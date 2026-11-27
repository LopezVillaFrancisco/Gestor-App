package market

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, se esperaba %s", what, got, want)
	}
}

// memStore es la base en memoria: implementa todos los stores del paquete con la misma semántica
// que las consultas SQL (upserts, "insertar si falta", lease atómico).
type memStore struct {
	mu      sync.Mutex
	success map[string]time.Time
	leases  map[string]time.Time
	errors  map[string]string
	quotes  map[[2]string]StoredQuote
	fx      map[string]FxRate
	docs    map[string]Doc
	now     func() time.Time
}

func newMemStore(now func() time.Time) *memStore {
	return &memStore{
		success: map[string]time.Time{}, leases: map[string]time.Time{}, errors: map[string]string{},
		quotes: map[[2]string]StoredQuote{}, fx: map[string]FxRate{}, docs: map[string]Doc{}, now: now,
	}
}

func (m *memStore) LastSuccess(_ context.Context, p string) (*time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.success[p]; ok {
		return &t, nil
	}
	return nil, nil
}

func (m *memStore) AcquireLease(_ context.Context, p string, d time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if until, ok := m.leases[p]; ok && until.After(m.now()) {
		return false, nil
	}
	m.leases[p] = m.now().Add(d)
	return true, nil
}

func (m *memStore) MarkSuccess(_ context.Context, p string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.success[p] = m.now()
	delete(m.leases, p)
	return nil
}

func (m *memStore) MarkFailure(_ context.Context, p, msg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errors[p] = msg
	delete(m.leases, p)
	return nil
}

func (m *memStore) UpsertQuotes(_ context.Context, qs []StoredQuote) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, q := range qs {
		q.FetchedAt = m.now()
		m.quotes[[2]string{q.Symbol, q.Source}] = q
	}
	return nil
}

func (m *memStore) ListQuotes(_ context.Context, symbols []string) ([]StoredQuote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[string]bool{}
	for _, s := range symbols {
		want[s] = true
	}
	var out []StoredQuote
	for _, q := range m.quotes {
		if want[q.Symbol] {
			out = append(out, q)
		}
	}
	return out, nil
}

func fxKey(t FxType, date calendar.Date) string { return string(t) + "@" + date.String() }

func (m *memStore) UpsertFxRate(_ context.Context, r FxRate) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.FetchedAt = m.now()
	m.fx[fxKey(r.Type, r.Date)] = r
	return nil
}

func (m *memStore) InsertFxRateIfMissing(_ context.Context, r FxRate) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.fx[fxKey(r.Type, r.Date)]; !ok {
		r.FetchedAt = m.now()
		m.fx[fxKey(r.Type, r.Date)] = r
	}
	return nil
}

func (m *memStore) GetFxRate(_ context.Context, t FxType, date calendar.Date) (*FxRate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.fx[fxKey(t, date)]; ok {
		return &r, nil
	}
	return nil, nil
}

func (m *memStore) LatestFxRates(context.Context) ([]FxRate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	latest := map[FxType]FxRate{}
	for _, r := range m.fx {
		if cur, ok := latest[r.Type]; !ok || r.Date.After(cur.Date) {
			latest[r.Type] = r
		}
	}
	var out []FxRate
	for _, r := range latest {
		out = append(out, r)
	}
	return out, nil
}

func (m *memStore) GetDoc(_ context.Context, key string) (*Doc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if doc, ok := m.docs[key]; ok {
		return &doc, nil
	}
	return nil, nil
}

func (m *memStore) UpsertDoc(_ context.Context, key string, payload json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.docs[key] = Doc{Payload: payload, FetchedAt: m.now()}
	return nil
}

// fakeAPIs imita a todos los proveedores en un solo servidor. Cada ruta responde con el JSON
// configurado (o con un status de error) y cuenta cuántas veces la llamaron.
type fakeAPIs struct {
	mu     sync.Mutex
	routes map[string]func() (int, string)
	calls  map[string]int
	srv    *httptest.Server
}

func newFakeAPIs(t *testing.T) *fakeAPIs {
	t.Helper()
	f := &fakeAPIs{routes: map[string]func() (int, string){}, calls: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls[r.URL.Path]++
		route, ok := f.routes[r.URL.Path]
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		status, body := route()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPIs) on(path string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[path] = func() (int, string) { return status, body }
}

func (f *fakeAPIs) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

// providers apunta todos los proveedores al servidor falso, sin esperas entre reintentos.
func (f *fakeAPIs) providers() *Providers {
	c, _, _ := testClient(&fakeQuota{})
	c.Policy.MaxRetries = 1
	// Los proveedores se llaman en paralelo: sin registrar esperas, así no hay datos compartidos.
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	return &Providers{
		Client:      c,
		DolarAPIURL: f.srv.URL, ArgentinaDatosURL: f.srv.URL, Data912URL: f.srv.URL,
		FinnhubURL: f.srv.URL, CoinGeckoURL: f.srv.URL,
		FinnhubKey: "fh", CoinGeckoKey: "cg",
		DolarAPIPerMinute: 100, ArgDatosPerMinute: 100, Data912PerMinute: 100,
		FinnhubPerMinute: 100, CoinGeckoPerMin: 100,
	}
}

// clock es un reloj controlable.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

const dolarAPIBody = `[
	{"casa":"oficial","compra":1000,"venta":1050,"fechaActualizacion":"2026-11-27T15:00:00.000Z"},
	{"casa":"bolsa","compra":1180,"venta":1200,"fechaActualizacion":"2026-11-27T15:00:00.000Z"},
	{"casa":"contadoconliqui","compra":1210,"venta":1230,"fechaActualizacion":"2026-11-27T15:00:00.000Z"},
	{"casa":"blue","compra":1190,"venta":1210,"fechaActualizacion":"2026-11-27T15:00:00.000Z"}
]`
