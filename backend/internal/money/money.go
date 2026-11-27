// Package money reúne los helpers de montos: monedas, conversión con tipo de cambio y operaciones
// seguras con decimales.
//
// Todos los montos son decimal.Decimal (precisión arbitraria). Nunca float64: 0.1 + 0.2 tiene que
// dar 0.3, y una suma de cientos de operaciones no puede acumular error.
package money

import "github.com/shopspring/decimal"

func init() {
	// Decimales en divisiones que no son exactas (ej. 1/3). El default (16) alcanza para mostrar,
	// pero los cálculos encadenan divisiones (costo promedio, porcentajes): con 24 el error queda
	// muy por debajo de cualquier redondeo visible. Se redondea solo al mostrar.
	decimal.DivisionPrecision = 24
}

// Currency es la moneda de un monto.
type Currency string

const (
	ARS Currency = "ARS"
	USD Currency = "USD"
)

// Valid indica si es una moneda soportada.
func (c Currency) Valid() bool { return c == ARS || c == USD }

var (
	Zero    = decimal.Zero
	Hundred = decimal.NewFromInt(100)
)

// SafeDiv divide y devuelve 0 si el divisor es 0 (ej. % de una cartera vacía).
func SafeDiv(a, b decimal.Decimal) decimal.Decimal {
	if b.IsZero() {
		return Zero
	}
	return a.Div(b)
}

// Pct es part / total × 100, o 0 si total es 0.
func Pct(part, total decimal.Decimal) decimal.Decimal {
	return SafeDiv(part, total).Mul(Hundred)
}

// Sum suma los valores.
func Sum(values ...decimal.Decimal) decimal.Decimal {
	total := Zero
	for _, v := range values {
		total = total.Add(v)
	}
	return total
}

// ToUSD convierte un monto en currency a USD con fxRate (ARS por 1 USD).
func ToUSD(amount decimal.Decimal, currency Currency, fxRate decimal.Decimal) decimal.Decimal {
	if currency == USD {
		return amount
	}
	return SafeDiv(amount, fxRate)
}

// ToARS convierte un monto en currency a ARS con fxRate (ARS por 1 USD).
func ToARS(amount decimal.Decimal, currency Currency, fxRate decimal.Decimal) decimal.Decimal {
	if currency == ARS {
		return amount
	}
	return amount.Mul(fxRate)
}

// Amounts es un mismo monto expresado en las dos monedas.
type Amounts struct {
	ARS decimal.Decimal `json:"ars"`
	USD decimal.Decimal `json:"usd"`
}

// AddConverted suma amount (en currency) convertido a ambas monedas.
func (a Amounts) AddConverted(amount decimal.Decimal, currency Currency, fxRate decimal.Decimal) Amounts {
	return Amounts{
		ARS: a.ARS.Add(ToARS(amount, currency, fxRate)),
		USD: a.USD.Add(ToUSD(amount, currency, fxRate)),
	}
}

// Sub resta b de a en ambas monedas.
func (a Amounts) Sub(b Amounts) Amounts {
	return Amounts{ARS: a.ARS.Sub(b.ARS), USD: a.USD.Sub(b.USD)}
}

// Percent devuelve pct% de a en ambas monedas.
func (a Amounts) Percent(pct decimal.Decimal) Amounts {
	return Amounts{ARS: a.ARS.Mul(pct).Div(Hundred), USD: a.USD.Mul(pct).Div(Hundred)}
}
