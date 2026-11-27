// Package investments contiene la lógica de inversiones: posiciones con costo promedio, valuación,
// resumen de cartera y rebalanceo. Todo el dominio es puro (sin base ni HTTP), así se testea solo.
package investments

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Side es compra o venta.
type Side string

const (
	Buy  Side = "BUY"
	Sell Side = "SELL"
)

// Operation es una compra o venta de un activo.
type Operation struct {
	ID       string
	Date     calendar.Date
	Side     Side
	Quantity decimal.Decimal
	// Price es el precio unitario en Currency.
	Price    decimal.Decimal
	Currency money.Currency
	// Commission es la comisión total en Currency.
	Commission decimal.Decimal
	// FxRate son los ARS por 1 USD usados para convertir la operación.
	FxRate decimal.Decimal
	// CreatedAt desempata operaciones del mismo día.
	CreatedAt time.Time
}

// RatioChange es un cambio de ratio de un CEDEAR: la cantidad se multiplica por New/Old y el costo
// total no cambia.
type RatioChange struct {
	Date     calendar.Date
	OldRatio decimal.Decimal
	NewRatio decimal.Decimal
}

// Position es la tenencia de un activo calculada a partir de sus operaciones.
type Position struct {
	Quantity decimal.Decimal `json:"quantity"`
	// CostBasisUSD es el costo total de la posición abierta, comisiones incluidas.
	CostBasisUSD decimal.Decimal `json:"costBasisUsd"`
	// AvgCostUSD es el costo promedio por unidad.
	AvgCostUSD decimal.Decimal `json:"avgCostUsd"`
	// RealizedUSD es la ganancia realizada acumulada por ventas.
	RealizedUSD decimal.Decimal `json:"realizedUsd"`
	// BoughtUSD es la suma de compras (con comisión).
	BoughtUSD decimal.Decimal `json:"boughtUsd"`
	// SoldUSD es la suma de ventas netas de comisión.
	SoldUSD decimal.Decimal `json:"soldUsd"`
}

// OversellError indica una venta mayor a la tenencia disponible en esa fecha.
type OversellError struct {
	OperationID string
	Available   decimal.Decimal
	Requested   decimal.Decimal
}

func (e *OversellError) Error() string {
	return fmt.Sprintf("La venta supera la tenencia disponible (%s disponibles, %s vendidos).",
		e.Available.String(), e.Requested.String())
}

// dust es la tolerancia para errores de redondeo en cantidades fraccionarias (cripto).
var dust = decimal.New(1, -9)

// event es una operación o un cambio de ratio, ordenados en una sola línea de tiempo.
type event struct {
	date  calendar.Date
	ratio *RatioChange
	op    *Operation
}

// order define el orden dentro de un mismo día: primero los cambios de ratio (rigen desde el inicio
// del día), después compras y por último ventas, desempatando por creación.
func (e event) order() int {
	switch {
	case e.ratio != nil:
		return 0
	case e.op.Side == Buy:
		return 1
	default:
		return 2
	}
}

func compareEvents(a, b event) int {
	if c := a.date.Compare(b.date); c != 0 {
		return c
	}
	if c := cmp.Compare(a.order(), b.order()); c != 0 {
		return c
	}
	if a.op != nil && b.op != nil {
		return a.op.CreatedAt.Compare(b.op.CreatedAt)
	}
	return 0
}

// ComputePosition calcula la posición con el método de costo promedio ponderado en USD:
//
//   - Compra: costo = cantidad × precio + comisión, convertido a USD con el TC de la operación.
//   - Venta: ingreso neto = cantidad × precio − comisión (USD);
//     realizado = ingreso − costo promedio × cantidad.
//   - Cambio de ratio (CEDEAR): cantidad × (nuevo / viejo); el costo total no cambia.
//
// Devuelve *OversellError si alguna venta supera la tenencia a esa fecha.
func ComputePosition(ops []Operation, ratios []RatioChange) (Position, error) {
	events := make([]event, 0, len(ops)+len(ratios))
	for i := range ratios {
		events = append(events, event{date: ratios[i].Date, ratio: &ratios[i]})
	}
	for i := range ops {
		events = append(events, event{date: ops[i].Date, op: &ops[i]})
	}
	slices.SortStableFunc(events, compareEvents)

	var (
		quantity  = money.Zero
		costBasis = money.Zero
		realized  = money.Zero
		bought    = money.Zero
		sold      = money.Zero
	)

	for _, ev := range events {
		if r := ev.ratio; r != nil {
			if factor := money.SafeDiv(r.NewRatio, r.OldRatio); !factor.IsZero() {
				quantity = quantity.Mul(factor)
			}
			continue
		}

		op := ev.op
		gross := op.Quantity.Mul(op.Price)
		if op.Side == Buy {
			cost := money.ToUSD(gross.Add(op.Commission), op.Currency, op.FxRate)
			quantity = quantity.Add(op.Quantity)
			costBasis = costBasis.Add(cost)
			bought = bought.Add(cost)
			continue
		}

		if op.Quantity.Sub(quantity).GreaterThan(dust) {
			return Position{}, &OversellError{OperationID: op.ID, Available: quantity, Requested: op.Quantity}
		}
		proceeds := money.ToUSD(gross.Sub(op.Commission), op.Currency, op.FxRate)
		costOut := money.SafeDiv(costBasis, quantity).Mul(op.Quantity)
		realized = realized.Add(proceeds.Sub(costOut))
		sold = sold.Add(proceeds)
		quantity = quantity.Sub(op.Quantity)
		costBasis = costBasis.Sub(costOut)
		if quantity.Abs().LessThan(dust) {
			quantity, costBasis = money.Zero, money.Zero
		}
	}

	return Position{
		Quantity:     quantity,
		CostBasisUSD: costBasis,
		AvgCostUSD:   money.SafeDiv(costBasis, quantity),
		RealizedUSD:  realized,
		BoughtUSD:    bought,
		SoldUSD:      sold,
	}, nil
}

// QuantityAt es la tenencia al final del día date (para validar una venta nueva).
func QuantityAt(ops []Operation, ratios []RatioChange, date calendar.Date) (decimal.Decimal, error) {
	var opsUntil []Operation
	for _, o := range ops {
		if !o.Date.After(date) {
			opsUntil = append(opsUntil, o)
		}
	}
	var ratiosUntil []RatioChange
	for _, r := range ratios {
		if !r.Date.After(date) {
			ratiosUntil = append(ratiosUntil, r)
		}
	}
	p, err := ComputePosition(opsUntil, ratiosUntil)
	return p.Quantity, err
}

// Valuation es el valor de mercado de una posición.
type Valuation struct {
	ValueUSD      decimal.Decimal `json:"valueUsd"`
	UnrealizedUSD decimal.Decimal `json:"unrealizedUsd"`
	// UnrealizedPct en %: 12.5 = 12,5 %.
	UnrealizedPct decimal.Decimal `json:"unrealizedPct"`
}

// Value valúa la posición al precio dado. Sin precio, se toma el costo y la ganancia es 0 (mejor
// mostrar algo razonable que valuar en 0 un activo cuya cotización no se pudo obtener).
func Value(p Position, priceUSD decimal.NullDecimal) Valuation {
	if !priceUSD.Valid {
		return Valuation{ValueUSD: p.CostBasisUSD, UnrealizedUSD: money.Zero, UnrealizedPct: money.Zero}
	}
	value := p.Quantity.Mul(priceUSD.Decimal)
	unrealized := value.Sub(p.CostBasisUSD)
	return Valuation{
		ValueUSD:      value,
		UnrealizedUSD: unrealized,
		UnrealizedPct: money.Pct(unrealized, p.CostBasisUSD),
	}
}
