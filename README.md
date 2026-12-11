# finance-tracker-go

[![CI](https://github.com/LopezVillaFrancisco/finance-tracker-go/actions/workflows/ci.yml/badge.svg)](https://github.com/LopezVillaFrancisco/finance-tracker-go/actions/workflows/ci.yml)

App personal de finanzas (inversiones en CEDEARs, acciones, ETFs y cripto; presupuesto; fondo de
emergencia; proyecciones; asistente con IA) con **backend en Go** y **SPA en React**.

Es la reescritura de una app que hice primero en Next.js + Prisma: la misma funcionalidad, pero
con una API en Go separada del frontend, un esquema de base nuevo y la lógica de negocio en
paquetes puros y testeados. La hice para aprender Go en un proyecto real, de punta a punta.

Se construyó por fases, cada una en su commit:

1. Base del backend: config, HTTP, auth con Supabase, Postgres, migraciones y rate limit
2. Lógica de dominio: posiciones, rebalanceo, presupuesto, colchón y proyecciones
3. Proveedores de mercado (dólar, BYMA, EE.UU., cripto) con caché, reintentos y cron diario
4. API REST de cada módulo y asistente con Gemini
5. SPA con Vite + React conectada a la API
6. CI con GitHub Actions y documentación

## Arquitectura

```mermaid
flowchart LR
  spa["SPA<br/>Vite + React"] -- "login" --> sauth["Supabase Auth"]
  spa -- "REST /v1<br/>Bearer JWT" --> api["API en Go<br/>net/http"]
  api -- "JWKS" --> sauth
  api -- "pgx / sqlc" --> db[("Postgres<br/>schema finance")]
  api -- "cotizaciones<br/>con caché" --> mkt["DolarApi · ArgentinaDatos<br/>data912 · Finnhub · CoinGecko"]
  api -- "chat" --> gem["Gemini"]
  cron["Cron diario"] -- "POST /cron/daily" --> api
```

La SPA nunca toca la base: Supabase se usa solo para el login y todo lo demás pasa por la API.

## Stack

| Capa          | Tecnología                                                                |
| ------------- | ------------------------------------------------------------------------- |
| API           | Go 1.27, `net/http` estándar, `log/slog`                                  |
| Base de datos | PostgreSQL (Supabase), `pgx/v5`, `sqlc`, migraciones con `goose`          |
| Montos        | `shopspring/decimal` ↔ `NUMERIC` (nunca `float64`)                        |
| Auth          | Supabase Auth: la API valida el JWT con las claves públicas (JWKS)        |
| Frontend      | Vite + React 19 + TypeScript, TanStack Router + Query, Tailwind v4, Radix |
| Deploy        | API en un contenedor (`backend/Dockerfile`), SPA como sitio estático      |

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
    api/              endpoints: validación, transacciones y DTOs de cada módulo
    assistant/        cliente de Gemini y formato de montos en es-AR
    market/           cotizaciones y noticias: DolarApi, ArgentinaDatos, data912, Finnhub, CoinGecko
    cron/             job diario (foto de la cartera y limpieza), una vez por día
    database/         pool de conexiones y runner de migraciones
    server/           router y cadena de middlewares
    store/            código generado por sqlc (no editar)
```

Decisiones:

- **Solo biblioteca estándar para HTTP:** `net/http` con el router de Go 1.22+ (`GET /v1/assets/{id}`)
  y middlewares propios. No hace falta un framework para una API de este tamaño.
- **SQL escrito a mano, tipado con `sqlc`:** las consultas viven en `db/queries/*.sql` y `sqlc`
  genera las funciones Go. Sin ORM: se ve exactamente qué SQL corre y el compilador avisa si una
  consulta no coincide con el esquema.
- **Dinero con `decimal`, nunca `float64`:** `NUMERIC` en la base, `shopspring/decimal` en Go y
  texto en el JSON.
- **El dominio no sabe de HTTP ni de la base:** `investments`, `budget`, `emergency` y `projection`
  son funciones puras con tests de tabla; `api` las arma con los datos de `store`.
- **La base se protege sola:** todas las tablas tienen RLS deny-all forzado y la API se conecta
  con un rol propio. Un test de integración falla si alguna tabla queda sin RLS.
- **Proveedores externos con stale-while-revalidate:** cada proveedor tiene caché, cupo por minuto,
  reintentos con backoff y un _lease_ en Postgres para que dos requests no lo refresquen a la vez.
- **Config validada al arrancar:** si falta o está mal una variable de entorno, la API no levanta
  y dice cuál es.

## API

Todo lo que está bajo `/v1` exige `Authorization: Bearer <access token de Supabase>` y tiene rate
limit por usuario. Los montos viajan como texto (`"1234.56"`) para no perder precisión, y los
errores siempre tienen la forma `{"error": {"code", "message", "fields"?, "requestId"}}`.

| Método y ruta                                                                                  | Qué hace                                                              |
| ---------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `GET /healthz` · `GET /readyz`                                                                 | El proceso vive · la base responde (públicos)                         |
| `POST /cron/daily`                                                                             | Foto diaria de la cartera y limpieza (con `CRON_SECRET`)              |
| `GET /v1/me`                                                                                   | Usuario autenticado                                                   |
| `GET /v1/home`                                                                                 | Resumen de inicio: cartera, mes y colchón                             |
| `GET /v1/fx?date=&type=`                                                                       | Dólar MEP/CCL/oficial de una fecha (día hábil anterior si hace falta) |
| `GET /v1/portfolio`                                                                            | Cartera valuada, resultado, desvío vs. objetivo e historial           |
| `GET·POST /v1/assets` · `PUT·DELETE /v1/assets/{id}`                                           | ABM de activos                                                        |
| `PATCH /v1/assets/{id}/archive`                                                                | Archivar o reactivar un activo                                        |
| `POST /v1/assets/{id}/ratio-changes` · `DELETE /v1/ratio-changes/{id}`                         | Cambios de ratio de CEDEARs                                           |
| `GET·POST /v1/operations` · `PUT·DELETE /v1/operations/{id}`                                   | Compras y ventas (rechaza ventas mayores a la tenencia)               |
| `GET /v1/brokers`                                                                              | Brokers usados                                                        |
| `PUT /v1/targets`                                                                              | Distribución objetivo (tiene que sumar 100 %)                         |
| `GET /v1/budget?month=`                                                                        | Presupuesto del mes: resumen, reparto, promedio y serie               |
| `POST /v1/budget/entries` · `PUT·DELETE /v1/budget/entries/{id}`                               | Ingresos y gastos                                                     |
| `GET·POST /v1/budget/categories` · `PUT·DELETE /v1/budget/categories/{id}` · `PATCH …/archive` | Categorías                                                            |
| `PUT /v1/budget/rule`                                                                          | Regla de reparto gastos / inversiones / colchón                       |
| `GET /v1/emergency` · `PUT /v1/emergency/settings`                                             | Estado y configuración del fondo de emergencia                        |
| `POST /v1/emergency/balances` · `DELETE /v1/emergency/balances/{id}`                           | Saldos del colchón                                                    |
| `GET /v1/projections` · `POST /v1/projections/simulate`                                        | Punto de partida y simulación a largo plazo                           |
| `POST /v1/projections/scenarios` · `PUT·DELETE /v1/projections/scenarios/{id}`                 | Escenarios guardados                                                  |
| `GET·PATCH /v1/settings`                                                                       | Umbral de desvío, ventana del promedio, perfil y horizonte            |
| `GET /v1/assistant/context` · `POST /v1/assistant/chat`                                        | Contexto financiero y chat con Gemini                                 |

## Frontend

SPA en `frontend/` que solo habla con la API de Go (nunca con la base). Supabase se usa únicamente
para el login: el access token viaja como `Bearer` en cada request.

```
frontend/src/
  main.tsx              arranque: providers, router y cierre de sesión global
  router.tsx            rutas, guardas de sesión, loaders y code splitting por pantalla
  routes/               componente de cada ruta (lee de la caché que precargó el loader)
  lib/api.ts            cliente HTTP: token, errores tipados (ApiError) y errores por campo
  lib/query-client.ts   caché de TanStack Query (reintenta solo ante fallas de red o 5xx)
  features/<módulo>/
    api.ts              queries (queryOptions) y mutaciones contra /v1/...
    components/         pantallas y formularios
  components/           UI compartida (shadcn/Radix), layout y estados de carga y error
```

Decisiones:

- **Loaders + `ensureQueryData`:** cada ruta precarga sus datos antes de renderizar y, con
  `defaultPreload: "intent"`, empieza a pedirlos (junto con el chunk de la pantalla) al pasar el
  mouse por el link.
- **Los cálculos viven en Go:** la proyección la calcula `POST /v1/projections/simulate` (con
  debounce mientras se tipea); el navegador valida y muestra.
- **Después de escribir se invalida toda la caché:** una operación cambia la cartera, el inicio,
  el asistente y las proyecciones a la vez. En una app de un usuario es más simple y seguro que
  mantener a mano qué invalida cada mutación.
- **El estado navegable vive en la URL** (ej. `/presupuesto?mes=2026-10`).
- **Errores de la API → formulario:** los `fields` del error de validación se muestran debajo de
  cada campo; el resto, como toast.

## Correr en local

Requisitos: Go 1.27+ y un Postgres (local o un proyecto de Supabase de desarrollo).

```bash
cd backend
cp .env.example .env          # completá los valores
go run ./cmd/migrate up       # crea las tablas
go run ./cmd/api              # API en http://localhost:8080
```

```bash
cd frontend
cp .env.example .env.local    # URL y anon key de Supabase
npm install
npm run dev                   # http://localhost:5173 (reenvía /v1 a la API)
```

```bash
curl localhost:8080/healthz   # {"status":"ok"}
curl localhost:8080/readyz    # {"status":"ready"} si la base responde
```

## Tests

- **Unitarios (Go):** dominio con tests de tabla, handlers con `httptest` y proveedores de mercado
  con fakes en memoria (sin red ni base).
- **Integración (Go, `-tags integration`):** contra un Postgres real: migraciones de ida y vuelta,
  RLS en todas las tablas, rate limit con hits concurrentes, lease de proveedores y el cron.
- **Frontend:** Vitest para el parseo de montos y el cálculo de rebalanceo del lado del cliente.

```bash
cd backend
go test ./...                                                     # unitarios
TEST_DATABASE_URL=postgres://... go test -tags integration ./...  # contra un Postgres DESCARTABLE

npm --prefix frontend test                                        # frontend
```

Para los de integración alcanza con un Postgres en Docker:

```bash
docker run --rm -d -p 5432:5432 -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=finance_test postgres:17-alpine
TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/finance_test?sslmode=disable" \
  go test -tags integration ./internal/database/...
```

## CI

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) corre en cada push a `main` y en cada PR:

| Job              | Qué verifica                                                                        |
| ---------------- | ----------------------------------------------------------------------------------- |
| Backend (Go)     | `gofmt`, `go mod tidy`, código de `sqlc` al día, `go vet`, tests con `-race`, build |
| Integración      | Tests `-tags integration` contra un contenedor de Postgres 17                       |
| Imagen Docker    | Que el `Dockerfile` compile (no se publica)                                         |
| Frontend (React) | Prettier, ESLint, `tsc`, Vitest y build de producción                               |

Dependabot propone una vez por mes las actualizaciones de Go, npm y GitHub Actions.

## Regenerar el código de la base

```bash
go tool sqlc generate
```
