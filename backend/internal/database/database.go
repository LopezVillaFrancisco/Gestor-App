// Package database abre el pool de conexiones a Postgres y corre las migraciones.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	pgxdecimal "github.com/jackc/pgx-shopspring-decimal"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx" para database/sql (lo usa goose)
	"github.com/pressly/goose/v3"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/db"
)

// Open crea el pool y verifica que la base responda.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database: URL inválida: %w", err)
	}

	// Supavisor en modo transacción (puerto 6543) reparte cada transacción en una conexión distinta
	// y no soporta prepared statements con nombre: el protocolo simple evita usarlos.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	// Una página dispara varias consultas en paralelo; con ~100 ms de latencia a Supabase, 8
	// conexiones alcanzan para que no se encolen sin pasarse del límite del plan gratis.
	cfg.MaxConns = 8
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	// NUMERIC ↔ decimal.Decimal: los montos nunca pasan por float64.
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		pgxdecimal.Register(conn.TypeMap())
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: no responde: %w", err)
	}
	return pool, nil
}

// Command es una operación de migración.
type Command string

const (
	Up      Command = "up"
	Down    Command = "down"
	Status  Command = "status"
	Version Command = "version"
)

// Migrate corre las migraciones embebidas. Usar la conexión directa o el session pooler (puerto
// 5432): las migraciones usan DDL y advisory locks, que no funcionan bien a través del pooler de
// transacciones.
func Migrate(ctx context.Context, url string, cmd Command) error {
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	defer conn.Close()

	// La tabla de versiones de goose vive en el schema finance (y no en public, que la Data API de
	// Supabase expone), así que el schema tiene que existir antes de la primera migración.
	if _, err := conn.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+db.Schema); err != nil {
		return fmt.Errorf("migrate: crear schema: %w", err)
	}

	goose.SetBaseFS(db.Migrations)
	goose.SetTableName(db.Schema + ".goose_db_version")
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	switch cmd {
	case Up:
		return goose.UpContext(ctx, conn, "migrations")
	case Down:
		return goose.DownContext(ctx, conn, "migrations")
	case Status:
		return goose.StatusContext(ctx, conn, "migrations")
	case Version:
		return goose.VersionContext(ctx, conn, "migrations")
	default:
		return errors.New("migrate: comando desconocido (usar up, down, status o version)")
	}
}
