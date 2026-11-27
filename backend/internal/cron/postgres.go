package cron

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// PostgresStore implementa Store con las consultas de sqlc.
type PostgresStore struct {
	q *store.Queries
}

// NewPostgresStore crea el store.
func NewPostgresStore(q *store.Queries) *PostgresStore { return &PostgresStore{q: q} }

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) StartRun(ctx context.Context, job string, date calendar.Date) (bool, error) {
	_, err := s.q.StartCronRun(ctx, store.StartCronRunParams{Job: job, Date: date.Time()})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // el upsert condicional no tocó la fila: ya corrió o está corriendo
	}
	return err == nil, err
}

func (s *PostgresStore) FinishRun(ctx context.Context, job string, date calendar.Date, ok bool, detail json.RawMessage) error {
	return s.q.FinishCronRun(ctx, store.FinishCronRunParams{Ok: &ok, Detail: detail, Job: job, Date: date.Time()})
}

func (s *PostgresStore) SaveSnapshot(ctx context.Context, date calendar.Date, snap Snapshot) error {
	holdings := snap.Holdings
	if holdings == nil {
		holdings = []SnapshotHolding{}
	}
	breakdown, err := json.Marshal(holdings)
	if err != nil {
		return err
	}
	return s.q.UpsertPortfolioSnapshot(ctx, store.UpsertPortfolioSnapshotParams{
		Date:        date.Time(),
		TotalUsd:    snap.TotalUSD,
		InvestedUsd: snap.InvestedUSD,
		TotalArs:    snap.TotalUSD.Mul(snap.MEP).Round(4),
		Mep:         snap.MEP,
		Breakdown:   breakdown,
	})
}

func (s *PostgresStore) PurgeRateLimitBuckets(ctx context.Context, olderThan time.Duration) (int64, error) {
	return s.q.PurgeRateLimitBuckets(ctx, int32(olderThan/time.Hour))
}

func (s *PostgresStore) PurgeProviderCalls(ctx context.Context, before time.Time) (int64, error) {
	return s.q.PurgeProviderCalls(ctx, before)
}
