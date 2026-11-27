// Package assistant contiene el cliente de Gemini y los textos del asistente financiero.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
)

// Role es quién escribió un mensaje.
type Role string

const (
	User  Role = "user"
	Model Role = "model"
)

// Message es un mensaje de la conversación.
type Message struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
}

// Source es una fuente citada (solo con búsqueda web).
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Reply es la respuesta del modelo.
type Reply struct {
	Text    string   `json:"text"`
	Sources []Source `json:"sources"`
	Model   string   `json:"model"`
}

// Gemini es el cliente de la API de Gemini (Google AI Studio).
type Gemini struct {
	APIKey string
	Model  string
	// WebSearch activa la búsqueda en Google. No entra en el plan gratis de la API.
	WebSearch bool
	BaseURL   string
	HTTP      *http.Client
	Log       market.CallLogger
}

// NewGemini crea el cliente.
func NewGemini(apiKey, model string, webSearch bool, log market.CallLogger) *Gemini {
	return &Gemini{
		APIKey: apiKey, Model: model, WebSearch: webSearch, Log: log,
		BaseURL: "https://generativelanguage.googleapis.com/v1beta/models",
		// El modelo puede tardar varios segundos, más con búsqueda web.
		HTTP: &http.Client{Timeout: 55 * time.Second},
	}
}

const noSearchNote = "\n\nNo tenés búsqueda web en esta conversación: basate en el <contexto> (incluye noticias recientes de Finnhub) y en lo que sabés. Si te piden datos actuales que no están en el contexto, aclaralo y no inventes."

type part struct {
	Text string `json:"text"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

type request struct {
	SystemInstruction content          `json:"systemInstruction"`
	Contents          []content        `json:"contents"`
	Tools             []map[string]any `json:"tools,omitempty"`
}

type response struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason      string `json:"finishReason"`
		GroundingMetadata struct {
			GroundingChunks []struct {
				Web *struct {
					URI   string `json:"uri"`
					Title string `json:"title"`
				} `json:"web"`
			} `json:"groundingChunks"`
		} `json:"groundingMetadata"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

// Ask le hace una pregunta al modelo con el contexto financiero como instrucción de sistema.
// Los errores salen como *httpx.Error con un mensaje apto para mostrar.
func (g *Gemini) Ask(ctx context.Context, finContext string, history []Message, question string) (Reply, error) {
	system := SystemInstructions
	if !g.WebSearch {
		system += noSearchNote
	}
	body := request{SystemInstruction: content{Parts: []part{{Text: system + "\n\n" + finContext}}}}
	for _, m := range history {
		body.Contents = append(body.Contents, content{Role: string(m.Role), Parts: []part{{Text: m.Text}}})
	}
	body.Contents = append(body.Contents, content{Role: string(User), Parts: []part{{Text: question}}})
	if g.WebSearch {
		body.Tools = []map[string]any{{"google_search": map[string]any{}}}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Reply{}, err
	}

	endpoint := fmt.Sprintf("%s/%s:generateContent", g.BaseURL, url.PathEscape(g.Model))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.APIKey) // la clave en header, nunca en la URL

	started := time.Now()
	call := market.Call{Provider: "gemini", Endpoint: "generateContent", Attempt: 1}
	defer func() {
		call.Latency = time.Since(started)
		if g.Log != nil {
			_ = g.Log.LogCall(context.WithoutCancel(ctx), call)
		}
	}()

	res, err := g.HTTP.Do(req)
	if err != nil {
		call.Error = err.Error()
		return Reply{}, httpx.Unavailable("No pudimos contactar a Gemini. Probá de nuevo en unos segundos.", err)
	}
	defer res.Body.Close()
	call.Status = res.StatusCode

	if res.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		call.Error = string(detail)
		switch res.StatusCode {
		case http.StatusTooManyRequests:
			return Reply{}, httpx.TooManyRequests("Gemini está limitando las consultas (cuota de la API). Probá en un rato.", time.Minute)
		case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound:
			return Reply{}, httpx.Unavailable("Gemini rechazó la consulta: revisá GEMINI_API_KEY y GEMINI_MODEL.", fmt.Errorf("HTTP %d", res.StatusCode))
		}
		return Reply{}, httpx.Unavailable("Gemini no respondió bien. Probá de nuevo en unos segundos.", fmt.Errorf("HTTP %d", res.StatusCode))
	}

	var parsed response
	if err := json.NewDecoder(io.LimitReader(res.Body, 5<<20)).Decode(&parsed); err != nil {
		call.Error = "respuesta inesperada: " + err.Error()
		return Reply{}, httpx.Unavailable("Gemini devolvió una respuesta inesperada.", err)
	}
	call.OK = true
	return toReply(parsed, g.Model)
}

func toReply(r response, model string) (Reply, error) {
	if len(r.Candidates) == 0 {
		if r.PromptFeedback.BlockReason != "" {
			return Reply{}, httpx.BadRequest("Gemini no quiso responder esa consulta. Probá reformularla.")
		}
		return Reply{}, httpx.Unavailable("Gemini no devolvió texto. Probá de nuevo.", nil)
	}
	c := r.Candidates[0]
	var sb strings.Builder
	for _, p := range c.Content.Parts {
		sb.WriteString(p.Text)
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		if c.FinishReason == "SAFETY" {
			return Reply{}, httpx.BadRequest("Gemini no quiso responder esa consulta. Probá reformularla.")
		}
		return Reply{}, httpx.Unavailable("Gemini no devolvió texto. Probá de nuevo.", nil)
	}

	sources := []Source{}
	seen := map[string]bool{}
	for _, ch := range c.GroundingMetadata.GroundingChunks {
		if ch.Web == nil || seen[ch.Web.URI] {
			continue
		}
		seen[ch.Web.URI] = true
		title := ch.Web.Title
		if title == "" {
			title = ch.Web.URI
		}
		sources = append(sources, Source{Title: title, URL: ch.Web.URI})
	}
	return Reply{Text: text, Sources: sources, Model: model}, nil
}
