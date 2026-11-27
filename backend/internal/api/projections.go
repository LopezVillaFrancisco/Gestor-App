package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/projection"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// scenarioReturns son los rendimientos por escenario de una cripto.
type scenarioReturns struct {
	Bear decimal.Decimal `json:"bear"`
	Base decimal.Decimal `json:"base"`
	Bull decimal.Decimal `json:"bull"`
}

type projectionAssetInput struct {
	Symbol            string           `json:"symbol"`
	WeightPct         decimal.Decimal  `json:"weightPct"`
	IsCrypto          bool             `json:"isCrypto"`
	ExpectedReturnPct decimal.Decimal  `json:"expectedReturnPct"`
	Scenarios         *scenarioReturns `json:"scenarios,omitempty"`
}

// ProjectionInputs son los supuestos de la calculadora. Se guardan tal cual como JSON en cada
// escenario. Los números aceptan número o texto.
type ProjectionInputs struct {
	InitialUSD             decimal.Decimal        `json:"initialUsd"`
	MonthlyContributionUSD decimal.Decimal        `json:"monthlyContributionUsd"`
	GrowthMode             projection.GrowthMode  `json:"growthMode"`
	GrowthValue            decimal.Decimal        `json:"growthValue"`
	CapMonthlyUSD          decimal.NullDecimal    `json:"capMonthlyUsd"`
	Years                  int                    `json:"years"`
	CryptoScenario         projection.Scenario    `json:"cryptoScenario"`
	InflationPct           decimal.Decimal        `json:"inflationPct"`
	WithdrawalRatePct      decimal.Decimal        `json:"withdrawalRatePct"`
	Assets                 []projectionAssetInput `json:"assets"`
}

func (in ProjectionInputs) validate() error {
	v := newValidator()
	rng := func(field string, d decimal.Decimal, lo, hi int64, label string) {
		v.check(d.GreaterThanOrEqual(decimal.NewFromInt(lo)), field, fmt.Sprintf("%s: mínimo %d", label, lo))
		v.check(d.LessThanOrEqual(decimal.NewFromInt(hi)), field, fmt.Sprintf("%s: máximo %d", label, hi))
	}
	rng("initialUsd", in.InitialUSD, 0, 1e9, "Capital inicial")
	rng("monthlyContributionUsd", in.MonthlyContributionUSD, 0, 1e7, "Aporte mensual")
	oneOf(v, "growthMode", in.GrowthMode, "Modo de aumento inválido", projection.GrowthPct, projection.GrowthFixed)
	rng("growthValue", in.GrowthValue, -100, 1e6, "Aumento anual")
	if in.CapMonthlyUSD.Valid {
		rng("capMonthlyUsd", in.CapMonthlyUSD.Decimal, 0, 1e7, "Tope")
	}
	v.check(in.Years >= 1 && in.Years <= 60, "years", "Años: entre 1 y 60")
	v.check(in.CryptoScenario.Valid(), "cryptoScenario", "Escenario inválido")
	rng("inflationPct", in.InflationPct, -5, 50, "Inflación")
	v.check(in.WithdrawalRatePct.GreaterThanOrEqual(decimal.RequireFromString("0.5")) && in.WithdrawalRatePct.LessThanOrEqual(decimal.NewFromInt(15)),
		"withdrawalRatePct", "Tasa de retiro: entre 0,5 y 15")
	v.check(len(in.Assets) >= 1, "assets", "Agregá al menos un activo")
	v.check(len(in.Assets) <= 30, "assets", "Máximo 30 activos")
	for i, as := range in.Assets {
		f := fmt.Sprintf("assets.%d", i)
		v.check(strings.TrimSpace(as.Symbol) != "" && len(as.Symbol) <= 15, f+".symbol", "Ticker inválido")
		rng(f+".weightPct", as.WeightPct, 0, 100, "Peso")
		rng(f+".expectedReturnPct", as.ExpectedReturnPct, -50, 100, "Rendimiento")
		if s := as.Scenarios; s != nil {
			rng(f+".scenarios.bear", s.Bear, -100, 300, "Bajista")
			rng(f+".scenarios.base", s.Base, -100, 300, "Base")
			rng(f+".scenarios.bull", s.Bull, -100, 300, "Alcista")
		}
	}
	return v.err()
}

func (in ProjectionInputs) toDomain() projection.Input {
	out := projection.Input{
		InitialUSD:             in.InitialUSD,
		MonthlyContributionUSD: in.MonthlyContributionUSD,
		ContributionGrowth:     projection.Growth{Mode: in.GrowthMode, Value: in.GrowthValue, CapMonthlyUSD: in.CapMonthlyUSD},
		Years:                  in.Years,
		CryptoScenario:         in.CryptoScenario,
		InflationPct:           in.InflationPct,
		WithdrawalRatePct:      in.WithdrawalRatePct,
	}
	for _, as := range in.Assets {
		pa := projection.Asset{Symbol: as.Symbol, WeightPct: as.WeightPct, IsCrypto: as.IsCrypto, ExpectedReturnPct: as.ExpectedReturnPct}
		if s := as.Scenarios; s != nil {
			pa.Scenarios = map[projection.Scenario]decimal.Decimal{projection.Bear: s.Bear, projection.Base: s.Base, projection.Bull: s.Bull}
		}
		out.Assets = append(out.Assets, pa)
	}
	return out
}

type scenarioDTO struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Inputs    ProjectionInputs `json:"inputs"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

// ProjectionStartDTO es el punto de partida de la calculadora: supuestos armados con la cartera
// real, el aporte según el reparto del presupuesto y los escenarios guardados.
type ProjectionStartDTO struct {
	Defaults ProjectionInputs `json:"defaults"`
	Real     struct {
		PortfolioUSD     string `json:"portfolioUsd"`
		MonthlyInvestUSD string `json:"monthlyInvestUsd"`
		HasTargets       bool   `json:"hasTargets"`
	} `json:"real"`
	Scenarios []scenarioDTO `json:"scenarios"`
}

// looksCrypto detecta activos que se comportan como cripto aunque coticen como ETF (ej. IBIT).
func looksCrypto(h HoldingDTO) bool {
	return h.Type == "CRYPTO" || h.Symbol == "IBIT" || strings.Contains(h.Symbol, "BTC") || strings.Contains(h.Symbol, "ETH")
}

func (a *API) getProjections(w http.ResponseWriter, r *http.Request) error {
	var (
		p     *portfolio
		b     *budgetResult
		saved []store.ProjectionScenario
	)
	g, gctx := errgroup.WithContext(r.Context())
	g.Go(func() (err error) { p, err = a.loadPortfolio(gctx); return })
	g.Go(func() (err error) { b, err = a.computeBudget(gctx, nil); return })
	g.Go(func() (err error) { saved, err = a.q.ListScenarios(gctx); return })
	if err := g.Wait(); err != nil {
		return err
	}

	dec := decimal.RequireFromString
	var active []HoldingDTO
	hasTargets := false
	for _, h := range p.DTO.Holdings {
		if !h.Archived && (dec(h.TargetPct).IsPositive() || dec(h.Quantity).IsPositive()) {
			active = append(active, h)
			hasTargets = hasTargets || dec(h.TargetPct).IsPositive()
		}
	}

	var assets []projectionAssetInput
	for _, h := range active {
		weight := dec(h.CurrentPct)
		if hasTargets {
			if !dec(h.TargetPct).IsPositive() {
				continue
			}
			weight = dec(h.TargetPct)
		}
		as := projectionAssetInput{Symbol: h.Symbol, WeightPct: weight.RoundBank(2), ExpectedReturnPct: projection.DefaultEquityReturn}
		if ret, ok := projection.DefaultReturns[h.Symbol]; ok {
			as.ExpectedReturnPct = ret
		}
		if looksCrypto(h) {
			s := projection.DefaultCryptoScenarios
			as.IsCrypto, as.ExpectedReturnPct = true, s[projection.Base]
			as.Scenarios = &scenarioReturns{Bear: s[projection.Bear], Base: s[projection.Base], Bull: s[projection.Bull]}
		}
		assets = append(assets, as)
	}
	if len(assets) == 0 {
		assets = []projectionAssetInput{{Symbol: "SPY", WeightPct: decimal.NewFromInt(100), ExpectedReturnPct: decimal.NewFromInt(8)}}
	}

	monthlyInvest := dec(b.DTO.Split.Invest.USD).RoundBank(2)
	monthly := monthlyInvest
	if !monthly.IsPositive() {
		monthly = decimal.NewFromInt(300)
	}
	initial := dec(p.DTO.Totals.ValueUSD).RoundBank(2)

	var dto ProjectionStartDTO
	dto.Defaults = ProjectionInputs{
		InitialUSD: initial, MonthlyContributionUSD: monthly,
		GrowthMode: projection.GrowthPct, GrowthValue: decimal.NewFromInt(3),
		Years: 20, CryptoScenario: projection.Base,
		InflationPct: decimal.RequireFromString("2.5"), WithdrawalRatePct: decimal.NewFromInt(4),
		Assets: assets,
	}
	dto.Real.PortfolioUSD, dto.Real.MonthlyInvestUSD, dto.Real.HasTargets = initial.String(), monthlyInvest.String(), hasTargets

	dto.Scenarios = []scenarioDTO{}
	for _, s := range saved {
		var in ProjectionInputs
		// Un escenario guardado con un formato viejo o inválido se omite en vez de romper la página.
		if json.Unmarshal(s.Inputs, &in) == nil && in.validate() == nil {
			dto.Scenarios = append(dto.Scenarios, scenarioDTO{ID: s.ID.String(), Name: s.Name, Inputs: in, UpdatedAt: s.UpdatedAt})
		}
	}
	return httpx.JSON(w, http.StatusOK, dto)
}

type projectionYearDTO struct {
	Year                int    `json:"year"`
	MonthlyContribution string `json:"monthlyContribution"`
	ContributedThisYear string `json:"contributedThisYear"`
	Contributed         string `json:"contributed"`
	Value               string `json:"value"`
	Generated           string `json:"generated"`
	RealValue           string `json:"realValue"`
	AnnualIncome        string `json:"annualIncome"`
	MonthlyIncomeReal   string `json:"monthlyIncomeReal"`
}

func toYearDTO(y projection.Year) projectionYearDTO {
	return projectionYearDTO{
		Year: y.Year, MonthlyContribution: ser(y.MonthlyContribution, 2), ContributedThisYear: ser(y.ContributedThisYear, 2),
		Contributed: ser(y.Contributed, 2), Value: ser(y.Value, 2), Generated: ser(y.Generated, 2),
		RealValue: ser(y.RealValue, 2), AnnualIncome: ser(y.AnnualIncome, 2), MonthlyIncomeReal: ser(y.MonthlyIncomeReal, 2),
	}
}

type projectionResultDTO struct {
	WeightedReturnPct string              `json:"weightedReturnPct"`
	Years             []projectionYearDTO `json:"years"`
	Final             projectionYearDTO   `json:"final"`
}

// simulate corre la proyección con los supuestos recibidos.
func (a *API) simulate(w http.ResponseWriter, r *http.Request) error {
	var in ProjectionInputs
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	res := projection.Project(in.toDomain())
	dto := projectionResultDTO{WeightedReturnPct: ser(res.WeightedReturnPct, 4), Final: toYearDTO(res.Final), Years: make([]projectionYearDTO, len(res.Years))}
	for i, y := range res.Years {
		dto.Years[i] = toYearDTO(y)
	}
	return httpx.JSON(w, http.StatusOK, dto)
}

type scenarioInput struct {
	Name   string           `json:"name"`
	Inputs ProjectionInputs `json:"inputs"`
}

func (in scenarioInput) validate() (string, json.RawMessage, error) {
	v := newValidator()
	name := v.text("name", in.Name, 60, "Poné un nombre")
	if err := v.err(); err != nil {
		return "", nil, err
	}
	if err := in.Inputs.validate(); err != nil {
		return "", nil, err
	}
	raw, err := json.Marshal(in.Inputs)
	return name, raw, err
}

func (a *API) createScenario(w http.ResponseWriter, r *http.Request) error {
	var in scenarioInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	name, inputs, err := in.validate()
	if err != nil {
		return err
	}
	id, err := a.q.CreateScenario(r.Context(), store.CreateScenarioParams{Name: name, Inputs: inputs})
	if err != nil {
		return err
	}
	return created(w, id)
}

func (a *API) updateScenario(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El escenario no existe.")
	if err != nil {
		return err
	}
	var in scenarioInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	name, inputs, err := in.validate()
	if err != nil {
		return err
	}
	n, err := a.q.UpdateScenario(r.Context(), store.UpdateScenarioParams{ID: id, Name: name, Inputs: inputs})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("El escenario no existe.")
	}
	return httpx.NoContent(w)
}

func (a *API) deleteScenario(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El escenario ya no existe.")
	if err != nil {
		return err
	}
	n, err := a.q.DeleteScenario(r.Context(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("El escenario ya no existe.")
	}
	return httpx.NoContent(w)
}
