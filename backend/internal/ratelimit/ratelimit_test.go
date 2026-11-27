package ratelimit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/auth"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
)

// memStore es un Store en memoria con ventanas alineadas, igual que la consulta SQL.
type memStore struct {
	mu     sync.Mutex
	now    func() time.Time
	counts map[string]int
	err    error
}

func newMemStore(now func() time.Time) *memStore {
	return &memStore{now: now, counts: map[string]int{}}
}

func (m *memStore) Hit(_ context.Context, key string, window time.Duration) (int, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return 0, time.Time{}, m.err
	}
	start := m.now().Truncate(window)
	k := key + "@" + start.String()
	m.counts[k]++
	return m.counts[k], start, nil
}

func TestAllow(t *testing.T) {
	now := time.Date(2026, 11, 26, 10, 0, 45, 0, time.UTC)
	clock := func() time.Time { return now }
	l := New(newMemStore(clock))
	l.now = clock
	rule := Rule{Name: "test", Limit: 2, Window: time.Minute, Message: "Esperá."}

	for i := range 2 {
		if err := l.Allow(context.Background(), "u1", rule); err != nil {
			t.Fatalf("hit %d debería pasar: %v", i+1, err)
		}
	}

	err := l.Allow(context.Background(), "u1", rule)
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusTooManyRequests {
		t.Fatalf("el tercer hit debería dar 429, dio %v", err)
	}
	if he.RetryAfter != 15*time.Second {
		t.Errorf("RetryAfter = %v, se esperaban 15s hasta el fin de la ventana", he.RetryAfter)
	}

	if err := l.Allow(context.Background(), "u2", rule); err != nil {
		t.Errorf("otro usuario tiene su propio contador: %v", err)
	}

	now = now.Add(time.Minute)
	if err := l.Allow(context.Background(), "u1", rule); err != nil {
		t.Errorf("en la ventana siguiente debería volver a pasar: %v", err)
	}
}

func TestAllowStoreError(t *testing.T) {
	s := newMemStore(time.Now)
	s.err = errors.New("conexión rechazada")
	err := New(s).Allow(context.Background(), "u1", Rule{Name: "x", Limit: 1, Window: time.Minute})
	var he *httpx.Error
	if err == nil || errors.As(err, &he) {
		t.Fatalf("un error de la base debería propagarse como error interno, no como %v", err)
	}
}

func TestPerUserMiddleware(t *testing.T) {
	l := New(newMemStore(time.Now))
	reads := Rule{Name: "read", Limit: 1, Window: time.Hour, Message: "Muchas lecturas."}
	writes := Rule{Name: "write", Limit: 1, Window: time.Hour, Message: "Muchas escrituras."}

	h := httpx.Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }),
		auth.DevBypass("yo@example.com"),
		l.PerUser(reads, writes),
	)
	do := func(method string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/", nil))
		return rec.Code
	}

	if do(http.MethodGet) != 200 || do(http.MethodGet) != 429 {
		t.Error("la segunda lectura debería superar el límite")
	}
	if do(http.MethodPost) != 200 {
		t.Error("las escrituras tienen su propio contador")
	}
	if do(http.MethodDelete) != 429 {
		t.Error("DELETE cuenta como escritura")
	}
}
