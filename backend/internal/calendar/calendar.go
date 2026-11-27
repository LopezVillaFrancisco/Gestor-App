// Package calendar modela fechas de calendario (sin hora ni zona) y meses, con "hoy" en hora de
// Argentina.
//
// Go no tiene un tipo de fecha sin hora, y usar time.Time para una fecha de operación trae bugs de
// zona horaria (una compra del 1/3 a las 22 h en Buenos Aires ya es 2/3 en UTC). Date encapsula
// eso: internamente es medianoche UTC y en JSON viaja como "YYYY-MM-DD".
package calendar

import (
	"fmt"
	"time"
	_ "time/tzdata" // zonas horarias embebidas: la imagen de producción (distroless) no las trae
)

// Argentina es la zona horaria en la que se define "hoy" y el día de cada operación.
var Argentina = mustLoad("America/Argentina/Buenos_Aires")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
)

// Date es una fecha de calendario. El valor cero es "sin fecha".
type Date struct {
	t time.Time // siempre a medianoche UTC
}

// NewDate crea una fecha (normaliza desbordes: 31 de febrero → 3 de marzo).
func NewDate(year int, month time.Month, day int) Date {
	return Date{t: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// DateOf toma el día de t en su propia zona horaria. Para una columna DATE leída de Postgres (que
// llega a medianoche UTC) devuelve ese mismo día.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return NewDate(y, m, d)
}

// Today es el día actual en Argentina.
func Today() Date { return TodayAt(time.Now()) }

// TodayAt es el día de now en Argentina (para tests).
func TodayAt(now time.Time) Date { return DateOf(now.In(Argentina)) }

// ParseDate lee una fecha "YYYY-MM-DD".
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return Date{}, fmt.Errorf("fecha inválida %q (formato AAAA-MM-DD)", s)
	}
	return Date{t: t}, nil
}

// MustDate es ParseDate que hace panic: solo para tests y constantes.
func MustDate(s string) Date {
	d, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

func (d Date) IsZero() bool          { return d.t.IsZero() }
func (d Date) Time() time.Time       { return d.t }
func (d Date) Year() int             { return d.t.Year() }
func (d Date) Month() Month          { return Month{Year: d.t.Year(), Month: d.t.Month()} }
func (d Date) AddDays(n int) Date    { return Date{t: d.t.AddDate(0, 0, n)} }
func (d Date) Before(o Date) bool    { return d.t.Before(o.t) }
func (d Date) After(o Date) bool     { return d.t.After(o.t) }
func (d Date) Equal(o Date) bool     { return d.t.Equal(o.t) }
func (d Date) Compare(o Date) int    { return d.t.Compare(o.t) }
func (d Date) Weekday() time.Weekday { return d.t.Weekday() }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.t.Format(dateLayout)
}

func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func (d *Date) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*d = Date{}
		return nil
	}
	parsed, err := ParseDate(string(b))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// Month es un mes de calendario.
type Month struct {
	Year  int
	Month time.Month
}

// ParseMonth lee un mes "YYYY-MM".
func ParseMonth(s string) (Month, error) {
	t, err := time.Parse(monthLayout, s)
	if err != nil {
		return Month{}, fmt.Errorf("mes inválido %q (formato AAAA-MM)", s)
	}
	return Month{Year: t.Year(), Month: t.Month()}, nil
}

// MustMonth es ParseMonth que hace panic: solo para tests.
func MustMonth(s string) Month {
	m, err := ParseMonth(s)
	if err != nil {
		panic(err)
	}
	return m
}

// Add suma n meses (n puede ser negativo).
func (m Month) Add(n int) Month {
	total := m.Year*12 + int(m.Month-1) + n
	year, month := total/12, total%12
	if month < 0 { // división entera de Go trunca hacia cero
		year, month = year-1, month+12
	}
	return Month{Year: year, Month: time.Month(month + 1)}
}

// First es el primer día del mes.
func (m Month) First() Date { return NewDate(m.Year, m.Month, 1) }

// Last es el último día del mes.
func (m Month) Last() Date { return m.Add(1).First().AddDays(-1) }

// Contains indica si d cae en el mes.
func (m Month) Contains(d Date) bool { return d.Month() == m }

// Compare devuelve -1, 0 o 1.
func (m Month) Compare(o Month) int {
	switch {
	case m.Year != o.Year:
		return cmpInt(m.Year, o.Year)
	default:
		return cmpInt(int(m.Month), int(o.Month))
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month)) }

func (m Month) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func (m *Month) UnmarshalText(b []byte) error {
	parsed, err := ParseMonth(string(b))
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
