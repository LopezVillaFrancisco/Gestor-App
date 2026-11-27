package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/cron"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/investments"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// ───────────────────────── DTOs ─────────────────────────

type quoteInfo struct {
	AsOf   time.Time `json:"asOf"`
	Source string    `json:"source"`
	Stale  bool      `json:"stale"`
}

// HoldingDTO es un activo de la cartera, valuado.
type HoldingDTO struct {
	ID              string     `json:"id"`
	Symbol          string     `json:"symbol"`
	Name            string     `json:"name"`
	Type            string     `json:"type"`
	Market          string     `json:"market"`
	Color           string     `json:"color"`
	Archived        bool       `json:"archived"`
	Quantity        string     `json:"quantity"`
	AvgCostUSD      string     `json:"avgCostUsd"`
	CostBasisUSD    string     `json:"costBasisUsd"`
	ValueUSD        string     `json:"valueUsd"`
	ValueARS        *string    `json:"valueArs"`
	UnrealizedUSD   string     `json:"unrealizedUsd"`
	UnrealizedPct   string     `json:"unrealizedPct"`
	RealizedUSD     string     `json:"realizedUsd"`
	DayChangePct    *string    `json:"dayChangePct"`
	PriceUSD        *string    `json:"priceUsd"`
	PriceARS        *string    `json:"priceArs"`
	Quote           *quoteInfo `json:"quote"`
	TargetPct       string     `json:"targetPct"`
	CurrentPct      string     `json:"currentPct"`
	DriftPts        string     `json:"driftPts"`
	Alert           bool       `json:"alert"`
	OperationsCount int        `json:"operationsCount"`
	// Error es un problema de cálculo (ej. una venta mayor a la tenencia).
	Error *string `json:"error"`
}

// FxDTO es el resumen del dólar que acompaña a la cartera.
type FxDTO struct {
	MEP       *string    `json:"mep"`
	CCL       *string    `json:"ccl"`
	Oficial   *string    `json:"oficial"`
	Date      *string    `json:"date"`
	FetchedAt *time.Time `json:"fetchedAt"`
	Error     *string    `json:"error"`
}

// TotalsDTO son los totales de la cartera.
type TotalsDTO struct {
	ValueUSD          string  `json:"valueUsd"`
	ValueARS          *string `json:"valueArs"`
	NetContributedUSD string  `json:"netContributedUsd"`
	CostBasisUSD      string  `json:"costBasisUsd"`
	UnrealizedUSD     string  `json:"unrealizedUsd"`
	UnrealizedPct     string  `json:"unrealizedPct"`
	RealizedUSD       string  `json:"realizedUsd"`
	TotalGainUSD      string  `json:"totalGainUsd"`
	TotalGainPct      string  `json:"totalGainPct"`
	DayChangeUSD      string  `json:"dayChangeUsd"`
	DayChangePct      string  `json:"dayChangePct"`
}

type historyPoint struct {
	Date        calendar.Date `json:"date"`
	ValueUSD    string        `json:"valueUsd"`
	InvestedUSD string        `json:"investedUsd"`
}

// PortfolioDTO es la cartera completa: precios, resultado, distribución vs. objetivo e historial.
type PortfolioDTO struct {
	GeneratedAt       time.Time      `json:"generatedAt"`
	Fx                FxDTO          `json:"fx"`
	Totals            TotalsDTO      `json:"totals"`
	Holdings          []HoldingDTO   `json:"holdings"`
	DriftThresholdPts string         `json:"driftThresholdPts"`
	Alerts            int            `json:"alerts"`
	HasStaleQuotes    bool           `json:"hasStaleQuotes"`
	History           []historyPoint `json:"history"`
}

// chartColors es la paleta para activos sin color propio (variables CSS de la SPA).
var chartColors = []string{"var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)", "var(--chart-6)"}

func assetColor(custom *string, index int) string {
	if custom != nil && *custom != "" {
		return *custom
	}
	return chartColors[index%len(chartColors)]
}

// ───────────────────────── Conversiones ─────────────────────────

func toDomainOp(o store.Operation) investments.Operation {
	return investments.Operation{
		ID: o.ID.String(), Date: calendar.DateOf(o.Date), Side: investments.Side(o.Side),
		Quantity: o.Quantity, Price: o.Price, Currency: money.Currency(o.Currency),
		Commission: o.Commission, FxRate: o.FxRate, CreatedAt: o.CreatedAt,
	}
}

func toDomainRatio(r store.AssetRatioChange) investments.RatioChange {
	return investments.RatioChange{Date: calendar.DateOf(r.EffectiveDate), OldRatio: r.OldRatio, NewRatio: r.NewRatio}
}

func quotable(a store.Asset) market.QuotableAsset {
	return market.QuotableAsset{
		ID: a.ID.String(), Symbol: a.Symbol, Type: investments.AssetType(a.Type),
		Exchange: market.Exchange(a.Market), UnderlyingSymbol: a.UnderlyingSymbol,
		CedearRatio: a.CedearRatio, CoingeckoID: a.CoingeckoID,
	}
}

// ───────────────────────── Cálculo de la cartera ─────────────────────────

// portfolio es la cartera calculada, con lo que necesitan otros módulos además del DTO.
type portfolio struct {
	DTO   PortfolioDTO
	Board market.Board
	// Assets son los activos de la base, por ID.
	Assets map[string]store.Asset
}

const historyDays = 730

// loadPortfolio lee todo, cotiza y calcula. Las lecturas son independientes y van en paralelo.
func (a *API) loadPortfolio(ctx context.Context) (*portfolio, error) {
	var (
		assets    []store.Asset
		ops       []store.Operation
		ratios    []store.AssetRatioChange
		targets   []store.TargetAllocation
		settings  store.Settings
		board     market.Board
		snapshots []store.ListSnapshotsSinceRow
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { assets, err = a.q.ListAssets(gctx); return })
	g.Go(func() (err error) { ops, err = a.q.ListAllOperations(gctx); return })
	g.Go(func() (err error) { ratios, err = a.q.ListAllRatioChanges(gctx); return })
	g.Go(func() (err error) { targets, err = a.q.ListTargets(gctx); return })
	g.Go(func() (err error) { settings, err = a.settings(gctx); return })
	g.Go(func() (err error) { board, err = a.fx.Current(gctx); return })
	g.Go(func() (err error) {
		since := a.today().AddDays(-historyDays).Time()
		snapshots, err = a.q.ListSnapshotsSince(gctx, since)
		return
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	opsBy := map[uuid.UUID][]investments.Operation{}
	for _, o := range ops {
		opsBy[o.AssetID] = append(opsBy[o.AssetID], toDomainOp(o))
	}
	ratiosBy := map[uuid.UUID][]investments.RatioChange{}
	for _, r := range ratios {
		ratiosBy[r.AssetID] = append(ratiosBy[r.AssetID], toDomainRatio(r))
	}

	// Solo se cotizan los activos activos que tienen operaciones.
	var toQuote []market.QuotableAsset
	for _, as := range assets {
		if len(opsBy[as.ID]) > 0 && as.ArchivedAt == nil {
			toQuote = append(toQuote, quotable(as))
		}
	}
	quotes, err := a.quotes.Quotes(ctx, toQuote)
	if err != nil {
		return nil, err
	}

	summaries := make([]investments.AssetSummary, len(assets))
	calcErrors := make([]*string, len(assets))
	for i, as := range assets {
		in := investments.AssetInput{
			ID: as.ID.String(), Symbol: as.Symbol, Name: as.Name,
			Type: investments.AssetType(as.Type), Color: as.Color,
			Operations: opsBy[as.ID], RatioChanges: ratiosBy[as.ID],
		}
		if q, ok := quotes[as.ID.String()]; ok {
			in.PriceUSD, in.DayChangePct = decimal.NewNullDecimal(q.PriceUSD), q.ChangePct
		}
		s, err := investments.SummarizeAsset(in)
		if err != nil {
			// Un historial inconsistente no rompe la cartera: el activo se muestra en cero con el error.
			msg := "No se pudo calcular la posición."
			var oe *investments.OversellError
			if errors.As(err, &oe) {
				msg = oe.Error()
			}
			calcErrors[i] = &msg
			in.Operations, in.RatioChanges, in.PriceUSD, in.DayChangePct = nil, nil, decimal.NullDecimal{}, decimal.NullDecimal{}
			s, _ = investments.SummarizeAsset(in)
		}
		summaries[i] = s
	}

	byID := map[string]store.Asset{}
	for _, as := range assets {
		byID[as.ID.String()] = as
	}

	var open []investments.Holding
	for _, s := range summaries {
		if s.Quantity.IsPositive() {
			open = append(open, investments.Holding{AssetID: s.ID, ValueUSD: s.ValueUSD, PriceUSD: s.PriceUSD})
		}
	}
	var goals []investments.Target
	for _, t := range targets {
		if as, ok := byID[t.AssetID.String()]; ok && as.ArchivedAt == nil {
			goals = append(goals, investments.Target{AssetID: t.AssetID.String(), TargetPct: t.TargetPct})
		}
	}
	drift := map[string]investments.DriftRow{}
	for _, r := range investments.AllocationDrift(open, goals, settings.DriftThresholdPts) {
		drift[r.AssetID] = r
	}

	var mep *decimal.Decimal
	if m := board.Get(market.MEP); m != nil {
		mep = &m.Rate
	}
	inARS := func(usd decimal.Decimal, dp int32) *string {
		if mep == nil {
			return nil
		}
		s := ser(usd.Mul(*mep), dp)
		return &s
	}

	holdings := make([]HoldingDTO, len(summaries))
	for i, s := range summaries {
		as := byID[s.ID]
		d := drift[s.ID]
		h := HoldingDTO{
			ID: s.ID, Symbol: s.Symbol, Name: s.Name, Type: string(s.Type), Market: string(as.Market),
			Color: assetColor(as.Color, i), Archived: as.ArchivedAt != nil,
			Quantity: ser(s.Quantity, 10), AvgCostUSD: ser(s.AvgCostUSD, 6),
			CostBasisUSD: ser(s.CostBasisUSD, 4), ValueUSD: ser(s.ValueUSD, 4), ValueARS: inARS(s.ValueUSD, 2),
			UnrealizedUSD: ser(s.UnrealizedUSD, 4), UnrealizedPct: ser(s.UnrealizedPct, 4),
			RealizedUSD:  ser(s.RealizedUSD, 4),
			DayChangePct: serNull(s.DayChangePct, 4), PriceUSD: serNull(s.PriceUSD, 6),
			TargetPct: ser(d.TargetPct, 2), CurrentPct: ser(d.CurrentPct, 4), DriftPts: ser(d.DriftPts, 4),
			Alert: d.Alert, OperationsCount: len(opsBy[as.ID]), Error: calcErrors[i],
		}
		if q, ok := quotes[s.ID]; ok {
			h.PriceARS = serNull(q.PriceARS, 4)
			h.Quote = &quoteInfo{AsOf: q.AsOf, Source: q.Source, Stale: q.Stale}
		}
		holdings[i] = h
	}
	// De mayor a menor valor (estable: a igual valor queda el orden de alta).
	slices.SortStableFunc(holdings, func(x, y HoldingDTO) int {
		return decimal.RequireFromString(y.ValueUSD).Cmp(decimal.RequireFromString(x.ValueUSD))
	})

	totals := investments.Summarize(summaries)
	dto := PortfolioDTO{
		GeneratedAt: a.now().UTC(),
		Fx:          fxDTO(board),
		Totals: TotalsDTO{
			ValueUSD: ser(totals.ValueUSD, 4), ValueARS: inARS(totals.ValueUSD, 2),
			NetContributedUSD: ser(totals.NetContributedUSD, 4), CostBasisUSD: ser(totals.CostBasisUSD, 4),
			UnrealizedUSD: ser(totals.UnrealizedUSD, 4), UnrealizedPct: ser(totals.UnrealizedPct, 4),
			RealizedUSD: ser(totals.RealizedUSD, 4), TotalGainUSD: ser(totals.TotalGainUSD, 4),
			TotalGainPct: ser(totals.TotalGainPct, 4), DayChangeUSD: ser(totals.DayChangeUSD, 4),
			DayChangePct: ser(totals.DayChangePct, 4),
		},
		Holdings:          holdings,
		DriftThresholdPts: ser(settings.DriftThresholdPts, 2),
		History:           make([]historyPoint, len(snapshots)),
	}
	for _, h := range holdings {
		if h.Alert {
			dto.Alerts++
		}
		if h.Quote != nil && h.Quote.Stale && decimal.RequireFromString(h.Quantity).IsPositive() {
			dto.HasStaleQuotes = true
		}
	}
	for i, s := range snapshots {
		dto.History[i] = historyPoint{Date: calendar.DateOf(s.Date), ValueUSD: ser(s.TotalUsd, 2), InvestedUSD: ser(s.InvestedUsd, 2)}
	}
	return &portfolio{DTO: dto, Board: board, Assets: byID}, nil
}

func fxDTO(b market.Board) FxDTO {
	rate := func(s *market.FxSnapshot) *string {
		if s == nil {
			return nil
		}
		v := ser(s.Rate, 2)
		return &v
	}
	out := FxDTO{MEP: rate(b.MEP), CCL: rate(b.CCL), Oficial: rate(b.Oficial)}
	if b.MEP != nil {
		date := b.MEP.Date.String()
		out.Date, out.FetchedAt = &date, &b.MEP.FetchedAt
	}
	if b.Error != "" {
		out.Error = &b.Error
	}
	return out
}

// settings lee la configuración general (con defaults si la fila no existiera).
func (a *API) settings(ctx context.Context) (store.Settings, error) {
	s, err := a.q.GetSettings(ctx)
	if isNotFound(err) {
		return store.Settings{DriftThresholdPts: decimal.NewFromInt(5), RiskProfile: "Moderado tirando a agresivo", Horizon: "Largo plazo", AvgMonthsWindow: 6}, nil
	}
	return s, err
}

func (a *API) getPortfolio(w http.ResponseWriter, r *http.Request) error {
	p, err := a.loadPortfolio(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, p.DTO)
}

// Snapshot implementa cron.Snapshotter: la foto diaria de la cartera.
func (a *API) Snapshot(ctx context.Context) (cron.Snapshot, error) {
	p, err := a.loadPortfolio(ctx)
	if err != nil {
		return cron.Snapshot{}, err
	}
	snap := cron.Snapshot{
		TotalUSD:    decimal.RequireFromString(p.DTO.Totals.ValueUSD),
		InvestedUSD: decimal.RequireFromString(p.DTO.Totals.NetContributedUSD),
		StaleQuotes: p.DTO.HasStaleQuotes,
	}
	if m := p.Board.Get(market.MEP); m != nil {
		snap.MEP = m.Rate
	}
	for _, h := range p.DTO.Holdings {
		qty := decimal.RequireFromString(h.Quantity)
		if qty.IsPositive() {
			snap.Holdings = append(snap.Holdings, cron.SnapshotHolding{
				AssetID: h.ID, Symbol: h.Symbol, Quantity: qty, ValueUSD: decimal.RequireFromString(h.ValueUSD),
			})
		}
	}
	slices.SortFunc(snap.Holdings, func(x, y cron.SnapshotHolding) int { return cmp.Compare(x.Symbol, y.Symbol) })
	return snap, nil
}
