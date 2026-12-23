package translate

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLanguageDetectionAndTargetResolution(t *testing.T) {
	if src, dst := ResolveLanguages("漢字", LanguageJA, LanguageAuto); src != LanguageJA || dst != LanguageZhCN {
		t.Fatalf("corrected Japanese auto: %s -> %s", src, dst)
	}
	if src, dst := ResolveLanguages("Gift", LanguageDE, LanguageFR); src != LanguageDE || dst != LanguageFR {
		t.Fatalf("manual language pair: %s -> %s", src, dst)
	}
	if src, dst := ResolveTarget("東京都立大学の研究所", LanguageAuto); src != LanguageJA || dst != LanguageZhCN {
		t.Fatalf("Japanese auto: %s -> %s", src, dst)
	}
	if got := DetectLanguage("这是一个中文句子"); got != LanguageZhCN {
		t.Fatalf("Chinese detection = %q", got)
	}
	if got := DetectLanguage("Hello world, translate this."); got != LanguageEN {
		t.Fatalf("English detection = %q", got)
	}
	src, tgt := ResolveTarget("你好世界", LanguageAuto)
	if src != LanguageZhCN || tgt != LanguageEN {
		t.Fatalf("auto zh -> %q/%q, want zh-CN/en", src, tgt)
	}
	src, tgt = ResolveTarget("Hello world", LanguageAuto)
	if src != LanguageEN || tgt != LanguageZhCN {
		t.Fatalf("auto en -> %q/%q, want en/zh-CN", src, tgt)
	}
	_, tgt = ResolveTarget("Hello world", LanguageZhCN)
	if tgt != LanguageZhCN {
		t.Fatalf("explicit target = %q, want zh-CN", tgt)
	}
	_, tgt = ResolveTarget("你好世界", Language("en"))
	if tgt != LanguageEN {
		t.Fatalf("explicit target = %q, want en", tgt)
	}
}

func TestResponsesStreamingTranslation(t *testing.T) {
	var gotPath string
	var gotInstructions string
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var body struct {
			Instructions string `json:"instructions"`
			Input        []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		gotInstructions = body.Instructions
		if len(body.Input) > 0 {
			gotUser = body.Input[0].Content
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hello \"}\n\n"))
		_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"world\"}\n\n"))
		_, _ = w.Write([]byte("data: {\"type\":\"response.completed\"}\n\n"))
	}))
	defer srv.Close()
	provider := NewLLMProvider(srv.URL, "responses", "gpt-4.1-mini", srv.Client())
	var streamed strings.Builder
	res, err := provider.Translate(context.Background(), "你好世界", LanguageAuto, func(delta string) error {
		streamed.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("path = %q", gotPath)
	}
	if res.Source != LanguageZhCN || res.Target != LanguageEN {
		t.Fatalf("result languages = %q/%q", res.Source, res.Target)
	}
	if res.Text != "Hello world" || streamed.String() != "Hello world" {
		t.Fatalf("text = %q streamed = %q", res.Text, streamed.String())
	}
	if !strings.Contains(gotInstructions, "English") || gotUser != "你好世界" {
		t.Fatalf("prompt instructions=%q user=%q", gotInstructions, gotUser)
	}
}

func TestOpenAIStreamingTranslation(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()
	provider := NewLLMProvider(srv.URL+"/v1", "openai", "gpt-4o-mini", srv.Client())
	var deltas []string
	res, err := provider.Translate(context.Background(), "Hello", LanguageAuto, func(delta string) error {
		deltas = append(deltas, delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if res.Source != LanguageEN || res.Target != LanguageZhCN || res.Text != "你好" {
		t.Fatalf("result = %#v", res)
	}
	if strings.Join(deltas, "") != "你好" {
		t.Fatalf("deltas = %v", deltas)
	}
}

func TestTranslateCancelAborts(t *testing.T) {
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
	provider := NewLLMProvider(srv.URL, "openai", "m", srv.Client())
	start := time.Now()
	res, err := provider.Translate(ctx, "Hello", LanguageZhCN, func(delta string) error {
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(start))
	}
	if res.Text != "first" {
		t.Fatalf("partial text = %q", res.Text)
	}
	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server did not observe cancellation")
	}
}

func TestTranslateErrorIsRedacted(t *testing.T) {
	const secretInput = "TOP-SECRET-INPUT-TEXT"
	const secretBody = "UPSTREAM-SECRET-BODY"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, secretBody, http.StatusInternalServerError)
	}))
	defer srv.Close()
	provider := NewLLMProvider(srv.URL, "openai", "m", srv.Client())
	_, err := provider.Translate(context.Background(), secretInput, LanguageAuto, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secretInput) || strings.Contains(err.Error(), secretBody) {
		t.Fatalf("error leaked content: %v", err)
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("error lost status classification: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderUsesInjectedHTTPClient(t *testing.T) {
	called := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called++
		body := "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})}
	provider := NewLLMProvider("https://api.openai.com", "openai", "m", client)
	res, err := provider.Translate(context.Background(), "你好", LanguageAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if called != 1 || res.Text != "ok" {
		t.Fatalf("called=%d result=%#v", called, res)
	}
}
