// Package ratelimit implementa límites de uso de ventana fija persistidos en Postgres.
//
// Se guardan en la base (y no en memoria) para que funcionen igual con varias instancias de la API
// o cuando la plataforma duerme y despierta el servicio.
package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// Store incrementa el contador de una clave en la ventana actual.
type Store interface {
	Hit(ctx context.Context, key string, window time.Duration) (count int, windowStart time.Time, err error)
}

// Rule es un límite: como mucho Limit hits por Window.
type Rule struct {
	Name    string
	Limit   int
	Window  time.Duration
	Message string
}

// Limiter aplica reglas sobre un Store.
type Limiter struct {
	store Store
	now   func() time.Time
}

// New crea un Limiter.
func New(s Store) *Limiter {
	return &Limiter{store: s, now: time.Now}
}

// Allow suma un hit para key. Si se pasó del límite devuelve un 429 con el tiempo hasta que se
// libere la ventana.
func (l *Limiter) Allow(ctx context.Context, key string, rule Rule) error {
	count, start, err := l.store.Hit(ctx, rule.Name+":"+key, rule.Window)
	if err != nil {
		return fmt.Errorf("ratelimit %s: %w", rule.Name, err)
	}
	if count <= rule.Limit {
		return nil
	}
	retry := start.Add(rule.Window).Sub(l.now())
	if retry < time.Second {
		retry = time.Second
	}
	return httpx.TooManyRequests(rule.Message, retry)
}

// Try suma un hit y dice si todavía hay cupo, sin convertirlo en error HTTP. Lo usan las llamadas
// a proveedores externos: sin cupo, no se llama y se sirve lo guardado.
func (l *Limiter) Try(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	count, _, err := l.store.Hit(ctx, key, window)
	if err != nil {
		return false, fmt.Errorf("ratelimit %s: %w", key, err)
	}
	return count <= limit, nil
}

// PerUser aplica una regla para lecturas y otra para escrituras, por usuario. Va después de
// auth.Require.
func (l *Limiter) PerUser(reads, writes Rule) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
			rule := reads
			if httpx.IsWrite(r.Method) {
				rule = writes
			}
			if err := l.Allow(r.Context(), auth.MustUser(r.Context()).ID, rule); err != nil {
				return err
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// PostgresStore implementa Store con la tabla finance.rate_limit_bucket.
type PostgresStore struct {
	q *store.Queries
}

// NewPostgresStore crea el store sobre las consultas generadas por sqlc.
func NewPostgresStore(q *store.Queries) *PostgresStore {
	return &PostgresStore{q: q}
}

func (s *PostgresStore) Hit(ctx context.Context, key string, window time.Duration) (int, time.Time, error) {
	row, err := s.q.HitRateLimit(ctx, store.HitRateLimitParams{
		Key:       key,
		WindowSec: int32(window / time.Second),
	})
	if err != nil {
		return 0, time.Time{}, err
	}
	return int(row.Count), row.WindowStart, nil
}
