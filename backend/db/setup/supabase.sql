-- ═══════════════════════════════════════════════════════════════════
-- finance-tracker: setup inicial en Supabase (correr UNA sola vez)
-- SQL Editor → pegá todo → cambiá la contraseña → Run
--
-- Crea el rol `finance_app` con el que se conecta la API. Tiene BYPASSRLS: el RLS deny-all de las
-- tablas bloquea a cualquier otro rol (incluidos anon y authenticated de la Data API), pero no a él.
-- Después, las tablas las crea la API con `go run ./cmd/migrate up`.
-- ═══════════════════════════════════════════════════════════════════

BEGIN;

DO $$
DECLARE
  pwd text := 'CAMBIAR_POR_PASSWORD_LARGO';   -- ← PONÉ TU CONTRASEÑA ACÁ (mínimo 20 caracteres)
BEGIN
  IF pwd = 'CAMBIAR_POR_PASSWORD_LARGO' OR length(pwd) < 20 THEN
    RAISE EXCEPTION 'Cambiá la contraseña (mínimo 20 caracteres) antes de ejecutar';
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'finance_app') THEN
    EXECUTE format('ALTER ROLE finance_app WITH LOGIN PASSWORD %L BYPASSRLS', pwd);
  ELSE
    EXECUTE format('CREATE ROLE finance_app WITH LOGIN PASSWORD %L BYPASSRLS', pwd);
  END IF;
END $$;

GRANT finance_app TO postgres;
CREATE SCHEMA IF NOT EXISTS finance AUTHORIZATION finance_app;
ALTER SCHEMA finance OWNER TO finance_app;

COMMIT;

-- Conexiones (Supabase → Connect), con el usuario `finance_app.<ref-del-proyecto>`:
--   DATABASE_URL         → Transaction pooler (puerto 6543): la usa la API.
--   DATABASE_DIRECT_URL  → Session pooler (puerto 5432): la usan las migraciones.
