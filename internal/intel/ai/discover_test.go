package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDiscoverModelsParsesAPICapabilities(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{
				"id":"deepseek/deepseek-flash",
				"display_name":"DeepSeek Flash",
				"modalities":{"input":["text","image"],"output":["text"]},
				"reasoning":true,
				"tool_call":true
			},
			{
				"id":"text-only/model",
				"modalities":{"input":["text"],"output":["text"]},
				"reasoning":false,
				"tool_call":false
			}
		]}`))
	}))
	defer srv.Close()
	models, err := DiscoverModelsWithKey(context.Background(), srv.URL, "sk-key", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/models" || gotAuth != "Bearer sk-key" {
		t.Fatalf("request = %s %s auth=%q", gotMethod, gotPath, gotAuth)
	}
	if len(models) != 2 {
		t.Fatalf("models = %#v", models)
	}
	if models[0].Name != "deepseek/deepseek-flash" || !models[0].Vision || !models[0].Reasoning || !models[0].ToolCall || models[0].DisplayName != "DeepSeek Flash" {
		t.Fatalf("unexpected model[0]: %#v", models[0])
	}
	if models[1].Name != "text-only/model" || models[1].Vision || models[1].Reasoning || models[1].ToolCall {
		t.Fatalf("unexpected model[1]: %#v", models[1])
	}
}

func TestDiscoverModelsUsesExplicitAPIVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/paas/v4/models" {
			t.Errorf("unexpected discovery path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"glm-4"}]}`))
	}))
	defer srv.Close()
	for _, path := range []string{"/api/paas/v4/", "/api/paas/v4/chat/completions"} {
		models, err := DiscoverModels(context.Background(), srv.URL+path, srv.Client())
		if err != nil || len(models) != 1 || models[0].Name != "glm-4" {
			t.Fatalf("%s: models=%v, err=%v", path, models, err)
		}
	}
}

func TestDiscoverModelsFallsBackToModelsPath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"demo/vision","modalities":{"input":["text","image"]}}]}`))
	}))
	defer srv.Close()
	models, err := DiscoverModels(context.Background(), srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "/v1/models" || paths[1] != "/models" {
		t.Fatalf("paths = %v", paths)
	}
	if len(models) != 1 || !models[0].Vision {
		t.Fatalf("models = %#v", models)
	}
}

func TestDiscoverModelsRejectsHTTPErrorWithoutBodyLeak(t *testing.T) {
	const secretBody = "SECRET-MODEL-LIST-BODY"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, secretBody, http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	_, err := DiscoverModels(context.Background(), srv.URL, srv.Client())
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err = %v, want HTTP 503 error", err)
	}
	if strings.Contains(err.Error(), secretBody) {
		t.Fatalf("error leaked response body: %v", err)
	}
}

func TestDiscoverModelsInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	}))
	defer srv.Close()
	_, err := DiscoverModels(context.Background(), srv.URL, srv.Client())
	if err == nil || !strings.Contains(err.Error(), "invalid model list") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscoverModelsContextCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer func() {
		close(release)
		srv.Close()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err := DiscoverModels(ctx, srv.URL, srv.Client())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(start))
	}
}

func TestDiscoverAnthropicModels(t *testing.T) {
	var gotKey, gotVer, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVer = r.Header.Get("anthropic-version")
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-4-5","display_name":"Claude Sonnet 4.5"}]}`))
	}))
	defer srv.Close()
	models, err := DiscoverModelsForProtocol(context.Background(), srv.URL, ProviderAnthropic, "sk-ant", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/models" || gotKey != "sk-ant" || gotVer != AnthropicVersion {
		t.Fatalf("request = %s key=%q ver=%q", gotPath, gotKey, gotVer)
	}
	if len(models) != 1 || models[0].Name != "claude-sonnet-4-5" || models[0].DisplayName != "Claude Sonnet 4.5" || !models[0].Vision {
		t.Fatalf("models = %#v", models)
	}
}
