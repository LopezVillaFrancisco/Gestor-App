# syntax=docker/dockerfile:1

# ── Build: compila binarios estáticos (sin cgo) ──
FROM golang:1.27-alpine AS build
WORKDIR /src

# Primero solo los módulos: esta capa se cachea mientras go.mod/go.sum no cambien.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ── Runtime: imagen mínima, sin shell, usuario sin privilegios ──
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
USER nonroot:nonroot
ENV APP_ENV=production
EXPOSE 8080
ENTRYPOINT ["/app/api"]
