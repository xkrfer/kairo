package translate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/xkrfer/kairo/internal/intel/ai"
)

func systemTranslationPrompt(target Language) string {
	return fmt.Sprintf("You are a translation engine. Translate the user's text into %s (%s). Detect the source language automatically. Output only the translation, with no explanations or extra commentary.", languageName(target), target)
}

var ErrServiceSetup = errors.New("translate: missing API key or model")

func missingKeyError() error { return ErrServiceSetup }

func sanitizeRequestError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return errors.New("translate: request failed")
}

func readLimitedDiscard(body io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 4096))
}

// OpenAICompatibleProvider translates through an OpenAI-compatible Chat
// Completions endpoint using Bearer authentication and SSE streaming.
type OpenAICompatibleProvider struct {
	BaseURL string
	Model   string
	APIKey  string
	HTTP    *http.Client
}

// NewOpenAICompatibleProvider constructs an OpenAI-compatible BYOK provider.
func NewOpenAICompatibleProvider(baseURL, model, apiKey string, httpClient *http.Client) *OpenAICompatibleProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	return &OpenAICompatibleProvider{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   strings.TrimSpace(model),
		APIKey:  apiKey,
		HTTP:    httpClient,
	}
}

func (p *OpenAICompatibleProvider) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	switch {
	case strings.HasSuffix(base, "/chat/completions"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/chat/completions"
	default:
		return base + "/v1/chat/completions"
	}
}

// Translate streams translation deltas from choices[0].delta.content.
func (p *OpenAICompatibleProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, ErrEmptyText
	}
	if p == nil {
		return Result{}, errors.New("translate: provider unavailable")
	}
	if strings.TrimSpace(p.APIKey) == "" {
		return Result{}, missingKeyError()
	}
	source, resolvedTarget := ResolveTarget(text, target)
	result := Result{Source: source, Target: resolvedTarget}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	reqBody := struct {
		Model    string `json:"model"`
		Stream   bool   `json:"stream"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}{
		Model:  p.Model,
		Stream: true,
	}
	reqBody.Messages = append(reqBody.Messages, struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: "system", Content: systemTranslationPrompt(resolvedTarget)})
	reqBody.Messages = append(reqBody.Messages, struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: "user", Content: text})
	data, err := json.Marshal(reqBody)
	if err != nil {
		return result, errors.New("translate: encode failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(data))
	if err != nil {
		return result, errors.New("translate: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	httpClient := p.HTTP
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return result, sanitizeRequestError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		readLimitedDiscard(resp.Body)
		return result, fmt.Errorf("translate: server returned HTTP %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var out strings.Builder
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		if payload == "" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return result, errors.New("translate: invalid stream response")
		}
		if chunk.Error != nil {
			return result, errors.New("translate: stream error")
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta.Content
		if delta == "" {
			delta = chunk.Choices[0].Message.Content
		}
		if delta == "" {
			continue
		}
		out.WriteString(delta)
		if onDelta != nil {
			if err := onDelta(delta); err != nil {
				return result, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return result, sanitizeRequestError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Text = out.String()
	return result, nil
}

// AnthropicProvider translates through the Anthropic Messages API with SSE.
type AnthropicProvider struct {
	BaseURL string
	Model   string
	APIKey  string
	HTTP    *http.Client
}

// NewAnthropicProvider constructs an Anthropic Messages BYOK provider.
func NewAnthropicProvider(baseURL, model, apiKey string, httpClient *http.Client) *AnthropicProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	return &AnthropicProvider{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   strings.TrimSpace(model),
		APIKey:  apiKey,
		HTTP:    httpClient,
	}
}

func (p *AnthropicProvider) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	switch {
	case strings.HasSuffix(base, "/v1/messages"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/messages"
	default:
		return base + "/v1/messages"
	}
}

// Translate streams content_block_delta text from /v1/messages.
func (p *AnthropicProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, ErrEmptyText
	}
	if p == nil {
		return Result{}, errors.New("translate: provider unavailable")
	}
	if strings.TrimSpace(p.APIKey) == "" || strings.TrimSpace(p.Model) == "" {
		return Result{}, missingKeyError()
	}
	source, resolvedTarget := ResolveTarget(text, target)
	result := Result{Source: source, Target: resolvedTarget}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	reqBody := struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		Stream    bool   `json:"stream"`
		System    string `json:"system"`
		Messages  []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}{
		Model:     p.Model,
		MaxTokens: 2048,
		Stream:    true,
		System:    systemTranslationPrompt(resolvedTarget),
	}
	reqBody.Messages = append(reqBody.Messages, struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: "user", Content: text})
	data, err := json.Marshal(reqBody)
	if err != nil {
		return result, errors.New("translate: encode failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(data))
	if err != nil {
		return result, errors.New("translate: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	httpClient := p.HTTP
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return result, sanitizeRequestError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		readLimitedDiscard(resp.Body)
		return result, fmt.Errorf("translate: server returned HTTP %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var out strings.Builder
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		var event struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Error *struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			return result, errors.New("translate: invalid stream response")
		}
		switch event.Type {
		case "content_block_delta":
			if event.Delta.Text == "" {
				continue
			}
			out.WriteString(event.Delta.Text)
			if onDelta != nil {
				if err := onDelta(event.Delta.Text); err != nil {
					return result, err
				}
			}
		case "message_stop":
			result.Text = out.String()
			return result, nil
		case "error":
			return result, errors.New("translate: stream error")
		}
	}
	if err := scanner.Err(); err != nil {
		return result, sanitizeRequestError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Text = out.String()
	return result, nil
}

// DeepLProvider translates through the DeepL /v2/translate API.
type DeepLProvider struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// NewDeepLProvider constructs a DeepL BYOK provider.
func NewDeepLProvider(baseURL, apiKey string, httpClient *http.Client) *DeepLProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api-free.deepl.com"
	}
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	return &DeepLProvider{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		HTTP:    httpClient,
	}
}

func (p *DeepLProvider) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	switch {
	case strings.HasSuffix(base, "/v2/translate"):
		return base
	case strings.HasSuffix(base, "/v2"):
		return base + "/translate"
	default:
		return base + "/v2/translate"
	}
}

func deepLTarget(lang Language) string {
	switch lang {
	case LanguageZhCN:
		return "ZH-HANS"
	case LanguageZhTW:
		return "ZH-HANT"
	case LanguagePT:
		return "PT-PT"
	default:
		return strings.ToUpper(string(lang))
	}
}

func deepLSource(raw string) Language {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "ZH", "ZH-HANS":
		return LanguageZhCN
	case "ZH-HANT":
		return LanguageZhTW
	case "EN", "EN-US", "EN-GB":
		return LanguageEN
	default:
		return NormalizeTarget(raw)
	}
}

// Translate performs a DeepL request and emits the translated text once.
func (p *DeepLProvider) Translate(ctx context.Context, text string, target Language, onDelta func(string) error) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, ErrEmptyText
	}
	if p == nil {
		return Result{}, errors.New("translate: provider unavailable")
	}
	if strings.TrimSpace(p.APIKey) == "" {
		return Result{}, missingKeyError()
	}
	source, resolvedTarget := ResolveTarget(text, target)
	result := Result{Source: source, Target: resolvedTarget}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	reqBody := struct {
		Text       []string `json:"text"`
		TargetLang string   `json:"target_lang"`
	}{
		Text:       []string{text},
		TargetLang: deepLTarget(resolvedTarget),
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return result, errors.New("translate: encode failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(data))
	if err != nil {
		return result, errors.New("translate: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "DeepL-Auth-Key "+p.APIKey)
	httpClient := p.HTTP
	if httpClient == nil {
		httpClient = ai.NewDefaultHTTPClient()
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return result, sanitizeRequestError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		readLimitedDiscard(resp.Body)
		return result, fmt.Errorf("translate: server returned HTTP %d", resp.StatusCode)
	}
	var decoded struct {
		Translations []struct {
			Text                   string `json:"text"`
			DetectedSourceLanguage string `json:"detected_source_language"`
		} `json:"translations"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&decoded); err != nil {
		return result, errors.New("translate: invalid response")
	}
	if len(decoded.Translations) == 0 {
		return result, errors.New("translate: empty response")
	}
	translated := decoded.Translations[0].Text
	if detected := decoded.Translations[0].DetectedSourceLanguage; detected != "" {
		result.Source = deepLSource(detected)
	}
	result.Text = translated
	if onDelta != nil && translated != "" {
		if err := onDelta(translated); err != nil {
			return result, err
		}
	}
	return result, nil
}

// MultiEngine is one enabled engine for parallel comparison translation.
type MultiEngine struct {
	ID       string
	Name     string
	Provider TranslateProvider
}

// EngineUpdate is one streaming update from an engine in MultiTranslator.
type EngineUpdate struct {
	Err      error
	EngineID string
	Name     string
	Delta    string
	Text     string
	Source   Language
	Target   Language
	Done     bool
	Failed   bool
}

// EngineResult is the final outcome for one engine.
type EngineResult struct {
	EngineID string
	Name     string
	Source   Language
	Target   Language
	Text     string
	Err      error
}

// MultiTranslator dispatches all engines concurrently under one context.
type MultiTranslator struct {
	Engines []MultiEngine
}

// NewMultiTranslator constructs a parallel translator for engines.
func NewMultiTranslator(engines []MultiEngine) *MultiTranslator {
	return &MultiTranslator{Engines: append([]MultiEngine(nil), engines...)}
}

// Translate runs every engine in its own goroutine. A single engine failure is
// reported in its EngineResult and via Failed updates without failing others.
func (m *MultiTranslator) Translate(ctx context.Context, text string, target Language, onUpdate func(EngineUpdate)) ([]EngineResult, error) {
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmptyText
	}
	if m == nil || len(m.Engines) == 0 {
		return nil, errors.New("translate: no engines")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := make([]EngineResult, len(m.Engines))
	var wg sync.WaitGroup
	for i, engine := range m.Engines {
		i, engine := i, engine
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := EngineResult{EngineID: engine.ID, Name: engine.Name}
			fail := func(err error) {
				res.Err = err
				results[i] = res
				if onUpdate != nil {
					onUpdate(EngineUpdate{
						EngineID: engine.ID,
						Name:     engine.Name,
						Text:     res.Text,
						Source:   res.Source,
						Target:   res.Target,
						Failed:   true,
						Err:      err,
					})
				}
			}
			if engine.Provider == nil {
				fail(errors.New("translate: provider unavailable"))
				return
			}
			var streamed strings.Builder
			providerResult, err := engine.Provider.Translate(ctx, text, target, func(delta string) error {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
				streamed.WriteString(delta)
				if onUpdate != nil {
					onUpdate(EngineUpdate{
						EngineID: engine.ID,
						Name:     engine.Name,
						Delta:    delta,
						Text:     streamed.String(),
					})
				}
				return nil
			})
			res.Text = providerResult.Text
			if res.Text == "" {
				res.Text = streamed.String()
			}
			res.Source = providerResult.Source
			res.Target = providerResult.Target
			if err != nil {
				fail(err)
				return
			}
			results[i] = res
			if onUpdate != nil {
				onUpdate(EngineUpdate{
					EngineID: engine.ID,
					Name:     engine.Name,
					Text:     res.Text,
					Source:   res.Source,
					Target:   res.Target,
					Done:     true,
				})
			}
		}()
	}
	wg.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return results, ctxErr
	}
	return results, nil
}
