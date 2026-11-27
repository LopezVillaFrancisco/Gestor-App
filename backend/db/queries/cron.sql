-- name: StartCronRun :one
-- Marca el inicio de un job del día. Devuelve fila solo si se puede correr: nunca corrió hoy, el
-- intento anterior falló, o quedó colgado más de 10 minutos. Así, dos disparos simultáneos no
-- corren el job dos veces.
INSERT INTO finance.cron_run (job, date, started_at)
VALUES (@job, @date, now())
ON CONFLICT (job, date) DO UPDATE SET started_at = now(), finished_at = NULL, ok = NULL, detail = NULL
WHERE finance.cron_run.ok IS DISTINCT FROM true
  AND (finance.cron_run.finished_at IS NOT NULL OR finance.cron_run.started_at < now() - interval '10 minutes')
RETURNING job;

-- name: FinishCronRun :exec
UPDATE finance.cron_run SET finished_at = now(), ok = @ok, detail = @detail
WHERE job = @job AND date = @date;

-- name: UpsertPortfolioSnapshot :exec
INSERT INTO finance.portfolio_snapshot (date, total_usd, invested_usd, total_ars, mep, breakdown)
VALUES (@date, @total_usd, @invested_usd, @total_ars, @mep, @breakdown)
ON CONFLICT (date) DO UPDATE SET
  total_usd = EXCLUDED.total_usd,
  invested_usd = EXCLUDED.invested_usd,
  total_ars = EXCLUDED.total_ars,
  mep = EXCLUDED.mep,
  breakdown = EXCLUDED.breakdown;
