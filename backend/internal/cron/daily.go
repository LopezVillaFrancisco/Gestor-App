// Package cron contiene las tareas programadas. Hoy hay una sola: el job diario, que se dispara con
// un POST protegido por secreto (desde GitHub Actions, el cron de la plataforma o a mano).
package cron

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
)

// Snapshot es la foto diaria de la cartera, para el gráfico de evolución.
type Snapshot struct {
	TotalUSD    decimal.Decimal
	InvestedUSD decimal.Decimal
	MEP         decimal.Decimal
	Holdings    []SnapshotHolding
	// StaleQuotes indica que algún precio no se pudo actualizar.
	StaleQuotes bool
}

// SnapshotHolding es una posición dentro de la foto.
type SnapshotHolding struct {
	AssetID  string          `json:"assetId"`
	Symbol   string          `json:"symbol"`
	Quantity decimal.Decimal `json:"quantity"`
	ValueUSD decimal.Decimal `json:"valueUsd"`
}

// Snapshotter arma la foto de la cartera (lo implementa el módulo de inversiones).
type Snapshotter interface {
	Snapshot(ctx context.Context) (Snapshot, error)
}

// Store es lo que el job necesita de la base.
type Store interface {
	// StartRun marca el inicio del job del día. Devuelve false si ya corrió bien hoy o si hay otra
	// ejecución en curso.
	StartRun(ctx context.Context, job string, date calendar.Date) (bool, error)
	FinishRun(ctx context.Context, job string, date calendar.Date, ok bool, detail json.RawMessage) error
	SaveSnapshot(ctx context.Context, date calendar.Date, s Snapshot) error
	PurgeRateLimitBuckets(ctx context.Context, olderThan time.Duration) (int64, error)
	PurgeProviderCalls(ctx context.Context, before time.Time) (int64, error)
}

// Daily es el job diario:
//  1. guarda la foto de la cartera (gráfico de evolución);
//  2. limpia ventanas de rate limit vencidas y el registro viejo de llamadas a proveedores.
//
// Corre como mucho una vez por día con éxito. Además, cada ejecución mantiene activo el proyecto
// de Supabase (el plan gratis se pausa tras 7 días sin uso).
type Daily struct {
	store         Store
	snapshots     Snapshotter
	callRetention time.Duration
	now           func() time.Time
}

// NewDaily crea el job.
func NewDaily(s Store, snap Snapshotter, providerCallRetention time.Duration) *Daily {
	return &Daily{store: s, snapshots: snap, callRetention: providerCallRetention, now: time.Now}
}

const jobName = "daily"

// Result es el resultado de una ejecución.
type Result struct {
	Skipped bool           `json:"skipped,omitempty"`
	Reason  string         `json:"reason,omitempty"`
	OK      bool           `json:"ok"`
	Detail  map[string]any `json:"detail,omitempty"`
}

// Run ejecuta el job. Cada tarea es independiente: si una falla, las demás corren igual y el
// resultado queda como fallido (y se puede reintentar ese mismo día).
func (d *Daily) Run(ctx context.Context) (Result, error) {
	today := calendar.TodayAt(d.now())
	started, err := d.store.StartRun(ctx, jobName, today)
	if err != nil {
		return Result{}, err
	}
	if !started {
		return Result{Skipped: true, OK: true, Reason: "Ya se ejecutó hoy o hay otra ejecución en curso."}, nil
	}

	detail := map[string]any{}
	ok := true

	if snap, err := d.snapshots.Snapshot(ctx); err != nil {
		ok = false
		detail["snapshotError"] = err.Error()
	} else if err := d.store.SaveSnapshot(ctx, today, snap); err != nil {
		ok = false
		detail["snapshotError"] = err.Error()
	} else {
		detail["snapshot"] = map[string]any{
			"totalUsd": snap.TotalUSD, "holdings": len(snap.Holdings), "staleQuotes": snap.StaleQuotes,
		}
	}

	buckets, err1 := d.store.PurgeRateLimitBuckets(ctx, 48*time.Hour)
	calls, err2 := d.store.PurgeProviderCalls(ctx, d.now().Add(-d.callRetention))
	if err1 != nil || err2 != nil {
		ok = false
		detail["cleanupError"] = firstError(err1, err2).Error()
	} else {
		detail["cleanup"] = map[string]int64{"buckets": buckets, "providerCalls": calls}
	}

	raw, _ := json.Marshal(detail)
	// Se registra el final aunque el request se haya cancelado: si no, el job quedaría "en curso".
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := d.store.FinishRun(finishCtx, jobName, today, ok, raw); err != nil {
		return Result{}, err
	}
	return Result{OK: ok, Detail: detail}, nil
}

func firstError(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// Handler expone el job como POST protegido con "Authorization: Bearer <CRON_SECRET>".
func Handler(secret string, d *Daily) http.Handler {
	expected := []byte("Bearer " + secret)
	return httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		got := []byte(strings.TrimSpace(r.Header.Get("Authorization")))
		// Comparación en tiempo constante: no filtra el secreto por diferencias de tiempo.
		if subtle.ConstantTimeCompare(got, expected) != 1 {
			return httpx.Unauthorized("No autorizado.")
		}

		res, err := d.Run(r.Context())
		if err != nil {
			return err
		}
		status := http.StatusOK
		if !res.OK {
			status = http.StatusInternalServerError
			slog.ErrorContext(r.Context(), "el job diario terminó con errores", "detail", res.Detail)
		}
		return httpx.JSON(w, status, res)
	})
}
