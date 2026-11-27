package money

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestNoFloatErrors(t *testing.T) {
	// El clásico: con float64, 0.1 + 0.2 = 0.30000000000000004.
	if got := Sum(d("0.1"), d("0.2")); !got.Equal(d("0.3")) {
		t.Errorf("0.1 + 0.2 = %s", got)
	}
}

func TestConversions(t *testing.T) {
	tests := []struct {
		name string
		got  decimal.Decimal
		want string
	}{
		{"ARS a USD", ToUSD(d("125000"), ARS, d("1250")), "100"},
		{"USD a USD", ToUSD(d("100"), USD, d("1250")), "100"},
		{"USD a ARS", ToARS(d("100"), USD, d("1250")), "125000"},
		{"ARS a ARS", ToARS(d("100"), ARS, d("1250")), "100"},
		{"TC cero no explota", ToUSD(d("100"), ARS, decimal.Zero), "0"},
		{"porcentaje", Pct(d("25"), d("200")), "12.5"},
		{"porcentaje sobre cero", Pct(d("25"), decimal.Zero), "0"},
	}
	for _, tt := range tests {
		if !tt.got.Equal(d(tt.want)) {
			t.Errorf("%s = %s, se esperaba %s", tt.name, tt.got, tt.want)
		}
	}
}

func TestAmounts(t *testing.T) {
	var a Amounts
	a = a.AddConverted(d("100000"), ARS, d("1000"))
	a = a.AddConverted(d("50"), USD, d("1000"))
	if !a.ARS.Equal(d("150000")) || !a.USD.Equal(d("150")) {
		t.Errorf("suma = %+v", a)
	}
	if p := a.Percent(d("10")); !p.ARS.Equal(d("15000")) || !p.USD.Equal(d("15")) {
		t.Errorf("10 %% = %+v", p)
	}
}

func TestDecimalsTravelAsStrings(t *testing.T) {
	// En JSON los montos viajan como string: el frontend no los convierte a float sin querer.
	b, _ := json.Marshal(Amounts{ARS: d("1234.5"), USD: d("1")})
	if string(b) != `{"ars":"1234.5","usd":"1"}` {
		t.Errorf("JSON = %s", b)
	}
}
