package market

import (
	"context"
	"log/slog"
	"time"
)

// leaseDuration es cuánto puede tardar un refresco antes de que otra request lo pueda reintentar.
const leaseDuration = 30 * time.Second

// RefreshResult dice qué pasó con un intento de refresco.
type RefreshResult struct {
	Refreshed bool
	// Err es el error del refresco, si lo hubo. No se propaga: el llamador sirve lo guardado.
	Err error
}

// RefreshIfStale implementa stale-while-revalidate con lease: si los datos del proveedor vencieron
// y esta request consigue el lease, ejecuta refresh. Si otra request ya está refrescando, o el
// caché está fresco, no hace nada y se sirve lo guardado.
func RefreshIfStale(ctx context.Context, s StateStore, provider string, ttl time.Duration, now func() time.Time, refresh func(context.Context) error) RefreshResult {
	last, err := s.LastSuccess(ctx, provider)
	if err != nil {
		return RefreshResult{Err: err}
	}
	if last != nil && now().Sub(*last) <= ttl {
		return RefreshResult{}
	}

	got, err := s.AcquireLease(ctx, provider, leaseDuration)
	if err != nil || !got {
		return RefreshResult{Err: err}
	}

	if err := refresh(ctx); err != nil {
		if mErr := s.MarkFailure(ctx, provider, truncate(err.Error(), 500)); mErr != nil {
			slog.WarnContext(ctx, "no se pudo registrar el fallo del proveedor", "provider", provider, "err", mErr)
		}
		slog.WarnContext(ctx, "refresco de proveedor fallido; se sirve lo guardado", "provider", provider, "err", err)
		return RefreshResult{Err: err}
	}
	if err := s.MarkSuccess(ctx, provider); err != nil {
		return RefreshResult{Refreshed: true, Err: err}
	}
	return RefreshResult{Refreshed: true}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
