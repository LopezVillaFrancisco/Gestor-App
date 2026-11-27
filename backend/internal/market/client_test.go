package market

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeQuota da cupo hasta limit llamadas en total.
type fakeQuota struct {
	mu    sync.Mutex
	used  map[string]int
	limit int
}

func (q *fakeQuota) Try(_ context.Context, key string, limit int, _ time.Duration) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.used == nil {
		q.used = map[string]int{}
	}
	q.used[key]++
	max := limit
	if q.limit > 0 {
		max = q.limit
	}
	return q.used[key] <= max, nil
}

type fakeLog struct {
	mu    sync.Mutex
	calls []Call
}

func (l *fakeLog) LogCall(_ context.Context, c Call) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, c)
	return nil
}

// testClient devuelve un cliente que no duerme entre reintentos y registra las esperas.
func testClient(q Quota) (*Client, *fakeLog, *[]time.Duration) {
	log := &fakeLog{}
	var waits []time.Duration
	c := &Client{
		HTTP:   &http.Client{},
		Quota:  q,
		Log:    log,
		Policy: RetryPolicy{MaxRetries: 3, BaseDelay: 100 * time.Millisecond, MaxDelay: time.Second, Timeout: time.Second},
		Sleep: func(_ context.Context, d time.Duration) error {
			waits = append(waits, d)
			return nil
		},
	}
	return c, log, &waits
}

// server responde con los status de la lista, en orden (el último se repite).
func server(t *testing.T, statuses []int, body string, headers map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(n.Add(1)) - 1
		status := statuses[min(i, len(statuses)-1)]
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

type payload struct {
	Price float64 `json:"price"`
}

func TestGetJSONSuccess(t *testing.T) {
	srv, _ := server(t, []int{200}, `{"price": 12.5}`, nil)
	c, log, _ := testClient(&fakeQuota{})

	var p payload
	err := c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL + "/quote?token=secreto"}, &p)
	if err != nil || p.Price != 12.5 {
		t.Fatalf("err=%v p=%+v", err, p)
	}
	if len(log.calls) != 1 || !log.calls[0].OK || log.calls[0].Endpoint != "/quote" {
		t.Errorf("registro = %+v (el endpoint no debe incluir la query)", log.calls)
	}
}

func TestGetJSONRetriesServerErrors(t *testing.T) {
	srv, n := server(t, []int{500, 503, 200}, `{"price": 1}`, nil)
	c, log, waits := testClient(&fakeQuota{})

	var p payload
	if err := c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL}, &p); err != nil {
		t.Fatalf("debería recuperarse al tercer intento: %v", err)
	}
	if n.Load() != 3 || len(*waits) != 2 || len(log.calls) != 3 {
		t.Errorf("intentos=%d esperas=%v registros=%d", n.Load(), *waits, len(log.calls))
	}
}

func TestGetJSONDoesNotRetryClientErrors(t *testing.T) {
	srv, n := server(t, []int{404}, `{}`, nil)
	c, _, _ := testClient(&fakeQuota{})

	err := c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL}, &payload{})
	if !IsStatus(err, 404) || n.Load() != 1 {
		t.Fatalf("un 404 no se reintenta: err=%v intentos=%d", err, n.Load())
	}
}

func TestGetJSONGivesUpAfterMaxRetries(t *testing.T) {
	srv, n := server(t, []int{502}, ``, nil)
	c, _, _ := testClient(&fakeQuota{})

	err := c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL}, &payload{})
	if !IsStatus(err, 502) || n.Load() != 4 { // 1 intento + 3 reintentos
		t.Fatalf("err=%v intentos=%d", err, n.Load())
	}
}

func TestGetJSONRespectsRetryAfter(t *testing.T) {
	srv, _ := server(t, []int{429, 200}, `{"price": 1}`, map[string]string{"Retry-After": "2"})
	c, _, waits := testClient(&fakeQuota{})

	_ = c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL}, &payload{})
	if len(*waits) != 1 || (*waits)[0] != time.Second {
		t.Errorf("esperas = %v: Retry-After de 2 s con tope de 1 s", *waits)
	}
}

func TestGetJSONParseErrorIsNotRetried(t *testing.T) {
	srv, n := server(t, []int{200}, `<html>mantenimiento</html>`, nil)
	c, _, _ := testClient(&fakeQuota{})

	err := c.GetJSON(context.Background(), Request{Provider: "p", PerMinute: 10, URL: srv.URL}, &payload{})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Reason != ReasonParse || n.Load() != 1 {
		t.Fatalf("err=%v intentos=%d", err, n.Load())
	}
}

func TestGetJSONWithoutQuotaDoesNotCall(t *testing.T) {
	srv, n := server(t, []int{200}, `{"price": 1}`, nil)
	c, _, _ := testClient(&fakeQuota{limit: 1})
	req := Request{Provider: "p", PerMinute: 10, URL: srv.URL}

	_ = c.GetJSON(context.Background(), req, &payload{})
	err := c.GetJSON(context.Background(), req, &payload{})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Reason != ReasonLocalLimit || n.Load() != 1 {
		t.Fatalf("sin cupo no se llama: err=%v llamadas=%d", err, n.Load())
	}
}

func TestBackoff(t *testing.T) {
	for attempt := range 6 {
		d := Backoff(attempt, 100*time.Millisecond, time.Second, -1)
		exp := min(time.Second, 100*time.Millisecond<<attempt)
		if d < exp*3/4 || d > exp*5/4 {
			t.Errorf("intento %d: %v fuera de %v ± 25 %%", attempt, d, exp)
		}
	}
	if d := Backoff(0, 100*time.Millisecond, time.Second, 0); d != 0 {
		t.Errorf("Retry-After 0 = %v", d)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	tests := map[string]time.Duration{
		"":                              -1,
		"basura":                        -1,
		"5":                             5 * time.Second,
		"Fri, 27 Nov 2026 12:00:30 GMT": 30 * time.Second,
		"Fri, 27 Nov 2026 11:00:00 GMT": 0, // fecha pasada
	}
	for h, want := range tests {
		if got := parseRetryAfter(h, now); got != want {
			t.Errorf("%q = %v, se esperaba %v", h, got, want)
		}
	}
}
