package market

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/investments"
)

// Viernes 27/11/2026, 12:00 en Buenos Aires (15:00 UTC): BYMA y Wall Street abiertos.
var friday = time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)

type env struct {
	apis  *fakeAPIs
	store *memStore
	clk   *clock
	fx    *FxService
	ctx   context.Context
}

func newEnv(t *testing.T) *env {
	t.Helper()
	clk := &clock{t: friday}
	apis := newFakeAPIs(t)
	apis.on("/v1/dolares", 200, dolarAPIBody)
	st := newMemStore(clk.now)
	fx := NewFxService(apis.providers(), st, st, 15*time.Minute)
	fx.now = clk.now
	return &env{apis: apis, store: st, clk: clk, fx: fx, ctx: context.Background()}
}

func TestFxCurrentRefreshesAndMemoizes(t *testing.T) {
	e := newEnv(t)

	b, err := e.fx.Current(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "MEP", b.MEP.Rate, "1200")
	eq(t, "CCL", b.CCL.Rate, "1230")
	eq(t, "oficial", b.Oficial.Rate, "1050")
	if b.MEP.Date.String() != "2026-11-27" || b.Error != "" {
		t.Errorf("tablero = %+v", b)
	}

	_, _ = e.fx.Current(e.ctx)
	if n := e.apis.count("/v1/dolares"); n != 1 {
		t.Errorf("la segunda lectura debería salir de memoria, hubo %d llamadas", n)
	}
}

func TestFxCurrentFallsBackToStored(t *testing.T) {
	e := newEnv(t)
	_, _ = e.fx.Current(e.ctx)

	e.clk.advance(20 * time.Minute) // vencen la memoria (30 s) y el caché (15 min)
	e.apis.on("/v1/dolares", 500, ``)

	b, err := e.fx.Current(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "MEP guardado", b.MEP.Rate, "1200")
	if b.Error == "" {
		t.Error("el tablero debería avisar que DolarApi falló")
	}
}

func TestFxForDateUsesPreviousBusinessDay(t *testing.T) {
	e := newEnv(t)
	base := "/v1/cotizaciones/dolares/bolsa/2026/11/"
	e.apis.on(base+"22", 404, `{}`) // domingo
	e.apis.on(base+"21", 404, `{}`) // sábado
	e.apis.on(base+"20", 200, `{"casa":"bolsa","compra":1150,"venta":1170,"fecha":"2026-11-20"}`)

	sunday := calendar.MustDate("2026-11-22")
	r, err := e.fx.ForDate(e.ctx, MEP, sunday)
	if err != nil || r == nil {
		t.Fatalf("r=%v err=%v", r, err)
	}
	eq(t, "MEP del viernes", r.Rate, "1170")
	if r.Date.String() != "2026-11-20" {
		t.Errorf("fecha = %s, se esperaba el viernes anterior", r.Date)
	}

	// Queda guardado también bajo el domingo: no se vuelve a pedir.
	calls := e.apis.count(base+"20") + e.apis.count(base+"21") + e.apis.count(base+"22")
	if _, err := e.fx.ForDate(e.ctx, MEP, sunday); err != nil {
		t.Fatal(err)
	}
	if again := e.apis.count(base+"20") + e.apis.count(base+"21") + e.apis.count(base+"22"); again != calls {
		t.Errorf("la segunda consulta llamó a la API (%d → %d)", calls, again)
	}
	if alias, _ := e.store.GetFxRate(e.ctx, MEP, sunday); alias == nil || alias.Source != "argentinadatos:2026-11-20" {
		t.Errorf("alias = %+v", alias)
	}
}

func TestFxForDateToday(t *testing.T) {
	e := newEnv(t)
	r, err := e.fx.ForDate(e.ctx, CCL, calendar.TodayAt(friday))
	if err != nil || r == nil {
		t.Fatalf("r=%v err=%v", r, err)
	}
	eq(t, "CCL de hoy", r.Rate, "1230")
}

func TestFxForDateProviderDown(t *testing.T) {
	e := newEnv(t)
	e.apis.on("/v1/cotizaciones/dolares/bolsa/2026/10/01", 500, ``)
	r, err := e.fx.ForDate(e.ctx, MEP, calendar.MustDate("2026-10-01"))
	if err != nil || r != nil {
		t.Fatalf("con el proveedor caído se devuelve nil sin error: r=%v err=%v", r, err)
	}
}

func ptr(s string) *string { return &s }

var (
	spy  = QuotableAsset{ID: "spy", Symbol: "SPY", Type: investments.Cedear, Exchange: ExchangeBYMA, UnderlyingSymbol: ptr("SPY"), CedearRatio: decimal.NewNullDecimal(d("20"))}
	ggal = QuotableAsset{ID: "ggal", Symbol: "GGAL", Type: investments.Stock, Exchange: ExchangeBYMA}
	aapl = QuotableAsset{ID: "aapl", Symbol: "AAPL", Type: investments.Stock, Exchange: ExchangeUS}
	btc  = QuotableAsset{ID: "btc", Symbol: "BTC", Type: investments.Crypto, Exchange: ExchangeCrypto, CoingeckoID: ptr("bitcoin")}
)

func (e *env) quotes() *QuoteService {
	qs := NewQuoteService(e.apis.providers(), e.store, e.store, e.fx, TTLs{
		Data912Open: 5 * time.Minute, Data912Closed: time.Hour,
		FinnhubOpen: 15 * time.Minute, FinnhubClosed: time.Hour,
		CoinGecko: 10 * time.Minute,
	})
	qs.now = e.clk.now
	return qs
}

func (e *env) allQuoteRoutes() {
	e.apis.on("/live/arg_cedears", 200, `[{"symbol":"SPY","c":36000,"pct_change":1.5},{"symbol":"SPYD","c":30,"pct_change":1.2}]`)
	e.apis.on("/live/arg_stocks", 200, `[{"symbol":"GGAL","px_bid":6000,"px_ask":6200,"c":null}]`)
	e.apis.on("/quote", 200, `{"c":190.5,"dp":0.8,"t":1764255600}`)
	e.apis.on("/simple/price", 200, `{"bitcoin":{"usd":95000,"usd_24h_change":-2.1,"last_updated_at":1764255600}}`)
}

func TestQuotesFromEveryProvider(t *testing.T) {
	e := newEnv(t)
	e.allQuoteRoutes()
	qs := e.quotes()

	got, err := qs.Quotes(e.ctx, []QuotableAsset{spy, ggal, aapl, btc})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("cotizaciones = %+v", got)
	}

	eq(t, "SPY USD (ticker D)", got["spy"].PriceUSD, "30")
	eq(t, "SPY ARS", got["spy"].PriceARS.Decimal, "36000")
	eq(t, "SPY var. del ticker en USD", got["spy"].ChangePct.Decimal, "1.2")

	eq(t, "GGAL ARS (punta promedio)", got["ggal"].PriceARS.Decimal, "6100")
	eq(t, "GGAL USD al MEP", got["ggal"].PriceUSD.RoundBank(4), "5.0833")

	eq(t, "AAPL USD", got["aapl"].PriceUSD, "190.5")
	eq(t, "AAPL ARS al MEP", got["aapl"].PriceARS.Decimal, "228600")

	eq(t, "BTC USD", got["btc"].PriceUSD, "95000")
	for id, q := range got {
		if q.Stale {
			t.Errorf("%s recién obtenido no debería estar viejo", id)
		}
	}

	// Segunda lectura dentro del TTL: ningún proveedor se vuelve a llamar.
	before := e.apis.count("/live/arg_cedears") + e.apis.count("/quote") + e.apis.count("/simple/price")
	if _, err := qs.Quotes(e.ctx, []QuotableAsset{spy, ggal, aapl, btc}); err != nil {
		t.Fatal(err)
	}
	if after := e.apis.count("/live/arg_cedears") + e.apis.count("/quote") + e.apis.count("/simple/price"); after != before {
		t.Errorf("con el caché fresco no se llama a los proveedores (%d → %d)", before, after)
	}
}

func TestQuotesCedearFallbackToUnderlying(t *testing.T) {
	e := newEnv(t)
	e.apis.on("/live/arg_cedears", 500, ``)
	e.apis.on("/quote", 200, `{"c":600,"dp":1,"t":1764255600}`)

	got, err := e.quotes().Quotes(e.ctx, []QuotableAsset{spy})
	if err != nil {
		t.Fatal(err)
	}
	q, ok := got["spy"]
	if !ok || q.Source != "finnhub-underlying" {
		t.Fatalf("cotización = %+v", got)
	}
	eq(t, "USD = subyacente / ratio", q.PriceUSD, "30")
	eq(t, "ARS al CCL", q.PriceARS.Decimal, "36900")
}

func TestQuotesServeStaleWhenProvidersFail(t *testing.T) {
	e := newEnv(t)
	e.allQuoteRoutes()
	qs := e.quotes()
	if _, err := qs.Quotes(e.ctx, []QuotableAsset{spy, btc}); err != nil {
		t.Fatal(err)
	}

	e.clk.advance(3 * time.Hour)
	for _, p := range []string{"/v1/dolares", "/live/arg_cedears", "/quote", "/simple/price"} {
		e.apis.on(p, 500, ``)
	}
	got, err := qs.Quotes(e.ctx, []QuotableAsset{spy, btc})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got["spy"].Stale || !got["btc"].Stale {
		t.Errorf("se sirven los guardados marcados como viejos: %+v", got)
	}
	eq(t, "SPY guardado", got["spy"].PriceUSD, "30")
}

func TestQuotesUnknownAssetIsOmitted(t *testing.T) {
	e := newEnv(t)
	e.allQuoteRoutes()
	unknown := QuotableAsset{ID: "x", Symbol: "NOEXISTE", Type: investments.Cedear, Exchange: ExchangeBYMA}
	got, err := e.quotes().Quotes(e.ctx, []QuotableAsset{unknown})
	if err != nil || len(got) != 0 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestRefreshIfStaleRespectsLease(t *testing.T) {
	e := newEnv(t)
	if ok, _ := e.store.AcquireLease(e.ctx, "p", time.Minute); !ok {
		t.Fatal("el primer lease debería tomarse")
	}
	called := false
	res := RefreshIfStale(e.ctx, e.store, "p", time.Minute, e.clk.now, func(context.Context) error {
		called = true
		return nil
	})
	if called || res.Refreshed {
		t.Error("con el lease tomado por otra request no se refresca")
	}
}

func TestDocsCacheAndFallback(t *testing.T) {
	e := newEnv(t)
	e.apis.on("/stock/profile2", 200, `{"name":"Apple Inc","ticker":"AAPL","country":"US"}`)
	e.apis.on("/company-news", 200, `[
		{"headline":"Vieja","url":"https://a","datetime":1764000000,"source":"X"},
		{"headline":"Nueva","url":"https://b","datetime":1764200000,"source":"Y"},
		{"headline":"","url":"https://c","datetime":1764100000}
	]`)
	docs := NewDocsService(e.apis.providers(), e.store, time.Hour)
	docs.now = e.clk.now

	got := docs.ForSymbols(e.ctx, []string{"aapl", "AAPL"})
	if len(got) != 1 || got[0].Profile == nil || got[0].Profile.Name != "Apple Inc" {
		t.Fatalf("docs = %+v", got)
	}
	if n := got[0].News; len(n) != 2 || n[0].Headline != "Nueva" {
		t.Errorf("noticias ordenadas y sin titulares vacíos: %+v", n)
	}

	e.clk.advance(2 * time.Hour)
	e.apis.on("/stock/profile2", 500, ``)
	e.apis.on("/company-news", 500, ``)
	got = docs.ForSymbols(e.ctx, []string{"AAPL", "MSFT"})
	if got[0].Profile == nil || len(got[0].News) != 2 {
		t.Errorf("con Finnhub caído se usa lo guardado: %+v", got[0])
	}
	if got[1].Profile != nil || got[1].News == nil || len(got[1].News) != 0 {
		t.Errorf("sin datos guardados: perfil nil y noticias vacías, se obtuvo %+v", got[1])
	}
}

func TestMarketHours(t *testing.T) {
	ba := calendar.Argentina
	tests := []struct {
		name  string
		plaza Plaza
		at    time.Time
		want  bool
	}{
		{"BYMA abierto", BYMA, time.Date(2026, 11, 27, 12, 0, 0, 0, ba), true},
		{"BYMA antes de abrir", BYMA, time.Date(2026, 11, 27, 10, 59, 0, 0, ba), false},
		{"BYMA justo al cierre", BYMA, time.Date(2026, 11, 27, 17, 0, 0, 0, ba), false},
		{"BYMA sábado", BYMA, time.Date(2026, 11, 28, 12, 0, 0, 0, ba), false},
		{"Wall Street abierto (10 h NY)", US, time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC), true},
		{"Wall Street 9:29 NY", US, time.Date(2026, 11, 27, 14, 29, 0, 0, time.UTC), false},
	}
	for _, tt := range tests {
		if got := tt.plaza.IsOpen(tt.at); got != tt.want {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
}
