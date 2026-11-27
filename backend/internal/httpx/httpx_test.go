package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func decodeError(t *testing.T, body io.Reader) errorPayload {
	t.Helper()
	var b errorBody
	if err := json.NewDecoder(body).Decode(&b); err != nil {
		t.Fatalf("respuesta de error ilegible: %v", err)
	}
	return b.Error
}

func TestHandlerFuncMapsErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{"error esperado", NotFound("No existe el activo."), 404, CodeNotFound, "No existe el activo."},
		{"error envuelto", errors.Join(errors.New("ctx"), Conflict("Ya existe.")), 409, CodeConflict, "Ya existe."},
		{"error interno no filtra detalles", errors.New("pq: password authentication failed"), 500, CodeInternal, "Algo salió mal. Probá de nuevo en unos segundos."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := HandlerFunc(func(w http.ResponseWriter, r *http.Request) error { return tt.err })
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, se esperaba %d", rec.Code, tt.wantStatus)
			}
			got := decodeError(t, rec.Body)
			if got.Code != tt.wantCode || got.Message != tt.wantMsg {
				t.Errorf("error = %+v", got)
			}
		})
	}
}

func TestRetryAfterHeader(t *testing.T) {
	h := HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		return TooManyRequests("Esperá.", 1500*time.Millisecond)
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Retry-After"); got != "2" {
		t.Errorf("Retry-After = %q, se esperaba redondeo hacia arriba a 2", got)
	}
}

func TestDecode(t *testing.T) {
	type input struct {
		Name string `json:"name"`
		Qty  int    `json:"qty"`
	}
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"válido", `{"name":"SPY","qty":3}`, ""},
		{"vacío", ``, "vacío"},
		{"mal formado", `{"name":`, "mal formado"},
		{"tipo inválido", `{"qty":"tres"}`, `"qty"`},
		{"campo desconocido", `{"nombre":"x"}`, "desconocido"},
		{"dos objetos", `{"name":"a"}{"name":"b"}`, "un solo objeto"},
		{"demasiado grande", `{"name":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, "demasiado grande"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			var dst input
			err := Decode(httptest.NewRecorder(), r, &dst)
			if tt.wantErr == "" {
				if err != nil || dst.Name != "SPY" || dst.Qty != 3 {
					t.Fatalf("err=%v dst=%+v", err, dst)
				}
				return
			}
			var he *Error
			if !errors.As(err, &he) || !strings.Contains(he.Message, tt.wantErr) {
				t.Fatalf("se esperaba error con %q, se obtuvo %v", tt.wantErr, err)
			}
		})
	}
}

func TestRecover(t *testing.T) {
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") }), WithRequestID, Recover)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec.Body); got.RequestID == "" {
		t.Error("la respuesta debería incluir el request id")
	}
}

func TestRequestID(t *testing.T) {
	var seen string
	h := WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) }))

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Request-ID", "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if seen != "abc-123" || rec.Header().Get("X-Request-ID") != "abc-123" {
		t.Errorf("debería reusar un ID entrante válido, vio %q", seen)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Request-ID", "<script>")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if seen == "<script>" || len(seen) != 16 {
		t.Errorf("debería reemplazar un ID inválido, vio %q", seen)
	}
}

func TestCORS(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := CORS([]string{"https://app.example"})(next)

	preflight := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodOptions, "/v1/me", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := preflight("https://app.example"); rec.Code != http.StatusNoContent ||
		rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example" ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight permitido: status=%d headers=%v", rec.Code, rec.Header())
	}
	if rec := preflight("https://evil.example"); rec.Code != http.StatusForbidden ||
		rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight de origen no permitido: status=%d", rec.Code)
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusTeapot {
		t.Errorf("sin Origin debería pasar al handler, status=%d", rec.Code)
	}
}

func TestLoggerRecordsStatus(t *testing.T) {
	var buf strings.Builder
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/x", nil))
	if !strings.Contains(buf.String(), `"status":201`) {
		t.Errorf("log sin status: %s", buf.String())
	}
}
