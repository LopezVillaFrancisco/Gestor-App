package market

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/investments"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
)

// Exchange es dónde cotiza un activo.
type Exchange string

const (
	ExchangeBYMA   Exchange = "BYMA"
	ExchangeUS     Exchange = "US"
	ExchangeCrypto Exchange = "CRYPTO"
)

// QuotableAsset es lo que hace falta saber de un activo para cotizarlo.
type QuotableAsset struct {
	ID               string
	Symbol           string
	Type             investments.AssetType
	Exchange         Exchange
	UnderlyingSymbol *string
	CedearRatio      decimal.NullDecimal
	CoingeckoID      *string
}

// AssetQuote es el precio vigente de un activo.
type AssetQuote struct {
	PriceUSD  decimal.Decimal     `json:"priceUsd"`
	PriceARS  decimal.NullDecimal `json:"priceArs"`
	ChangePct decimal.NullDecimal `json:"changePct"`
	AsOf      time.Time           `json:"asOf"`
	Source    string              `json:"source"`
	// Stale indica que no se pudo refrescar y es el último precio guardado.
	Stale bool `json:"stale"`
}

// TTLs son los tiempos de caché de cada proveedor.
type TTLs struct {
	Data912Open, Data912Closed time.Duration
	FinnhubOpen, FinnhubClosed time.Duration
	CoinGecko                  time.Duration
}

// QuoteService obtiene precios con caché por proveedor y respaldo cuando uno falla.
type QuoteService struct {
	providers *Providers
	state     StateStore
	store     QuoteStore
	fx        *FxService
	ttl       TTLs
	now       func() time.Time
}

// NewQuoteService crea el servicio.
func NewQuoteService(p *Providers, state StateStore, store QuoteStore, fx *FxService, ttl TTLs) *QuoteService {
	return &QuoteService{providers: p, state: state, store: store, fx: fx, ttl: ttl, now: time.Now}
}

// newAssetTTL es el TTL cuando hay un activo sin ninguna cotización guardada (ej. recién
// agregado): no se espera al TTL normal, pero con un piso para no martillar al proveedor si el
// ticker no existe.
const newAssetTTL = time.Minute

// Quotes devuelve el precio de cada activo (clave: ID). Cada proveedor se refresca solo si su
// caché venció y hay cupo; si falla, se usa el respaldo o el último precio guardado.
//
//   - CEDEAR: data912 (ARS y ticker "D" en USD MEP) → respaldo: Finnhub (subyacente / ratio).
//   - Acción o ETF en BYMA: data912 (ARS → USD con el MEP).
//   - Acción o ETF en EE.UU.: Finnhub.
//   - Cripto: CoinGecko (todas en una llamada).
//
// Un activo sin ningún precio obtenible no aparece en el resultado.
func (s *QuoteService) Quotes(ctx context.Context, assets []QuotableAsset) (map[string]AssetQuote, error) {
	now := s.now()
	data912TTL, finnhubTTL := s.ttl.Data912Closed, s.ttl.FinnhubClosed
	if BYMA.IsOpen(now) {
		data912TTL = s.ttl.Data912Open
	}
	if US.IsOpen(now) {
		finnhubTTL = s.ttl.FinnhubOpen
	}

	var cedears, bymaStocks, usStocks, cryptos []QuotableAsset
	for _, a := range assets {
		switch {
		case a.Type == investments.Cedear:
			cedears = append(cedears, a)
		case a.Type == investments.Crypto:
			if a.CoingeckoID != nil && *a.CoingeckoID != "" {
				cryptos = append(cryptos, a)
			}
		case a.Exchange == ExchangeBYMA:
			bymaStocks = append(bymaStocks, a)
		case a.Exchange == ExchangeUS:
			usStocks = append(usStocks, a)
		}
	}

	board, err := s.fx.Current(ctx)
	if err != nil {
		return nil, err
	}

	symbols := make([]string, len(assets))
	for i, a := range assets {
		symbols[i] = a.Symbol
	}
	existing, err := s.store.ListQuotes(ctx, symbols)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, q := range existing {
		known[q.Symbol] = true
	}
	ttlFor := func(group []QuotableAsset, base time.Duration) time.Duration {
		for _, a := range group {
			if !known[a.Symbol] {
				return min(base, newAssetTTL)
			}
		}
		return base
	}

	// Los proveedores son independientes: se refrescan en paralelo.
	var wg sync.WaitGroup
	if len(cedears) > 0 {
		wg.Go(func() { s.refreshCedears(ctx, cedears, ttlFor(cedears, data912TTL), finnhubTTL, board) })
	}
	if len(bymaStocks) > 0 {
		wg.Go(func() { s.refreshArgStocks(ctx, bymaStocks, ttlFor(bymaStocks, data912TTL)) })
	}
	if len(usStocks) > 0 {
		wg.Go(func() { s.refreshUSStocks(ctx, usStocks, ttlFor(usStocks, finnhubTTL)) })
	}
	if len(cryptos) > 0 {
		wg.Go(func() { s.refreshCryptos(ctx, cryptos, ttlFor(cryptos, s.ttl.CoinGecko)) })
	}
	wg.Wait()

	stored, err := s.store.ListQuotes(ctx, symbols)
	if err != nil {
		return nil, err
	}
	sourceTTL := func(source string) time.Duration {
		switch source {
		case "coingecko":
			return s.ttl.CoinGecko
		case "data912":
			return data912TTL
		}
		return finnhubTTL
	}
	return pickQuotes(assets, stored, board.Get(MEP), sourceTTL, now), nil
}

// pickQuotes elige, por activo, la cotización más reciente entre sus fuentes y completa la moneda
// que falte con el MEP.
func pickQuotes(assets []QuotableAsset, stored []StoredQuote, mep *FxSnapshot, ttlFor func(string) time.Duration, now time.Time) map[string]AssetQuote {
	bySymbol := map[string][]StoredQuote{}
	for _, q := range stored {
		bySymbol[q.Symbol] = append(bySymbol[q.Symbol], q)
	}

	nonZero := func(v decimal.NullDecimal) bool { return v.Valid && !v.Decimal.IsZero() }
	out := map[string]AssetQuote{}
	for _, a := range assets {
		candidates := bySymbol[a.Symbol]
		slices.SortStableFunc(candidates, func(x, y StoredQuote) int { return y.AsOf.Compare(x.AsOf) })

		for _, c := range candidates {
			usd, ars := c.PriceUSD, c.PriceARS
			if !nonZero(ars) {
				ars = decimal.NullDecimal{}
			}
			if !nonZero(usd) {
				if !ars.Valid || mep == nil {
					continue // sin precio utilizable en esta fuente
				}
				usd = decimal.NewNullDecimal(money.SafeDiv(ars.Decimal, mep.Rate))
			}
			if !ars.Valid && mep != nil {
				ars = decimal.NewNullDecimal(usd.Decimal.Mul(mep.Rate))
			}
			change := c.ChangePct
			if !nonZero(change) {
				change = decimal.NullDecimal{}
			}
			out[a.ID] = AssetQuote{
				PriceUSD:  usd.Decimal,
				PriceARS:  ars,
				ChangePct: change,
				AsOf:      c.AsOf,
				Source:    c.Source,
				Stale:     now.Sub(c.FetchedAt) > 2*ttlFor(c.Source),
			}
			break
		}
	}
	return out
}

func (s *QuoteService) refresh(ctx context.Context, provider string, ttl time.Duration, fn func(context.Context) ([]StoredQuote, error)) RefreshResult {
	return RefreshIfStale(ctx, s.state, provider, ttl, s.now, func(ctx context.Context) error {
		rows, err := fn(ctx)
		if err != nil {
			return err
		}
		return s.store.UpsertQuotes(ctx, rows)
	})
}

func (s *QuoteService) refreshCedears(ctx context.Context, cedears []QuotableAsset, ttl, fallbackTTL time.Duration, board Board) {
	res := s.refresh(ctx, "data912:cedears", ttl, func(ctx context.Context) ([]StoredQuote, error) {
		panel, err := s.providers.CedearPanel(ctx)
		if err != nil {
			return nil, err
		}
		now := s.now()
		var rows []StoredQuote
		for _, a := range cedears {
			sym := strings.ToUpper(a.Symbol)
			ars, hasARS := panel[sym]
			usd, hasUSD := panel[sym+"D"]
			if !hasARS && !hasUSD {
				continue
			}
			q := StoredQuote{Symbol: a.Symbol, Source: "data912", AsOf: now}
			if hasARS {
				q.PriceARS, q.ChangePct = decimal.NewNullDecimal(ars.Price), ars.ChangePct
			}
			if hasUSD {
				q.PriceUSD = decimal.NewNullDecimal(usd.Price)
				if usd.ChangePct.Valid {
					q.ChangePct = usd.ChangePct
				}
			}
			rows = append(rows, q)
		}
		return rows, nil
	})
	if res.Err == nil {
		return
	}

	// Respaldo: precio del subyacente en EE.UU. / ratio del CEDEAR.
	s.refresh(ctx, "finnhub:cedear-fallback", fallbackTTL, func(ctx context.Context) ([]StoredQuote, error) {
		var rows []StoredQuote
		for _, a := range cedears {
			if a.UnderlyingSymbol == nil || !a.CedearRatio.Valid || !a.CedearRatio.Decimal.IsPositive() {
				continue
			}
			q, err := s.providers.USQuote(ctx, *a.UnderlyingSymbol)
			if err != nil {
				return nil, err
			}
			if q == nil {
				continue
			}
			usd := investments.CedearUSDFromUnderlying(q.Price, a.CedearRatio.Decimal)
			row := StoredQuote{Symbol: a.Symbol, Source: "finnhub-underlying", PriceUSD: decimal.NewNullDecimal(usd), ChangePct: q.ChangePct, AsOf: q.AsOf}
			if ccl := board.Get(CCL); ccl != nil {
				row.PriceARS = decimal.NewNullDecimal(usd.Mul(ccl.Rate))
			}
			rows = append(rows, row)
		}
		return rows, nil
	})
}

func (s *QuoteService) refreshArgStocks(ctx context.Context, stocks []QuotableAsset, ttl time.Duration) {
	s.refresh(ctx, "data912:arg_stocks", ttl, func(ctx context.Context) ([]StoredQuote, error) {
		panel, err := s.providers.ArgStocksPanel(ctx)
		if err != nil {
			return nil, err
		}
		now := s.now()
		var rows []StoredQuote
		for _, a := range stocks {
			if q, ok := panel[strings.ToUpper(a.Symbol)]; ok {
				rows = append(rows, StoredQuote{Symbol: a.Symbol, Source: "data912", PriceARS: decimal.NewNullDecimal(q.Price), ChangePct: q.ChangePct, AsOf: now})
			}
		}
		return rows, nil
	})
}

func (s *QuoteService) refreshUSStocks(ctx context.Context, stocks []QuotableAsset, ttl time.Duration) {
	s.refresh(ctx, "finnhub:quotes", ttl, func(ctx context.Context) ([]StoredQuote, error) {
		var rows []StoredQuote
		for _, a := range stocks {
			q, err := s.providers.USQuote(ctx, a.Symbol)
			if err != nil {
				return nil, err
			}
			if q != nil {
				rows = append(rows, StoredQuote{Symbol: a.Symbol, Source: "finnhub", PriceUSD: decimal.NewNullDecimal(q.Price), ChangePct: q.ChangePct, AsOf: q.AsOf})
			}
		}
		return rows, nil
	})
}

func (s *QuoteService) refreshCryptos(ctx context.Context, cryptos []QuotableAsset, ttl time.Duration) {
	s.refresh(ctx, "coingecko", ttl, func(ctx context.Context) ([]StoredQuote, error) {
		ids := make([]string, len(cryptos))
		for i, a := range cryptos {
			ids[i] = *a.CoingeckoID
		}
		prices, err := s.providers.CryptoPrices(ctx, ids)
		if err != nil {
			return nil, err
		}
		var rows []StoredQuote
		for _, a := range cryptos {
			if q, ok := prices[strings.ToLower(*a.CoingeckoID)]; ok {
				rows = append(rows, StoredQuote{Symbol: a.Symbol, Source: "coingecko", PriceUSD: decimal.NewNullDecimal(q.Price), ChangePct: q.ChangePct, AsOf: q.AsOf})
			}
		}
		return rows, nil
	})
}
