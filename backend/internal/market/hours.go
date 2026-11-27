package market

import (
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// Plaza es un mercado con horario de operación.
type Plaza struct {
	Name     string
	Location *time.Location
	Open     time.Duration // desde la medianoche local
	Close    time.Duration
}

var (
	// BYMA opera de 11 a 17 h, hora de Buenos Aires.
	BYMA = Plaza{Name: "BYMA", Location: calendar.Argentina, Open: 11 * time.Hour, Close: 17 * time.Hour}
	// US (NYSE/Nasdaq) opera de 9:30 a 16 h, hora de Nueva York.
	US = Plaza{Name: "US", Location: mustLoad("America/New_York"), Open: 9*time.Hour + 30*time.Minute, Close: 16 * time.Hour}
)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// IsOpen indica si la plaza está operando en now (lunes a viernes; no contempla feriados).
// Con el mercado cerrado los precios no cambian, así que el caché puede durar más.
func (p Plaza) IsOpen(now time.Time) bool {
	local := now.In(p.Location)
	if wd := local.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	y, m, d := local.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, p.Location)
	since := local.Sub(midnight)
	return since >= p.Open && since < p.Close
}
