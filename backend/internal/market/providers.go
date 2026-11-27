package market

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// Providers agrupa los clientes de las APIs externas. Las URLs base se pueden reemplazar en tests
// para apuntar a un servidor falso.
type Providers struct {
	Client *Client

	DolarAPIURL       string
	ArgentinaDatosURL string
	Data912URL        string
	FinnhubURL        string
	CoinGeckoURL      string

	FinnhubKey   string
	CoinGeckoKey string

	DolarAPIPerMinute int
	ArgDatosPerMinute int
	Data912PerMinute  int
	FinnhubPerMinute  int
	CoinGeckoPerMin   int
}

// DefaultURLs completa las URLs reales de cada proveedor.
func (p *Providers) DefaultURLs() {
	p.DolarAPIURL = "https://dolarapi.com"
	p.ArgentinaDatosURL = "https://api.argentinadatos.com"
	p.Data912URL = "https://data912.com"
	p.FinnhubURL = "https://finnhub.io/api/v1"
	p.CoinGeckoURL = "https://api.coingecko.com/api/v3"
}

// ───────────────────────── Dólar ─────────────────────────

// FxQuote es una cotización del dólar obtenida de un proveedor.
type FxQuote struct {
	Type FxType
	Buy  decimal.Decimal
	Sell decimal.Decimal
	Date calendar.Date
	AsOf time.Time
}

// casas mapea los tipos de dólar a los nombres que usan DolarApi y ArgentinaDatos.
var casas = map[FxType]string{MEP: "bolsa", CCL: "contadoconliqui", Oficial: "oficial"}

func fxTypeOf(casa string) (FxType, bool) {
	for t, c := range casas {
		if c == casa {
			return t, true
		}
	}
	return "", false
}

// CurrentFx trae las cotizaciones actuales de DolarApi (una sola llamada para todas las casas).
func (p *Providers) CurrentFx(ctx context.Context) ([]FxQuote, error) {
	var rows []struct {
		Casa               string              `json:"casa"`
		Compra             decimal.NullDecimal `json:"compra"`
		Venta              decimal.NullDecimal `json:"venta"`
		FechaActualizacion time.Time           `json:"fechaActualizacion"`
	}
	err := p.Client.GetJSON(ctx, Request{
		Provider: "dolarapi", PerMinute: p.DolarAPIPerMinute, URL: p.DolarAPIURL + "/v1/dolares",
	}, &rows)
	if err != nil {
		return nil, err
	}

	var out []FxQuote
	for _, r := range rows {
		t, ok := fxTypeOf(r.Casa)
		if !ok || !r.Venta.Valid || !r.Venta.Decimal.IsPositive() {
			continue
		}
		buy := r.Venta.Decimal
		if r.Compra.Valid && r.Compra.Decimal.IsPositive() {
			buy = r.Compra.Decimal
		}
		out = append(out, FxQuote{Type: t, Buy: buy, Sell: r.Venta.Decimal, AsOf: r.FechaActualizacion})
	}
	return out, nil
}

// HistoricalFx trae la cotización de un día de ArgentinaDatos. Devuelve nil si ese día no hubo
// cotización (fin de semana o feriado).
func (p *Providers) HistoricalFx(ctx context.Context, t FxType, date calendar.Date) (*FxQuote, error) {
	var r struct {
		Compra decimal.NullDecimal `json:"compra"`
		Venta  decimal.NullDecimal `json:"venta"`
		Fecha  string              `json:"fecha"`
	}
	casa := casas[t]
	err := p.Client.GetJSON(ctx, Request{
		Provider:  "argentinadatos",
		PerMinute: p.ArgDatosPerMinute,
		URL:       fmt.Sprintf("%s/v1/cotizaciones/dolares/%s/%04d/%02d/%02d", p.ArgentinaDatosURL, casa, date.Year(), date.Month().Month, date.Time().Day()),
		Endpoint:  "/v1/cotizaciones/dolares/" + casa + "/:fecha",
	}, &r)
	if IsStatus(err, 404) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !r.Venta.Valid || len(r.Fecha) < 10 {
		return nil, &ProviderError{Provider: "argentinadatos", Reason: ReasonParse, Msg: "respuesta sin venta o fecha"}
	}
	day, err := calendar.ParseDate(r.Fecha[:10])
	if err != nil {
		return nil, &ProviderError{Provider: "argentinadatos", Reason: ReasonParse, Msg: err.Error()}
	}
	buy := r.Venta.Decimal
	if r.Compra.Valid {
		buy = r.Compra.Decimal
	}
	// Cierre aproximado del día (17 h en Buenos Aires = 20 h UTC).
	asOf := day.Time().Add(20 * time.Hour)
	return &FxQuote{Type: t, Buy: buy, Sell: r.Venta.Decimal, Date: day, AsOf: asOf}, nil
}

// ───────────────────────── data912 (BYMA) ─────────────────────────

// PanelQuote es el precio de un ticker en un panel de data912.
type PanelQuote struct {
	Price     decimal.Decimal
	ChangePct decimal.NullDecimal
}

// panel trae un panel completo de data912 (sin key, una llamada para todo el panel). Los tickers
// con sufijo "D" cotizan en dólar MEP (SPYD); sin sufijo, en pesos (SPY).
func (p *Providers) panel(ctx context.Context, path string) (map[string]PanelQuote, error) {
	var rows []struct {
		Symbol    string              `json:"symbol"`
		Bid       decimal.NullDecimal `json:"px_bid"`
		Ask       decimal.NullDecimal `json:"px_ask"`
		Close     decimal.NullDecimal `json:"c"`
		PctChange decimal.NullDecimal `json:"pct_change"`
	}
	if err := p.Client.GetJSON(ctx, Request{Provider: "data912", PerMinute: p.Data912PerMinute, URL: p.Data912URL + path}, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]PanelQuote, len(rows))
	for _, r := range rows {
		if price, ok := panelPrice(r.Close, r.Bid, r.Ask); ok {
			out[strings.ToUpper(r.Symbol)] = PanelQuote{Price: price, ChangePct: r.PctChange}
		}
	}
	return out, nil
}

// panelPrice usa el último precio; si no hay, el promedio de punta compradora y vendedora, o la
// que exista.
func panelPrice(last, bid, ask decimal.NullDecimal) (decimal.Decimal, bool) {
	pos := func(v decimal.NullDecimal) bool { return v.Valid && v.Decimal.IsPositive() }
	switch {
	case pos(last):
		return last.Decimal, true
	case pos(bid) && pos(ask):
		return bid.Decimal.Add(ask.Decimal).Div(decimal.NewFromInt(2)), true
	case pos(bid):
		return bid.Decimal, true
	case pos(ask):
		return ask.Decimal, true
	}
	return decimal.Zero, false
}

// CedearPanel es el panel de CEDEARs (en ARS y en USD MEP).
func (p *Providers) CedearPanel(ctx context.Context) (map[string]PanelQuote, error) {
	return p.panel(ctx, "/live/arg_cedears")
}

// ArgStocksPanel es el panel de acciones argentinas.
func (p *Providers) ArgStocksPanel(ctx context.Context) (map[string]PanelQuote, error) {
	return p.panel(ctx, "/live/arg_stocks")
}

// ───────────────────────── Finnhub (EE.UU.) ─────────────────────────

func (p *Providers) finnhub(ctx context.Context, path string, params url.Values, dst any) error {
	return p.Client.GetJSON(ctx, Request{
		Provider:  "finnhub",
		PerMinute: p.FinnhubPerMinute,
		URL:       p.FinnhubURL + path + "?" + params.Encode(),
		Endpoint:  path,
		Headers:   map[string]string{"X-Finnhub-Token": p.FinnhubKey},
	}, dst)
}

// Quote es una cotización en USD.
type Quote struct {
	Price     decimal.Decimal
	ChangePct decimal.NullDecimal
	AsOf      time.Time
}

// USQuote trae la cotización de un ticker de EE.UU. Devuelve nil si el ticker no existe (Finnhub
// responde precio 0 en ese caso).
func (p *Providers) USQuote(ctx context.Context, symbol string) (*Quote, error) {
	var q struct {
		Current   decimal.NullDecimal `json:"c"`
		ChangePct decimal.NullDecimal `json:"dp"`
		Timestamp int64               `json:"t"`
	}
	if err := p.finnhub(ctx, "/quote", url.Values{"symbol": {strings.ToUpper(symbol)}}, &q); err != nil {
		return nil, err
	}
	if !q.Current.Valid || !q.Current.Decimal.IsPositive() {
		return nil, nil
	}
	asOf := time.Now()
	if q.Timestamp > 0 {
		asOf = time.Unix(q.Timestamp, 0)
	}
	return &Quote{Price: q.Current.Decimal, ChangePct: q.ChangePct, AsOf: asOf}, nil
}

// CompanyProfile es el perfil de una empresa.
type CompanyProfile struct {
	Name                 string   `json:"name,omitempty"`
	Ticker               string   `json:"ticker,omitempty"`
	FinnhubIndustry      string   `json:"finnhubIndustry,omitempty"`
	Country              string   `json:"country,omitempty"`
	Exchange             string   `json:"exchange,omitempty"`
	MarketCapitalization *float64 `json:"marketCapitalization,omitempty"`
	WebURL               string   `json:"weburl,omitempty"`
	IPO                  string   `json:"ipo,omitempty"`
}

// Profile trae el perfil de la empresa detrás de un ticker.
func (p *Providers) Profile(ctx context.Context, symbol string) (CompanyProfile, error) {
	var out CompanyProfile
	err := p.finnhub(ctx, "/stock/profile2", url.Values{"symbol": {strings.ToUpper(symbol)}}, &out)
	return out, err
}

// NewsItem es una noticia.
type NewsItem struct {
	Headline string    `json:"headline"`
	Summary  string    `json:"summary"`
	Source   string    `json:"source"`
	URL      string    `json:"url"`
	Datetime time.Time `json:"datetime"`
}

// maxNews es cuántas noticias se guardan por activo.
const maxNews = 8

// News trae las noticias de un ticker entre from y to, de la más nueva a la más vieja.
func (p *Providers) News(ctx context.Context, symbol string, from, to calendar.Date) ([]NewsItem, error) {
	type finnhubNews struct {
		Headline string `json:"headline"`
		Summary  string `json:"summary"`
		Source   string `json:"source"`
		URL      string `json:"url"`
		Datetime int64  `json:"datetime"`
	}
	var rows []finnhubNews
	params := url.Values{"symbol": {strings.ToUpper(symbol)}, "from": {from.String()}, "to": {to.String()}}
	if err := p.finnhub(ctx, "/company-news", params, &rows); err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b finnhubNews) int { return cmp.Compare(b.Datetime, a.Datetime) })

	out := make([]NewsItem, 0, min(len(rows), maxNews))
	for _, r := range rows {
		if len(out) == maxNews {
			break
		}
		if r.Headline == "" || r.URL == "" {
			continue
		}
		out = append(out, NewsItem{
			Headline: r.Headline,
			Summary:  truncate(r.Summary, 400),
			Source:   r.Source,
			URL:      r.URL,
			Datetime: time.Unix(r.Datetime, 0).UTC(),
		})
	}
	return out, nil
}

// ───────────────────────── CoinGecko (cripto) ─────────────────────────

// CryptoPrices trae el precio en USD de varias criptos en una sola llamada. La clave del mapa es
// el id de CoinGecko en minúsculas.
func (p *Providers) CryptoPrices(ctx context.Context, ids []string) (map[string]Quote, error) {
	var unique []string
	for _, id := range ids {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return map[string]Quote{}, nil
	}

	var data map[string]struct {
		USD           decimal.NullDecimal `json:"usd"`
		USD24hChange  decimal.NullDecimal `json:"usd_24h_change"`
		LastUpdatedAt int64               `json:"last_updated_at"`
	}
	params := url.Values{
		"ids":                     {strings.Join(unique, ",")},
		"vs_currencies":           {"usd"},
		"include_24hr_change":     {"true"},
		"include_last_updated_at": {"true"},
	}
	err := p.Client.GetJSON(ctx, Request{
		Provider:  "coingecko",
		PerMinute: p.CoinGeckoPerMin,
		URL:       p.CoinGeckoURL + "/simple/price?" + params.Encode(),
		Endpoint:  "/simple/price",
		Headers:   map[string]string{"x-cg-demo-api-key": p.CoinGeckoKey},
	}, &data)
	if err != nil {
		return nil, err
	}

	out := make(map[string]Quote, len(data))
	for id, v := range data {
		if !v.USD.Valid {
			continue
		}
		asOf := time.Now()
		if v.LastUpdatedAt > 0 {
			asOf = time.Unix(v.LastUpdatedAt, 0)
		}
		out[strings.ToLower(id)] = Quote{Price: v.USD.Decimal, ChangePct: v.USD24hChange, AsOf: asOf}
	}
	return out, nil
}
