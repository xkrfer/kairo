package translate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenAICompatibleProviderSSE(t *testing.T) {
	var gotAuth, gotPath, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		gotModel = body.Model
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n"))
		_, _ = w.Write([]byte("event: message\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()
	p := NewOpenAICompatibleProvider(srv.URL+"/v1", "gpt-test", "sk-test-key", srv.Client())
	var deltas []string
	res, err := p.Translate(context.Background(), "Hello world", LanguageAuto, func(d string) error {
		deltas = append(deltas, d)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test-key" || gotModel != "gpt-test" {
		t.Fatalf("path=%q auth=%q model=%q", gotPath, gotAuth, gotModel)
	}
	if res.Text != "你好" || strings.Join(deltas, "") != "你好" {
		t.Fatalf("text=%q deltas=%v", res.Text, deltas)
	}
	if res.Source != LanguageEN || res.Target != LanguageZhCN {
		t.Fatalf("languages = %q/%q", res.Source, res.Target)
	}
}

func TestAnthropicProviderSSE(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		var body struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
			Stream    bool   `json:"stream"`
			System    string `json:"system"`
			Messages  []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		if body.Model != "claude-test" || body.MaxTokens <= 0 || !body.Stream || body.System == "" || len(body.Messages) != 1 {
			t.Errorf("unexpected anthropic body: %+v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: content_block_delta\n"))
		_, _ = w.Write([]byte("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Bon\"}}\n\n"))
		_, _ = w.Write([]byte("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"jour\"}}\n\n"))
		_, _ = w.Write([]byte("data: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()
	p := NewAnthropicProvider(srv.URL, "claude-test", "ant-key-123", srv.Client())
	var streamed strings.Builder
	res, err := p.Translate(context.Background(), "你好", LanguageAuto, func(d string) error {
		streamed.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/messages" || gotKey != "ant-key-123" || gotVersion != "2023-06-01" {
		t.Fatalf("path=%q key=%q version=%q", gotPath, gotKey, gotVersion)
	}
	if res.Text != "Bonjour" || streamed.String() != "Bonjour" {
		t.Fatalf("text=%q streamed=%q", res.Text, streamed.String())
	}
	if res.Source != LanguageZhCN || res.Target != LanguageEN {
		t.Fatalf("languages = %q/%q", res.Source, res.Target)
	}
	// Missing key is rejected without making a request.
	missing := NewAnthropicProvider(srv.URL, "claude-test", "", srv.Client())
	if _, err := missing.Translate(context.Background(), "你好", LanguageAuto, nil); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("missing key err = %v", err)
	}
}

func TestDeepLProviderRequestAndResponse(t *testing.T) {
	var gotPath, gotAuth, gotTarget string
	var gotText []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Text       []string `json:"text"`
			TargetLang string   `json:"target_lang"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		gotTarget = body.TargetLang
		gotText = body.Text
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"translations":[{"text":"Hola mundo","detected_source_language":"EN"}]}`))
	}))
	defer srv.Close()
	p := NewDeepLProvider(srv.URL, "deepl-key-xyz", srv.Client())
	var deltas []string
	res, err := p.Translate(context.Background(), "Hello world", LanguageAuto, func(d string) error {
		deltas = append(deltas, d)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v2/translate" || gotAuth != "DeepL-Auth-Key deepl-key-xyz" {
		t.Fatalf("path=%q auth=%q", gotPath, gotAuth)
	}
	if gotTarget != "ZH-HANS" || len(gotText) != 1 || gotText[0] != "Hello world" {
		t.Fatalf("target=%q text=%v", gotTarget, gotText)
	}
	if res.Text != "Hola mundo" || res.Target != LanguageZhCN || res.Source != LanguageEN {
		t.Fatalf("result = %+v", res)
	}
	if len(deltas) != 1 || deltas[0] != "Hola mundo" {
		t.Fatalf("deltas = %v", deltas)
	}
}

func TestBYOKErrorsAreRedactedAndMissingKeyRejected(t *testing.T) {
	const secretText = "TOP-SECRET-INPUT-TEXT"
	const secretBody = "UPSTREAM-SECRET-BODY"
	const secretKey = "sk-secret-key-value"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, secretBody, http.StatusUnauthorized)
	}))
	defer srv.Close()
	providers := []TranslateProvider{
		NewOpenAICompatibleProvider(srv.URL, "m", secretKey, srv.Client()),
		NewAnthropicProvider(srv.URL, "m", secretKey, srv.Client()),
		NewDeepLProvider(srv.URL, secretKey, srv.Client()),
	}
	for _, p := range providers {
		_, err := p.Translate(context.Background(), secretText, LanguageAuto, nil)
		if err == nil {
			t.Fatalf("%T: expected error", p)
		}
		msg := err.Error()
		if strings.Contains(msg, secretText) || strings.Contains(msg, secretBody) || strings.Contains(msg, secretKey) {
			t.Fatalf("%T leaked sensitive data: %s", p, msg)
		}
		if !strings.Contains(msg, "401") {
			t.Fatalf("%T lost status classification: %s", p, msg)
		}
	}
	for _, p := range []TranslateProvider{
		NewOpenAICompatibleProvider(srv.URL, "m", "", srv.Client()),
		NewAnthropicProvider(srv.URL, "m", "", srv.Client()),
		NewDeepLProvider(srv.URL, "", srv.Client()),
	} {
		if _, err := p.Translate(context.Background(), "Hello", LanguageAuto, nil); err == nil || !strings.Contains(err.Error(), "API key") {
			t.Fatalf("%T missing key err = %v", p, err)
		}
	}
}

func TestOpenAIProviderCancelAbortsStream(t *testing.T) {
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
	p := NewOpenAICompatibleProvider(srv.URL, "m", "key", srv.Client())
	start := time.Now()
	_, err := p.Translate(ctx, "Hello", LanguageZhCN, func(delta string) error {
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(start))
	}
	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server did not observe cancel")
	}
}

func TestBYOKProvidersRespectContextCancel(t *testing.T) {
	builders := map[string]func(*httptest.Server) TranslateProvider{
		"openai": func(s *httptest.Server) TranslateProvider {
			return NewOpenAICompatibleProvider(s.URL, "m", "key", s.Client())
		},
		"anthropic": func(s *httptest.Server) TranslateProvider {
			return NewAnthropicProvider(s.URL, "m", "key", s.Client())
		},
		"deepl": func(s *httptest.Server) TranslateProvider {
			return NewDeepLProvider(s.URL, "key", s.Client())
		},
	}
	for name, build := range builders {
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			var once sync.Once
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				once.Do(func() { close(started) })
				select {
				case <-r.Context().Done():
				case <-time.After(300 * time.Millisecond):
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p := build(srv)
			done := make(chan error, 1)
			go func() {
				_, err := p.Translate(ctx, "Hello", LanguageAuto, nil)
				done <- err
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("request did not reach mock server")
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
			case <-time.After(time.Second):
				t.Fatal("cancel did not abort provider request")
			}
		})
	}
}

type fakeProvider struct {
	id      string
	onStart func(string)
	blockCh <-chan struct{}
	fail    error
	delay   time.Duration
	deltas  []string
}

func (f *fakeProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	if f.onStart != nil {
		f.onStart(f.id)
	}
	if f.blockCh != nil {
		select {
		case <-f.blockCh:
		case <-ctx.Done():
			return Result{Source: LanguageEN, Target: target}, ctx.Err()
		}
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return Result{Source: LanguageEN, Target: target}, ctx.Err()
		}
	}
	if f.fail != nil {
		return Result{Source: LanguageEN, Target: target}, f.fail
	}
	var out strings.Builder
	for _, d := range f.deltas {
		if ctx.Err() != nil {
			return Result{Source: LanguageEN, Target: target, Text: out.String()}, ctx.Err()
		}
		out.WriteString(d)
		if onDelta != nil {
			if err := onDelta(d); err != nil {
				return Result{Source: LanguageEN, Target: target, Text: out.String()}, err
			}
		}
	}
	return Result{Source: LanguageEN, Target: LanguageZhCN, Text: out.String()}, nil
}

func TestMultiTranslatorConcurrentStreamingAndFailureIsolation(t *testing.T) {
	started := make(chan string, 3)
	release := make(chan struct{})
	engines := []MultiEngine{
		{ID: "a", Name: "Engine A", Provider: &fakeProvider{id: "a", onStart: func(id string) { started <- id }, blockCh: release, deltas: []string{"你", "好"}}},
		{ID: "b", Name: "Engine B", Provider: &fakeProvider{id: "b", onStart: func(id string) { started <- id }, blockCh: release, deltas: []string{"Hel", "lo"}}},
		{ID: "c", Name: "Engine C", Provider: &fakeProvider{id: "c", onStart: func(id string) { started <- id }, blockCh: release, fail: errors.New("engine c failed")}},
	}
	var updateMu sync.Mutex
	updates := map[string]string{}
	failed := map[string]bool{}
	done := map[string]bool{}
	mt := NewMultiTranslator(engines)
	resultCh := make(chan struct {
		results []EngineResult
		err     error
	}, 1)
	go func() {
		res, err := mt.Translate(context.Background(), "Hello", LanguageAuto, func(u EngineUpdate) {
			updateMu.Lock()
			if u.Delta != "" {
				updates[u.EngineID] += u.Delta
			}
			if u.Failed {
				failed[u.EngineID] = true
			}
			if u.Done {
				done[u.EngineID] = true
			}
			updateMu.Unlock()
		})
		resultCh <- struct {
			results []EngineResult
			err     error
		}{res, err}
	}()
	// All three engines must start concurrently before any is released.
	for i := 0; i < 3; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("only %d engines started concurrently", i)
		}
	}
	close(release)
	var out struct {
		results []EngineResult
		err     error
	}
	select {
	case out = <-resultCh:
	case <-time.After(2 * time.Second):
		t.Fatal("multi translator did not finish")
	}
	if out.err != nil {
		t.Fatalf("unexpected top-level err: %v", out.err)
	}
	if len(out.results) != 3 {
		t.Fatalf("results len = %d", len(out.results))
	}
	byID := map[string]EngineResult{}
	for _, r := range out.results {
		byID[r.EngineID] = r
	}
	if byID["a"].Text != "你好" || byID["a"].Err != nil {
		t.Fatalf("engine a = %+v", byID["a"])
	}
	if byID["b"].Text != "Hello" || byID["b"].Err != nil {
		t.Fatalf("engine b = %+v", byID["b"])
	}
	if byID["c"].Err == nil {
		t.Fatalf("engine c should fail: %+v", byID["c"])
	}
	updateMu.Lock()
	defer updateMu.Unlock()
	if updates["a"] != "你好" || updates["b"] != "Hello" || !failed["c"] || !done["a"] || !done["b"] {
		t.Fatalf("updates=%v failed=%v done=%v", updates, failed, done)
	}
}

func TestSessionReplaysOnlySuccessForMatchingTarget(t *testing.T) {
	calls := 0
	provider := &fakeProvider{onStart: func(string) { calls++ }, deltas: []string{"one", " two"}, fail: context.Canceled}
	engines := []MultiEngine{{ID: "a", Provider: provider}}
	var session Session
	session.Wrap(engines)
	p := engines[0].Provider
	if _, err := p.Translate(context.Background(), "input", LanguageDE, nil); err == nil {
		t.Fatal("expected cancellation")
	}
	provider.fail = nil
	for _, lang := range []Language{LanguageDE, LanguageJA, LanguageDE} {
		var out string
		_, err := p.Translate(context.Background(), "input", lang, func(s string) error { out += s; return nil })
		if out != "one two" || err != nil {
			t.Fatalf("wrong replay: %q %v", out, err)
		}
	}
	if calls != 3 {
		t.Fatalf("want failed request and two targets, got %d requests", calls)
	}
	if deepLTarget(LanguageJA) != "JA" || deepLTarget(LanguageZhTW) != "ZH-HANT" || deepLSource("DE") != LanguageDE {
		t.Fatal("language silently changed")
	}
}

func TestMultiTranslatorContextCancelStopsAll(t *testing.T) {
	started := make(chan string, 2)
	engines := []MultiEngine{
		{ID: "a", Name: "A", Provider: &fakeProvider{id: "a", onStart: func(id string) { started <- id }, blockCh: make(chan struct{})}},
		{ID: "b", Name: "B", Provider: &fakeProvider{id: "b", onStart: func(id string) { started <- id }, blockCh: make(chan struct{})}},
	}
	mt := NewMultiTranslator(engines)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := mt.Translate(ctx, "Hello", LanguageZhCN, nil)
		done <- err
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("engine %d did not start", i)
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop all engines")
	}
}

func TestMultiTranslatorValidatesInput(t *testing.T) {
	if _, err := NewMultiTranslator(nil).Translate(context.Background(), "Hello", LanguageAuto, nil); err == nil || !strings.Contains(err.Error(), "no engines") {
		t.Fatalf("no engines err = %v", err)
	}
	mt := NewMultiTranslator([]MultiEngine{{ID: "a", Provider: &fakeProvider{id: "a"}}})
	if _, err := mt.Translate(context.Background(), "  ", LanguageAuto, nil); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("empty text err = %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := mt.Translate(cancelled, "Hello", LanguageAuto, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled err = %v", err)
	}
}
