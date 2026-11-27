// Package projection simula la evolución de la cartera a largo plazo: interés compuesto mensual,
// aportes crecientes, escenarios para cripto, inflación en USD y renta con la regla del 4 %.
package projection

import (
	"math"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Scenario es el escenario de rendimiento para cripto.
type Scenario string

const (
	Bear Scenario = "bear"
	Base Scenario = "base"
	Bull Scenario = "bull"
)

// Valid indica si es un escenario conocido.
func (s Scenario) Valid() bool { return s == Bear || s == Base || s == Bull }

// Asset es un activo de la distribución objetivo con su rendimiento esperado.
type Asset struct {
	Symbol string `json:"symbol"`
	// WeightPct es el peso en la distribución (se normaliza: no hace falta que sumen 100).
	WeightPct decimal.Decimal `json:"weightPct"`
	IsCrypto  bool            `json:"isCrypto"`
	// ExpectedReturnPct es el rendimiento anual esperado en USD (%).
	ExpectedReturnPct decimal.Decimal `json:"expectedReturnPct"`
	// Scenarios reemplaza a ExpectedReturnPct en cripto, según el escenario elegido.
	Scenarios map[Scenario]decimal.Decimal `json:"scenarios,omitempty"`
}

// GrowthMode es cómo aumenta el aporte cada año.
type GrowthMode string

const (
	// GrowthPct aumenta el aporte un porcentaje por año.
	GrowthPct GrowthMode = "pct"
	// GrowthFixed le suma un monto fijo en USD por año.
	GrowthFixed GrowthMode = "fixed"
)

// Growth es el aumento anual del aporte mensual.
type Growth struct {
	Mode  GrowthMode      `json:"mode"`
	Value decimal.Decimal `json:"value"`
	// CapMonthlyUSD es el tope del aporte mensual (opcional).
	CapMonthlyUSD decimal.NullDecimal `json:"capMonthlyUsd"`
}

// Input son los supuestos de la proyección.
type Input struct {
	InitialUSD             decimal.Decimal `json:"initialUsd"`
	MonthlyContributionUSD decimal.Decimal `json:"monthlyContributionUsd"`
	ContributionGrowth     Growth          `json:"contributionGrowth"`
	Years                  int             `json:"years"`
	Assets                 []Asset         `json:"assets"`
	CryptoScenario         Scenario        `json:"cryptoScenario"`
	// InflationPct es la inflación anual en USD (%), para expresar resultados en dólares de hoy.
	InflationPct decimal.Decimal `json:"inflationPct"`
	// WithdrawalRatePct es la tasa de retiro seguro (%): la regla del 4 %.
	WithdrawalRatePct decimal.Decimal `json:"withdrawalRatePct"`
}

// Year es el resultado al cierre de un año.
type Year struct {
	Year                int             `json:"year"`
	MonthlyContribution decimal.Decimal `json:"monthlyContribution"`
	ContributedThisYear decimal.Decimal `json:"contributedThisYear"`
	// Contributed es el capital inicial más los aportes acumulados.
	Contributed decimal.Decimal `json:"contributed"`
	Value       decimal.Decimal `json:"value"`
	// Generated es Value − Contributed: lo que generó el interés compuesto.
	Generated decimal.Decimal `json:"generated"`
	// RealValue es Value en dólares de hoy.
	RealValue decimal.Decimal `json:"realValue"`
	// AnnualIncome es la renta anual nominal con la tasa de retiro.
	AnnualIncome decimal.Decimal `json:"annualIncome"`
	// MonthlyIncomeReal es la renta mensual en dólares de hoy.
	MonthlyIncomeReal decimal.Decimal `json:"monthlyIncomeReal"`
}

// Result es la proyección completa.
type Result struct {
	WeightedReturnPct decimal.Decimal `json:"weightedReturnPct"`
	Years             []Year          `json:"years"`
	Final             Year            `json:"final"`
}

var (
	one      = decimal.NewFromInt(1)
	twelve   = decimal.NewFromInt(12)
	minRate  = decimal.RequireFromString("-0.99") // un rendimiento de −100 % o peor no tiene sentido
	monthsPY = 12
)

// WeightedReturn es el rendimiento anual (%) ponderado por la distribución objetivo, usando para
// cripto el escenario elegido.
func WeightedReturn(assets []Asset, scenario Scenario) decimal.Decimal {
	total := money.Zero
	for _, a := range assets {
		total = total.Add(a.WeightPct)
	}
	if total.IsZero() {
		return money.Zero
	}
	r := money.Zero
	for _, a := range assets {
		ret := a.ExpectedReturnPct
		if s, ok := a.Scenarios[scenario]; a.IsCrypto && ok {
			ret = s
		}
		r = r.Add(a.WeightPct.Div(total).Mul(ret))
	}
	return r
}

// ContributionForYear es el aporte mensual del año year (desde 1), con el aumento anual y el tope.
func ContributionForYear(in Input, year int) decimal.Decimal {
	g := in.ContributionGrowth
	c := in.MonthlyContributionUSD
	capped := func(v decimal.Decimal) decimal.Decimal {
		if g.CapMonthlyUSD.Valid && v.GreaterThan(g.CapMonthlyUSD.Decimal) {
			return g.CapMonthlyUSD.Decimal
		}
		return v
	}
	for y := 2; y <= year; y++ {
		if g.Mode == GrowthFixed {
			c = c.Add(g.Value)
		} else {
			c = c.Mul(one.Add(g.Value.Div(money.Hundred)))
		}
		c = capped(c)
	}
	return decimal.Max(money.Zero, capped(c))
}

// Project simula con capitalización mensual (tasa mensual equivalente a la anual) y aportes a fin
// de cada mes. Los resultados van en USD nominales y reales (descontando la inflación en USD).
func Project(in Input) Result {
	annual := WeightedReturn(in.Assets, in.CryptoScenario).Div(money.Hundred)
	growth := one.Add(monthlyRate(decimal.Max(minRate, annual)))
	inflation := one.Add(in.InflationPct.Div(money.Hundred))
	withdrawal := in.WithdrawalRatePct.Div(money.Hundred)

	value := in.InitialUSD
	contributed := in.InitialUSD
	years := make([]Year, 0, max(in.Years, 0))

	for y := 1; y <= in.Years; y++ {
		monthly := ContributionForYear(in, y)
		for range monthsPY {
			value = value.Mul(growth).Add(monthly)
			contributed = contributed.Add(monthly)
		}
		realValue := money.SafeDiv(value, inflation.Pow(decimal.NewFromInt(int64(y))))
		years = append(years, Year{
			Year:                y,
			MonthlyContribution: monthly,
			ContributedThisYear: monthly.Mul(twelve),
			Contributed:         contributed,
			Value:               value,
			Generated:           value.Sub(contributed),
			RealValue:           realValue,
			AnnualIncome:        value.Mul(withdrawal),
			MonthlyIncomeReal:   realValue.Mul(withdrawal).Div(twelve),
		})
	}

	final := Year{
		MonthlyContribution: in.MonthlyContributionUSD,
		ContributedThisYear: money.Zero,
		Contributed:         in.InitialUSD,
		Value:               in.InitialUSD,
		Generated:           money.Zero,
		RealValue:           in.InitialUSD,
		AnnualIncome:        in.InitialUSD.Mul(withdrawal),
		MonthlyIncomeReal:   in.InitialUSD.Mul(withdrawal).Div(twelve),
	}
	if len(years) > 0 {
		final = years[len(years)-1]
	}
	return Result{WeightedReturnPct: annual.Mul(money.Hundred), Years: years, Final: final}
}

// monthlyRate es la tasa mensual equivalente a una anual: (1 + r)^(1/12) − 1.
//
// La raíz duodécima se calcula en float64: decimal no tiene raíces exactas y para una proyección
// (que ya es una estimación) 15 dígitos significativos sobran. El resto del cálculo, aportes y
// acumulado, sigue en decimal.
func monthlyRate(annual decimal.Decimal) decimal.Decimal {
	r := annual.InexactFloat64()
	return decimal.NewFromFloat(math.Pow(1+r, 1.0/12) - 1)
}

// Supuestos por defecto (editables desde la app): rendimientos conservadores de largo plazo en USD.
var (
	DefaultReturns = map[string]decimal.Decimal{
		"SPY": decimal.NewFromInt(8),
		"QQQ": decimal.NewFromInt(9),
		"MCD": decimal.NewFromInt(7),
	}
	DefaultEquityReturn    = decimal.NewFromInt(7)
	DefaultCryptoScenarios = map[Scenario]decimal.Decimal{
		Bear: decimal.NewFromInt(-10),
		Base: decimal.NewFromInt(12),
		Bull: decimal.NewFromInt(30),
	}
)
