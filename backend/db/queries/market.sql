-- name: ProviderLastSuccess :one
SELECT last_success_at FROM finance.provider_state WHERE provider = @provider;

-- name: EnsureProviderState :exec
INSERT INTO finance.provider_state (provider) VALUES (@provider) ON CONFLICT DO NOTHING;

-- name: AcquireProviderLease :execrows
-- Atómico: entre requests concurrentes, solo una ve el lease libre y lo toma.
UPDATE finance.provider_state
SET lease_until = now() + make_interval(secs => @seconds::integer)
WHERE provider = @provider AND (lease_until IS NULL OR lease_until < now());

-- name: MarkProviderSuccess :exec
INSERT INTO finance.provider_state (provider, last_success_at)
VALUES (@provider, now())
ON CONFLICT (provider) DO UPDATE SET last_success_at = now(), lease_until = NULL;

-- name: MarkProviderFailure :exec
INSERT INTO finance.provider_state (provider, last_error_at, last_error)
VALUES (@provider, now(), @error)
ON CONFLICT (provider) DO UPDATE SET last_error_at = now(), last_error = @error, lease_until = NULL;

-- name: UpsertPriceQuote :exec
INSERT INTO finance.price_quote (symbol, source, price_ars, price_usd, change_pct, as_of, fetched_at)
VALUES (@symbol, @source, @price_ars, @price_usd, @change_pct, @as_of, now())
ON CONFLICT (symbol, source) DO UPDATE SET
  price_ars = EXCLUDED.price_ars,
  price_usd = EXCLUDED.price_usd,
  change_pct = EXCLUDED.change_pct,
  as_of = EXCLUDED.as_of,
  fetched_at = now();

-- name: ListPriceQuotes :many
SELECT * FROM finance.price_quote WHERE symbol = ANY(@symbols::text[]);

-- name: UpsertFxRate :exec
INSERT INTO finance.fx_rate (type, date, buy, sell, source, fetched_at)
VALUES (@type, @date, @buy, @sell, @source, now())
ON CONFLICT (type, date) DO UPDATE SET
  buy = EXCLUDED.buy, sell = EXCLUDED.sell, source = EXCLUDED.source, fetched_at = now();

-- name: InsertFxRateIfMissing :exec
INSERT INTO finance.fx_rate (type, date, buy, sell, source)
VALUES (@type, @date, @buy, @sell, @source)
ON CONFLICT (type, date) DO NOTHING;

-- name: GetFxRate :one
SELECT * FROM finance.fx_rate WHERE type = @type AND date = @date;

-- name: LatestFxRates :many
-- La cotización más reciente de cada tipo de dólar.
SELECT DISTINCT ON (type) * FROM finance.fx_rate ORDER BY type, date DESC;

-- name: GetMarketDoc :one
SELECT * FROM finance.market_doc WHERE key = @key;

-- name: UpsertMarketDoc :exec
INSERT INTO finance.market_doc (key, payload, fetched_at) VALUES (@key, @payload, now())
ON CONFLICT (key) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now();

-- name: InsertProviderCall :exec
INSERT INTO finance.provider_call (provider, endpoint, status, ok, latency_ms, attempt, error)
VALUES (@provider, @endpoint, @status, @ok, @latency_ms, @attempt, @error);

-- name: PurgeProviderCalls :execrows
DELETE FROM finance.provider_call WHERE created_at < @before;
