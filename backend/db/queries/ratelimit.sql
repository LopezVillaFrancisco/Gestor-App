-- name: HitRateLimit :one
-- Incrementa el contador de la ventana actual y devuelve el valor nuevo. El upsert es atómico:
-- dos requests concurrentes nunca leen el mismo contador.
INSERT INTO finance.rate_limit_bucket (key, window_start, count)
VALUES (
  @key,
  to_timestamp(floor(extract(epoch FROM now()) / @window_sec::integer) * @window_sec::integer),
  1
)
ON CONFLICT (key, window_start)
DO UPDATE SET count = finance.rate_limit_bucket.count + 1
RETURNING count, window_start;

-- name: PurgeRateLimitBuckets :execrows
-- Borra ventanas vencidas (lo corre el cron diario).
DELETE FROM finance.rate_limit_bucket
WHERE window_start < now() - make_interval(hours => @older_than_hours::integer);
