// Command api levanta la API HTTP de finance-tracker.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/api"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/assistant"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/config"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/cron"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/database"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/ratelimit"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/server"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("la API terminó con error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// En local las variables salen de .env; en producción las pone la plataforma y esto no hace nada.
	_ = godotenv.Load()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)

	// ctx se cancela con Ctrl+C o con el SIGTERM que manda la plataforma al redeployar.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	authMw, err := newAuth(ctx, cfg)
	if err != nil {
		return err
	}

	queries := store.New(pool)
	limiter := ratelimit.New(ratelimit.NewPostgresStore(queries))
	app := newApp(cfg, pool, queries, limiter)

	handler := server.New(server.Deps{
		Config:   cfg,
		Logger:   logger,
		DB:       pool,
		Auth:     authMw,
		Limiter:  limiter,
		Rules:    server.RulesFrom(cfg.Limits),
		Features: []server.Feature{app},
		Cron:     cron.Handler(cfg.CronSecret, cron.NewDaily(cron.NewPostgresStore(queries), app, cfg.Market.ProviderCallRetention)),
	})

	srv := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// El asistente con IA puede tardar varios segundos en responder.
		WriteTimeout:   90 * time.Second,
		IdleTimeout:    2 * time.Minute,
		MaxHeaderBytes: 16 << 10,
		BaseContext:    func(net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("API escuchando", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("servidor HTTP: %w", err)
	case <-ctx.Done():
	}

	// Apagado ordenado: deja terminar las requests en curso antes de cerrar la base.
	logger.Info("apagando la API")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagado: %w", err)
	}
	return nil
}

// newApp arma los servicios de mercado, el asistente y los endpoints de la app.
func newApp(cfg *config.Config, pool *pgxpool.Pool, queries *store.Queries, limiter *ratelimit.Limiter) *api.API {
	m := cfg.Market
	marketStore := market.NewPostgresStore(pool)

	providers := &market.Providers{
		Client: market.NewClient(limiter, marketStore, market.RetryPolicy{
			MaxRetries: m.HTTPMaxRetries, BaseDelay: m.HTTPBaseDelay, MaxDelay: m.HTTPMaxDelay, Timeout: m.HTTPTimeout,
		}),
		FinnhubKey: m.FinnhubAPIKey, CoinGeckoKey: m.CoinGeckoAPIKey,
		DolarAPIPerMinute: m.DolarAPIPerMinute, ArgDatosPerMinute: m.ArgDatosPerMinute,
		Data912PerMinute: m.Data912PerMinute, FinnhubPerMinute: m.FinnhubPerMinute, CoinGeckoPerMin: m.CoinGeckoPerMin,
	}
	providers.DefaultURLs()

	fx := market.NewFxService(providers, marketStore, marketStore, m.DolarAPITTL)
	quotes := market.NewQuoteService(providers, marketStore, marketStore, fx, market.TTLs{
		Data912Open: m.Data912TTLOpen, Data912Closed: m.Data912TTLClosed,
		FinnhubOpen: m.FinnhubTTLOpen, FinnhubClosed: m.FinnhubTTLClosed,
		CoinGecko: m.CoinGeckoTTL,
	})

	var ai *assistant.Gemini
	if cfg.AI.GeminiAPIKey != "" {
		ai = assistant.NewGemini(cfg.AI.GeminiAPIKey, cfg.AI.Model, cfg.AI.WebSearch, marketStore)
	} else {
		slog.Info("asistente deshabilitado: falta GEMINI_API_KEY")
	}

	return api.New(api.Deps{
		Pool: pool, FX: fx, Quotes: quotes,
		Docs:    market.NewDocsService(providers, marketStore, m.FinnhubDocsTTL),
		Limiter: limiter, AI: ai,
		AIRules: []ratelimit.Rule{
			{Name: "app:ai:min", Limit: cfg.Limits.AIPerMinute, Window: time.Minute, Message: "Muchas consultas seguidas al asistente. Esperá un minuto."},
			{Name: "app:ai:day", Limit: cfg.Limits.AIPerDay, Window: 24 * time.Hour, Message: "Llegaste al tope diario de consultas al asistente."},
		},
	})
}

func newAuth(ctx context.Context, cfg *config.Config) (httpx.Middleware, error) {
	if cfg.DevAuthBypass {
		slog.Warn("DEV_AUTH_BYPASS activo: todas las requests entran como " + cfg.AllowedEmail)
		return auth.DevBypass(cfg.AllowedEmail), nil
	}
	v, err := auth.NewSupabaseVerifier(ctx, auth.Options{
		SupabaseURL:  cfg.SupabaseURL,
		AllowedEmail: cfg.AllowedEmail,
		HS256Secret:  cfg.SupabaseJWTSecret,
	})
	if err != nil {
		return nil, err
	}
	return auth.Require(v), nil
}

func newLogger(cfg *config.Config) *slog.Logger {
	if cfg.IsProduction() {
		// JSON en producción: la plataforma de logs lo indexa por campo.
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
