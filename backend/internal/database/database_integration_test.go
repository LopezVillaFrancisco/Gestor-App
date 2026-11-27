//go:build integration

// Tests contra un Postgres real. Se corren con:
//
//	TEST_DATABASE_URL=postgres://... go test -tags integration ./...
//
// La base se migra desde cero: usar una base descartable, nunca la de producción.
package database

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/ratelimit"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no está definida")
	}
	return url
}

func TestMigrationsAndSecurity(t *testing.T) {
	url := testURL(t)
	ctx := context.Background()

	// Ida y vuelta: las migraciones tienen que poder revertirse y volver a aplicarse.
	for _, cmd := range []Command{Up, Down, Down, Up} {
		if err := Migrate(ctx, url, cmd); err != nil {
			t.Fatalf("migrate %s: %v", cmd, err)
		}
	}

	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, "SELECT table_name FROM finance.tables_without_rls()")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		_ = rows.Scan(&name)
		t.Errorf("tabla sin RLS forzado: %s", name)
	}

	var singles int
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM finance.settings)
		+ (SELECT count(*) FROM finance.allocation_rule)
		+ (SELECT count(*) FROM finance.emergency_fund)`).Scan(&singles)
	if err != nil || singles != 3 {
		t.Errorf("filas únicas de configuración: %d (%v)", singles, err)
	}
}

func TestRateLimitConcurrentHits(t *testing.T) {
	url := testURL(t)
	ctx := context.Background()
	if err := Migrate(ctx, url, Up); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	s := ratelimit.NewPostgresStore(store.New(pool))
	key := "test:" + time.Now().Format(time.RFC3339Nano)

	// 20 hits en paralelo: el upsert tiene que dar contadores 1..20 sin repetir ninguno.
	const n = 20
	seen := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			c, _, err := s.Hit(ctx, key, time.Hour)
			if err != nil {
				t.Error(err)
				return
			}
			seen <- c
		})
	}
	wg.Wait()
	close(seen)

	got := map[int]bool{}
	for c := range seen {
		if got[c] {
			t.Errorf("contador repetido: %d", c)
		}
		got[c] = true
	}
	if len(got) != n || !got[1] || !got[n] {
		t.Errorf("contadores = %v", got)
	}
}
