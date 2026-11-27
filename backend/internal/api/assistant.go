package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/assistant"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/investments"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
)

// AssistantContextDTO es el contexto financiero que recibe el modelo.
type AssistantContextDTO struct {
	Text        string    `json:"text"`
	Symbols     []string  `json:"symbols"`
	GeneratedAt time.Time `json:"generatedAt"`
	// Enabled indica si el chat está disponible (hay GEMINI_API_KEY).
	Enabled bool `json:"enabled"`
}

func (a *API) getAssistantContext(w http.ResponseWriter, r *http.Request) error {
	ctx, err := a.buildContext(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, ctx)
}

type chatInput struct {
	Question string              `json:"question"`
	History  []assistant.Message `json:"history"`
}

func (a *API) chat(w http.ResponseWriter, r *http.Request) error {
	if a.ai == nil {
		return httpx.Unavailable("El asistente no está configurado: falta GEMINI_API_KEY.", nil)
	}
	var in chatInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	v := newValidator()
	question := v.text("question", in.Question, assistant.MaxQuestionChars, "Escribí una pregunta.")
	v.check(len(in.History) <= assistant.MaxHistory*4, "history", "Historial demasiado largo")
	for i, m := range in.History {
		v.check(m.Role == assistant.User || m.Role == assistant.Model, fmt.Sprintf("history.%d.role", i), "Rol inválido")
		v.check(utf8.RuneCountInString(m.Text) <= assistant.MaxMessageChars, fmt.Sprintf("history.%d.text", i), "Mensaje demasiado largo")
	}
	if err := v.err(); err != nil {
		return err
	}

	// Cada consulta gasta cuota de la API: tope por minuto y por día.
	user := auth.MustUser(r.Context())
	for _, rule := range a.aiRules {
		if err := a.limiter.Allow(r.Context(), user.ID, rule); err != nil {
			return err
		}
	}

	finCtx, err := a.buildContext(r.Context())
	if err != nil {
		return err
	}
	history := in.History[max(0, len(in.History)-assistant.MaxHistory):]
	reply, err := a.ai.Ask(r.Context(), finCtx.Text, history, question)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, reply)
}

// buildContext arma el resumen en texto de la situación financiera: perfil, dólar, cartera,
// presupuesto, colchón y noticias recientes de los activos.
func (a *API) buildContext(ctx context.Context) (AssistantContextDTO, error) {
	var (
		p *portfolio
		b *budgetResult
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { p, err = a.loadPortfolio(gctx); return })
	g.Go(func() (err error) { b, err = a.computeBudget(gctx, nil); return })
	if err := g.Wait(); err != nil {
		return AssistantContextDTO{}, err
	}

	// Noticias de los subyacentes en EE.UU. (Finnhub no cubre cripto directa). Se recorre en el
	// orden de la cartera (de mayor a menor valor): si hay más activos que el tope de consultas,
	// quedan afuera los más chicos.
	var newsSymbols []string
	for _, h := range p.DTO.Holdings {
		as := p.Assets[h.ID]
		if as.ArchivedAt != nil || string(as.Type) == string(investments.Crypto) {
			continue
		}
		sym := as.Symbol
		if as.UnderlyingSymbol != nil {
			sym = *as.UnderlyingSymbol
		}
		newsSymbols = append(newsSymbols, sym)
	}
	docs := a.docs.ForSymbols(ctx, newsSymbols)

	text := renderContext(a.today().String(), p, b, b.Ctx.settings.RiskProfile, b.Ctx.settings.Horizon, docs)

	symbols := []string{}
	for _, h := range p.DTO.Holdings {
		if !h.Archived && (dec(h.Quantity).IsPositive() || dec(h.TargetPct).IsPositive()) {
			symbols = append(symbols, h.Symbol)
		}
	}
	return AssistantContextDTO{Text: text, Symbols: symbols, GeneratedAt: a.now().UTC(), Enabled: a.ai != nil}, nil
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func decPtr(s *string) decimal.Decimal {
	if s == nil {
		return decimal.Zero
	}
	return dec(*s)
}

// renderContext es puro (sin base ni red) para poder testearlo.
func renderContext(today string, p *portfolio, b *budgetResult, riskProfile, horizon string, docs []market.AssetDocs) string {
	usd := func(s string) string { return assistant.USD(dec(s)) }
	ars := func(s string) string { return assistant.ARS(dec(s)) }
	pct := func(s string) string { return assistant.Pct(dec(s), 1, true) }
	pct1 := func(s string) string { return assistant.Pct(dec(s), 1, false) }

	var sb strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&sb, format+"\n", args...) }

	line(`<contexto fecha="%s">`, today)
	line("## Perfil")
	line("- Perfil de riesgo: %s", riskProfile)
	line("- Horizonte: %s", horizon)
	line("- Vive en Argentina, cobra en pesos y aporta en USD vía dólar MEP. Invierte en CEDEARs por Balanz.")
	line("")

	fx := p.DTO.Fx
	orND := func(s *string) string {
		if s == nil {
			return "s/d"
		}
		return ars(*s)
	}
	line("## Dólar")
	line("- MEP %s · CCL %s · Oficial %s", orND(fx.MEP), orND(fx.CCL), orND(fx.Oficial))
	line("")

	t := p.DTO.Totals
	line("## Cartera (USD)")
	total := "- Valor total: " + usd(t.ValueUSD)
	if t.ValueARS != nil {
		total += " (≈ " + ars(*t.ValueARS) + ")"
	}
	line("%s", total)
	line("- Aportado neto: %s · Ganancia total: %s (%s)", usd(t.NetContributedUSD), usd(t.TotalGainUSD), pct(t.TotalGainPct))
	line("- Hoy: %s (%s)", usd(t.DayChangeUSD), pct(t.DayChangePct))
	line("- Umbral de alerta de desvío: %s pts", p.DTO.DriftThresholdPts)
	openCount := 0
	for _, h := range p.DTO.Holdings {
		if !dec(h.Quantity).IsPositive() {
			continue
		}
		openCount++
		kind := h.Type
		if as, ok := p.Assets[h.ID]; ok && as.UnderlyingSymbol != nil {
			kind += ", subyacente " + *as.UnderlyingSymbol
		}
		flags := ""
		if h.Alert {
			flags += " ⚠ desvío mayor al umbral"
		}
		if h.Quote != nil && h.Quote.Stale {
			flags += " (precio desactualizado)"
		}
		line("- %s (%s): %s u., valor %s, costo prom. %s, P&L no realizado %s (%s), peso %s vs objetivo %s%s",
			h.Symbol, kind, assistant.Number(dec(h.Quantity), 4), usd(h.ValueUSD), usd(h.AvgCostUSD),
			usd(h.UnrealizedUSD), pct(h.UnrealizedPct), pct1(h.CurrentPct), pct1(h.TargetPct), flags)
	}
	if openCount == 0 {
		line("- Todavía no cargó operaciones.")
	}
	line("")

	bd := b.DTO
	rule := fmt.Sprintf("%s/%s/%s", bd.Rule.SpendPct, bd.Rule.InvestPct, bd.Rule.EmergencyPct)
	line("## Presupuesto (%s)", bd.Month)
	hasBudget := dec(bd.Summary.Income.ARS).IsPositive() || dec(bd.Summary.Expense.ARS).IsPositive() || len(bd.Average.Months) > 0
	if hasBudget {
		line("- Ingresos %s (%s), gastos %s (%s), ahorro %s", ars(bd.Summary.Income.ARS), usd(bd.Summary.Income.USD),
			ars(bd.Summary.Expense.ARS), usd(bd.Summary.Expense.USD), assistant.Pct(dec(bd.Summary.SavingsRate), 0, false))
		line("- Gasto mensual promedio (%d meses con datos, ventana de %d): %s", len(bd.Average.Months), bd.Average.Window, usd(bd.Average.AvgUSD))
		prioritized := ""
		if bd.Split.Prioritized {
			prioritized = " (colchón priorizado)"
		}
		line("- Regla de reparto %s → este mes: invertir %s (%s), colchón %s%s", rule,
			ars(bd.Split.Invest.ARS), usd(bd.Split.Invest.USD), ars(bd.Split.Emergency.ARS), prioritized)
	} else {
		line("- Todavía no cargó ingresos ni gastos. Regla de reparto: %s (gastos/inversiones/colchón).", rule)
	}
	if s := contributionSuggestion(p, dec(bd.Split.Invest.USD)); s != "" {
		line("- Reparto matemático sugerido del aporte (rebalanceo sin vender): %s", s)
	}
	line("")

	e := b.Ctx.emergency
	line("## Colchón")
	if e.HasBaseline {
		complete := ""
		if e.Complete {
			complete = " — completo"
		}
		line("- Saldo %s de objetivo %s (%s), cubre %s meses de gastos%s", assistant.USD(e.BalanceUSD), assistant.USD(e.TargetUSD),
			assistant.Pct(e.ProgressPct, 0, false), assistant.Number(e.MonthsCovered, 1), complete)
	} else {
		line("- Saldo %s. Objetivo sin calcular: faltan gastos cargados.", assistant.USD(e.BalanceUSD))
	}
	line("")

	line("## Noticias recientes de sus activos (Finnhub, últimos 7 días)")
	news := 0
	for _, d := range docs {
		if len(d.News) == 0 {
			continue
		}
		head := "### " + d.Symbol
		if d.Profile != nil && d.Profile.Name != "" {
			head += " — " + d.Profile.Name
			if d.Profile.FinnhubIndustry != "" {
				head += " (" + d.Profile.FinnhubIndustry + ")"
			}
		}
		line("%s", head)
		for _, n := range d.News[:min(len(d.News), 4)] {
			news++
			line("- [%s] %s (%s) %s", n.Datetime.Format("2006-01-02"), n.Headline, n.Source, n.URL)
		}
	}
	if news == 0 {
		line("- Sin noticias disponibles.")
	}
	sb.WriteString("</contexto>")
	return sb.String()
}

// contributionSuggestion reparte el aporte del mes entre los activos según el objetivo (sin vender).
func contributionSuggestion(p *portfolio, investUSD decimal.Decimal) string {
	if !investUSD.IsPositive() {
		return ""
	}
	var holdings []investments.Holding
	var targets []investments.Target
	symbol := map[string]string{}
	for _, h := range p.DTO.Holdings {
		symbol[h.ID] = h.Symbol
		price := decimal.NullDecimal{}
		if h.PriceUSD != nil {
			price = decimal.NewNullDecimal(decPtr(h.PriceUSD))
		}
		holdings = append(holdings, investments.Holding{AssetID: h.ID, ValueUSD: dec(h.ValueUSD), PriceUSD: price})
		targets = append(targets, investments.Target{AssetID: h.ID, TargetPct: dec(h.TargetPct)})
	}
	var parts []string
	for _, s := range investments.SuggestContribution(holdings, targets, investUSD) {
		parts = append(parts, symbol[s.AssetID]+": "+assistant.USD(s.AmountUSD))
	}
	return strings.Join(parts, ", ")
}
