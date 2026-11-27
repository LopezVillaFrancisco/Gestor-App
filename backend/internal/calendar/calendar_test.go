package calendar

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTodayUsesArgentinaTime(t *testing.T) {
	// 1 de marzo, 23:30 en Buenos Aires = 2 de marzo, 02:30 UTC.
	now := time.Date(2026, 3, 2, 2, 30, 0, 0, time.UTC)
	if got := TodayAt(now).String(); got != "2026-03-01" {
		t.Errorf("TodayAt = %s, se esperaba el día de Argentina (2026-03-01)", got)
	}
}

func TestMonthAdd(t *testing.T) {
	tests := []struct {
		from string
		n    int
		want string
	}{
		{"2026-01", 1, "2026-02"},
		{"2026-12", 1, "2027-01"},
		{"2026-01", -1, "2025-12"},
		{"2026-03", -15, "2024-12"},
		{"2026-03", 0, "2026-03"},
		{"2026-11", 26, "2029-01"},
	}
	for _, tt := range tests {
		if got := MustMonth(tt.from).Add(tt.n).String(); got != tt.want {
			t.Errorf("%s %+d = %s, se esperaba %s", tt.from, tt.n, got, tt.want)
		}
	}
}

func TestMonthRange(t *testing.T) {
	tests := map[string][2]string{
		"2026-02": {"2026-02-01", "2026-02-28"},
		"2028-02": {"2028-02-01", "2028-02-29"},
		"2026-12": {"2026-12-01", "2026-12-31"},
	}
	for m, want := range tests {
		month := MustMonth(m)
		if month.First().String() != want[0] || month.Last().String() != want[1] {
			t.Errorf("%s: %s..%s", m, month.First(), month.Last())
		}
	}
}

func TestDateJSON(t *testing.T) {
	type payload struct {
		Date  Date  `json:"date"`
		Month Month `json:"month"`
	}
	in := payload{Date: MustDate("2026-07-09"), Month: MustMonth("2026-07")}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"date":"2026-07-09","month":"2026-07"}` {
		t.Errorf("JSON = %s", b)
	}

	var out payload
	if err := json.Unmarshal(b, &out); err != nil || !out.Date.Equal(in.Date) || out.Month != in.Month {
		t.Errorf("ida y vuelta: %+v (%v)", out, err)
	}
	if err := json.Unmarshal([]byte(`{"date":"09/07/2026"}`), &out); err == nil {
		t.Error("debería rechazar formatos que no sean AAAA-MM-DD")
	}
}

func TestDateOfPostgresDate(t *testing.T) {
	// pgx entrega una columna DATE como medianoche UTC.
	pg := time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC)
	if d := DateOf(pg); d.String() != "2026-07-09" || !d.Month().Contains(d) {
		t.Errorf("DateOf = %s", d)
	}
}
