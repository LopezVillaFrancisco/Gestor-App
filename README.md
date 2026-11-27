# finance-tracker-go

App personal de finanzas (inversiones en CEDEARs, acciones, ETFs y cripto; presupuesto; fondo de
emergencia; proyecciones; asistente con IA) con **backend en Go** y **SPA en React**.

> 🚧 En construcción. Avance por fases:
>
> - [x] **Fase 1:** base del backend (config, HTTP, auth con Supabase, Postgres, migraciones, rate limit)
> - [x] **Fase 2:** lógica de dominio (posiciones, rebalanceo, presupuesto, colchón, proyecciones)
> - [x] **Fase 3:** proveedores de mercado (dólar, BYMA, EE.UU., cripto) con caché, reintentos y cron diario
> - [ ] Fase 4: endpoints de cada módulo y asistente
> - [ ] Fase 5: SPA con Vite + React
> - [ ] Fase 6: deploy, CI y documentación

## Stack

| Capa          | Tecnología                                                                 |
| ------------- | -------------------------------------------------------------------------- |
| API           | Go 1.27, `net/http` estándar, `log/slog`                                   |
| Base de datos | PostgreSQL (Supabase), `pgx/v5`, `sqlc`, migraciones con `goose`           |
| Montos        | `shopspring/decimal` ↔ `NUMERIC` (nunca `float64`)                         |
| Auth          | Supabase Auth: la API valida el JWT con las claves públicas (JWKS)         |
| Frontend      | Vite + React + TanStack Router + TanStack Query _(fase 5)_                 |
| Deploy        | API en Railway (Docker), SPA en Vercel _(fase 6)_                          |

## Estructura del backend

```
backend/
  cmd/api/            servidor HTTP
  cmd/migrate/        migraciones (up, down, status, version)
  db/migrations/      SQL de goose (embebido en el binario)
  db/queries/         consultas SQL → código Go tipado con sqlc
  db/setup/           script único para crear el rol de la app en Supabase
  internal/
    config/           variables de entorno, validadas todas al arrancar
    httpx/            errores tipados, JSON, middlewares (request id, logs, CORS, seguridad)
    auth/             verificación de JWT de Supabase + usuario autorizado
    ratelimit/        límites de ventana fija persistidos en Postgres
    money/            monedas, conversión con tipo de cambio y decimales seguros
    calendar/         fechas sin hora y meses, con "hoy" en hora de Argentina
    investments/      posiciones (costo promedio), valuación, cartera y rebalanceo
    budget/           resumen mensual, promedio de gastos y reparto del ingreso
    emergency/        objetivo y progreso del fondo de emergencia
    projection/       interés compuesto, aportes crecientes, inflación y regla del 4 %
    market/           cotizaciones y noticias: DolarApi, ArgentinaDatos, data912, Finnhub, CoinGecko
    cron/             job diario (foto de la cartera y limpieza), una vez por día
    database/         pool de conexiones y runner de migraciones
    server/           router y cadena de middlewares
    store/            código generado por sqlc (no editar)
```

## Correr en local

Requisitos: Go 1.27+ y un Postgres (local o un proyecto de Supabase de desarrollo).

```bash
cd backend
cp .env.example .env          # completá los valores
go run ./cmd/migrate up       # crea las tablas
go run ./cmd/api              # API en http://localhost:8080
```

```bash
curl localhost:8080/healthz   # {"status":"ok"}
curl localhost:8080/readyz    # {"status":"ready"} si la base responde
```

## Tests

```bash
go test ./...                                                 # unitarios
TEST_DATABASE_URL=postgres://... go test -tags integration ./...  # contra un Postgres descartable
```

## Regenerar el código de la base

```bash
go tool sqlc generate
```
