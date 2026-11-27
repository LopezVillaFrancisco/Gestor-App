-- name: ListAssets :many
SELECT * FROM finance.asset ORDER BY created_at, id;

-- name: GetAsset :one
SELECT * FROM finance.asset WHERE id = @id;

-- name: CreateAsset :one
INSERT INTO finance.asset (symbol, name, type, market, underlying_symbol, cedear_ratio, coingecko_id, color)
VALUES (@symbol, @name, @type, @market, @underlying_symbol, @cedear_ratio, @coingecko_id, @color)
RETURNING id;

-- name: UpdateAsset :execrows
UPDATE finance.asset SET
  symbol = @symbol, name = @name, type = @type, market = @market,
  underlying_symbol = @underlying_symbol, cedear_ratio = @cedear_ratio,
  coingecko_id = @coingecko_id, color = @color
WHERE id = @id;

-- name: SetAssetArchived :execrows
UPDATE finance.asset SET archived_at = CASE WHEN @archived::boolean THEN now() ELSE NULL END
WHERE id = @id;

-- name: SetAssetCedearRatio :exec
UPDATE finance.asset SET cedear_ratio = @cedear_ratio WHERE id = @id;

-- name: DeleteAsset :execrows
DELETE FROM finance.asset WHERE id = @id;

-- name: CountOperationsByAsset :many
SELECT asset_id, count(*)::integer AS operations FROM finance.operation GROUP BY asset_id;

-- name: ListAllOperations :many
SELECT * FROM finance.operation ORDER BY date, created_at;

-- name: ListAssetOperations :many
SELECT * FROM finance.operation WHERE asset_id = @asset_id ORDER BY date, created_at;

-- name: ListOperationsDetailed :many
-- Para la tabla de operaciones: las más recientes primero, con ticker y broker.
SELECT o.*, a.symbol, b.name AS broker_name
FROM finance.operation o
JOIN finance.asset a ON a.id = o.asset_id
LEFT JOIN finance.broker b ON b.id = o.broker_id
WHERE (sqlc.narg('asset_id')::uuid IS NULL OR o.asset_id = sqlc.narg('asset_id'))
ORDER BY o.date DESC, o.created_at DESC
LIMIT 500;

-- name: GetOperation :one
SELECT * FROM finance.operation WHERE id = @id;

-- name: CreateOperation :one
INSERT INTO finance.operation (date, asset_id, side, quantity, price, currency, commission, fx_rate, fx_type, broker_id, note)
VALUES (@date, @asset_id, @side, @quantity, @price, @currency, @commission, @fx_rate, @fx_type, @broker_id, @note)
RETURNING id;

-- name: UpdateOperation :execrows
UPDATE finance.operation SET
  date = @date, asset_id = @asset_id, side = @side, quantity = @quantity, price = @price,
  currency = @currency, commission = @commission, fx_rate = @fx_rate, fx_type = @fx_type,
  broker_id = @broker_id, note = @note
WHERE id = @id;

-- name: DeleteOperation :one
DELETE FROM finance.operation WHERE id = @id RETURNING asset_id;

-- name: UpsertBroker :one
INSERT INTO finance.broker (name) VALUES (@name)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: ListBrokerNames :many
SELECT name FROM finance.broker ORDER BY name;

-- name: ListAllRatioChanges :many
SELECT * FROM finance.asset_ratio_change ORDER BY effective_date;

-- name: ListAssetRatioChanges :many
SELECT * FROM finance.asset_ratio_change WHERE asset_id = @asset_id ORDER BY effective_date;

-- name: CreateRatioChange :exec
INSERT INTO finance.asset_ratio_change (asset_id, effective_date, old_ratio, new_ratio, note)
VALUES (@asset_id, @effective_date, @old_ratio, @new_ratio, @note);

-- name: LatestRatioChange :one
SELECT * FROM finance.asset_ratio_change WHERE asset_id = @asset_id
ORDER BY effective_date DESC LIMIT 1;

-- name: DeleteRatioChange :one
DELETE FROM finance.asset_ratio_change WHERE id = @id RETURNING asset_id;

-- name: ListTargets :many
SELECT * FROM finance.target_allocation;

-- name: DeleteAllTargets :exec
DELETE FROM finance.target_allocation;

-- name: DeleteAssetTarget :exec
DELETE FROM finance.target_allocation WHERE asset_id = @asset_id;

-- name: InsertTarget :exec
INSERT INTO finance.target_allocation (asset_id, target_pct) VALUES (@asset_id, @target_pct);

-- name: ListSnapshotsSince :many
SELECT date, total_usd, invested_usd FROM finance.portfolio_snapshot
WHERE date >= @since ORDER BY date;

-- name: GetSettings :one
SELECT * FROM finance.settings WHERE id = 1;

-- name: UpdateSettings :exec
-- Cada campo es opcional: NULL deja el valor actual.
UPDATE finance.settings SET
  drift_threshold_pts = COALESCE(sqlc.narg('drift_threshold_pts'), drift_threshold_pts),
  avg_months_window = COALESCE(sqlc.narg('avg_months_window'), avg_months_window),
  risk_profile = COALESCE(sqlc.narg('risk_profile'), risk_profile),
  horizon = COALESCE(sqlc.narg('horizon'), horizon)
WHERE id = 1;
