package api

import (
	"net/http"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// SettingsDTO es la configuración general.
type SettingsDTO struct {
	DriftThresholdPts string `json:"driftThresholdPts"`
	AvgMonthsWindow   int    `json:"avgMonthsWindow"`
	RiskProfile       string `json:"riskProfile"`
	Horizon           string `json:"horizon"`
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) error {
	s, err := a.settings(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, SettingsDTO{
		DriftThresholdPts: ser(s.DriftThresholdPts, 2), AvgMonthsWindow: int(s.AvgMonthsWindow),
		RiskProfile: s.RiskProfile, Horizon: s.Horizon,
	})
}

// settingsPatch: cada campo es opcional; los que no vienen quedan como están.
type settingsPatch struct {
	DriftThresholdPts *string `json:"driftThresholdPts"`
	AvgMonthsWindow   *int    `json:"avgMonthsWindow"`
	RiskProfile       *string `json:"riskProfile"`
	Horizon           *string `json:"horizon"`
}

var maxDrift = decimal.NewFromInt(50)

func (a *API) patchSettings(w http.ResponseWriter, r *http.Request) error {
	var in settingsPatch
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	v := newValidator()
	var p store.UpdateSettingsParams
	if in.DriftThresholdPts != nil {
		d := v.decimal("driftThresholdPts", *in.DriftThresholdPts, num{label: "el umbral", sign: positive, maxDecimals: 2})
		v.check(d.LessThanOrEqual(maxDrift), "driftThresholdPts", "El umbral máximo es 50 puntos")
		p.DriftThresholdPts = decimal.NewNullDecimal(d)
	}
	if in.AvgMonthsWindow != nil {
		n := *in.AvgMonthsWindow
		v.check(n >= 1, "avgMonthsWindow", "Mínimo 1 mes")
		v.check(n <= 24, "avgMonthsWindow", "Máximo 24 meses")
		n32 := int32(n)
		p.AvgMonthsWindow = &n32
	}
	if in.RiskProfile != nil {
		s := v.text("riskProfile", *in.RiskProfile, 60, "Contá tu perfil")
		p.RiskProfile = &s
	}
	if in.Horizon != nil {
		s := v.text("horizon", *in.Horizon, 60, "Contá tu horizonte")
		p.Horizon = &s
	}
	if err := v.err(); err != nil {
		return err
	}
	if err := a.q.UpdateSettings(r.Context(), p); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// ───────────────────────── Inicio ─────────────────────────

type homeEmergencyDTO struct {
	ProgressPct   string `json:"progressPct"`
	BalanceUSD    string `json:"balanceUsd"`
	TargetUSD     string `json:"targetUsd"`
	MonthsCovered string `json:"monthsCovered"`
	TargetMonths  int    `json:"targetMonths"`
	Complete      bool   `json:"complete"`
	HasBaseline   bool   `json:"hasBaseline"`
}

type homeMonthDTO struct {
	Month   calendar.Month `json:"month"`
	Summary summaryDTO     `json:"summary"`
	Split   splitDTO       `json:"split"`
}

// HomeDTO es el resumen de la pantalla de inicio.
type HomeDTO struct {
	Portfolio PortfolioDTO     `json:"portfolio"`
	Month     homeMonthDTO     `json:"month"`
	Emergency homeEmergencyDTO `json:"emergency"`
}

func (a *API) getHome(w http.ResponseWriter, r *http.Request) error {
	var (
		p *portfolio
		b *budgetResult
	)
	g, gctx := errgroup.WithContext(r.Context())
	g.Go(func() (err error) { p, err = a.loadPortfolio(gctx); return })
	g.Go(func() (err error) { b, err = a.computeBudget(gctx, nil); return })
	if err := g.Wait(); err != nil {
		return err
	}
	s := b.Ctx.emergency
	return httpx.JSON(w, http.StatusOK, HomeDTO{
		Portfolio: p.DTO,
		Month:     homeMonthDTO{Month: b.DTO.Month, Summary: b.DTO.Summary, Split: b.DTO.Split},
		Emergency: homeEmergencyDTO{
			ProgressPct: ser(s.ProgressPct, 2), BalanceUSD: ser(s.BalanceUSD, 2), TargetUSD: ser(s.TargetUSD, 2),
			MonthsCovered: ser(s.MonthsCovered, 2), TargetMonths: int(b.Ctx.fund.TargetMonths),
			Complete: s.Complete, HasBaseline: s.HasBaseline,
		},
	})
}

// ───────────────────────── Dólar ─────────────────────────

type fxForDateDTO struct {
	Rate *string       `json:"rate"`
	Date calendar.Date `json:"date"`
	Type string        `json:"type"`
}

// getFx devuelve el tipo de cambio de una fecha (para precargar los formularios).
func (a *API) getFx(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	t := market.FxType(q.Get("type"))
	if t == "" {
		t = market.MEP
	}
	if t != market.MEP && t != market.CCL && t != market.Oficial {
		return httpx.BadRequest("Tipo de dólar inválido (MEP, CCL u OFICIAL).")
	}
	date := a.today()
	if raw := q.Get("date"); raw != "" {
		d, err := calendar.ParseDate(raw)
		if err != nil {
			return httpx.BadRequest("Fecha inválida (formato AAAA-MM-DD).")
		}
		date = d
	}
	fx, err := a.fx.ForDate(r.Context(), t, date)
	if err != nil {
		return err
	}
	out := fxForDateDTO{Date: date, Type: string(t)}
	if fx != nil {
		rate := ser(fx.Rate, 2)
		out.Rate, out.Date = &rate, fx.Date
	}
	return httpx.JSON(w, http.StatusOK, out)
}
