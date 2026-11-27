package api

import (
	"net/http"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/emergency"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

type emergencySettingsDTO struct {
	TargetMonths int    `json:"targetMonths"`
	Location     string `json:"location"`
	Prioritize   bool   `json:"prioritize"`
	PriorityPct  string `json:"priorityPct"`
}

type emergencyStatusDTO struct {
	TargetUSD     string  `json:"targetUsd"`
	BalanceUSD    string  `json:"balanceUsd"`
	BalanceARS    *string `json:"balanceArs"`
	RemainingUSD  string  `json:"remainingUsd"`
	ProgressPct   string  `json:"progressPct"`
	MonthsCovered string  `json:"monthsCovered"`
	Complete      bool    `json:"complete"`
	HasBaseline   bool    `json:"hasBaseline"`
}

type balanceDTO struct {
	ID        string        `json:"id"`
	Date      calendar.Date `json:"date"`
	Amount    string        `json:"amount"`
	Currency  string        `json:"currency"`
	AmountUSD string        `json:"amountUsd"`
	Note      *string       `json:"note"`
}

// EmergencyDTO es el estado del colchón con su historial.
type EmergencyDTO struct {
	Settings             emergencySettingsDTO `json:"settings"`
	Status               emergencyStatusDTO   `json:"status"`
	AvgMonthlyExpenseUSD string               `json:"avgMonthlyExpenseUsd"`
	AvgMonths            []calendar.Month     `json:"avgMonths"`
	// MonthlyContributionUSD es el aporte mensual sugerido según la regla de reparto.
	MonthlyContributionUSD string       `json:"monthlyContributionUsd"`
	MonthsToComplete       *int         `json:"monthsToComplete"`
	MEP                    *string      `json:"mep"`
	History                []balanceDTO `json:"history"`
}

func (a *API) getEmergency(w http.ResponseWriter, r *http.Request) error {
	b, err := a.computeBudget(r.Context(), nil)
	if err != nil {
		return err
	}
	history, err := a.q.ListEmergencyBalances(r.Context())
	if err != nil {
		return err
	}
	bc, s := b.Ctx, b.Ctx.emergency

	dto := EmergencyDTO{
		Settings: emergencySettingsDTO{
			TargetMonths: int(bc.fund.TargetMonths), Location: bc.fund.Location,
			Prioritize: bc.fund.Prioritize, PriorityPct: ser(bc.fund.PriorityPct, 2),
		},
		Status: emergencyStatusDTO{
			TargetUSD: ser(s.TargetUSD, 2), BalanceUSD: ser(s.BalanceUSD, 2),
			RemainingUSD: ser(s.RemainingUSD, 2), ProgressPct: ser(s.ProgressPct, 2),
			MonthsCovered: ser(s.MonthsCovered, 2), Complete: s.Complete, HasBaseline: s.HasBaseline,
		},
		AvgMonthlyExpenseUSD:   ser(bc.average.AvgUSD, 2),
		AvgMonths:              bc.average.Months,
		MonthlyContributionUSD: ser(b.MonthlyEmergencyUSD, 2),
		MonthsToComplete:       emergency.MonthsToComplete(s.RemainingUSD, b.MonthlyEmergencyUSD),
		MEP:                    serPtr(bc.mep, 2),
		History:                make([]balanceDTO, len(history)),
	}
	if bc.mep != nil {
		v := ser(s.BalanceUSD.Mul(*bc.mep), 2)
		dto.Status.BalanceARS = &v
	}
	for i, h := range history {
		dto.History[i] = balanceDTO{
			ID: h.ID.String(), Date: calendar.DateOf(h.Date), Amount: ser(h.Amount, 2), Currency: string(h.Currency),
			AmountUSD: ser(money.ToUSD(h.Amount, money.Currency(h.Currency), h.FxRate), 2), Note: h.Note,
		}
	}
	return httpx.JSON(w, http.StatusOK, dto)
}

type emergencySettingsInput struct {
	TargetMonths int    `json:"targetMonths"`
	Location     string `json:"location"`
	Prioritize   bool   `json:"prioritize"`
	PriorityPct  string `json:"priorityPct"`
}

func (a *API) saveEmergencySettings(w http.ResponseWriter, r *http.Request) error {
	var in emergencySettingsInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	v := newValidator()
	v.check(in.TargetMonths >= 1, "targetMonths", "Mínimo 1 mes")
	v.check(in.TargetMonths <= 36, "targetMonths", "Máximo 36 meses")
	p := store.UpdateEmergencyFundParams{
		TargetMonths: int32(in.TargetMonths),
		Location:     v.text("location", in.Location, 80, "Contá dónde está el colchón"),
		Prioritize:   in.Prioritize,
		PriorityPct:  v.decimal("priorityPct", in.PriorityPct, num{label: "el porcentaje", sign: nonNegative, maxDecimals: 2}),
	}
	v.check(p.PriorityPct.LessThanOrEqual(money.Hundred), "priorityPct", "Máximo 100%")
	if err := v.err(); err != nil {
		return err
	}
	if err := a.q.UpdateEmergencyFund(r.Context(), p); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

type balanceInput struct {
	Date     string  `json:"date"`
	Amount   string  `json:"amount"`
	Currency string  `json:"currency"`
	Note     *string `json:"note"`
	FxRate   string  `json:"fxRate"`
}

func (a *API) addBalance(w http.ResponseWriter, r *http.Request) error {
	var in balanceInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	v := newValidator()
	date := v.date("date", in.Date)
	amount := v.decimal("amount", in.Amount, num{label: "el saldo", sign: nonNegative, maxDecimals: 2})
	currency := oneOf(v, "currency", store.Currency(in.Currency), "Elegí la moneda", store.Currency(money.ARS), store.Currency(money.USD))
	note := v.optionalText("note", in.Note, 200)
	given := v.optionalDecimal("fxRate", in.FxRate, num{label: "el tipo de cambio", sign: positive, maxDecimals: 6})
	if err := v.err(); err != nil {
		return err
	}
	fx, err := a.resolveFx(r.Context(), store.FxType(market.MEP), date, given)
	if err != nil {
		return err
	}
	id, err := a.q.CreateEmergencyBalance(r.Context(), store.CreateEmergencyBalanceParams{
		Date: date.Time(), Amount: amount, Currency: currency, FxRate: fx, Note: note,
	})
	if err != nil {
		return err
	}
	return created(w, id)
}

func (a *API) deleteBalance(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El registro ya no existe.")
	if err != nil {
		return err
	}
	n, err := a.q.DeleteEmergencyBalance(r.Context(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("El registro ya no existe.")
	}
	return httpx.NoContent(w)
}
