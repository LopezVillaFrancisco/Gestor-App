// Package emergency contiene la lógica del fondo de emergencia ("colchón").
package emergency

import (
	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Status es el estado del colchón contra su objetivo.
type Status struct {
	TargetUSD    decimal.Decimal `json:"targetUsd"`
	BalanceUSD   decimal.Decimal `json:"balanceUsd"`
	RemainingUSD decimal.Decimal `json:"remainingUsd"`
	// ProgressPct va de 0 a 100.
	ProgressPct decimal.Decimal `json:"progressPct"`
	// MonthsCovered son los meses de gastos que cubre el saldo actual.
	MonthsCovered decimal.Decimal `json:"monthsCovered"`
	Complete      bool            `json:"complete"`
	// HasBaseline es false si no hay gastos cargados: sin eso no se puede calcular el objetivo.
	HasBaseline bool `json:"hasBaseline"`
}

// Compute calcula el estado. Objetivo = meses × gasto mensual promedio (USD).
func Compute(balanceUSD, avgMonthlyExpenseUSD decimal.Decimal, targetMonths int) Status {
	hasBaseline := avgMonthlyExpenseUSD.IsPositive()
	target := avgMonthlyExpenseUSD.Mul(decimal.NewFromInt(int64(targetMonths)))
	progress := money.Zero
	if hasBaseline {
		progress = decimal.Min(money.Hundred, money.Pct(balanceUSD, target))
	}
	return Status{
		TargetUSD:     target,
		BalanceUSD:    balanceUSD,
		RemainingUSD:  decimal.Max(money.Zero, target.Sub(balanceUSD)),
		ProgressPct:   progress,
		MonthsCovered: money.SafeDiv(balanceUSD, avgMonthlyExpenseUSD),
		Complete:      hasBaseline && balanceUSD.GreaterThanOrEqual(target),
		HasBaseline:   hasBaseline,
	}
}

// MonthsToComplete estima cuántos meses faltan aportando monthlyUSD por mes. Devuelve nil si no
// se completa nunca (aporte cero o negativo).
func MonthsToComplete(remainingUSD, monthlyUSD decimal.Decimal) *int {
	n := 0
	switch {
	case !remainingUSD.IsPositive():
	case !monthlyUSD.IsPositive():
		return nil
	default:
		n = int(remainingUSD.Div(monthlyUSD).Ceil().IntPart())
	}
	return &n
}
