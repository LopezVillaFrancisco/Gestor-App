package investments

import (
	"slices"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Holding es el valor actual de un activo en la cartera.
type Holding struct {
	AssetID  string
	ValueUSD decimal.Decimal
	PriceUSD decimal.NullDecimal
}

// Target es el porcentaje objetivo (0-100) de un activo.
type Target struct {
	AssetID   string
	TargetPct decimal.Decimal
}

// DriftRow compara la distribución actual de un activo con su objetivo.
type DriftRow struct {
	AssetID    string          `json:"assetId"`
	CurrentPct decimal.Decimal `json:"currentPct"`
	TargetPct  decimal.Decimal `json:"targetPct"`
	// DriftPts es actual − objetivo, en puntos porcentuales.
	DriftPts decimal.Decimal `json:"driftPts"`
	// Alert indica que el desvío supera el umbral configurado.
	Alert bool `json:"alert"`
}

// AllocationDrift calcula la distribución actual vs. la objetivo, con alerta cuando el desvío
// absoluto supera thresholdPts. Incluye activos con objetivo pero sin tenencia (y viceversa).
// Ordena por objetivo y luego por peso actual, de mayor a menor.
func AllocationDrift(holdings []Holding, targets []Target, thresholdPts decimal.Decimal) []DriftRow {
	total := money.Zero
	values := map[string]decimal.Decimal{}
	var ids []string // orden de aparición: los empates del sort quedan estables
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, h := range holdings {
		total = total.Add(h.ValueUSD)
		values[h.AssetID] = values[h.AssetID].Add(h.ValueUSD)
		add(h.AssetID)
	}
	goals := map[string]decimal.Decimal{}
	for _, t := range targets {
		goals[t.AssetID] = t.TargetPct
		add(t.AssetID)
	}

	rows := make([]DriftRow, 0, len(ids))
	for _, id := range ids {
		current := money.Pct(values[id], total)
		drift := current.Sub(goals[id])
		rows = append(rows, DriftRow{
			AssetID:    id,
			CurrentPct: current,
			TargetPct:  goals[id],
			DriftPts:   drift,
			// Con la cartera vacía no hay desvío real que avisar.
			Alert: !total.IsZero() && drift.Abs().GreaterThan(thresholdPts),
		})
	}
	slices.SortStableFunc(rows, func(a, b DriftRow) int {
		if c := b.TargetPct.Cmp(a.TargetPct); c != 0 {
			return c
		}
		return b.CurrentPct.Cmp(a.CurrentPct)
	})
	return rows
}

// Suggestion es cuánto aportar a un activo.
type Suggestion struct {
	AssetID   string          `json:"assetId"`
	AmountUSD decimal.Decimal `json:"amountUsd"`
	// ApproxUnits son las unidades aproximadas (redondeo hacia abajo), si hay precio.
	ApproxUnits decimal.NullDecimal `json:"approxUnits"`
}

// minSuggestion descarta montos que redondean a 0 centavos.
var minSuggestion = decimal.RequireFromString("0.005")

// SuggestContribution reparte un aporte nuevo para acercarse al objetivo SIN vender:
//
//  1. Calcula el faltante de cada activo contra su objetivo sobre el total después del aporte.
//  2. Si el aporte cubre todos los faltantes, los completa y reparte el resto según el objetivo.
//  3. Si no, reparte el aporte en proporción a los faltantes.
//
// Devuelve las sugerencias de mayor a menor monto.
func SuggestContribution(holdings []Holding, targets []Target, amountUSD decimal.Decimal) []Suggestion {
	var valid []Target
	for _, t := range targets {
		if t.TargetPct.IsPositive() {
			valid = append(valid, t)
		}
	}
	if !amountUSD.IsPositive() || len(valid) == 0 {
		return nil
	}

	byID := map[string]Holding{}
	current := money.Zero
	for _, h := range holdings {
		byID[h.AssetID] = h
		current = current.Add(h.ValueUSD)
	}
	newTotal := current.Add(amountUSD)

	targetSum := money.Zero
	for _, t := range valid {
		targetSum = targetSum.Add(t.TargetPct)
	}

	type deficit struct {
		id     string
		weight decimal.Decimal
		amount decimal.Decimal
	}
	deficits := make([]deficit, len(valid))
	totalDeficit := money.Zero
	for i, t := range valid {
		w := money.SafeDiv(t.TargetPct, targetSum)
		missing := decimal.Max(money.Zero, w.Mul(newTotal).Sub(byID[t.AssetID].ValueUSD))
		deficits[i] = deficit{id: t.AssetID, weight: w, amount: missing}
		totalDeficit = totalDeficit.Add(missing)
	}

	out := make([]Suggestion, 0, len(deficits))
	for _, df := range deficits {
		var amount decimal.Decimal
		if totalDeficit.LessThanOrEqual(amountUSD) {
			rest := amountUSD.Sub(totalDeficit)
			amount = df.amount.Add(rest.Mul(df.weight))
		} else {
			amount = amountUSD.Mul(money.SafeDiv(df.amount, totalDeficit))
		}
		if !amount.GreaterThan(minSuggestion) {
			continue
		}

		s := Suggestion{AssetID: df.id, AmountUSD: amount.RoundBank(2)}
		if p := byID[df.id].PriceUSD; p.Valid && p.Decimal.IsPositive() {
			s.ApproxUnits = decimal.NewNullDecimal(amount.Div(p.Decimal).Floor())
		}
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b Suggestion) int { return b.AmountUSD.Cmp(a.AmountUSD) })
	return out
}
