package projection

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, se esperaba %s", what, got, want)
	}
}

func spy(ret string) []Asset {
	return []Asset{{Symbol: "SPY", WeightPct: d("100"), ExpectedReturnPct: d(ret)}}
}

// base: aporte de 100 por mes, sin crecimiento, rendimiento e inflación 0, regla del 4 %.
func base() Input {
	return Input{
		InitialUSD:             decimal.Zero,
		MonthlyContributionUSD: d("100"),
		ContributionGrowth:     Growth{Mode: GrowthPct, Value: decimal.Zero},
		Years:                  1,
		Assets:                 spy("0"),
		CryptoScenario:         Base,
		InflationPct:           decimal.Zero,
		WithdrawalRatePct:      d("4"),
	}
}

func TestWeightedReturn(t *testing.T) {
	assets := []Asset{
		{Symbol: "SPY", WeightPct: d("60"), ExpectedReturnPct: d("8")},
		{Symbol: "QQQ", WeightPct: d("30"), ExpectedReturnPct: d("10")},
		{Symbol: "IBIT", WeightPct: d("10"), IsCrypto: true, Scenarios: map[Scenario]decimal.Decimal{
			Bear: d("-20"), Base: d("15"), Bull: d("40"),
		}},
	}
	eq(t, "base", WeightedReturn(assets, Base), "9.3") // 4,8 + 3 + 1,5
	eq(t, "bear", WeightedReturn(assets, Bear), "5.8")
	eq(t, "bull", WeightedReturn(assets, Bull), "11.8")

	// Pesos que no suman 100 se normalizan.
	eq(t, "normalizado", WeightedReturn([]Asset{
		{WeightPct: d("1"), ExpectedReturnPct: d("10")},
		{WeightPct: d("1"), ExpectedReturnPct: d("0")},
	}, Base), "5")

	eq(t, "sin activos", WeightedReturn(nil, Base), "0")
}

func TestContributionForYear(t *testing.T) {
	in := base()
	in.ContributionGrowth = Growth{Mode: GrowthPct, Value: d("10"), CapMonthlyUSD: decimal.NewNullDecimal(d("125"))}
	for year, want := range map[int]string{1: "100", 2: "110", 3: "121", 4: "125", 10: "125"} {
		eq(t, "aporte con +10 % y tope", ContributionForYear(in, year), want)
	}

	in.ContributionGrowth = Growth{Mode: GrowthFixed, Value: d("50")}
	eq(t, "aporte con +50 fijo, año 3", ContributionForYear(in, 3), "200")
}

func TestProjectWithoutReturnIsJustContributions(t *testing.T) {
	in := base()
	in.Years, in.InitialUSD = 2, d("1000")
	r := Project(in)
	eq(t, "aportado", r.Final.Contributed, "3400")
	eq(t, "valor", r.Final.Value, "3400")
	if !r.Final.Generated.IsZero() || len(r.Years) != 2 {
		t.Errorf("resultado = %+v", r.Final)
	}
}

func TestProjectCompoundsMonthly(t *testing.T) {
	in := base()
	in.MonthlyContributionUSD, in.InitialUSD, in.Years, in.Assets = decimal.Zero, d("1000"), 10, spy("7")
	r := Project(in)
	// 1000 × 1,07^10 = 1967,15: la tasa mensual equivalente reproduce la anual.
	eq(t, "valor a 10 años", r.Final.Value.RoundBank(2), "1967.15")
	eq(t, "rendimiento ponderado", r.WeightedReturnPct, "7")
}

func TestProjectRealValueAndWithdrawal(t *testing.T) {
	in := base()
	in.MonthlyContributionUSD, in.InitialUSD, in.InflationPct, in.Assets = decimal.Zero, d("100000"), d("3"), spy("3")
	r := Project(in)
	// Rinde lo mismo que la inflación: en dólares de hoy queda igual.
	eq(t, "valor real", r.Final.RealValue.RoundBank(2), "100000")
	eq(t, "renta anual (4 % de 103.000)", r.Final.AnnualIncome.RoundBank(2), "4120")
	eq(t, "renta mensual real", r.Final.MonthlyIncomeReal.RoundBank(2), "333.33")
}

func TestProjectAnnuity(t *testing.T) {
	in := base()
	in.Assets = spy("12.682503") // ≈ 1 % mensual
	// Valor futuro de 100 por mes durante 12 meses al 1 % ≈ 1268,25
	eq(t, "valor", Project(in).Final.Value.Round(0), "1268")
}

func TestProjectZeroYears(t *testing.T) {
	in := base()
	in.Years, in.InitialUSD = 0, d("500")
	r := Project(in)
	if len(r.Years) != 0 {
		t.Errorf("años = %d", len(r.Years))
	}
	eq(t, "valor", r.Final.Value, "500")
}

func TestProjectTotalLossIsBounded(t *testing.T) {
	in := base()
	in.InitialUSD, in.MonthlyContributionUSD, in.Assets = d("1000"), decimal.Zero, spy("-150")
	v := Project(in).Final.Value
	if v.IsNegative() || v.GreaterThan(d("1000")) {
		t.Errorf("con rendimiento < −100 %% el valor tiene que caer sin volverse negativo: %s", v)
	}
}
