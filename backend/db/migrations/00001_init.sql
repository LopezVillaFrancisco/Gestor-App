-- Esquema inicial de finance-tracker.
--
-- Convenciones:
--   * Todo vive en el schema `finance`, que no se expone por la Data API de Supabase.
--   * Montos siempre NUMERIC (nunca float). Cada operación guarda su moneda y el tipo de cambio usado.
--   * Fechas de calendario como DATE; instantes como TIMESTAMPTZ.
--   * IDs UUID generados por la base.

-- +goose Up
CREATE SCHEMA IF NOT EXISTS finance;

CREATE TYPE finance.asset_type AS ENUM ('CEDEAR', 'STOCK', 'ETF', 'CRYPTO');
CREATE TYPE finance.market AS ENUM ('BYMA', 'US', 'CRYPTO');
CREATE TYPE finance.side AS ENUM ('BUY', 'SELL');
CREATE TYPE finance.currency AS ENUM ('ARS', 'USD');
CREATE TYPE finance.fx_type AS ENUM ('MEP', 'CCL', 'OFICIAL');
CREATE TYPE finance.category_kind AS ENUM ('INCOME', 'EXPENSE');

-- updated_at lo mantiene la base, así ningún UPDATE se olvida de tocarlo.
-- +goose StatementBegin
CREATE FUNCTION finance.touch_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- ───────────────────────── Inversiones ─────────────────────────

CREATE TABLE finance.asset (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  symbol            text NOT NULL UNIQUE,
  name              text NOT NULL,
  type              finance.asset_type NOT NULL,
  market            finance.market NOT NULL,
  -- CEDEAR: ticker del subyacente en EE.UU. (ej. SPY)
  underlying_symbol text,
  -- CEDEAR: cantidad de CEDEARs que equivalen a 1 acción del subyacente (ej. 20)
  cedear_ratio      numeric(20, 8) CHECK (cedear_ratio > 0),
  -- Cripto: id de CoinGecko (ej. "bitcoin")
  coingecko_id      text,
  color             text,
  archived_at       timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

-- Cambio de ratio de un CEDEAR: la cantidad se multiplica por new_ratio/old_ratio y el costo total no cambia.
CREATE TABLE finance.asset_ratio_change (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  asset_id       uuid NOT NULL REFERENCES finance.asset (id) ON DELETE CASCADE,
  effective_date date NOT NULL,
  old_ratio      numeric(20, 8) NOT NULL CHECK (old_ratio > 0),
  new_ratio      numeric(20, 8) NOT NULL CHECK (new_ratio > 0),
  note           text,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (asset_id, effective_date)
);

CREATE TABLE finance.broker (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE finance.operation (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  date       date NOT NULL,
  asset_id   uuid NOT NULL REFERENCES finance.asset (id) ON DELETE RESTRICT,
  side       finance.side NOT NULL,
  quantity   numeric(28, 10) NOT NULL CHECK (quantity > 0),
  -- Precio unitario en `currency`
  price      numeric(24, 10) NOT NULL CHECK (price >= 0),
  currency   finance.currency NOT NULL,
  -- Comisión total en `currency`
  commission numeric(20, 4) NOT NULL DEFAULT 0 CHECK (commission >= 0),
  -- ARS por 1 USD usado para convertir la operación
  fx_rate    numeric(18, 6) NOT NULL CHECK (fx_rate > 0),
  fx_type    finance.fx_type NOT NULL DEFAULT 'MEP',
  broker_id  uuid REFERENCES finance.broker (id) ON DELETE SET NULL,
  note       text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX operation_asset_date_idx ON finance.operation (asset_id, date);
CREATE INDEX operation_date_idx ON finance.operation (date);

CREATE TABLE finance.target_allocation (
  asset_id   uuid PRIMARY KEY REFERENCES finance.asset (id) ON DELETE CASCADE,
  -- Porcentaje objetivo (0-100)
  target_pct numeric(7, 4) NOT NULL CHECK (target_pct BETWEEN 0 AND 100),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- Configuración general: fila única (id = 1).
CREATE TABLE finance.settings (
  id                  smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  drift_threshold_pts numeric(5, 2) NOT NULL DEFAULT 5 CHECK (drift_threshold_pts >= 0),
  risk_profile        text NOT NULL DEFAULT 'Moderado tirando a agresivo',
  horizon             text NOT NULL DEFAULT 'Largo plazo',
  avg_months_window   integer NOT NULL DEFAULT 6 CHECK (avg_months_window BETWEEN 1 AND 36),
  updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE finance.portfolio_snapshot (
  date         date PRIMARY KEY,
  total_usd    numeric(20, 4) NOT NULL,
  invested_usd numeric(20, 4) NOT NULL,
  total_ars    numeric(24, 4) NOT NULL,
  mep          numeric(18, 6) NOT NULL,
  -- [{ assetId, symbol, quantity, valueUsd }]
  breakdown    jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- ───────────────────────── Mercado ─────────────────────────

-- Último precio conocido por activo y fuente.
CREATE TABLE finance.price_quote (
  symbol     text NOT NULL,
  source     text NOT NULL,
  price_ars  numeric(24, 10),
  price_usd  numeric(24, 10),
  change_pct numeric(10, 4),
  as_of      timestamptz NOT NULL,
  fetched_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (symbol, source)
);

-- Cotizaciones del dólar. Los históricos se guardan para siempre.
CREATE TABLE finance.fx_rate (
  type       finance.fx_type NOT NULL,
  date       date NOT NULL,
  buy        numeric(18, 6) NOT NULL,
  sell       numeric(18, 6) NOT NULL,
  source     text NOT NULL,
  fetched_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (type, date)
);

-- Estado por proveedor: frescura del caché y "lease" para evitar refrescos concurrentes.
CREATE TABLE finance.provider_state (
  provider        text PRIMARY KEY,
  last_success_at timestamptz,
  last_error_at   timestamptz,
  last_error      text,
  lease_until     timestamptz
);

-- Caché de documentos externos (perfil y noticias de Finnhub).
CREATE TABLE finance.market_doc (
  key        text PRIMARY KEY,
  payload    jsonb NOT NULL,
  fetched_at timestamptz NOT NULL DEFAULT now()
);

-- Registro de llamadas a APIs externas (latencia, errores, reintentos).
CREATE TABLE finance.provider_call (
  id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  provider   text NOT NULL,
  endpoint   text NOT NULL,
  status     integer,
  ok         boolean NOT NULL,
  latency_ms integer NOT NULL,
  attempt    integer NOT NULL,
  error      text,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX provider_call_created_at_idx ON finance.provider_call (created_at);

-- ───────────────────────── Infra ─────────────────────────

-- Rate limit de ventana fija: un contador por clave y ventana.
CREATE TABLE finance.rate_limit_bucket (
  key          text NOT NULL,
  window_start timestamptz NOT NULL,
  count        integer NOT NULL,
  PRIMARY KEY (key, window_start)
);
CREATE INDEX rate_limit_bucket_window_start_idx ON finance.rate_limit_bucket (window_start);

-- Una fila por job y día: garantiza que el cron corra una sola vez por día.
CREATE TABLE finance.cron_run (
  job         text NOT NULL,
  date        date NOT NULL,
  started_at  timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  ok          boolean,
  detail      jsonb,
  PRIMARY KEY (job, date)
);

-- ───────────────────────── Presupuesto ─────────────────────────

CREATE TABLE finance.category (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL,
  kind        finance.category_kind NOT NULL,
  color       text NOT NULL DEFAULT '#6366F1',
  icon        text NOT NULL DEFAULT 'circle',
  sort_order  integer NOT NULL DEFAULT 0,
  archived_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (name, kind)
);

CREATE TABLE finance.budget_entry (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  date        date NOT NULL,
  amount      numeric(20, 4) NOT NULL CHECK (amount > 0),
  currency    finance.currency NOT NULL,
  -- ARS por 1 USD (MEP del día)
  fx_rate     numeric(18, 6) NOT NULL CHECK (fx_rate > 0),
  category_id uuid NOT NULL REFERENCES finance.category (id) ON DELETE RESTRICT,
  note        text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX budget_entry_date_idx ON finance.budget_entry (date);
CREATE INDEX budget_entry_category_idx ON finance.budget_entry (category_id);

-- Regla de reparto del ingreso: fila única. Los porcentajes suman 100.
CREATE TABLE finance.allocation_rule (
  id            smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  spend_pct     numeric(5, 2) NOT NULL DEFAULT 60,
  invest_pct    numeric(5, 2) NOT NULL DEFAULT 25,
  emergency_pct numeric(5, 2) NOT NULL DEFAULT 15,
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (spend_pct >= 0 AND invest_pct >= 0 AND emergency_pct >= 0),
  CHECK (spend_pct + invest_pct + emergency_pct = 100)
);

-- ───────────────────────── Colchón ─────────────────────────

-- Fondo de emergencia: fila única.
CREATE TABLE finance.emergency_fund (
  id            smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  target_months integer NOT NULL DEFAULT 6 CHECK (target_months BETWEEN 1 AND 60),
  location      text NOT NULL DEFAULT 'FCI money market',
  -- Mientras no esté completo, desviar parte de "inversiones" al colchón.
  prioritize    boolean NOT NULL DEFAULT true,
  -- % de la parte de inversiones que se redirige al colchón mientras esté incompleto.
  priority_pct  numeric(5, 2) NOT NULL DEFAULT 50 CHECK (priority_pct BETWEEN 0 AND 100),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

-- Saldo del colchón en una fecha: el último registro es el saldo actual.
CREATE TABLE finance.emergency_fund_balance (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  date       date NOT NULL,
  amount     numeric(20, 4) NOT NULL CHECK (amount >= 0),
  currency   finance.currency NOT NULL,
  fx_rate    numeric(18, 6) NOT NULL CHECK (fx_rate > 0),
  note       text,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX emergency_fund_balance_date_idx ON finance.emergency_fund_balance (date);

-- ───────────────────────── Proyecciones ─────────────────────────

CREATE TABLE finance.projection_scenario (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL,
  inputs     jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- ───────────────────────── Triggers y filas únicas ─────────────────────────

CREATE TRIGGER asset_touch BEFORE UPDATE ON finance.asset
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER operation_touch BEFORE UPDATE ON finance.operation
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER target_allocation_touch BEFORE UPDATE ON finance.target_allocation
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER settings_touch BEFORE UPDATE ON finance.settings
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER budget_entry_touch BEFORE UPDATE ON finance.budget_entry
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER allocation_rule_touch BEFORE UPDATE ON finance.allocation_rule
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER emergency_fund_touch BEFORE UPDATE ON finance.emergency_fund
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();
CREATE TRIGGER projection_scenario_touch BEFORE UPDATE ON finance.projection_scenario
  FOR EACH ROW EXECUTE FUNCTION finance.touch_updated_at();

INSERT INTO finance.settings DEFAULT VALUES;
INSERT INTO finance.allocation_rule DEFAULT VALUES;
INSERT INTO finance.emergency_fund DEFAULT VALUES;

-- +goose Down
-- No se borra el schema: ahí vive también la tabla de versiones de goose.
DROP TABLE finance.projection_scenario, finance.emergency_fund_balance, finance.emergency_fund,
  finance.allocation_rule, finance.budget_entry, finance.category, finance.cron_run,
  finance.rate_limit_bucket, finance.provider_call, finance.market_doc, finance.provider_state,
  finance.fx_rate, finance.price_quote, finance.portfolio_snapshot, finance.settings,
  finance.target_allocation, finance.operation, finance.broker, finance.asset_ratio_change,
  finance.asset;
DROP FUNCTION finance.touch_updated_at();
DROP TYPE finance.category_kind, finance.fx_type, finance.currency, finance.side, finance.market,
  finance.asset_type;
