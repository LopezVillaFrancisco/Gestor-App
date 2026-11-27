package investments

import (
	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// AssetType es el tipo de instrumento.
type AssetType string

const (
	Cedear AssetType = "CEDEAR"
	Stock  AssetType = "STOCK"
	ETF    AssetType = "ETF"
	Crypto AssetType = "CRYPTO"
)

// AssetInput es lo necesario para resumir un activo: sus operaciones y su cotización actual.
type AssetInput struct {
	ID           string
	Symbol       string
	Name         string
	Type         AssetType
	Color        *string
	Operations   []Operation
	RatioChanges []RatioChange
	PriceUSD     decimal.NullDecimal
	DayChangePct decimal.NullDecimal
}

// AssetSummary es la posición valuada de un activo.
type AssetSummary struct {
	ID     string    `json:"id"`
	Symbol string    `json:"symbol"`
	Name   string    `json:"name"`
	Type   AssetType `json:"type"`
	Color  *string   `json:"color"`
	Position
	Valuation
	PriceUSD     decimal.NullDecimal `json:"priceUsd"`
	DayChangePct decimal.NullDecimal `json:"dayChangePct"`
	DayChangeUSD decimal.Decimal     `json:"dayChangeUsd"`
	HasPrice     bool                `json:"hasPrice"`
}

// SummarizeAsset calcula posición, valuación y variación del día de un activo.
func SummarizeAsset(a AssetInput) (AssetSummary, error) {
	pos, err := ComputePosition(a.Operations, a.RatioChanges)
	if err != nil {
		return AssetSummary{}, err
	}
	val := Value(pos, a.PriceUSD)

	// Variación del día = valor actual − valor al cierre anterior, con cierre = valor / (1 + var%).
	dayChange := money.Zero
	if a.PriceUSD.Valid && a.DayChangePct.Valid {
		prevClose := money.SafeDiv(val.ValueUSD, a.DayChangePct.Decimal.Div(money.Hundred).Add(decimal.NewFromInt(1)))
		dayChange = val.ValueUSD.Sub(prevClose)
	}

	return AssetSummary{
		ID:           a.ID,
		Symbol:       a.Symbol,
		Name:         a.Name,
		Type:         a.Type,
		Color:        a.Color,
		Position:     pos,
		Valuation:    val,
		PriceUSD:     a.PriceUSD,
		DayChangePct: a.DayChangePct,
		DayChangeUSD: dayChange,
		HasPrice:     a.PriceUSD.Valid,
	}, nil
}

// Totals es el resumen de toda la cartera.
type Totals struct {
	ValueUSD decimal.Decimal `json:"valueUsd"`
	// NetContributedUSD es lo aportado neto: compras − ventas.
	NetContributedUSD decimal.Decimal `json:"netContributedUsd"`
	CostBasisUSD      decimal.Decimal `json:"costBasisUsd"`
	UnrealizedUSD     decimal.Decimal `json:"unrealizedUsd"`
	UnrealizedPct     decimal.Decimal `json:"unrealizedPct"`
	RealizedUSD       decimal.Decimal `json:"realizedUsd"`
	// TotalGainUSD = no realizada + realizada.
	TotalGainUSD decimal.Decimal `json:"totalGainUsd"`
	// TotalGainPct se calcula sobre lo comprado: sigue teniendo sentido aunque haya ventas.
	TotalGainPct decimal.Decimal `json:"totalGainPct"`
	DayChangeUSD decimal.Decimal `json:"dayChangeUsd"`
	DayChangePct decimal.Decimal `json:"dayChangePct"`
}

// Summarize suma los activos en los totales de la cartera.
func Summarize(assets []AssetSummary) Totals {
	var value, bought, sold, cost, unrealized, realized, dayChange decimal.Decimal
	for _, a := range assets {
		value = value.Add(a.ValueUSD)
		bought = bought.Add(a.BoughtUSD)
		sold = sold.Add(a.SoldUSD)
		cost = cost.Add(a.CostBasisUSD)
		unrealized = unrealized.Add(a.UnrealizedUSD)
		realized = realized.Add(a.RealizedUSD)
		dayChange = dayChange.Add(a.DayChangeUSD)
	}
	totalGain := unrealized.Add(realized)
	return Totals{
		ValueUSD:          value,
		NetContributedUSD: bought.Sub(sold),
		CostBasisUSD:      cost,
		UnrealizedUSD:     unrealized,
		UnrealizedPct:     money.Pct(unrealized, cost),
		RealizedUSD:       realized,
		TotalGainUSD:      totalGain,
		TotalGainPct:      money.Pct(totalGain, bought),
		DayChangeUSD:      dayChange,
		DayChangePct:      money.Pct(dayChange, value.Sub(dayChange)),
	}
}

// CedearUSDFromUnderlying es el precio en USD de un CEDEAR: subyacente / ratio.
func CedearUSDFromUnderlying(underlyingUSD, ratio decimal.Decimal) decimal.Decimal {
	return money.SafeDiv(underlyingUSD, ratio)
}

// CedearARSFromUnderlying es el precio en ARS de un CEDEAR: subyacente / ratio × CCL.
func CedearARSFromUnderlying(underlyingUSD, ratio, ccl decimal.Decimal) decimal.Decimal {
	return money.SafeDiv(underlyingUSD, ratio).Mul(ccl)
}
