-- Seguridad en Supabase: la única vía de acceso a los datos es la API en Go.
--
-- 1) RLS activado y forzado en todas las tablas, sin políticas: deny-all para cualquier rol sin
--    BYPASSRLS. La API se conecta con un rol propio que sí lo tiene (ver db/setup/supabase.sql).
-- 2) Se revoca todo a los roles de la Data API de Supabase (anon, authenticated), por si alguien
--    llegara a exponer el schema. En un Postgres sin esos roles (local, CI) solo se revoca a public.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE t record;
BEGIN
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'finance' LOOP
    EXECUTE format('ALTER TABLE finance.%I ENABLE ROW LEVEL SECURITY', t.tablename);
    EXECUTE format('ALTER TABLE finance.%I FORCE ROW LEVEL SECURITY', t.tablename);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['anon', 'authenticated', 'public'] LOOP
    IF r = 'public' OR EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
      EXECUTE format('REVOKE ALL ON SCHEMA finance FROM %s', r);
      EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA finance FROM %s', r);
      EXECUTE format('REVOKE ALL ON ALL SEQUENCES IN SCHEMA finance FROM %s', r);
      EXECUTE format('REVOKE ALL ON ALL FUNCTIONS IN SCHEMA finance FROM %s', r);
      EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA finance REVOKE ALL ON TABLES FROM %s', r);
      EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA finance REVOKE ALL ON SEQUENCES FROM %s', r);
      EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA finance REVOKE ALL ON FUNCTIONS FROM %s', r);
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

-- Control: tablas de finance sin RLS (debería devolver 0 filas; lo verifica un test de integración).
-- +goose StatementBegin
CREATE FUNCTION finance.tables_without_rls() RETURNS TABLE (table_name text)
LANGUAGE sql STABLE AS $$
  SELECT c.relname::text
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = 'finance' AND c.relkind = 'r'
    AND (NOT c.relrowsecurity OR NOT c.relforcerowsecurity);
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION finance.tables_without_rls() FROM public;

-- +goose Down
DROP FUNCTION finance.tables_without_rls();
-- +goose StatementBegin
DO $$
DECLARE t record;
BEGIN
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'finance' LOOP
    EXECUTE format('ALTER TABLE finance.%I NO FORCE ROW LEVEL SECURITY', t.tablename);
    EXECUTE format('ALTER TABLE finance.%I DISABLE ROW LEVEL SECURITY', t.tablename);
  END LOOP;
END $$;
-- +goose StatementEnd
