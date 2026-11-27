package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// HandlerFunc es un handler que devuelve error en vez de escribirlo: cada handler hace `return err`
// y la traducción a HTTP queda en un solo lugar (WriteError).
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (fn HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := fn(w, r); err != nil {
		WriteError(w, r, err)
	}
}

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"requestId,omitempty"`
}

// WriteError responde un error en el formato estándar {"error": {...}}.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	reqID := RequestID(r.Context())

	var he *Error
	if !errors.As(err, &he) {
		slog.ErrorContext(r.Context(), "error interno", "err", err, "request_id", reqID,
			"method", r.Method, "path", r.URL.Path)
		he = &Error{
			Status:  http.StatusInternalServerError,
			Code:    CodeInternal,
			Message: "Algo salió mal. Probá de nuevo en unos segundos.",
		}
	} else if he.Err != nil || he.Status >= 500 {
		slog.WarnContext(r.Context(), "error esperado con causa", "err", err, "request_id", reqID)
	}

	if he.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(he.RetryAfter.Seconds()))))
	}
	_ = JSON(w, he.Status, errorBody{Error: errorPayload{
		Code:      he.Code,
		Message:   he.Message,
		Fields:    he.Fields,
		RequestID: reqID,
	}})
}

// JSON escribe v como JSON con el status indicado.
func JSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return nil
	}
	return json.NewEncoder(w).Encode(v)
}

// NoContent responde 204.
func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// MaxBodyBytes es el tamaño máximo aceptado para un body JSON.
const MaxBodyBytes = 1 << 20 // 1 MiB

// Decode lee un body JSON en dst. Es estricto: rechaza campos desconocidos, bodies gigantes y basura
// después del objeto. Los errores salen como 400 con un mensaje entendible.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return &Error{Status: http.StatusUnsupportedMediaType, Code: CodeBadRequest, Message: "El body tiene que ser JSON."}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return BadRequest("El body está vacío.")
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return BadRequest("El JSON del body está mal formado.")
		case errors.As(err, &typeErr):
			return BadRequest(fmt.Sprintf("El campo %q tiene un tipo inválido.", typeErr.Field))
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			return BadRequest("Campo desconocido: " + strings.TrimPrefix(err.Error(), "json: unknown field "))
		case errors.As(err, &maxErr):
			return &Error{Status: http.StatusRequestEntityTooLarge, Code: CodeBadRequest, Message: "El body es demasiado grande."}
		default:
			return BadRequest("No se pudo leer el body.")
		}
	}
	if dec.More() {
		return BadRequest("El body tiene que tener un solo objeto JSON.")
	}
	return nil
}
