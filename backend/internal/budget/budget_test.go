package budget

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, se esperaba %s", what, got, want)
	}
}

func month(s string) calendar.Month { return calendar.MustMonth(s) }

// entry arma un movimiento en ARS con MEP 1000; la categoría por defecto depende del tipo.
func entry(date, amount string, kind Kind, opts ...func(*Entry)) Entry {
	e := Entry{
		Date:       calendar.MustDate(date),
		Amount:     d(amount),
		Currency:   money.ARS,
		FxRate:     d("1000"),
		CategoryID: "super",
		Kind:       kind,
	}
	if kind == Income {
		e.CategoryID = "sueldo"
	}
	for _, f := range opts {
		f(&e)
	}
	return e
}

func fx(s string) func(*Entry)  { return func(e *Entry) { e.FxRate = d(s) } }
func cat(s string) func(*Entry) { return func(e *Entry) { e.CategoryID = s } }
func inUSD() func(*Entry)       { return func(e *Entry) { e.Currency = money.USD } }

var entries = []Entry{
	entry("2026-07-01", "2000000", Income),
	entry("2026-07-05", "500000", Expense, cat("alquiler")),
	entry("2026-07-10", "300000", Expense),
	entry("2026-08-01", "2200000", Income, fx("1100")),
	entry("2026-08-05", "550000", Expense, cat("alquiler"), fx("1100")),
	entry("2026-08-12", "100", Expense, inUSD(), fx("1100"), cat("viaje")),
	entry("2026-09-02", "400000", Expense, fx("1250")),
}

func TestSummarize(t *testing.T) {
	s := Summarize(entries, month("2026-07"))
	eq(t, "ingreso ARS", s.Income.ARS, "2000000")
	eq(t, "gasto ARS", s.Expense.ARS, "800000")
	eq(t, "ahorro USD", s.Savings.USD, "1200")
	eq(t, "tasa de ahorro", s.SavingsRate, "60")
	if s.Entries != 3 {
		t.Errorf("movimientos = %d", s.Entries)
	}
}

func TestSummarizeConvertsAndGroupsByCategory(t *testing.T) {
	s := Summarize(entries, month("2026-08"))
	eq(t, "gasto ARS", s.Expense.ARS, "660000") // 550.000 + 100 × 1.100
	eq(t, "gasto USD", s.Expense.USD, "600")
	if len(s.ExpenseByCategory) != 2 || s.ExpenseByCategory[0].CategoryID != "alquiler" || s.ExpenseByCategory[1].CategoryID != "viaje" {
		t.Fatalf("categorías = %+v", s.ExpenseByCategory)
	}
	eq(t, "% alquiler", s.ExpenseByCategory[0].Pct.RoundBank(2), "83.33")
}

func TestSummarizeEmptyMonth(t *testing.T) {
	s := Summarize(entries, month("2025-01"))
	if !s.Income.ARS.IsZero() || !s.SavingsRate.IsZero() || len(s.ExpenseByCategory) != 0 {
		t.Errorf("mes vacío: %+v", s)
	}
}

func TestAverageMonthlyExpenses(t *testing.T) {
	a := AverageMonthlyExpenses(entries, month("2026-09"), 6)
	eq(t, "promedio USD", a.AvgUSD, "700") // julio 800 + agosto 600
	if len(a.Months) != 2 || a.Months[0] != month("2026-07") || a.Months[1] != month("2026-08") {
		t.Errorf("meses = %v", a.Months)
	}

	a = AverageMonthlyExpenses(entries, month("2026-09"), 1)
	eq(t, "ventana de 1 mes", a.AvgUSD, "600")

	a = AverageMonthlyExpenses(entries[6:], month("2026-09"), 6)
	eq(t, "sin meses completos usa el actual", a.AvgUSD, "320")
	if len(a.Months) != 1 || a.Months[0] != month("2026-09") {
		t.Errorf("meses = %v", a.Months)
	}

	a = AverageMonthlyExpenses(nil, month("2026-09"), 6)
	if !a.AvgUSD.IsZero() || a.Months == nil {
		t.Errorf("sin gastos: %+v (Months debe ser [] y no null en JSON)", a)
	}
}

func TestSplitIncome(t *testing.T) {
	income := money.Amounts{ARS: d("1000000"), USD: d("800")}
	rule := Rule{SpendPct: d("60"), InvestPct: d("25"), EmergencyPct: d("15")}

	s := SplitIncome(income, rule, EmergencyState{Complete: true, Prioritize: true, PriorityPct: d("50")})
	eq(t, "gastos ARS", s.Spend.ARS, "600000")
	eq(t, "inversión USD", s.Invest.USD, "200")
	eq(t, "colchón USD", s.Emergency.USD, "120")
	if s.Prioritized {
		t.Error("con el colchón completo no se prioriza")
	}

	s = SplitIncome(income, rule, EmergencyState{Prioritize: true, PriorityPct: d("40")})
	// 40 % de 25 = 10 puntos pasan de inversiones al colchón
	eq(t, "inversión efectiva", s.Effective.InvestPct, "15")
	eq(t, "colchón efectivo", s.Effective.EmergencyPct, "25")
	eq(t, "total repartido", money.Sum(s.Spend.ARS, s.Invest.ARS, s.Emergency.ARS), "1000000")
	if !s.Prioritized {
		t.Error("colchón incompleto y priorizado")
	}

	s = SplitIncome(income, rule, EmergencyState{Prioritize: false, PriorityPct: d("100")})
	eq(t, "sin priorizar no cambia", s.Effective.InvestPct, "25")
}

func TestMonthlySeries(t *testing.T) {
	s := MonthlySeries(entries, month("2026-09"), 3)
	if len(s) != 3 || s[0].Month != month("2026-07") || s[2].Month != month("2026-09") {
		t.Fatalf("serie = %+v", s)
	}
	eq(t, "gasto de septiembre", s[2].Expense.USD, "320")
}
