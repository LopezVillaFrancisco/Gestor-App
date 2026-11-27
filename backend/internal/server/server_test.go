package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/config"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/ratelimit"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

// fakeVerifier acepta un único token fijo.
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, token string) (auth.User, error) {
	if token == "ok" {
		return auth.User{ID: "u1", Email: "yo@example.com"}, nil
	}
	return auth.User{}, auth.ErrInvalidToken
}

type noLimit struct{}

func (noLimit) Hit(context.Context, string, time.Duration) (int, time.Time, error) {
	return 1, time.Now(), nil
}

func newTestServer(t *testing.T, db Pinger) http.Handler {
	t.Helper()
	cfg := &config.Config{CORSOrigins: []string{"https://app.example"}, Limits: config.Limits{ReadsPerMinute: 10, WritesPerMinute: 10}}
	return New(Deps{
		Config:  cfg,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:      db,
		Auth:    auth.Require(fakeVerifier{}),
		Limiter: ratelimit.New(noLimit{}),
		Rules:   RulesFrom(cfg.Limits),
	})
}

func do(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestRoutes(t *testing.T) {
	h := newTestServer(t, fakeDB{})
	tests := []struct {
		name       string
		method     string
		path       string
		headers    map[string]string
		wantStatus int
	}{
		{"healthz público", "GET", "/healthz", nil, 200},
		{"readyz público", "GET", "/readyz", nil, 200},
		{"me sin token", "GET", "/v1/me", nil, 401},
		{"me con token", "GET", "/v1/me", map[string]string{"Authorization": "Bearer ok"}, 200},
		{"ruta protegida inexistente pide auth", "GET", "/v1/nada", nil, 401},
		{"ruta protegida inexistente", "GET", "/v1/nada", map[string]string{"Authorization": "Bearer ok"}, 404},
		{"ruta pública inexistente", "GET", "/nada", nil, 404},
		{"preflight no pide token", "OPTIONS", "/v1/me", map[string]string{"Origin": "https://app.example", "Access-Control-Request-Method": "GET"}, 204},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, tt.method, tt.path, tt.headers)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, se esperaba %d: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if rec.Header().Get("X-Request-ID") == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("faltan headers comunes: %v", rec.Header())
			}
		})
	}
}

func TestMeResponse(t *testing.T) {
	rec := do(newTestServer(t, fakeDB{}), "GET", "/v1/me", map[string]string{"Authorization": "Bearer ok"})
	var got meResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "u1" || got.Email != "yo@example.com" {
		t.Errorf("me = %+v", got)
	}
}

func TestReadyzWhenDatabaseIsDown(t *testing.T) {
	rec := do(newTestServer(t, fakeDB{err: errors.New("timeout")}), "GET", "/readyz", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
}
