package app

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xkrfer/kairo/internal/i18n"
)

func TestModelOCRUsesVisionModelAndRejectsPartialResponses(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(data), `"model":"vision"`) || !strings.Contains(string(data), "data:image/png;base64,") {
			t.Error("unexpected OCR payload")
		}
		if strings.HasPrefix(r.URL.Path, "/redirect/") {
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			_, _ = io.WriteString(w, `data: {"type":"response.output_text.delta","delta":"hello world"}`+"\n")
			if strings.HasPrefix(r.URL.Path, "/cut/") {
				_, _ = io.WriteString(w, "data: {\"type\":\"response.incomplete\"}\ndata: [DONE]\n")
			} else {
				_, _ = io.WriteString(w, "data: {\"type\":\"response.completed\"}\n")
			}
			return
		}
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"hello"}}]}`+"\n")
		switch r.URL.Path {
		case "/v1/chat/completions":
			_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":" world"},"finish_reason":"stop"}]}`+"\n")
		case "/length/v1/chat/completions":
			_, _ = io.WriteString(w, `data: {"choices":[{"finish_reason":"length"}]}`+"\ndata: [DONE]\n")
		case "/cut/v1/chat/completions": // clean EOF after a partial answer
		default:
			t.Error("redirect followed or unexpected OCR endpoint", r.URL.Path)
		}
	}))
	defer server.Close()
	c := &Coordinator{aiHTTP: server.Client(), bundle: i18n.NewManager("en", nil)}
	img := image.NewNRGBA(image.Rect(0, 0, 20, 12))
	cfg := DefaultConfig()
	cfg.OCREngine = "missing/vision"
	cfg.Models = []ModelConfig{
		{ID: "demo/vision", Name: "Demo", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: server.URL, Model: "vision", Vision: true},
		{ID: "demo/plain", Name: "Demo", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: server.URL, Model: "plain"},
	}
	ignore := func(string) {}
	if text, msg := c.modelOCR(t.Context(), cfg, img, ignore); text != "" || msg != i18n.PanelOCRFailed || calls.Load() != 0 {
		t.Fatal("missing model submitted image")
	}
	cfg.OCREngine = "demo/vision"
	c.cfg = cfg
	if choices := c.ocrEngines(); len(choices) != 2 || choices[1].ID != "demo/vision" || choices[1].Endpoint != server.URL || !strings.Contains(choices[1].Label, "Demo / vision") {
		t.Fatal(choices)
	}
	for _, tc := range []struct {
		kind, path string
		success    bool
	}{
		{ProviderOpenAI, "", true}, {ProviderOpenAI, "/cut", false}, {ProviderOpenAI, "/length", false}, {ProviderOpenAI, "/redirect", false},
		{ProviderResponses, "", true}, {ProviderResponses, "/cut", false},
	} {
		cfg.Models[0].Protocol = tc.kind
		cfg.Models[0].BaseURL = server.URL + tc.path
		before := calls.Load()
		text, msg := c.modelOCR(t.Context(), cfg, img, ignore)
		if calls.Load() != before+1 || (tc.success && (text != "hello world" || msg != "")) || (!tc.success && (text != "" || msg != i18n.PanelOCRFailed)) {
			t.Fatal(tc, text, msg)
		}
	}
}
