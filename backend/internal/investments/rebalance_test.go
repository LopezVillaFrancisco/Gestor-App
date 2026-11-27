package investments

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

var (
	holdings = []Holding{
		{AssetID: "SPY", ValueUSD: d("500"), PriceUSD: price("13")},
		{AssetID: "QQQ", ValueUSD: d("300"), PriceUSD: price("39")},
		{AssetID: "IBIT", ValueUSD: d("200"), PriceUSD: price("5")},
	}
	targets = []Target{
		{AssetID: "SPY", TargetPct: d("50")},
		{AssetID: "QQQ", TargetPct: d("40")},
		{AssetID: "IBIT", TargetPct: d("10")},
	}
)

func byAsset[T any](rows []T, id func(T) string) map[string]T {
	m := map[string]T{}
	for _, r := range rows {
		m[id(r)] = r
	}
	return m
}

func TestAllocationDrift(t *testing.T) {
	rows := AllocationDrift(holdings, targets, d("5"))
	by := byAsset(rows, func(r DriftRow) string { return r.AssetID })

	eq(t, "SPY actual", by["SPY"].CurrentPct, "50")
	if by["SPY"].Alert {
		t.Error("SPY está en objetivo: no debería alertar")
	}
	eq(t, "QQQ desvío", by["QQQ"].DriftPts, "-10")
	eq(t, "IBIT desvío", by["IBIT"].DriftPts, "10")
	if !by["QQQ"].Alert || !by["IBIT"].Alert {
		t.Error("QQQ e IBIT superan el umbral de 5 puntos")
	}

	order := []string{rows[0].AssetID, rows[1].AssetID, rows[2].AssetID}
	if order[0] != "SPY" || order[1] != "QQQ" || order[2] != "IBIT" {
		t.Errorf("orden por objetivo = %v", order)
	}
}

func TestAllocationDriftTargetWithoutHolding(t *testing.T) {
	rows := AllocationDrift(nil, []Target{{AssetID: "MCD", TargetPct: d("20")}}, d("5"))
	if len(rows) != 1 || !rows[0].CurrentPct.IsZero() || rows[0].Alert {
		t.Errorf("sin cartera no hay alerta: %+v", rows)
	}
}

func TestSuggestContributionFillsDeficits(t *testing.T) {
	s := SuggestContribution(holdings, targets, d("100"))
	// total post-aporte 1100: QQQ objetivo 440 → faltan 140; SPY 550 → faltan 50; IBIT sobra.
	if len(s) != 2 || s[0].AssetID != "QQQ" || s[1].AssetID != "SPY" {
		t.Fatalf("sugerencias = %+v", s)
	}
	eq(t, "suma", money.Sum(s[0].AmountUSD, s[1].AmountUSD), "100")

	// Unidades aproximadas con el precio, redondeando hacia abajo.
	eq(t, "unidades QQQ", s[0].ApproxUnits.Decimal, s[0].AmountUSD.Div(d("39")).Floor().String())
}

func TestSuggestContributionSpreadsTheRest(t *testing.T) {
	s := SuggestContribution(holdings, targets, d("1000"))
	// total 2000 → SPY 1000 (+500), QQQ 800 (+500), IBIT 200 (+0)
	by := byAsset(s, func(x Suggestion) string { return x.AssetID })
	if len(s) != 2 {
		t.Fatalf("sugerencias = %+v", s)
	}
	eq(t, "SPY", by["SPY"].AmountUSD, "500")
	eq(t, "QQQ", by["QQQ"].AmountUSD, "500")
}

func TestSuggestContributionEmptyPortfolio(t *testing.T) {
	s := SuggestContribution(nil, targets, d("200"))
	by := byAsset(s, func(x Suggestion) string { return x.AssetID })
	eq(t, "SPY", by["SPY"].AmountUSD, "100")
	eq(t, "QQQ", by["QQQ"].AmountUSD, "80")
	eq(t, "IBIT", by["IBIT"].AmountUSD, "20")
	if by["SPY"].ApproxUnits.Valid {
		t.Error("sin tenencia no hay precio para estimar unidades")
	}
}

func TestSuggestContributionNothingToDo(t *testing.T) {
	cases := map[string][]Suggestion{
		"sin objetivos":     SuggestContribution(holdings, nil, d("100")),
		"aporte cero":       SuggestContribution(holdings, targets, decimal.Zero),
		"aporte negativo":   SuggestContribution(holdings, targets, d("-5")),
		"objetivos en cero": SuggestContribution(holdings, []Target{{AssetID: "SPY", TargetPct: decimal.Zero}}, d("100")),
	}
	for name, s := range cases {
		if len(s) != 0 {
			t.Errorf("%s: %+v", name, s)
		}
	}
}
