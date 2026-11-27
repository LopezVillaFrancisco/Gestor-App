// Command migrate aplica las migraciones de la base.
//
//	go run ./cmd/migrate up       aplica las pendientes
//	go run ./cmd/migrate down     revierte la última
//	go run ./cmd/migrate status   lista el estado de cada una
//	go run ./cmd/migrate version  muestra la versión actual
//
// Usa DATABASE_DIRECT_URL (conexión directa o session pooler, puerto 5432) y si no está,
// DATABASE_URL.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/joho/godotenv"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/database"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	_ = godotenv.Load()

	if len(args) != 1 {
		return errors.New("uso: migrate up|down|status|version")
	}
	url := os.Getenv("DATABASE_DIRECT_URL")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		return errors.New("falta DATABASE_DIRECT_URL (o DATABASE_URL)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return database.Migrate(ctx, url, database.Command(args[0]))
}
