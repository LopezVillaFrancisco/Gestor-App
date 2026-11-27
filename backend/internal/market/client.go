// Package market obtiene cotizaciones (CEDEARs, acciones, cripto y dólar) y documentos (perfil y
// noticias) de APIs externas gratuitas, con caché en Postgres para no depender de ellas.
//
// Reglas que sigue todo el paquete:
//   - Nunca se llama a un proveedor sin cupo: el límite por minuto se controla de nuestro lado.
//   - Los errores de un proveedor no rompen la app: se sirve lo último guardado, marcado como viejo.
//   - Las claves de API viajan en headers, nunca en la URL (las URLs terminan en logs).
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Reason clasifica por qué falló una llamada.
type Reason string

const (
	ReasonLocalLimit  Reason = "rate_limited_local"  // sin cupo de nuestro lado: no se llamó
	ReasonRemoteLimit Reason = "rate_limited_remote" // el proveedor respondió 429
	ReasonHTTP        Reason = "http"
	ReasonNetwork     Reason = "network"
	ReasonParse       Reason = "parse"
)

// ProviderError es un error de un proveedor externo.
type ProviderError struct {
	Provider string
	Reason   Reason
	Status   int // 0 si no hubo respuesta HTTP
	Msg      string
}

func (e *ProviderError) Error() string { return fmt.Sprintf("[%s] %s", e.Provider, e.Msg) }

// retryable indica si conviene reintentar: límites remotos, errores 5xx y de red.
func (e *ProviderError) retryable() bool {
	switch e.Reason {
	case ReasonRemoteLimit, ReasonNetwork:
		return true
	case ReasonHTTP:
		return e.Status >= 500
	}
	return false
}

// Quota decide si hay cupo para llamar a un proveedor.
type Quota interface {
	Try(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// Call es una llamada registrada a un proveedor.
type Call struct {
	Provider string
	Endpoint string
	Status   int
	OK       bool
	Latency  time.Duration
	Attempt  int
	Error    string
}

// CallLogger guarda el registro de llamadas (latencia, errores, reintentos).
type CallLogger interface {
	LogCall(ctx context.Context, c Call) error
}

// RetryPolicy configura reintentos y timeout.
type RetryPolicy struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	Timeout    time.Duration
}

// Client hace GET JSON a proveedores con cupo, timeout, reintentos con backoff y registro.
type Client struct {
	HTTP   *http.Client
	Quota  Quota
	Log    CallLogger
	Policy RetryPolicy
	// Sleep espera entre reintentos (en tests se reemplaza para no esperar de verdad).
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient crea un cliente con los defaults de producción.
func NewClient(q Quota, log CallLogger, p RetryPolicy) *Client {
	return &Client{HTTP: &http.Client{}, Quota: q, Log: log, Policy: p, Sleep: sleepCtx}
}

// Request describe una llamada.
type Request struct {
	Provider  string
	PerMinute int
	URL       string
	Headers   map[string]string
	// Endpoint es la etiqueta para el registro. Si está vacía se usa el path de la URL (nunca la
	// query, que puede tener datos sensibles).
	Endpoint string
}

// GetJSON hace la llamada y decodifica la respuesta en dst.
func (c *Client) GetJSON(ctx context.Context, req Request, dst any) error {
	endpoint := req.Endpoint
	if endpoint == "" {
		if u, err := url.Parse(req.URL); err == nil {
			endpoint = u.Path
		}
	}

	var last *ProviderError
	for attempt := 0; attempt <= c.Policy.MaxRetries; attempt++ {
		ok, err := c.Quota.Try(ctx, "ext:"+req.Provider, req.PerMinute, time.Minute)
		if err != nil {
			return err
		}
		if !ok {
			return &ProviderError{Provider: req.Provider, Reason: ReasonLocalLimit, Msg: "cupo local por minuto agotado"}
		}

		retryAfter, perr := c.do(ctx, req, endpoint, attempt, dst)
		if perr == nil {
			return nil
		}
		last = perr
		if !perr.retryable() || attempt == c.Policy.MaxRetries {
			break
		}
		if err := c.Sleep(ctx, Backoff(attempt, c.Policy.BaseDelay, c.Policy.MaxDelay, retryAfter)); err != nil {
			return err
		}
	}
	return last
}

// do hace un intento. Devuelve el Retry-After del proveedor (o -1) y el error, si hubo.
func (c *Client) do(ctx context.Context, req Request, endpoint string, attempt int, dst any) (time.Duration, *ProviderError) {
	ctx, cancel := context.WithTimeout(ctx, c.Policy.Timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return -1, &ProviderError{Provider: req.Provider, Reason: ReasonNetwork, Msg: "URL inválida: " + err.Error()}
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "finance-tracker/1.0")
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	started := time.Now()
	call := Call{Provider: req.Provider, Endpoint: endpoint, Attempt: attempt}
	defer func() { c.logCall(ctx, call) }()

	res, err := c.HTTP.Do(httpReq)
	call.Latency = time.Since(started)
	if err != nil {
		call.Error = err.Error()
		return -1, &ProviderError{Provider: req.Provider, Reason: ReasonNetwork, Msg: "error de red: " + err.Error()}
	}
	defer res.Body.Close()
	call.Status = res.StatusCode

	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) // reusar la conexión
		reason := ReasonHTTP
		if res.StatusCode == http.StatusTooManyRequests {
			reason = ReasonRemoteLimit
		}
		return parseRetryAfter(res.Header.Get("Retry-After"), time.Now()),
			&ProviderError{Provider: req.Provider, Reason: reason, Status: res.StatusCode, Msg: "HTTP " + strconv.Itoa(res.StatusCode)}
	}

	if err := json.NewDecoder(io.LimitReader(res.Body, 10<<20)).Decode(dst); err != nil {
		call.Error = err.Error()
		return -1, &ProviderError{Provider: req.Provider, Reason: ReasonParse, Status: res.StatusCode, Msg: "respuesta inesperada: " + err.Error()}
	}
	call.OK = true
	return -1, nil
}

func (c *Client) logCall(ctx context.Context, call Call) {
	if c.Log == nil {
		return
	}
	if len(call.Error) > 500 {
		call.Error = call.Error[:500]
	}
	// El registro nunca rompe la llamada; se usa un contexto propio por si el de la request venció.
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := c.Log.LogCall(logCtx, call); err != nil {
		slog.DebugContext(ctx, "no se pudo registrar la llamada", "provider", call.Provider, "err", err)
	}
}

// Backoff es la espera antes del reintento attempt (desde 0): exponencial con jitter de ±25 % y
// tope. Si el proveedor mandó Retry-After (>= 0), se respeta (con el mismo tope).
func Backoff(attempt int, base, maxDelay, retryAfter time.Duration) time.Duration {
	if retryAfter >= 0 {
		return min(maxDelay, retryAfter)
	}
	exp := min(float64(maxDelay), float64(base)*math.Pow(2, float64(attempt)))
	jitter := exp * 0.25 * (rand.Float64()*2 - 1)
	return time.Duration(max(0, exp+jitter))
}

// parseRetryAfter lee el header en segundos o como fecha HTTP. Devuelve -1 si no vino o es inválido.
func parseRetryAfter(h string, now time.Time) time.Duration {
	if h == "" {
		return -1
	}
	if s, err := strconv.Atoi(h); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(0, t.Sub(now))
	}
	return -1
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// IsStatus indica si err es un ProviderError con ese status HTTP.
func IsStatus(err error, status int) bool {
	var pe *ProviderError
	return errors.As(err, &pe) && pe.Status == status
}
