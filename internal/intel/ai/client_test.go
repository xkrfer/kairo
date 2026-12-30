package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckRequiresTextReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/responses" {
			_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n"))
		}
		_, _ = w.Write([]byte("data: [DONE]\n"))
	}))
	defer srv.Close()
	if err := NewClient(srv.URL, ProviderOpenAI, "test", srv.Client()).Check(context.Background()); err == nil {
		t.Fatal("empty stream passed check")
	}
	if err := NewClient(srv.URL, ProviderResponses, "test", srv.Client()).Check(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestResponsesSSEStream(t *testing.T) {
	var gotPath string
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Hel\"}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = w.Write([]byte("event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"lo\"}\n\n"))
		_, _ = w.Write([]byte("event: response.completed\ndata: {\"type\":\"response.completed\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClientWithKey(srv.URL, ProviderResponses, "gpt-4.1-mini", "sk-test", srv.Client())
	var out strings.Builder
	err := client.StreamChat(context.Background(), []Message{
		{Role: "system", Content: "be helpful"},
		{Role: "user", Content: "hi", Images: []string{"aW1n"}},
	}, func(delta string) error {
		out.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if out.String() != "Hello" {
		t.Fatalf("stream = %q", out.String())
	}
	if gotBody["model"] != "gpt-4.1-mini" || gotBody["stream"] != true || gotBody["instructions"] != "be helpful" {
		t.Fatalf("body = %#v", gotBody)
	}
	inputs := gotBody["input"].([]any)
	item := inputs[0].(map[string]any)
	parts := item["content"].([]any)
	if len(parts) != 2 {
		t.Fatalf("parts = %#v", parts)
	}
	imgPart := parts[1].(map[string]any)
	if imgPart["type"] != "input_image" || !strings.HasPrefix(imgPart["image_url"].(string), "data:image/png;base64,aW1n") {
		t.Fatalf("image part = %#v", imgPart)
	}
}

func TestOpenAICompatibleSSEStream(t *testing.T) {
	var gotPath string
	var gotContentType string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"A\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"B\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient(srv.URL+"/v1", ProviderOpenAI, "gpt-4o-mini", srv.Client())
	var out strings.Builder
	err := client.StreamChat(context.Background(), []Message{
		{Role: "user", Content: "describe", Images: []string{"YWJj"}},
	}, func(delta string) error {
		out.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotContentType != "application/json" {
		t.Fatalf("content-type = %q", gotContentType)
	}
	if out.String() != "AB" {
		t.Fatalf("stream = %q", out.String())
	}
	msgs := gotBody["messages"].([]any)
	content := msgs[0].(map[string]any)["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content parts = %#v", content)
	}
	imgPart := content[1].(map[string]any)
	url := imgPart["image_url"].(map[string]any)["url"]
	if !strings.HasPrefix(url.(string), "data:image/png;base64,YWJj") {
		t.Fatalf("image url = %v", url)
	}
}

func TestStreamServerErrorDoesNotLeakPrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error: secret-prompt-text", http.StatusInternalServerError)
	}))
	defer srv.Close()
	client := NewClient(srv.URL, ProviderOpenAI, "m", srv.Client())
	err := client.StreamChat(context.Background(), []Message{{Role: "user", Content: "TOP-SECRET-SCREEN"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "TOP-SECRET-SCREEN") || strings.Contains(err.Error(), "secret-prompt-text") {
		t.Fatalf("error leaked data: %v", err)
	}
}

func TestStreamInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("data: not-json\n\n"))
	}))
	defer srv.Close()
	client := NewClient(srv.URL, ProviderOpenAI, "m", srv.Client())
	err := client.StreamChat(context.Background(), []Message{{Role: "user", Content: "x"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid stream JSON") {
		t.Fatalf("err = %v", err)
	}
}

func TestStreamContextCancel(t *testing.T) {
	serverDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(serverDone)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := NewClient(srv.URL, ProviderOpenAI, "m", srv.Client())
	gotTokens := 0
	start := time.Now()
	err := client.StreamChat(ctx, []Message{{Role: "user", Content: "x"}}, func(delta string) error {
		gotTokens++
		cancel()
		return nil
	})
	elapsed := time.Since(start)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if gotTokens != 1 {
		t.Fatalf("tokens = %d", gotTokens)
	}
	if elapsed > time.Second {
		t.Fatalf("cancel took too long: %v", elapsed)
	}
	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server did not observe cancellation")
	}
}

func TestBreakCheckStreamCancelGuard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(800 * time.Millisecond):
		}
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"late\"}}]}\n\n"))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	client := NewClient(srv.URL, ProviderOpenAI, "m", srv.Client())
	var got []string
	err := client.StreamChat(ctx, []Message{{Role: "user", Content: "x"}}, func(delta string) error {
		got = append(got, delta)
		cancel()
		return nil
	})
	if len(got) != 1 || got[0] != "first" {
		t.Fatalf("tokens = %v", got)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel guard broken: err = %v", err)
	}
}

func TestEndpointResolution(t *testing.T) {
	cases := []struct {
		base, provider, want string
	}{
		{"https://api.openai.com", "", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/", "openai", "https://api.openai.com/v1/chat/completions"},
		{"http://localhost:8080/v1", "openai", "http://localhost:8080/v1/chat/completions"},
		{"https://open.bigmodel.cn/api/paas/v4", "openai", "https://open.bigmodel.cn/api/paas/v4/chat/completions"},
		{"https://open.bigmodel.cn/api/paas/v4/chat/completions/", "openai", "https://open.bigmodel.cn/api/paas/v4/chat/completions"},
		{"https://example.com/proxy/v12/", "responses", "https://example.com/proxy/v12/responses"},
		{"https://example.com/v4/proxy", "openai", "https://example.com/v4/proxy/v1/chat/completions"},
		{"https://api.openai.com", "responses", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1", "responses", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1/responses", "responses", "https://api.openai.com/v1/responses"},
		{"https://api.anthropic.com", "anthropic", "https://api.anthropic.com/v1/messages"},
		{"https://api.anthropic.com/v1", "anthropic", "https://api.anthropic.com/v1/messages"},
		{"https://api.anthropic.com/v1/messages", "anthropic", "https://api.anthropic.com/v1/messages"},
		{"", "anthropic", "https://api.anthropic.com/v1/messages"},
	}
	for _, tc := range cases {
		c := NewClient(tc.base, tc.provider, "m", nil)
		if got := c.Endpoint(); got != tc.want {
			t.Errorf("Endpoint(%q,%q) = %q, want %q", tc.base, tc.provider, got, tc.want)
		}
	}
}

func TestDefaultHTTPClientHasTimeoutsButNoStreamDeadline(t *testing.T) {
	c := NewDefaultHTTPClient()
	if c.Timeout != 0 {
		t.Fatalf("client timeout = %v, want 0 for streaming", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T", c.Transport)
	}
	if tr.ResponseHeaderTimeout <= 0 || tr.TLSHandshakeTimeout <= 0 {
		t.Fatalf("missing transport timeouts: %#v", tr)
	}
}

func TestAnthropicSSEStream(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\"}\n\n"))
		_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hel\"}}\n\n"))
		_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n"))
		_, _ = w.Write([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n"))
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClientWithKey(srv.URL, ProviderAnthropic, "claude-sonnet-4-5", "sk-ant-test", srv.Client())
	var out strings.Builder
	err := client.StreamComplete(context.Background(), []Message{
		{Role: "system", Content: "be concise"},
		{Role: "user", Content: "hi", Images: []string{"aW1n"}},
	}, func(delta string) error {
		out.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/messages" || gotKey != "sk-ant-test" || gotVersion != AnthropicVersion {
		t.Fatalf("request = %s key=%q ver=%q", gotPath, gotKey, gotVersion)
	}
	if out.String() != "Hello" {
		t.Fatalf("stream = %q", out.String())
	}
	if gotBody["model"] != "claude-sonnet-4-5" || gotBody["system"] != "be concise" || gotBody["stream"] != true {
		t.Fatalf("body = %#v", gotBody)
	}
	msgs := gotBody["messages"].([]any)
	blocks := msgs[0].(map[string]any)["content"].([]any)
	if len(blocks) != 2 || blocks[0].(map[string]any)["type"] != "image" || blocks[1].(map[string]any)["type"] != "text" {
		t.Fatalf("blocks = %#v", blocks)
	}
}
