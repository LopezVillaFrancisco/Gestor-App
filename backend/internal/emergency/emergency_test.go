package emergency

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

func TestCompute(t *testing.T) {
	s := Compute(d("1500"), d("700"), 6)
	eq(t, "objetivo", s.TargetUSD, "4200")
	eq(t, "falta", s.RemainingUSD, "2700")
	eq(t, "progreso", s.ProgressPct.RoundBank(2), "35.71")
	eq(t, "meses cubiertos", s.MonthsCovered.RoundBank(2), "2.14")
	if s.Complete || !s.HasBaseline {
		t.Errorf("estado = %+v", s)
	}
}

func TestComputeComplete(t *testing.T) {
	s := Compute(d("5000"), d("700"), 6)
	if !s.Complete {
		t.Error("el saldo supera el objetivo")
	}
	eq(t, "progreso con tope", s.ProgressPct, "100")
	eq(t, "falta", s.RemainingUSD, "0")
}

func TestComputeWithoutExpenses(t *testing.T) {
	s := Compute(d("1000"), decimal.Zero, 6)
	if s.HasBaseline || s.Complete || !s.ProgressPct.IsZero() {
		t.Errorf("sin gastos no hay objetivo calculable: %+v", s)
	}
}

func TestMonthsToComplete(t *testing.T) {
	tests := []struct {
		remaining, monthly string
		want               *int
	}{
		{"2700", "500", ptr(6)}, // 5,4 → 6
		{"0", "500", ptr(0)},
		{"-10", "500", ptr(0)},
		{"100", "0", nil},
	}
	for _, tt := range tests {
		got := MonthsToComplete(d(tt.remaining), d(tt.monthly))
		switch {
		case tt.want == nil && got != nil:
			t.Errorf("%s/%s = %d, se esperaba nil", tt.remaining, tt.monthly, *got)
		case tt.want != nil && (got == nil || *got != *tt.want):
			t.Errorf("%s/%s = %v, se esperaba %d", tt.remaining, tt.monthly, got, *tt.want)
		}
	}
}

func ptr(n int) *int { return &n }
