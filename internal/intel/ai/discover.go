package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const discoveryTimeout = 5 * time.Second

// Model describes one model returned by a provider's /models endpoint, with
// capabilities derived directly from the API response.
type Model struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Vision      bool   `json:"vision"`
	Reasoning   bool   `json:"reasoning,omitempty"`
	ToolCall    bool   `json:"toolCall,omitempty"`
}

// DiscoverModels lists available models via GET /v1/models (falling back to
// /models if /v1/models returns 404) without an API key.
func DiscoverModels(ctx context.Context, baseURL string, client *http.Client) ([]Model, error) {
	return DiscoverModelsWithKey(ctx, baseURL, "", client)
}

// DiscoverModelsWithKey lists available models and parses model capabilities
// (modalities.input, architecture.input_modalities, reasoning, tool_call)
// directly from the API payload.
func DiscoverModelsWithKey(ctx context.Context, baseURL, apiKey string, client *http.Client) ([]Model, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	endpoints := modelDiscoveryEndpoints(base)
	if client == nil {
		client = &http.Client{Timeout: discoveryTimeout}
	}
	var lastErr error
	for i, endpoint := range endpoints {
		models, statusCode, err := fetchModelsFromEndpoint(ctx, endpoint, apiKey, client)
		if err == nil {
			return models, nil
		}
		lastErr = err
		// Only retry fallback path (/models) when the primary (/v1/models) returned 404.
		if statusCode != http.StatusNotFound || i == len(endpoints)-1 {
			return nil, err
		}
	}
	return nil, lastErr
}

func modelDiscoveryEndpoints(base string) []string {
	switch {
	case strings.HasSuffix(base, "/models"):
		return []string{base}
	case strings.HasSuffix(base, "/v1"):
		return []string{base + "/models"}
	case strings.HasSuffix(base, "/chat/completions"):
		return []string{strings.TrimSuffix(base, "/chat/completions") + "/models"}
	case strings.HasSuffix(base, "/responses"):
		return []string{strings.TrimSuffix(base, "/responses") + "/models"}
	default:
		return []string{base + "/v1/models", base + "/models"}
	}
}

func fetchModelsFromEndpoint(ctx context.Context, endpoint, apiKey string, client *http.Client) ([]Model, int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, errors.New("models: invalid discovery request")
	}
	req.Header.Set("Accept", "application/json")
	if key := strings.TrimSpace(apiKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, 0, ctxErr
		}
		if errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return nil, 0, errors.New("models: discovery timed out")
		}
		return nil, 0, errors.New("models: discovery request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, resp.StatusCode, fmt.Errorf("models: server returned HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Modalities  *struct {
				Input []string `json:"input"`
			} `json:"modalities"`
			Architecture *struct {
				InputModalities []string `json:"input_modalities"`
			} `json:"architecture"`
			Capabilities *struct {
				Vision    bool `json:"vision"`
				Reasoning bool `json:"reasoning"`
				Tools     bool `json:"tools"`
			} `json:"capabilities"`
			Reasoning bool `json:"reasoning"`
			ToolCall  bool `json:"tool_call"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8*1024*1024)).Decode(&payload); err != nil {
		return nil, resp.StatusCode, errors.New("models: invalid model list")
	}
	seen := make(map[string]bool, len(payload.Data))
	models := make([]Model, 0, len(payload.Data))
	for _, item := range payload.Data {
		name := strings.TrimSpace(item.ID)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		vision := false
		if item.Modalities != nil && hasModality(item.Modalities.Input, "image") {
			vision = true
		}
		if item.Architecture != nil && hasModality(item.Architecture.InputModalities, "image") {
			vision = true
		}
		if item.Capabilities != nil && item.Capabilities.Vision {
			vision = true
		}
		reasoning := item.Reasoning || (item.Capabilities != nil && item.Capabilities.Reasoning)
		toolCall := item.ToolCall || (item.Capabilities != nil && item.Capabilities.Tools)
		models = append(models, Model{
			Name:        name,
			DisplayName: strings.TrimSpace(item.DisplayName),
			Vision:      vision,
			Reasoning:   reasoning,
			ToolCall:    toolCall,
		})
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].Name < models[j].Name
	})
	return models, resp.StatusCode, nil
}

func hasModality(list []string, target string) bool {
	for _, m := range list {
		if strings.EqualFold(strings.TrimSpace(m), target) {
			return true
		}
	}
	return false
}
