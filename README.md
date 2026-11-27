# finance-tracker-go

App personal de finanzas (inversiones en CEDEARs, acciones, ETFs y cripto; presupuesto; fondo de
emergencia; proyecciones; asistente con IA) con **backend en Go** y **SPA en React**.

> 🚧 En construcción. Avance por fases:
>
> - [x] **Fase 1:** base del backend (config, HTTP, auth con Supabase, Postgres, migraciones, rate limit)
> - [x] **Fase 2:** lógica de dominio (posiciones, rebalanceo, presupuesto, colchón, proyecciones)
> - [x] **Fase 3:** proveedores de mercado (dólar, BYMA, EE.UU., cripto) con caché, reintentos y cron diario
> - [x] **Fase 4:** API REST de cada módulo y asistente con Gemini
> - [x] **Fase 5:** SPA con Vite + React conectada a la API
> - [ ] Fase 6: CI y documentación

## Stack

| Capa          | Tecnología                                                                 |
| ------------- | -------------------------------------------------------------------------- |
| API           | Go 1.27, `net/http` estándar, `log/slog`                                   |
| Base de datos | PostgreSQL (Supabase), `pgx/v5`, `sqlc`, migraciones con `goose`           |
| Montos        | `shopspring/decimal` ↔ `NUMERIC` (nunca `float64`)                         |
| Auth          | Supabase Auth: la API valida el JWT con las claves públicas (JWKS)         |
| Frontend      | Vite + React 19 + TypeScript, TanStack Router + Query, Tailwind v4, Radix  |
| Deploy        | API en un contenedor (`backend/Dockerfile`), SPA como sitio estático       |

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

## API

Todo lo que está bajo `/v1` exige `Authorization: Bearer <access token de Supabase>` y tiene rate
limit por usuario. Los montos viajan como texto (`"1234.56"`) para no perder precisión, y los
errores siempre tienen la forma `{"error": {"code", "message", "fields"?, "requestId"}}`.

| Método y ruta                                  | Qué hace                                                       |
| ---------------------------------------------- | -------------------------------------------------------------- |
| `GET /healthz` · `GET /readyz`                 | El proceso vive · la base responde (públicos)                  |
| `POST /cron/daily`                             | Foto diaria de la cartera y limpieza (con `CRON_SECRET`)       |
| `GET /v1/me`                                   | Usuario autenticado                                            |
| `GET /v1/home`                                 | Resumen de inicio: cartera, mes y colchón                      |
| `GET /v1/fx?date=&type=`                       | Dólar MEP/CCL/oficial de una fecha (día hábil anterior si hace falta) |
| `GET /v1/portfolio`                            | Cartera valuada, resultado, desvío vs. objetivo e historial    |
| `GET·POST /v1/assets` · `PUT·DELETE /v1/assets/{id}` | ABM de activos                                           |
| `PATCH /v1/assets/{id}/archive`                | Archivar o reactivar un activo                                 |
| `POST /v1/assets/{id}/ratio-changes` · `DELETE /v1/ratio-changes/{id}` | Cambios de ratio de CEDEARs            |
| `GET·POST /v1/operations` · `PUT·DELETE /v1/operations/{id}` | Compras y ventas (rechaza ventas mayores a la tenencia) |
| `GET /v1/brokers`                              | Brokers usados                                                 |
| `PUT /v1/targets`                              | Distribución objetivo (tiene que sumar 100 %)                  |
| `GET /v1/budget?month=`                        | Presupuesto del mes: resumen, reparto, promedio y serie        |
| `POST /v1/budget/entries` · `PUT·DELETE /v1/budget/entries/{id}` | Ingresos y gastos                            |
| `GET·POST /v1/budget/categories` · `PUT·DELETE /v1/budget/categories/{id}` · `PATCH …/archive` | Categorías |
| `PUT /v1/budget/rule`                          | Regla de reparto gastos / inversiones / colchón                |
| `GET /v1/emergency` · `PUT /v1/emergency/settings` | Estado y configuración del fondo de emergencia             |
| `POST /v1/emergency/balances` · `DELETE /v1/emergency/balances/{id}` | Saldos del colchón                       |
| `GET /v1/projections` · `POST /v1/projections/simulate` | Punto de partida y simulación a largo plazo           |
| `POST /v1/projections/scenarios` · `PUT·DELETE /v1/projections/scenarios/{id}` | Escenarios guardados   |
| `GET·PATCH /v1/settings`                       | Umbral de desvío, ventana del promedio, perfil y horizonte     |
| `GET /v1/assistant/context` · `POST /v1/assistant/chat` | Contexto financiero y chat con Gemini                 |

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

```bash
go test ./...                                                 # unitarios
npm --prefix frontend test                                    # unitarios del frontend
TEST_DATABASE_URL=postgres://... go test -tags integration ./...  # contra un Postgres descartable
```

## Regenerar el código de la base

```bash
go tool sqlc generate
```
