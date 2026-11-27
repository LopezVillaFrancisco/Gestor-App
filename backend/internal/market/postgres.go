package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// PostgresStore implementa StateStore, QuoteStore, FxStore, DocStore y CallLogger con las
// consultas generadas por sqlc.
type PostgresStore struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// NewPostgresStore crea el store.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool, q: store.New(pool)}
}

var (
	_ StateStore = (*PostgresStore)(nil)
	_ QuoteStore = (*PostgresStore)(nil)
	_ FxStore    = (*PostgresStore)(nil)
	_ DocStore   = (*PostgresStore)(nil)
	_ CallLogger = (*PostgresStore)(nil)
)

func (s *PostgresStore) LastSuccess(ctx context.Context, provider string) (*time.Time, error) {
	t, err := s.q.ProviderLastSuccess(ctx, provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

func (s *PostgresStore) AcquireLease(ctx context.Context, provider string, d time.Duration) (bool, error) {
	if err := s.q.EnsureProviderState(ctx, provider); err != nil {
		return false, err
	}
	n, err := s.q.AcquireProviderLease(ctx, store.AcquireProviderLeaseParams{Provider: provider, Seconds: int32(d / time.Second)})
	return n == 1, err
}

func (s *PostgresStore) MarkSuccess(ctx context.Context, provider string) error {
	return s.q.MarkProviderSuccess(ctx, provider)
}

func (s *PostgresStore) MarkFailure(ctx context.Context, provider, msg string) error {
	return s.q.MarkProviderFailure(ctx, store.MarkProviderFailureParams{Provider: provider, Error: &msg})
}

// UpsertQuotes guarda todas las cotizaciones en una transacción: o se actualiza el panel entero o
// nada.
func (s *PostgresStore) UpsertQuotes(ctx context.Context, quotes []StoredQuote) error {
	if len(quotes) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no hace nada si ya se hizo commit

	q := s.q.WithTx(tx)
	for _, r := range quotes {
		err := q.UpsertPriceQuote(ctx, store.UpsertPriceQuoteParams{
			Symbol: r.Symbol, Source: r.Source,
			PriceArs: r.PriceARS, PriceUsd: r.PriceUSD, ChangePct: r.ChangePct,
			AsOf: r.AsOf,
		})
		if err != nil {
			return fmt.Errorf("guardar cotización de %s: %w", r.Symbol, err)
		}
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) ListQuotes(ctx context.Context, symbols []string) ([]StoredQuote, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListPriceQuotes(ctx, symbols)
	if err != nil {
		return nil, err
	}
	out := make([]StoredQuote, len(rows))
	for i, r := range rows {
		out[i] = StoredQuote{
			Symbol: r.Symbol, Source: r.Source,
			PriceARS: r.PriceArs, PriceUSD: r.PriceUsd, ChangePct: r.ChangePct,
			AsOf: r.AsOf, FetchedAt: r.FetchedAt,
		}
	}
	return out, nil
}

func (s *PostgresStore) UpsertFxRate(ctx context.Context, r FxRate) error {
	return s.q.UpsertFxRate(ctx, store.UpsertFxRateParams{
		Type: store.FxType(r.Type), Date: r.Date.Time(), Buy: r.Buy, Sell: r.Sell, Source: r.Source,
	})
}

func (s *PostgresStore) InsertFxRateIfMissing(ctx context.Context, r FxRate) error {
	return s.q.InsertFxRateIfMissing(ctx, store.InsertFxRateIfMissingParams{
		Type: store.FxType(r.Type), Date: r.Date.Time(), Buy: r.Buy, Sell: r.Sell, Source: r.Source,
	})
}

func (s *PostgresStore) GetFxRate(ctx context.Context, t FxType, date calendar.Date) (*FxRate, error) {
	r, err := s.q.GetFxRate(ctx, store.GetFxRateParams{Type: store.FxType(t), Date: date.Time()})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fx := fxFromRow(r)
	return &fx, nil
}

func (s *PostgresStore) LatestFxRates(ctx context.Context) ([]FxRate, error) {
	rows, err := s.q.LatestFxRates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]FxRate, len(rows))
	for i, r := range rows {
		out[i] = fxFromRow(r)
	}
	return out, nil
}

func fxFromRow(r store.FxRate) FxRate {
	return FxRate{
		Type: FxType(r.Type), Date: calendar.DateOf(r.Date),
		Buy: r.Buy, Sell: r.Sell, Source: r.Source, FetchedAt: r.FetchedAt,
	}
}

func (s *PostgresStore) GetDoc(ctx context.Context, key string) (*Doc, error) {
	d, err := s.q.GetMarketDoc(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Doc{Payload: d.Payload, FetchedAt: d.FetchedAt}, nil
}

func (s *PostgresStore) UpsertDoc(ctx context.Context, key string, payload json.RawMessage) error {
	return s.q.UpsertMarketDoc(ctx, store.UpsertMarketDocParams{Key: key, Payload: payload})
}

func (s *PostgresStore) LogCall(ctx context.Context, c Call) error {
	p := store.InsertProviderCallParams{
		Provider:  c.Provider,
		Endpoint:  c.Endpoint,
		Ok:        c.OK,
		LatencyMs: int32(c.Latency / time.Millisecond),
		Attempt:   int32(c.Attempt),
	}
	if c.Status != 0 {
		status := int32(c.Status)
		p.Status = &status
	}
	if c.Error != "" {
		p.Error = &c.Error
	}
	return s.q.InsertProviderCall(ctx, p)
}
