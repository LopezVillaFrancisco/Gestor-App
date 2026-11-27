package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/budget"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/emergency"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// ───────────────────────── DTOs ─────────────────────────

// M2 es un monto en pesos y en dólares.
type M2 struct {
	ARS string `json:"ars"`
	USD string `json:"usd"`
}

func m2(a money.Amounts) M2 { return M2{ARS: ser(a.ARS, 2), USD: ser(a.USD, 2)} }

// CategoryDTO es una categoría del presupuesto.
type CategoryDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Color        string `json:"color"`
	Archived     bool   `json:"archived"`
	EntriesCount int    `json:"entriesCount"`
}

// EntryDTO es un movimiento.
type EntryDTO struct {
	ID         string        `json:"id"`
	Date       calendar.Date `json:"date"`
	Amount     string        `json:"amount"`
	Currency   string        `json:"currency"`
	FxRate     string        `json:"fxRate"`
	AmountUSD  string        `json:"amountUsd"`
	AmountARS  string        `json:"amountArs"`
	CategoryID string        `json:"categoryId"`
	Kind       string        `json:"kind"`
	Note       *string       `json:"note"`
}

type categoryTotalDTO struct {
	CategoryID string `json:"categoryId"`
	ARS        string `json:"ars"`
	USD        string `json:"usd"`
	Pct        string `json:"pct"`
}

type ruleDTO struct {
	SpendPct     string `json:"spendPct"`
	InvestPct    string `json:"investPct"`
	EmergencyPct string `json:"emergencyPct"`
}

func toRuleDTO(r budget.Rule) ruleDTO {
	return ruleDTO{SpendPct: ser(r.SpendPct, 2), InvestPct: ser(r.InvestPct, 2), EmergencyPct: ser(r.EmergencyPct, 2)}
}

type summaryDTO struct {
	Income            M2                 `json:"income"`
	Expense           M2                 `json:"expense"`
	Savings           M2                 `json:"savings"`
	SavingsRate       string             `json:"savingsRate"`
	ExpenseByCategory []categoryTotalDTO `json:"expenseByCategory"`
}

type splitDTO struct {
	Spend       M2      `json:"spend"`
	Invest      M2      `json:"invest"`
	Emergency   M2      `json:"emergency"`
	Effective   ruleDTO `json:"effective"`
	Prioritized bool    `json:"prioritized"`
}

type averageDTO struct {
	AvgUSD string           `json:"avgUsd"`
	AvgARS string           `json:"avgArs"`
	Months []calendar.Month `json:"months"`
	Window int              `json:"window"`
}

type seriesDTO struct {
	Month   calendar.Month `json:"month"`
	Income  M2             `json:"income"`
	Expense M2             `json:"expense"`
	Savings M2             `json:"savings"`
}

// BudgetDTO es el presupuesto de un mes con su contexto.
type BudgetDTO struct {
	Month        calendar.Month `json:"month"`
	CurrentMonth calendar.Month `json:"currentMonth"`
	MEP          *string        `json:"mep"`
	Summary      summaryDTO     `json:"summary"`
	Split        splitDTO       `json:"split"`
	Rule         ruleDTO        `json:"rule"`
	Average      averageDTO     `json:"average"`
	Series       []seriesDTO    `json:"series"`
	Entries      []EntryDTO     `json:"entries"`
	Categories   []CategoryDTO  `json:"categories"`
}

// ───────────────────────── Cálculo ─────────────────────────

// budgetContext son los datos base que comparten presupuesto, colchón, inicio y asistente.
type budgetContext struct {
	current, target calendar.Month
	settings        store.Settings
	rule            budget.Rule
	fund            store.EmergencyFund
	board           market.Board
	mep             *decimal.Decimal
	rows            []store.ListEntriesBetweenRow
	entries         []budget.Entry
	average         budget.ExpenseAverage
	emergency       emergency.Status
}

func defaultFund() store.EmergencyFund {
	return store.EmergencyFund{TargetMonths: 6, Location: "FCI money market", Prioritize: true, PriorityPct: decimal.NewFromInt(50)}
}

func (a *API) loadBudgetContext(ctx context.Context, target *calendar.Month) (*budgetContext, error) {
	bc := &budgetContext{current: a.today().Month(), fund: defaultFund()}
	bc.target = bc.current
	if target != nil {
		bc.target = *target
	}

	var lastBalance *store.EmergencyFundBalance
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { bc.settings, err = a.settings(gctx); return })
	g.Go(func() error {
		r, err := a.q.GetAllocationRule(gctx)
		if isNotFound(err) {
			bc.rule = budget.Rule{SpendPct: decimal.NewFromInt(60), InvestPct: decimal.NewFromInt(25), EmergencyPct: decimal.NewFromInt(15)}
			return nil
		}
		bc.rule = budget.Rule{SpendPct: r.SpendPct, InvestPct: r.InvestPct, EmergencyPct: r.EmergencyPct}
		return err
	})
	g.Go(func() error {
		f, err := a.q.GetEmergencyFund(gctx)
		if err == nil {
			bc.fund = f
		}
		if isNotFound(err) {
			return nil
		}
		return err
	})
	g.Go(func() error {
		b, err := a.q.LastEmergencyBalance(gctx)
		if err == nil {
			lastBalance = &b
		}
		if isNotFound(err) {
			return nil
		}
		return err
	})
	g.Go(func() (err error) { bc.board, err = a.fx.Current(gctx); return })
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if m := bc.board.Get(market.MEP); m != nil {
		bc.mep = &m.Rate
	}

	// Rango: desde el primer mes que hace falta (ventana del promedio o serie de 6 meses) hasta el
	// último día del mes más reciente entre el mostrado y el actual.
	window := int(bc.settings.AvgMonthsWindow)
	earliest := minMonth(bc.current.Add(-window), bc.target.Add(-5), bc.target)
	latest := bc.current
	if bc.target.Compare(latest) > 0 {
		latest = bc.target
	}
	rows, err := a.q.ListEntriesBetween(ctx, store.ListEntriesBetweenParams{FromDate: earliest.First().Time(), ToDate: latest.Last().Time()})
	if err != nil {
		return nil, err
	}
	bc.rows = rows
	bc.entries = make([]budget.Entry, len(rows))
	for i, e := range rows {
		bc.entries[i] = budget.Entry{
			Date: calendar.DateOf(e.Date), Amount: e.Amount, Currency: money.Currency(e.Currency),
			FxRate: e.FxRate, CategoryID: e.CategoryID.String(), Kind: budget.Kind(e.Kind),
		}
	}
	bc.average = budget.AverageMonthlyExpenses(bc.entries, bc.current, window)

	// El saldo del colchón en pesos se valúa al MEP de hoy (si no hay, al del día de la carga).
	balanceUSD := decimal.Zero
	if lastBalance != nil {
		rate := lastBalance.FxRate
		if bc.mep != nil {
			rate = *bc.mep
		}
		balanceUSD = money.ToUSD(lastBalance.Amount, money.Currency(lastBalance.Currency), rate)
	}
	bc.emergency = emergency.Compute(balanceUSD, bc.average.AvgUSD, int(bc.fund.TargetMonths))
	return bc, nil
}

func minMonth(ms ...calendar.Month) calendar.Month {
	out := ms[0]
	for _, m := range ms[1:] {
		if m.Compare(out) < 0 {
			out = m
		}
	}
	return out
}

func (bc *budgetContext) emergencyState() budget.EmergencyState {
	return budget.EmergencyState{Complete: bc.emergency.Complete, Prioritize: bc.fund.Prioritize, PriorityPct: bc.fund.PriorityPct}
}

// budgetResult es el presupuesto calculado más lo que usan otros módulos.
type budgetResult struct {
	DTO BudgetDTO
	Ctx *budgetContext
	// MonthlyEmergencyUSD es el aporte mensual al colchón según el reparto: el del mes mostrado o,
	// si todavía no hay ingresos, el del mes anterior.
	MonthlyEmergencyUSD decimal.Decimal
}

func (a *API) computeBudget(ctx context.Context, month *calendar.Month) (*budgetResult, error) {
	var (
		bc         *budgetContext
		categories []CategoryDTO
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { bc, err = a.loadBudgetContext(gctx, month); return })
	g.Go(func() (err error) { categories, err = a.categories(gctx); return })
	if err := g.Wait(); err != nil {
		return nil, err
	}

	summary := budget.Summarize(bc.entries, bc.target)
	split := budget.SplitIncome(summary.Income, bc.rule, bc.emergencyState())

	dto := BudgetDTO{
		Month: bc.target, CurrentMonth: bc.current, MEP: serPtr(bc.mep, 2),
		Summary: summaryDTO{
			Income: m2(summary.Income), Expense: m2(summary.Expense), Savings: m2(summary.Savings),
			SavingsRate:       ser(summary.SavingsRate, 2),
			ExpenseByCategory: make([]categoryTotalDTO, len(summary.ExpenseByCategory)),
		},
		Split: splitDTO{
			Spend: m2(split.Spend), Invest: m2(split.Invest), Emergency: m2(split.Emergency),
			Effective: toRuleDTO(split.Effective), Prioritized: split.Prioritized,
		},
		Rule: toRuleDTO(bc.rule),
		Average: averageDTO{
			AvgUSD: ser(bc.average.AvgUSD, 2), AvgARS: ser(bc.average.AvgARS, 2),
			Months: bc.average.Months, Window: bc.average.Window,
		},
		Entries:    []EntryDTO{},
		Categories: categories,
	}
	for i, c := range summary.ExpenseByCategory {
		dto.Summary.ExpenseByCategory[i] = categoryTotalDTO{CategoryID: c.CategoryID, ARS: ser(c.ARS, 2), USD: ser(c.USD, 2), Pct: ser(c.Pct, 2)}
	}
	for _, s := range budget.MonthlySeries(bc.entries, bc.target, 6) {
		dto.Series = append(dto.Series, seriesDTO{Month: s.Month, Income: m2(s.Income), Expense: m2(s.Expense), Savings: m2(s.Savings)})
	}
	for _, e := range bc.rows {
		if !bc.target.Contains(calendar.DateOf(e.Date)) {
			continue
		}
		cur := money.Currency(e.Currency)
		dto.Entries = append(dto.Entries, EntryDTO{
			ID: e.ID.String(), Date: calendar.DateOf(e.Date), Amount: ser(e.Amount, 2), Currency: string(e.Currency),
			FxRate: ser(e.FxRate, 6), AmountUSD: ser(money.ToUSD(e.Amount, cur, e.FxRate), 2),
			AmountARS: ser(money.ToARS(e.Amount, cur, e.FxRate), 2), CategoryID: e.CategoryID.String(),
			Kind: string(e.Kind), Note: e.Note,
		})
	}

	base := summary.Income
	if !base.USD.IsPositive() {
		base = budget.Summarize(bc.entries, bc.target.Add(-1)).Income
	}
	monthly := budget.SplitIncome(base, bc.rule, bc.emergencyState()).Emergency.USD
	return &budgetResult{DTO: dto, Ctx: bc, MonthlyEmergencyUSD: monthly}, nil
}

func (a *API) getBudget(w http.ResponseWriter, r *http.Request) error {
	var month *calendar.Month
	if raw := r.URL.Query().Get("month"); raw != "" {
		m, err := calendar.ParseMonth(raw)
		if err != nil {
			return httpx.BadRequest("Mes inválido (formato AAAA-MM).")
		}
		month = &m
	}
	res, err := a.computeBudget(r.Context(), month)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, res.DTO)
}

// ───────────────────────── Categorías ─────────────────────────

var defaultCategories = []store.InsertDefaultCategoryParams{
	{Name: "Sueldo", Kind: "INCOME", Color: "#4f46e5"},
	{Name: "Freelance", Kind: "INCOME", Color: "#2a78d6"},
	{Name: "Otros ingresos", Kind: "INCOME", Color: "#1baf7a"},
	{Name: "Vivienda", Kind: "EXPENSE", Color: "#4f46e5"},
	{Name: "Supermercado", Kind: "EXPENSE", Color: "#eb6834"},
	{Name: "Servicios", Kind: "EXPENSE", Color: "#1baf7a"},
	{Name: "Transporte", Kind: "EXPENSE", Color: "#eda100"},
	{Name: "Salidas", Kind: "EXPENSE", Color: "#e87ba4"},
	{Name: "Salud", Kind: "EXPENSE", Color: "#2a78d6"},
	{Name: "Suscripciones", Kind: "EXPENSE", Color: "#7b7bf0"},
	{Name: "Otros gastos", Kind: "EXPENSE", Color: "#8a8aa8"},
}

// categories lista las categorías; la primera vez crea las de defecto (editables después).
func (a *API) categories(ctx context.Context) ([]CategoryDTO, error) {
	rows, err := a.q.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		err := a.inTx(ctx, func(q *store.Queries) error {
			for i, c := range defaultCategories {
				c.SortOrder = int32(i)
				if err := q.InsertDefaultCategory(ctx, c); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if rows, err = a.q.ListCategories(ctx); err != nil {
			return nil, err
		}
	}
	out := make([]CategoryDTO, len(rows))
	for i, c := range rows {
		out[i] = CategoryDTO{
			ID: c.ID.String(), Name: c.Name, Kind: string(c.Kind), Color: c.Color,
			Archived: c.ArchivedAt != nil, EntriesCount: int(c.Entries),
		}
	}
	return out, nil
}

func (a *API) listCategories(w http.ResponseWriter, r *http.Request) error {
	cats, err := a.categories(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, cats)
}

type categoryInput struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Color string `json:"color"`
}

func (in categoryInput) validate() (store.CreateCategoryParams, error) {
	v := newValidator()
	p := store.CreateCategoryParams{
		Name:  v.text("name", in.Name, 40, "Ingresá un nombre"),
		Kind:  oneOf(v, "kind", store.CategoryKind(in.Kind), "Elegí ingreso o gasto", store.CategoryKind(budget.Income), store.CategoryKind(budget.Expense)),
		Color: in.Color,
	}
	v.check(colorRe.MatchString(in.Color), "color", "Color inválido")
	return p, v.err()
}

func duplicateCategory(err error, name string) error {
	if pgCode(err) == pgUniqueViolation {
		return httpx.Conflict(fmt.Sprintf("Ya existe la categoría %q.", name))
	}
	return err
}

func (a *API) createCategory(w http.ResponseWriter, r *http.Request) error {
	var in categoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	id, err := a.q.CreateCategory(r.Context(), p)
	if err != nil {
		return duplicateCategory(err, p.Name)
	}
	return created(w, id)
}

func (a *API) updateCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "La categoría no existe.")
	if err != nil {
		return err
	}
	var in categoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	prev, err := a.q.GetCategory(r.Context(), id)
	if isNotFound(err) {
		return httpx.NotFound("La categoría no existe.")
	}
	if err != nil {
		return err
	}
	// Cambiar el tipo reclasificaría los movimientos ya cargados (un gasto pasaría a ser ingreso).
	if prev.Kind != p.Kind && prev.Entries > 0 {
		return httpx.BadRequest("No se puede cambiar el tipo de una categoría con movimientos.")
	}
	if _, err := a.q.UpdateCategory(r.Context(), store.UpdateCategoryParams{ID: id, Name: p.Name, Kind: p.Kind, Color: p.Color}); err != nil {
		return duplicateCategory(err, p.Name)
	}
	return httpx.NoContent(w)
}

func (a *API) archiveCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "La categoría no existe.")
	if err != nil {
		return err
	}
	var in archiveInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	n, err := a.q.SetCategoryArchived(r.Context(), store.SetCategoryArchivedParams{ID: id, Archived: in.Archived})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("La categoría no existe.")
	}
	return httpx.NoContent(w)
}

func (a *API) deleteCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "La categoría no existe.")
	if err != nil {
		return err
	}
	n, err := a.q.DeleteCategory(r.Context(), id)
	if pgCode(err) == pgForeignKeyViolation {
		return httpx.Conflict("La categoría tiene movimientos: archivala en lugar de borrarla.")
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("La categoría no existe.")
	}
	return httpx.NoContent(w)
}

// ───────────────────────── Movimientos ─────────────────────────

type entryInput struct {
	Date       string  `json:"date"`
	Amount     string  `json:"amount"`
	Currency   string  `json:"currency"`
	CategoryID string  `json:"categoryId"`
	Note       *string `json:"note"`
	// FxRate vacío: el servidor usa el MEP de esa fecha.
	FxRate string `json:"fxRate"`
}

type entryData struct {
	date     calendar.Date
	amount   decimal.Decimal
	currency store.Currency
	category uuid.UUID
	note     *string
	fxRate   decimal.NullDecimal
}

func (in entryInput) validate() (entryData, error) {
	v := newValidator()
	d := entryData{
		date:     v.date("date", in.Date),
		amount:   v.decimal("amount", in.Amount, num{label: "el monto", sign: positive, maxDecimals: 2}),
		currency: oneOf(v, "currency", store.Currency(in.Currency), "Elegí la moneda", store.Currency(money.ARS), store.Currency(money.USD)),
		category: v.id("categoryId", in.CategoryID, "Elegí una categoría"),
		note:     v.optionalText("note", in.Note, 300),
		fxRate:   v.optionalDecimal("fxRate", in.FxRate, num{label: "el tipo de cambio", sign: positive, maxDecimals: 6}),
	}
	return d, v.err()
}

func (a *API) assertCategory(ctx context.Context, id uuid.UUID) error {
	c, err := a.q.GetCategory(ctx, id)
	if isNotFound(err) {
		return httpx.NotFound("La categoría no existe.")
	}
	if err != nil {
		return err
	}
	if c.ArchivedAt != nil {
		return httpx.BadRequest("La categoría está archivada.")
	}
	return nil
}

func (a *API) createEntry(w http.ResponseWriter, r *http.Request) error {
	var in entryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := in.validate()
	if err != nil {
		return err
	}
	if err := a.assertCategory(r.Context(), d.category); err != nil {
		return err
	}
	fx, err := a.resolveFx(r.Context(), store.FxType(market.MEP), d.date, d.fxRate)
	if err != nil {
		return err
	}
	id, err := a.q.CreateEntry(r.Context(), store.CreateEntryParams{
		Date: d.date.Time(), Amount: d.amount, Currency: d.currency, FxRate: fx, CategoryID: d.category, Note: d.note,
	})
	if err != nil {
		return err
	}
	return created(w, id)
}

func (a *API) updateEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El movimiento no existe.")
	if err != nil {
		return err
	}
	var in entryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := in.validate()
	if err != nil {
		return err
	}
	prev, err := a.q.GetEntry(r.Context(), id)
	if isNotFound(err) {
		return httpx.NotFound("El movimiento no existe.")
	}
	if err != nil {
		return err
	}
	if prev.CategoryID != d.category {
		if err := a.assertCategory(r.Context(), d.category); err != nil {
			return err
		}
	}
	fx, err := a.resolveFx(r.Context(), store.FxType(market.MEP), d.date, d.fxRate)
	if err != nil {
		return err
	}
	_, err = a.q.UpdateEntry(r.Context(), store.UpdateEntryParams{
		ID: id, Date: d.date.Time(), Amount: d.amount, Currency: d.currency, FxRate: fx, CategoryID: d.category, Note: d.note,
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (a *API) deleteEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El movimiento ya no existe.")
	if err != nil {
		return err
	}
	n, err := a.q.DeleteEntry(r.Context(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("El movimiento ya no existe.")
	}
	return httpx.NoContent(w)
}

// ───────────────────────── Regla de reparto ─────────────────────────

type ruleInput struct {
	SpendPct     string `json:"spendPct"`
	InvestPct    string `json:"investPct"`
	EmergencyPct string `json:"emergencyPct"`
}

func (in ruleInput) validate() (store.UpdateAllocationRuleParams, error) {
	v := newValidator()
	pct := func(field, raw, label string) decimal.Decimal {
		d := v.decimal(field, raw, num{label: label, sign: nonNegative, maxDecimals: 2})
		v.check(d.LessThanOrEqual(money.Hundred), field, "Máximo 100%")
		return d
	}
	p := store.UpdateAllocationRuleParams{
		SpendPct:     pct("spendPct", in.SpendPct, "gastos"),
		InvestPct:    pct("investPct", in.InvestPct, "inversiones"),
		EmergencyPct: pct("emergencyPct", in.EmergencyPct, "colchón"),
	}
	if v.ok() {
		// Exacto: la base tiene un CHECK que exige que sumen 100.
		v.check(money.Sum(p.SpendPct, p.InvestPct, p.EmergencyPct).Equal(money.Hundred), "spendPct", "Las tres partes tienen que sumar 100%")
	}
	return p, v.err()
}

func (a *API) saveRule(w http.ResponseWriter, r *http.Request) error {
	var in ruleInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	if err := a.q.UpdateAllocationRule(r.Context(), p); err != nil {
		return err
	}
	return httpx.NoContent(w)
}
