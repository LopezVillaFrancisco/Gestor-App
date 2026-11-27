package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
)

func TestNumberFormat(t *testing.T) {
	d := decimal.RequireFromString
	tests := []struct {
		got, want string
	}{
		{USD(d("1234.567")), "US$ 1.234,57"},
		{USD(d("0")), "US$ 0,00"},
		{USD(d("-50.5")), "US$ -50,50"},
		{ARS(d("1234567.89")), "$ 1.234.568"},
		{ARS(d("999")), "$ 999"},
		{Pct(d("12.345"), 1, true), "+12,3 %"},
		{Pct(d("-3.2"), 1, true), "-3,2 %"},
		{Pct(d("0.04"), 1, true), "0,0 %"},
		{Number(d("-0.001"), 2), "0,00"}, // sin "-0,00"
		{Number(d("1000000"), 0), "1.000.000"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%q, se esperaba %q", tt.got, tt.want)
		}
	}
}

// fakeGemini responde como la API real y guarda el último body recibido.
func fakeGemini(t *testing.T, status int, body string) (*Gemini, *request) {
	t.Helper()
	var got request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "clave" || strings.Contains(r.URL.RawQuery, "clave") {
			t.Error("la clave tiene que ir en el header y nunca en la URL")
		}
		if !strings.HasSuffix(r.URL.Path, "/gemini-test:generateContent") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	g := NewGemini("clave", "gemini-test", false, nil)
	g.BaseURL = srv.URL
	return g, &got
}

func TestAsk(t *testing.T) {
	g, sent := fakeGemini(t, 200, `{"candidates":[{"content":{"parts":[{"text":"Tu cartera "},{"text":"va bien."}]},"finishReason":"STOP"}]}`)
	history := []Message{{Role: User, Text: "hola"}, {Role: Model, Text: "¿en qué te ayudo?"}}

	reply, err := g.Ask(context.Background(), "<contexto>...</contexto>", history, "¿Cómo estoy?")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Text != "Tu cartera va bien." || reply.Model != "gemini-test" || reply.Sources == nil {
		t.Errorf("respuesta = %+v", reply)
	}
	if len(sent.Contents) != 3 || sent.Contents[2].Parts[0].Text != "¿Cómo estoy?" || sent.Contents[1].Role != "model" {
		t.Errorf("conversación enviada = %+v", sent.Contents)
	}
	sys := sent.SystemInstruction.Parts[0].Text
	if !strings.Contains(sys, "<contexto>") || !strings.Contains(sys, "No tenés búsqueda web") || sent.Tools != nil {
		t.Errorf("instrucción de sistema sin contexto o sin la aclaración de búsqueda: %q", sys)
	}
}

func TestAskWithWebSearchReturnsSources(t *testing.T) {
	g, sent := fakeGemini(t, 200, `{"candidates":[{"content":{"parts":[{"text":"SPY subió."}]},
		"groundingMetadata":{"groundingChunks":[
			{"web":{"uri":"https://a.com","title":"A"}},
			{"web":{"uri":"https://a.com","title":"A"}},
			{"web":{"uri":"https://b.com"}}]}}]}`)
	g.WebSearch = true

	reply, err := g.Ask(context.Background(), "", nil, "¿SPY?")
	if err != nil {
		t.Fatal(err)
	}
	if len(sent.Tools) != 1 {
		t.Error("con búsqueda web se manda la herramienta google_search")
	}
	if len(reply.Sources) != 2 || reply.Sources[1].Title != "https://b.com" {
		t.Errorf("fuentes sin duplicados y con título por defecto: %+v", reply.Sources)
	}
}

func TestAskErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantStatus int
	}{
		{"cuota agotada", 429, `{}`, http.StatusTooManyRequests},
		{"clave inválida", 403, `{}`, http.StatusServiceUnavailable},
		{"bloqueada por seguridad", 200, `{"promptFeedback":{"blockReason":"SAFETY"}}`, http.StatusBadRequest},
		{"sin texto", 200, `{"candidates":[{"content":{"parts":[]}}]}`, http.StatusServiceUnavailable},
		{"JSON roto", 200, `{`, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, _ := fakeGemini(t, tt.status, tt.body)
			_, err := g.Ask(context.Background(), "", nil, "?")
			var he *httpx.Error
			if !errors.As(err, &he) || he.Status != tt.wantStatus {
				t.Fatalf("err = %v, se esperaba status %d", err, tt.wantStatus)
			}
		})
	}
}
