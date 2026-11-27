// Package budget contiene la lógica del presupuesto: resumen mensual, promedio de gastos y reparto
// del ingreso según la regla de asignación.
package budget

import (
	"slices"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Kind es ingreso o gasto.
type Kind string

const (
	Income  Kind = "INCOME"
	Expense Kind = "EXPENSE"
)

// Entry es un movimiento del presupuesto.
type Entry struct {
	Date     calendar.Date
	Amount   decimal.Decimal
	Currency money.Currency
	// FxRate son los ARS por 1 USD del día (MEP).
	FxRate     decimal.Decimal
	CategoryID string
	Kind       Kind
}

func (e Entry) addTo(a money.Amounts) money.Amounts {
	return a.AddConverted(e.Amount, e.Currency, e.FxRate)
}

// CategoryTotal es el total de una categoría en el mes.
type CategoryTotal struct {
	CategoryID string          `json:"categoryId"`
	ARS        decimal.Decimal `json:"ars"`
	USD        decimal.Decimal `json:"usd"`
	// Pct es el peso de la categoría sobre el total del mes (en ARS).
	Pct decimal.Decimal `json:"pct"`
}

// MonthSummary es el resumen de un mes. Los montos van en ARS nominales (la moneda en la que se
// cobra) y en USD convertidos con el MEP del día de cada movimiento.
type MonthSummary struct {
	Month   calendar.Month `json:"month"`
	Income  money.Amounts  `json:"income"`
	Expense money.Amounts  `json:"expense"`
	Savings money.Amounts  `json:"savings"`
	// SavingsRate es el % del ingreso que se ahorró (en USD, robusto a la inflación).
	SavingsRate       decimal.Decimal `json:"savingsRate"`
	ExpenseByCategory []CategoryTotal `json:"expenseByCategory"`
	IncomeByCategory  []CategoryTotal `json:"incomeByCategory"`
	Entries           int             `json:"entries"`
}

func byCategory(entries []Entry) []CategoryTotal {
	totals := map[string]money.Amounts{}
	var order []string
	for _, e := range entries {
		if _, ok := totals[e.CategoryID]; !ok {
			order = append(order, e.CategoryID)
		}
		totals[e.CategoryID] = e.addTo(totals[e.CategoryID])
	}
	grand := money.Zero
	for _, t := range totals {
		grand = grand.Add(t.ARS)
	}

	out := make([]CategoryTotal, 0, len(order))
	for _, id := range order {
		t := totals[id]
		out = append(out, CategoryTotal{CategoryID: id, ARS: t.ARS, USD: t.USD, Pct: money.Pct(t.ARS, grand)})
	}
	slices.SortStableFunc(out, func(a, b CategoryTotal) int { return b.ARS.Cmp(a.ARS) })
	return out
}

// Summarize resume los movimientos de month.
func Summarize(entries []Entry, month calendar.Month) MonthSummary {
	var incomes, expenses []Entry
	for _, e := range entries {
		if !month.Contains(e.Date) {
			continue
		}
		if e.Kind == Income {
			incomes = append(incomes, e)
		} else {
			expenses = append(expenses, e)
		}
	}

	var income, expense money.Amounts
	for _, e := range incomes {
		income = e.addTo(income)
	}
	for _, e := range expenses {
		expense = e.addTo(expense)
	}
	savings := income.Sub(expense)

	return MonthSummary{
		Month:             month,
		Income:            income,
		Expense:           expense,
		Savings:           savings,
		SavingsRate:       money.Pct(savings.USD, income.USD),
		ExpenseByCategory: byCategory(expenses),
		IncomeByCategory:  byCategory(incomes),
		Entries:           len(incomes) + len(expenses),
	}
}

// ExpenseAverage es el gasto mensual promedio.
type ExpenseAverage struct {
	// AvgUSD es el promedio en USD (robusto a la inflación).
	AvgUSD decimal.Decimal `json:"avgUsd"`
	// AvgARS es el promedio de los montos nominales en ARS (referencia).
	AvgARS decimal.Decimal `json:"avgArs"`
	// Months son los meses con datos usados, en orden.
	Months []calendar.Month `json:"months"`
	Window int              `json:"window"`
}

// AverageMonthlyExpenses promedia los gastos de los últimos window meses COMPLETOS (sin contar
// current). Solo cuenta meses con al menos un gasto, así los primeros meses de uso no se diluyen
// con ceros. Si todavía no hay ningún mes completo, usa current como estimación.
func AverageMonthlyExpenses(entries []Entry, current calendar.Month, window int) ExpenseAverage {
	totals := map[calendar.Month]money.Amounts{}
	for _, e := range entries {
		if e.Kind == Expense {
			totals[e.Date.Month()] = e.addTo(totals[e.Date.Month()])
		}
	}

	var months []calendar.Month
	for i := window; i >= 1; i-- { // del más viejo al más nuevo
		if m := current.Add(-i); hasKey(totals, m) {
			months = append(months, m)
		}
	}
	if len(months) == 0 && hasKey(totals, current) {
		months = []calendar.Month{current}
	}
	if len(months) == 0 {
		return ExpenseAverage{AvgUSD: money.Zero, AvgARS: money.Zero, Months: []calendar.Month{}, Window: window}
	}

	var sum money.Amounts
	for _, m := range months {
		sum = money.Amounts{ARS: sum.ARS.Add(totals[m].ARS), USD: sum.USD.Add(totals[m].USD)}
	}
	n := decimal.NewFromInt(int64(len(months)))
	return ExpenseAverage{AvgUSD: sum.USD.Div(n), AvgARS: sum.ARS.Div(n), Months: months, Window: window}
}

func hasKey[K comparable, V any](m map[K]V, k K) bool {
	_, ok := m[k]
	return ok
}

// Rule es la regla de reparto del ingreso. Los porcentajes suman 100.
type Rule struct {
	SpendPct     decimal.Decimal `json:"spendPct"`
	InvestPct    decimal.Decimal `json:"investPct"`
	EmergencyPct decimal.Decimal `json:"emergencyPct"`
}

// EmergencyState es lo que el reparto necesita saber del colchón.
type EmergencyState struct {
	Complete   bool
	Prioritize bool
	// PriorityPct es el % de la parte de inversiones que se redirige al colchón mientras esté incompleto.
	PriorityPct decimal.Decimal
}

// Split es el ingreso del mes repartido según la regla.
type Split struct {
	Spend     money.Amounts `json:"spend"`
	Invest    money.Amounts `json:"invest"`
	Emergency money.Amounts `json:"emergency"`
	// Effective son los porcentajes después de priorizar el colchón.
	Effective   Rule `json:"effective"`
	Prioritized bool `json:"prioritized"`
}

// SplitIncome reparte el ingreso según la regla. Si el colchón no está completo y está priorizado,
// mueve PriorityPct % de la parte de inversiones al colchón.
func SplitIncome(income money.Amounts, rule Rule, em EmergencyState) Split {
	eff := rule
	prioritized := em.Prioritize && !em.Complete && rule.InvestPct.IsPositive()
	if prioritized {
		moved := rule.InvestPct.Mul(em.PriorityPct).Div(money.Hundred)
		eff.InvestPct = rule.InvestPct.Sub(moved)
		eff.EmergencyPct = rule.EmergencyPct.Add(moved)
	}
	return Split{
		Spend:       income.Percent(eff.SpendPct),
		Invest:      income.Percent(eff.InvestPct),
		Emergency:   income.Percent(eff.EmergencyPct),
		Effective:   eff,
		Prioritized: prioritized,
	}
}

// SeriesPoint es un mes de la serie histórica.
type SeriesPoint struct {
	Month   calendar.Month `json:"month"`
	Income  money.Amounts  `json:"income"`
	Expense money.Amounts  `json:"expense"`
	Savings money.Amounts  `json:"savings"`
}

// MonthlySeries devuelve los últimos count meses (terminando en current) con ingresos y gastos.
func MonthlySeries(entries []Entry, current calendar.Month, count int) []SeriesPoint {
	out := make([]SeriesPoint, 0, count)
	for i := count - 1; i >= 0; i-- {
		s := Summarize(entries, current.Add(-i))
		out = append(out, SeriesPoint{Month: s.Month, Income: s.Income, Expense: s.Expense, Savings: s.Savings})
	}
	return out
}
