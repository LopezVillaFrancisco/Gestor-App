package market

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// FxSnapshot es la cotización vigente de un tipo de dólar.
type FxSnapshot struct {
	Type FxType `json:"type"`
	// Rate es la venta: ARS por 1 USD.
	Rate      decimal.Decimal `json:"rate"`
	Buy       decimal.Decimal `json:"buy"`
	Date      calendar.Date   `json:"date"`
	FetchedAt time.Time       `json:"fetchedAt"`
}

// Board es el tablero de cotizaciones actuales. Un tipo puede faltar si nunca se pudo obtener.
type Board struct {
	MEP     *FxSnapshot `json:"MEP"`
	CCL     *FxSnapshot `json:"CCL"`
	Oficial *FxSnapshot `json:"OFICIAL"`
	// Error es el último error del proveedor, si el tablero se sirvió desde el caché por un fallo.
	Error string `json:"error,omitempty"`
}

// Get devuelve la cotización de un tipo (nil si no hay).
func (b Board) Get(t FxType) *FxSnapshot {
	switch t {
	case MEP:
		return b.MEP
	case CCL:
		return b.CCL
	case Oficial:
		return b.Oficial
	}
	return nil
}

func (b *Board) set(s *FxSnapshot) {
	switch s.Type {
	case MEP:
		b.MEP = s
	case CCL:
		b.CCL = s
	case Oficial:
		b.Oficial = s
	}
}

// FxService da las cotizaciones del dólar: actuales (DolarApi, con caché) e históricas
// (ArgentinaDatos, guardadas para siempre).
type FxService struct {
	providers *Providers
	state     StateStore
	store     FxStore
	ttl       time.Duration
	now       func() time.Time

	// Una misma pantalla pide el tablero varias veces (cartera, presupuesto, colchón): se comparte
	// unos segundos para no repetir los viajes a la base.
	memoTTL time.Duration
	mu      sync.Mutex
	memo    *Board
	memoAt  time.Time
}

// NewFxService crea el servicio. ttl es cada cuánto se refresca DolarApi.
func NewFxService(p *Providers, state StateStore, store FxStore, ttl time.Duration) *FxService {
	return &FxService{providers: p, state: state, store: store, ttl: ttl, now: time.Now, memoTTL: 30 * time.Second}
}

// Current es el tablero actual. Si DolarApi falla, sirve la última cotización guardada.
func (s *FxService) Current(ctx context.Context) (Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.memo != nil && s.now().Sub(s.memoAt) < s.memoTTL {
		return *s.memo, nil
	}

	board, err := s.load(ctx)
	if err != nil {
		return Board{}, err // los errores no se memorizan
	}
	s.memo, s.memoAt = &board, s.now()
	return board, nil
}

func (s *FxService) load(ctx context.Context) (Board, error) {
	res := RefreshIfStale(ctx, s.state, "dolarapi", s.ttl, s.now, func(ctx context.Context) error {
		quotes, err := s.providers.CurrentFx(ctx)
		if err != nil {
			return err
		}
		today := calendar.TodayAt(s.now())
		for _, q := range quotes {
			if err := s.store.UpsertFxRate(ctx, FxRate{Type: q.Type, Date: today, Buy: q.Buy, Sell: q.Sell, Source: "dolarapi"}); err != nil {
				return err
			}
		}
		return nil
	})

	rows, err := s.store.LatestFxRates(ctx)
	if err != nil {
		return Board{}, err
	}
	var b Board
	if res.Err != nil {
		b.Error = res.Err.Error()
	}
	for _, r := range rows {
		b.set(&FxSnapshot{Type: r.Type, Rate: r.Sell, Buy: r.Buy, Date: r.Date, FetchedAt: r.FetchedAt})
	}
	return b, nil
}

// DatedRate es el tipo de cambio que se usó para una fecha.
type DatedRate struct {
	Rate decimal.Decimal `json:"rate"`
	// Date es el día de la cotización: puede ser anterior al pedido si ese día no hubo mercado.
	Date calendar.Date `json:"date"`
}

// maxLookback es cuántos días hacia atrás se busca una cotización (fin de semana largo + feriados).
const maxLookback = 7

// ForDate es el tipo de cambio de un día. Para hoy (o una fecha futura) usa el tablero actual.
// Para el pasado busca primero en la base y si no está, en ArgentinaDatos; si ese día no hubo
// cotización usa el día hábil anterior y lo guarda también bajo la fecha pedida, así nunca se
// vuelve a pedir. Devuelve nil si no se pudo obtener.
func (s *FxService) ForDate(ctx context.Context, t FxType, date calendar.Date) (*DatedRate, error) {
	if !date.Before(calendar.TodayAt(s.now())) {
		board, err := s.Current(ctx)
		if err != nil {
			return nil, err
		}
		if cur := board.Get(t); cur != nil {
			return &DatedRate{Rate: cur.Rate, Date: cur.Date}, nil
		}
		return nil, nil
	}

	stored, err := s.store.GetFxRate(ctx, t, date)
	if err != nil {
		return nil, err
	}
	if stored != nil {
		return &DatedRate{Rate: stored.Sell, Date: date}, nil
	}

	for back := 0; back <= maxLookback; back++ {
		day := date.AddDays(-back)

		var found *FxRate
		if back > 0 {
			existing, err := s.store.GetFxRate(ctx, t, day)
			if err != nil {
				return nil, err
			}
			found = existing
		}
		if found == nil {
			q, err := s.providers.HistoricalFx(ctx, t, day)
			if err != nil {
				// No insistir con más días: el proveedor está fallando, no es que falte el dato.
				slog.WarnContext(ctx, "no se pudo obtener el dólar histórico", "type", t, "date", day, "err", err)
				return nil, nil
			}
			if q == nil {
				continue // ese día no hubo cotización
			}
			found = &FxRate{Type: t, Date: day, Buy: q.Buy, Sell: q.Sell, Source: "argentinadatos"}
			if err := s.store.InsertFxRateIfMissing(ctx, *found); err != nil {
				return nil, err
			}
		}

		if !day.Equal(date) {
			alias := FxRate{Type: t, Date: date, Buy: found.Buy, Sell: found.Sell, Source: "argentinadatos:" + day.String()}
			if err := s.store.InsertFxRateIfMissing(ctx, alias); err != nil {
				return nil, err
			}
		}
		return &DatedRate{Rate: found.Sell, Date: day}, nil
	}
	return nil, nil
}
