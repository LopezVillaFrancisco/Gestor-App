package investments

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func price(s string) decimal.NullDecimal { return decimal.NewNullDecimal(d(s)) }

// eq compara por valor (15.1 == 15.10) y muestra ambos lados si falla.
func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, se esperaba %s", what, got, want)
	}
}

// op arma una operación con defaults razonables: 1 unidad a USD 1, sin comisión, TC 1000.
func op(side Side, date string, opts ...func(*Operation)) Operation {
	o := Operation{
		ID:         date + string(side),
		Date:       calendar.MustDate(date),
		Side:       side,
		Quantity:   d("1"),
		Price:      d("1"),
		Currency:   money.USD,
		Commission: d("0"),
		FxRate:     d("1000"),
	}
	for _, f := range opts {
		f(&o)
	}
	return o
}

func qty(s string) func(*Operation) { return func(o *Operation) { o.Quantity = d(s) } }
func at(s string) func(*Operation)  { return func(o *Operation) { o.Price = d(s) } }
func fee(s string) func(*Operation) { return func(o *Operation) { o.Commission = d(s) } }
func ars(fx string) func(*Operation) {
	return func(o *Operation) { o.Currency, o.FxRate = money.ARS, d(fx) }
}

func mustPosition(t *testing.T, ops []Operation, ratios []RatioChange) Position {
	t.Helper()
	p, err := ComputePosition(ops, ratios)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	return p
}

func TestAverageCostIncludesCommissions(t *testing.T) {
	p := mustPosition(t, []Operation{
		op(Buy, "2026-01-10", qty("10"), at("10"), fee("1")),
		op(Buy, "2026-02-10", qty("10"), at("20"), fee("1")),
	}, nil)
	eq(t, "cantidad", p.Quantity, "20")
	eq(t, "costo", p.CostBasisUSD, "302")
	eq(t, "costo promedio", p.AvgCostUSD, "15.1")
	eq(t, "realizado", p.RealizedUSD, "0")
}

func TestBuyInARSUsesOperationFxRate(t *testing.T) {
	// 5 × 20.000 = 100.000 ARS / 1.250 = 80 USD
	p := mustPosition(t, []Operation{op(Buy, "2026-01-10", qty("5"), at("20000"), ars("1250"))}, nil)
	eq(t, "costo", p.CostBasisUSD, "80")
}

func TestSellRealizesGainAgainstAverageCost(t *testing.T) {
	p := mustPosition(t, []Operation{
		op(Buy, "2026-01-10", qty("10"), at("10")),
		op(Buy, "2026-01-11", qty("10"), at("20")),
		op(Sell, "2026-03-01", qty("5"), at("30"), fee("2")),
	}, nil)
	// promedio 15; ingreso neto 150 − 2 = 148; costo de salida 75 → realizado 73
	eq(t, "realizado", p.RealizedUSD, "73")
	eq(t, "cantidad", p.Quantity, "15")
	eq(t, "costo", p.CostBasisUSD, "225")
	eq(t, "costo promedio", p.AvgCostUSD, "15")
	eq(t, "vendido", p.SoldUSD, "148")
}

func TestSellingEverythingClosesThePosition(t *testing.T) {
	p := mustPosition(t, []Operation{
		op(Buy, "2026-01-10", qty("0.5"), at("60000")),
		op(Sell, "2026-01-20", qty("0.5"), at("50000")),
	}, nil)
	if !p.Quantity.IsZero() || !p.CostBasisUSD.IsZero() {
		t.Errorf("posición no cerrada: %+v", p)
	}
	eq(t, "realizado", p.RealizedUSD, "-5000")
}

func TestBuysComeBeforeSellsOnTheSameDay(t *testing.T) {
	p := mustPosition(t, []Operation{
		op(Sell, "2026-01-10", at("12")),
		op(Buy, "2026-01-10", at("10")),
	}, nil)
	eq(t, "realizado", p.RealizedUSD, "2")
}

func TestOversellIsRejected(t *testing.T) {
	_, err := ComputePosition([]Operation{
		op(Buy, "2026-01-10"),
		op(Sell, "2026-01-11", qty("2")),
	}, nil)
	var oe *OversellError
	if !errors.As(err, &oe) {
		t.Fatalf("se esperaba OversellError, se obtuvo %v", err)
	}
	eq(t, "disponible", oe.Available, "1")
	eq(t, "pedido", oe.Requested, "2")
}

func TestSameDayTiesBreakByCreation(t *testing.T) {
	base := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	first := op(Sell, "2026-01-11", qty("1"), at("20"))
	first.CreatedAt = base
	second := op(Sell, "2026-01-11", qty("1"), at("30"))
	second.CreatedAt = base.Add(time.Minute)

	// Pasadas al revés: igual tienen que aplicarse en orden de creación.
	p := mustPosition(t, []Operation{op(Buy, "2026-01-10", qty("2"), at("10")), second, first}, nil)
	eq(t, "realizado", p.RealizedUSD, "30") // (20 − 10) + (30 − 10)
}

func TestRatioChangeAdjustsQuantityNotCost(t *testing.T) {
	p := mustPosition(t,
		[]Operation{op(Buy, "2026-01-10", qty("10"), at("20"))},
		[]RatioChange{{Date: calendar.MustDate("2026-02-01"), OldRatio: d("10"), NewRatio: d("20")}},
	)
	eq(t, "cantidad", p.Quantity, "20")
	eq(t, "costo", p.CostBasisUSD, "200")
	eq(t, "costo promedio", p.AvgCostUSD, "10")
}

func TestRatioChangeAppliesAtStartOfDay(t *testing.T) {
	p := mustPosition(t,
		[]Operation{
			op(Buy, "2026-01-10", qty("10"), at("20")),
			op(Buy, "2026-02-01", qty("5"), at("10")),
		},
		[]RatioChange{{Date: calendar.MustDate("2026-02-01"), OldRatio: d("1"), NewRatio: d("2")}},
	)
	eq(t, "cantidad", p.Quantity, "25") // 10 × 2 + 5: la compra del día ya es con el ratio nuevo
}

func TestValue(t *testing.T) {
	p := mustPosition(t, []Operation{op(Buy, "2026-01-10", qty("10"), at("10"))}, nil)
	v := Value(p, price("12"))
	eq(t, "valor", v.ValueUSD, "120")
	eq(t, "no realizado", v.UnrealizedUSD, "20")
	eq(t, "no realizado %", v.UnrealizedPct, "20")

	v = Value(p, decimal.NullDecimal{})
	eq(t, "valor sin precio", v.ValueUSD, "100")
	if !v.UnrealizedUSD.IsZero() {
		t.Error("sin precio la ganancia no realizada es 0")
	}
}

func TestQuantityAt(t *testing.T) {
	ops := []Operation{op(Buy, "2026-01-10", qty("3")), op(Buy, "2026-03-10", qty("4"))}
	for date, want := range map[string]string{"2026-01-09": "0", "2026-02-01": "3", "2026-03-10": "7"} {
		q, err := QuantityAt(ops, nil, calendar.MustDate(date))
		if err != nil {
			t.Fatal(err)
		}
		eq(t, "tenencia al "+date, q, want)
	}
}

func TestSummarize(t *testing.T) {
	spy, err := SummarizeAsset(AssetInput{
		ID: "spy", Symbol: "SPY", Type: Cedear,
		Operations:   []Operation{op(Buy, "2026-01-10", qty("10"), at("10"))},
		PriceUSD:     price("11"),
		DayChangePct: price("10"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// valor 110, cierre anterior 100 → +10 en el día
	eq(t, "variación del día", spy.DayChangeUSD, "10")

	btc, err := SummarizeAsset(AssetInput{
		ID: "btc", Symbol: "BTC", Type: Crypto,
		Operations: []Operation{
			op(Buy, "2026-01-10", qty("2"), at("50")),
			op(Sell, "2026-02-10", qty("1"), at("80")),
		},
		// Sin cotización: se valúa al costo.
	})
	if err != nil {
		t.Fatal(err)
	}
	if btc.HasPrice || !btc.DayChangeUSD.IsZero() {
		t.Errorf("sin precio: %+v", btc)
	}

	tot := Summarize([]AssetSummary{spy, btc})
	eq(t, "valor", tot.ValueUSD, "160")                  // 110 + 50 al costo
	eq(t, "aportado neto", tot.NetContributedUSD, "120") // 200 comprado − 80 vendido
	eq(t, "realizado", tot.RealizedUSD, "30")
	eq(t, "no realizado", tot.UnrealizedUSD, "10")
	eq(t, "ganancia total", tot.TotalGainUSD, "40")
	eq(t, "ganancia total %", tot.TotalGainPct, "20")                     // 40 / 200
	eq(t, "variación del día %", tot.DayChangePct.RoundBank(4), "6.6667") // 10 / 150
}

func TestSummarizeAssetPropagatesOversell(t *testing.T) {
	_, err := SummarizeAsset(AssetInput{Operations: []Operation{op(Sell, "2026-01-10")}})
	var oe *OversellError
	if !errors.As(err, &oe) {
		t.Fatalf("se esperaba OversellError, se obtuvo %v", err)
	}
}

func TestCedearPriceFromUnderlying(t *testing.T) {
	eq(t, "USD", CedearUSDFromUnderlying(d("600"), d("20")), "30")
	eq(t, "ARS", CedearARSFromUnderlying(d("600"), d("20"), d("1200")), "36000")
	eq(t, "ratio 0", CedearUSDFromUnderlying(d("600"), d("0")), "0")
}
