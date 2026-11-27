// Package api implementa los endpoints de la app: traduce HTTP ↔ dominio, valida la entrada, usa
// las consultas de sqlc y arma las respuestas (DTOs) que consume la SPA.
//
// La lógica de negocio vive en los paquetes de dominio (investments, budget, emergency,
// projection), que son puros; acá solo se orquesta.
package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/assistant"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/ratelimit"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// API agrupa las dependencias de los handlers.
type API struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	fx      *market.FxService
	quotes  *market.QuoteService
	docs    *market.DocsService
	limiter *ratelimit.Limiter
	ai      *assistant.Gemini // nil si no hay GEMINI_API_KEY
	aiRules []ratelimit.Rule
	now     func() time.Time
}

// Deps son las dependencias para crear la API.
type Deps struct {
	Pool    *pgxpool.Pool
	FX      *market.FxService
	Quotes  *market.QuoteService
	Docs    *market.DocsService
	Limiter *ratelimit.Limiter
	AI      *assistant.Gemini
	AIRules []ratelimit.Rule
}

// New crea la API.
func New(d Deps) *API {
	return &API{
		pool: d.Pool, q: store.New(d.Pool),
		fx: d.FX, quotes: d.Quotes, docs: d.Docs,
		limiter: d.Limiter, ai: d.AI, aiRules: d.AIRules,
		now: time.Now,
	}
}

// Routes registra todos los endpoints protegidos (van bajo /v1, detrás de auth y rate limit).
func (a *API) Routes(mux *http.ServeMux) {
	h := func(pattern string, fn httpx.HandlerFunc) { mux.Handle(pattern, fn) }

	h("GET /v1/home", a.getHome)
	h("GET /v1/fx", a.getFx)

	// Inversiones
	h("GET /v1/portfolio", a.getPortfolio)
	h("GET /v1/assets", a.listAssets)
	h("POST /v1/assets", a.createAsset)
	h("PUT /v1/assets/{id}", a.updateAsset)
	h("PATCH /v1/assets/{id}/archive", a.archiveAsset)
	h("DELETE /v1/assets/{id}", a.deleteAsset)
	h("POST /v1/assets/{id}/ratio-changes", a.addRatioChange)
	h("DELETE /v1/ratio-changes/{id}", a.deleteRatioChange)
	h("GET /v1/operations", a.listOperations)
	h("POST /v1/operations", a.createOperation)
	h("PUT /v1/operations/{id}", a.updateOperation)
	h("DELETE /v1/operations/{id}", a.deleteOperation)
	h("GET /v1/brokers", a.listBrokers)
	h("PUT /v1/targets", a.saveTargets)

	// Presupuesto
	h("GET /v1/budget", a.getBudget)
	h("POST /v1/budget/entries", a.createEntry)
	h("PUT /v1/budget/entries/{id}", a.updateEntry)
	h("DELETE /v1/budget/entries/{id}", a.deleteEntry)
	h("GET /v1/budget/categories", a.listCategories)
	h("POST /v1/budget/categories", a.createCategory)
	h("PUT /v1/budget/categories/{id}", a.updateCategory)
	h("PATCH /v1/budget/categories/{id}/archive", a.archiveCategory)
	h("DELETE /v1/budget/categories/{id}", a.deleteCategory)
	h("PUT /v1/budget/rule", a.saveRule)

	// Colchón
	h("GET /v1/emergency", a.getEmergency)
	h("PUT /v1/emergency/settings", a.saveEmergencySettings)
	h("POST /v1/emergency/balances", a.addBalance)
	h("DELETE /v1/emergency/balances/{id}", a.deleteBalance)

	// Proyecciones
	h("GET /v1/projections", a.getProjections)
	h("POST /v1/projections/simulate", a.simulate)
	h("POST /v1/projections/scenarios", a.createScenario)
	h("PUT /v1/projections/scenarios/{id}", a.updateScenario)
	h("DELETE /v1/projections/scenarios/{id}", a.deleteScenario)

	// Ajustes
	h("GET /v1/settings", a.getSettings)
	h("PATCH /v1/settings", a.patchSettings)

	// Asistente
	h("GET /v1/assistant/context", a.getAssistantContext)
	h("POST /v1/assistant/chat", a.chat)
}

// today es el día actual en Argentina.
func (a *API) today() calendar.Date { return calendar.TodayAt(a.now()) }

// inTx corre fn en una transacción: si devuelve error (o hay panic) se revierte todo.
func (a *API) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error { return fn(a.q.WithTx(tx)) })
}

// pathID lee el {id} de la ruta. Un ID mal formado se responde como "no existe".
func pathID(r *http.Request, notFound string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, httpx.NotFound(notFound)
	}
	return id, nil
}

// Códigos de error de Postgres que se traducen a mensajes para el usuario.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func isNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// idResponse es la respuesta de las altas.
type idResponse struct {
	ID string `json:"id"`
}

func created(w http.ResponseWriter, id uuid.UUID) error {
	return httpx.JSON(w, http.StatusCreated, idResponse{ID: id.String()})
}

// ser serializa un decimal con dp decimales (redondeo bancario, como al mostrarlo). Los montos
// viajan como string para que el frontend no los pase por float sin querer.
func ser(d decimal.Decimal, dp int32) string { return d.RoundBank(dp).String() }

func serNull(d decimal.NullDecimal, dp int32) *string {
	if !d.Valid {
		return nil
	}
	s := ser(d.Decimal, dp)
	return &s
}

func serPtr(d *decimal.Decimal, dp int32) *string {
	if d == nil {
		return nil
	}
	s := ser(*d, dp)
	return &s
}
