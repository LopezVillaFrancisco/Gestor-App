package cron

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// memStore reproduce la regla de StartCronRun: se puede correr si nunca corrió hoy, si el intento
// anterior falló o si quedó colgado más de 10 minutos.
type memStore struct {
	mu        sync.Mutex
	runs      map[string]*run
	snapshots map[string]Snapshot
	purgeErr  error
	now       func() time.Time
}

type run struct {
	started  time.Time
	finished bool
	ok       *bool
	detail   json.RawMessage
}

func newMemStore(now func() time.Time) *memStore {
	return &memStore{runs: map[string]*run{}, snapshots: map[string]Snapshot{}, now: now}
}

func (m *memStore) StartRun(_ context.Context, job string, date calendar.Date) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := job + "@" + date.String()
	if r, ok := m.runs[key]; ok {
		succeeded := r.ok != nil && *r.ok
		hung := !r.finished && m.now().Sub(r.started) > 10*time.Minute
		if succeeded || (!r.finished && !hung) {
			return false, nil
		}
	}
	m.runs[key] = &run{started: m.now()}
	return true, nil
}

func (m *memStore) FinishRun(_ context.Context, job string, date calendar.Date, ok bool, detail json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.runs[job+"@"+date.String()]
	r.finished, r.ok, r.detail = true, &ok, detail
	return nil
}

func (m *memStore) SaveSnapshot(_ context.Context, date calendar.Date, s Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshots[date.String()] = s
	return nil
}

func (m *memStore) PurgeRateLimitBuckets(context.Context, time.Duration) (int64, error) {
	return 3, m.purgeErr
}

func (m *memStore) PurgeProviderCalls(context.Context, time.Time) (int64, error) {
	return 10, m.purgeErr
}

type fakeSnap struct {
	err   error
	calls int
}

func (f *fakeSnap) Snapshot(context.Context) (Snapshot, error) {
	f.calls++
	if f.err != nil {
		return Snapshot{}, f.err
	}
	return Snapshot{
		TotalUSD: decimal.NewFromInt(1500), InvestedUSD: decimal.NewFromInt(1200), MEP: decimal.NewFromInt(1200),
		Holdings: []SnapshotHolding{{AssetID: "spy", Symbol: "SPY", Quantity: decimal.NewFromInt(50), ValueUSD: decimal.NewFromInt(1500)}},
	}, nil
}

const secret = "un-secreto-de-cron-de-32-caracteres!!"

// 27/11/2026 a las 18:30 en Buenos Aires.
var at = time.Date(2026, 11, 27, 21, 30, 0, 0, time.UTC)

func setup() (*Daily, *memStore, *fakeSnap, *time.Time) {
	now := at
	clock := func() time.Time { return now }
	st := newMemStore(clock)
	snap := &fakeSnap{}
	d := NewDaily(st, snap, 30*24*time.Hour)
	d.now = clock
	return d, st, snap, &now
}

func post(h http.Handler, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/cron/daily", nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHandlerRequiresSecret(t *testing.T) {
	d, _, snap, _ := setup()
	h := Handler(secret, d)
	for _, auth := range []string{"", "Bearer otro", secret, "Bearer " + secret + "x"} {
		if rec := post(h, auth); rec.Code != http.StatusUnauthorized {
			t.Errorf("Authorization %q: status %d", auth, rec.Code)
		}
	}
	if snap.calls != 0 {
		t.Error("sin el secreto el job no corre")
	}
}

func TestDailyRunsOncePerDay(t *testing.T) {
	d, st, snap, _ := setup()
	h := Handler(secret, d)

	rec := post(h, "Bearer "+secret)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if s, ok := st.snapshots["2026-11-27"]; !ok || !s.TotalUSD.Equal(decimal.NewFromInt(1500)) {
		t.Errorf("snapshot del día = %+v", st.snapshots)
	}

	rec = post(h, "Bearer "+secret)
	if !strings.Contains(rec.Body.String(), `"skipped":true`) || snap.calls != 1 {
		t.Errorf("la segunda ejecución del día se saltea: %s (snapshots: %d)", rec.Body, snap.calls)
	}
}

func TestDailyRetriesAfterFailure(t *testing.T) {
	d, st, snap, _ := setup()
	snap.err = errors.New("sin precios")

	res, err := d.Run(context.Background())
	if err != nil || res.OK || res.Detail["snapshotError"] != "sin precios" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, ok := res.Detail["cleanup"]; !ok {
		t.Error("la limpieza corre aunque falle la foto")
	}

	snap.err = nil
	res, err = d.Run(context.Background())
	if err != nil || !res.OK || res.Skipped {
		t.Fatalf("después de un fallo se puede reintentar el mismo día: res=%+v err=%v", res, err)
	}
	if len(st.snapshots) != 1 {
		t.Errorf("snapshots = %d", len(st.snapshots))
	}
}

func TestDailyCleanupFailureMarksRunFailed(t *testing.T) {
	d, st, _, _ := setup()
	st.purgeErr = errors.New("timeout")
	res, err := d.Run(context.Background())
	if err != nil || res.OK || res.Detail["cleanupError"] != "timeout" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if rec := post(Handler(secret, d), "Bearer "+secret); rec.Code != http.StatusInternalServerError {
		t.Errorf("un job fallido responde 500 para que el scheduler lo marque: %d", rec.Code)
	}
}

func TestDailySkipsWhileAnotherRunIsInProgress(t *testing.T) {
	d, st, _, now := setup()
	today := calendar.TodayAt(at)
	if ok, _ := st.StartRun(context.Background(), jobName, today); !ok {
		t.Fatal("setup")
	}

	if res, _ := d.Run(context.Background()); !res.Skipped {
		t.Error("con otra ejecución en curso se saltea")
	}

	*now = now.Add(11 * time.Minute) // la otra quedó colgada
	if res, _ := d.Run(context.Background()); res.Skipped {
		t.Error("una ejecución colgada más de 10 minutos se puede retomar")
	}
}
