package market

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// AssetDocs son el perfil y las noticias recientes de un activo.
type AssetDocs struct {
	Symbol  string          `json:"symbol"`
	Profile *CompanyProfile `json:"profile"`
	News    []NewsItem      `json:"news"`
}

// DocsService da perfil y noticias de Finnhub, con caché en la base.
type DocsService struct {
	providers *Providers
	store     DocStore
	ttl       time.Duration
	now       func() time.Time
}

// NewDocsService crea el servicio.
func NewDocsService(p *Providers, store DocStore, ttl time.Duration) *DocsService {
	return &DocsService{providers: p, store: store, ttl: ttl, now: time.Now}
}

// maxDocSymbols limita cuántos activos se consultan por pedido (cuida el cupo de Finnhub).
const maxDocSymbols = 8

// newsDays es la ventana de noticias.
const newsDays = 7

// ForSymbols devuelve perfil y noticias de la última semana de cada símbolo (hasta 8). Si Finnhub
// falla se usa lo guardado; si nunca hubo datos, el perfil queda nil y las noticias vacías.
func (s *DocsService) ForSymbols(ctx context.Context, symbols []string) []AssetDocs {
	var unique []string
	for _, sym := range symbols {
		if sym = strings.ToUpper(strings.TrimSpace(sym)); sym != "" && !slices.Contains(unique, sym) {
			unique = append(unique, sym)
		}
	}
	unique = unique[:min(len(unique), maxDocSymbols)]

	to := calendar.TodayAt(s.now())
	from := to.AddDays(-newsDays)

	out := make([]AssetDocs, len(unique))
	var wg sync.WaitGroup
	for i, sym := range unique {
		wg.Go(func() {
			profile, _ := cached(ctx, s, "profile:"+sym, func(ctx context.Context) (CompanyProfile, error) {
				return s.providers.Profile(ctx, sym)
			})
			news, _ := cached(ctx, s, "news:"+sym, func(ctx context.Context) ([]NewsItem, error) {
				return s.providers.News(ctx, sym, from, to)
			})
			doc := AssetDocs{Symbol: sym, Profile: profile, News: []NewsItem{}}
			if news != nil {
				doc.News = *news
			}
			out[i] = doc
		})
	}
	wg.Wait()
	return out
}

// cached lee un documento de la base; si venció intenta refrescarlo y ante error devuelve el
// guardado (aunque esté vencido). Devuelve nil si no hay nada.
func cached[T any](ctx context.Context, s *DocsService, key string, load func(context.Context) (T, error)) (*T, error) {
	doc, err := s.store.GetDoc(ctx, key)
	if err != nil {
		return nil, err
	}
	var saved *T
	if doc != nil {
		var v T
		if err := json.Unmarshal(doc.Payload, &v); err == nil {
			saved = &v
		}
		if saved != nil && s.now().Sub(doc.FetchedAt) < s.ttl {
			return saved, nil
		}
	}

	fresh, err := load(ctx)
	if err != nil {
		slog.WarnContext(ctx, "no se pudo refrescar el documento; se usa el guardado", "key", key, "err", err)
		return saved, nil
	}
	if payload, err := json.Marshal(fresh); err == nil {
		if err := s.store.UpsertDoc(ctx, key, payload); err != nil {
			slog.WarnContext(ctx, "no se pudo guardar el documento", "key", key, "err", err)
		}
	}
	return &fresh, nil
}
