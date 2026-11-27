// Package db contiene las migraciones SQL (embebidas en el binario) y las consultas para sqlc.
package db

import "embed"

// Migrations son las migraciones de goose. Al estar embebidas, el binario de la API se puede
// migrar solo, sin copiar archivos al contenedor.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// Schema es el schema de Postgres donde vive todo.
const Schema = "finance"
