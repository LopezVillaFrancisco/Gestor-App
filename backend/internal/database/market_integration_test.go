//go:build integration

package database

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/cron"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// Estos tests verifican contra Postgres real las consultas que en los tests unitarios se simulan
// en memoria: el lease atómico, los upserts y el "una vez por día" del cron.

func openMigrated(t *testing.T) (context.Context, *market.PostgresStore, *store.Queries) {
	t.Helper()
	url := testURL(t)
	ctx := context.Background()
	if err := Migrate(ctx, url, Up); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return ctx, market.NewPostgresStore(pool), store.New(pool)
}

func TestProviderLeaseIsExclusive(t *testing.T) {
	ctx, s, _ := openMigrated(t)
	provider := "test-lease-" + time.Now().Format(time.RFC3339Nano)

	var won atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if ok, err := s.AcquireLease(ctx, provider, time.Minute); err != nil {
				t.Error(err)
			} else if ok {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("%d requests tomaron el lease; tiene que ser exactamente 1", won.Load())
	}

	if err := s.MarkSuccess(ctx, provider); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.AcquireLease(ctx, provider, time.Minute); !ok {
		t.Error("MarkSuccess libera el lease")
	}
	if last, _ := s.LastSuccess(ctx, provider); last == nil {
		t.Error("MarkSuccess registra el último éxito")
	}
}

func TestQuotesAndFxRoundTrip(t *testing.T) {
	ctx, s, _ := openMigrated(t)
	sym := "T" + time.Now().Format("150405.000000")

	q := market.StoredQuote{Symbol: sym, Source: "test", PriceUSD: decimal.NewNullDecimal(decimal.RequireFromString("123.4567890123")), AsOf: time.Now()}
	if err := s.UpsertQuotes(ctx, []market.StoredQuote{q}); err != nil {
		t.Fatal(err)
	}
	q.PriceUSD = decimal.NewNullDecimal(decimal.RequireFromString("124"))
	if err := s.UpsertQuotes(ctx, []market.StoredQuote{q}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListQuotes(ctx, []string{sym})
	if err != nil || len(got) != 1 || !got[0].PriceUSD.Decimal.Equal(decimal.NewFromInt(124)) || got[0].PriceARS.Valid {
		t.Fatalf("cotizaciones = %+v (%v)", got, err)
	}

	day := calendar.MustDate("1999-01-04")
	rate := market.FxRate{Type: market.MEP, Date: day, Buy: decimal.NewFromInt(1), Sell: decimal.NewFromInt(2), Source: "a"}
	if err := s.InsertFxRateIfMissing(ctx, rate); err != nil {
		t.Fatal(err)
	}
	rate.Sell, rate.Source = decimal.NewFromInt(99), "b"
	if err := s.InsertFxRateIfMissing(ctx, rate); err != nil {
		t.Fatal(err)
	}
	stored, err := s.GetFxRate(ctx, market.MEP, day)
	if err != nil || stored == nil || stored.Source != "a" || !stored.Date.Equal(day) {
		t.Fatalf("InsertFxRateIfMissing no pisa lo existente: %+v (%v)", stored, err)
	}
}

func TestCronStartRunOncePerDay(t *testing.T) {
	ctx, _, q := openMigrated(t)
	s := cron.NewPostgresStore(q)
	job := "test-" + time.Now().Format(time.RFC3339Nano)
	day := calendar.MustDate("2000-01-01")

	if ok, err := s.StartRun(ctx, job, day); err != nil || !ok {
		t.Fatalf("primera ejecución: %v %v", ok, err)
	}
	if ok, _ := s.StartRun(ctx, job, day); ok {
		t.Error("con una ejecución en curso no se puede empezar otra")
	}
	if err := s.FinishRun(ctx, job, day, false, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.StartRun(ctx, job, day); !ok {
		t.Error("después de un fallo se puede reintentar")
	}
	if err := s.FinishRun(ctx, job, day, true, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.StartRun(ctx, job, day); ok {
		t.Error("después de un éxito no se vuelve a correr ese día")
	}
}
