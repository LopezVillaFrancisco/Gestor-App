// Package server arma el router HTTP: rutas públicas, rutas protegidas y la cadena de middlewares.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/config"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/ratelimit"
)

// Pinger es lo que necesita /readyz para saber si la base responde.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps son las dependencias del servidor. Se inyectan para poder reemplazarlas en tests.
type Deps struct {
	Config   *config.Config
	Logger   *slog.Logger
	DB       Pinger
	Auth     httpx.Middleware
	Limiter  *ratelimit.Limiter
	Rules    Rules
	Features []Feature
	// Cron es el handler del job diario (opcional). Va fuera de /v1: se autentica con CRON_SECRET.
	Cron http.Handler
}

// Rules son las reglas de rate limit por usuario.
type Rules struct {
	Reads  ratelimit.Rule
	Writes ratelimit.Rule
}

// RulesFrom arma las reglas a partir de la configuración.
func RulesFrom(l config.Limits) Rules {
	return Rules{
		Reads:  ratelimit.Rule{Name: "app:read", Limit: l.ReadsPerMinute, Window: time.Minute, Message: "Demasiadas consultas seguidas. Esperá un minuto."},
		Writes: ratelimit.Rule{Name: "app:write", Limit: l.WritesPerMinute, Window: time.Minute, Message: "Demasiadas modificaciones seguidas. Esperá un minuto."},
	}
}

// Feature es un módulo de la app (inversiones, presupuesto, ...) que registra sus rutas protegidas.
type Feature interface {
	Routes(mux *http.ServeMux)
}

// New devuelve el handler raíz de la API.
func New(d Deps) http.Handler {
	// Rutas protegidas: todo lo que está bajo /v1/ exige usuario y pasa por el rate limit.
	api := http.NewServeMux()
	api.Handle("GET /v1/me", httpx.HandlerFunc(me))
	for _, f := range d.Features {
		f.Routes(api)
	}
	api.Handle("/", httpx.HandlerFunc(notFound))

	root := http.NewServeMux()
	root.Handle("GET /healthz", httpx.HandlerFunc(healthz))
	root.Handle("GET /readyz", httpx.HandlerFunc(readyz(d.DB)))
	if d.Cron != nil {
		root.Handle("POST /cron/daily", d.Cron)
	}
	root.Handle("/v1/", httpx.Chain(api, d.Auth, d.Limiter.PerUser(d.Rules.Reads, d.Rules.Writes)))
	root.Handle("/", httpx.HandlerFunc(notFound))

	// El orden importa: CORS va afuera de todo para que el preflight no pida token.
	return httpx.Chain(root,
		httpx.WithRequestID,
		httpx.Logger(d.Logger),
		httpx.Recover,
		httpx.SecurityHeaders,
		httpx.CORS(d.Config.CORSOrigins),
	)
}

// healthz responde si el proceso está vivo (no toca la base: la plataforma lo usa para reiniciar).
func healthz(w http.ResponseWriter, _ *http.Request) error {
	return httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz responde si la API puede atender (la base responde).
func readyz(db Pinger) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			return httpx.Unavailable("La base de datos no responde.", err)
		}
		return httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

type meResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// me devuelve el usuario autenticado: la SPA lo usa para confirmar que la sesión es válida.
func me(w http.ResponseWriter, r *http.Request) error {
	u := auth.MustUser(r.Context())
	return httpx.JSON(w, http.StatusOK, meResponse{ID: u.ID, Email: u.Email})
}

func notFound(_ http.ResponseWriter, _ *http.Request) error {
	return httpx.NotFound("Ruta inexistente.")
}
