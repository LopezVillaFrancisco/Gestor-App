-- name: CountCategories :one
SELECT count(*)::integer FROM finance.category;

-- name: InsertDefaultCategory :exec
INSERT INTO finance.category (name, kind, color, sort_order) VALUES (@name, @kind, @color, @sort_order)
ON CONFLICT (name, kind) DO NOTHING;

-- name: ListCategories :many
SELECT c.*, (SELECT count(*) FROM finance.budget_entry e WHERE e.category_id = c.id)::integer AS entries
FROM finance.category c
ORDER BY c.kind DESC, c.sort_order, c.name;

-- name: GetCategory :one
SELECT c.*, (SELECT count(*) FROM finance.budget_entry e WHERE e.category_id = c.id)::integer AS entries
FROM finance.category c WHERE c.id = @id;

-- name: CreateCategory :one
INSERT INTO finance.category (name, kind, color, sort_order)
VALUES (@name, @kind, @color, (SELECT COALESCE(max(sort_order), 0) + 1 FROM finance.category))
RETURNING id;

-- name: UpdateCategory :execrows
UPDATE finance.category SET name = @name, kind = @kind, color = @color WHERE id = @id;

-- name: SetCategoryArchived :execrows
UPDATE finance.category SET archived_at = CASE WHEN @archived::boolean THEN now() ELSE NULL END
WHERE id = @id;

-- name: DeleteCategory :execrows
DELETE FROM finance.category WHERE id = @id;

-- name: ListEntriesBetween :many
SELECT e.*, c.kind
FROM finance.budget_entry e
JOIN finance.category c ON c.id = e.category_id
WHERE e.date BETWEEN @from_date AND @to_date
ORDER BY e.date DESC, e.created_at DESC;

-- name: GetEntry :one
SELECT * FROM finance.budget_entry WHERE id = @id;

-- name: CreateEntry :one
INSERT INTO finance.budget_entry (date, amount, currency, fx_rate, category_id, note)
VALUES (@date, @amount, @currency, @fx_rate, @category_id, @note)
RETURNING id;

-- name: UpdateEntry :execrows
UPDATE finance.budget_entry SET
  date = @date, amount = @amount, currency = @currency, fx_rate = @fx_rate,
  category_id = @category_id, note = @note
WHERE id = @id;

-- name: DeleteEntry :execrows
DELETE FROM finance.budget_entry WHERE id = @id;

-- name: GetAllocationRule :one
SELECT * FROM finance.allocation_rule WHERE id = 1;

-- name: UpdateAllocationRule :exec
UPDATE finance.allocation_rule SET spend_pct = @spend_pct, invest_pct = @invest_pct, emergency_pct = @emergency_pct
WHERE id = 1;

-- name: GetEmergencyFund :one
SELECT * FROM finance.emergency_fund WHERE id = 1;

-- name: UpdateEmergencyFund :exec
UPDATE finance.emergency_fund SET
  target_months = @target_months, location = @location, prioritize = @prioritize, priority_pct = @priority_pct
WHERE id = 1;

-- name: LastEmergencyBalance :one
SELECT * FROM finance.emergency_fund_balance ORDER BY date DESC, created_at DESC LIMIT 1;

-- name: ListEmergencyBalances :many
SELECT * FROM finance.emergency_fund_balance ORDER BY date DESC, created_at DESC LIMIT 50;

-- name: CreateEmergencyBalance :one
INSERT INTO finance.emergency_fund_balance (date, amount, currency, fx_rate, note)
VALUES (@date, @amount, @currency, @fx_rate, @note)
RETURNING id;

-- name: DeleteEmergencyBalance :execrows
DELETE FROM finance.emergency_fund_balance WHERE id = @id;

-- name: ListScenarios :many
SELECT * FROM finance.projection_scenario ORDER BY updated_at DESC LIMIT 20;

-- name: CreateScenario :one
INSERT INTO finance.projection_scenario (name, inputs) VALUES (@name, @inputs) RETURNING id;

-- name: UpdateScenario :execrows
UPDATE finance.projection_scenario SET name = @name, inputs = @inputs WHERE id = @id;

-- name: DeleteScenario :execrows
DELETE FROM finance.projection_scenario WHERE id = @id;
