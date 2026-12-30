package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	ProviderOpenAI    = "openai"
	ProviderResponses = "responses"
	ProviderAnthropic = "anthropic"

	DefaultBaseURL          = "https://api.openai.com"
	DefaultAnthropicBaseURL = "https://api.anthropic.com"
	AnthropicVersion        = "2023-06-01"
)

// Message is one chat turn. Images are base64-encoded image payloads for vision models.
type Message struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"-"`
}

// Client calls an OpenAI Chat Completions (/v1/chat/completions) or OpenAI
// Responses (/v1/responses) endpoint.
type Client struct {
	BaseURL  string
	Provider string
	Model    string
	APIKey   string
	HTTP     *http.Client
}

// NewDefaultHTTPClient returns a streaming-friendly client with connection and
// response-header timeouts but no total duration timeout (so streams can run).
func NewDefaultHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{Transport: transport, Timeout: 0}
}

// NewClient constructs a client. Empty baseURL defaults to https://api.openai.com
// and unknown/empty provider defaults to ProviderOpenAI.
func NewClient(baseURL, provider, model string, httpClient *http.Client) *Client {
	return NewClientWithKey(baseURL, provider, model, "", httpClient)
}

// NewClientWithKey constructs a client with an optional API key.
func NewClientWithKey(baseURL, provider, model, apiKey string, httpClient *http.Client) *Client {
	provider = strings.ToLower(strings.TrimSpace(provider))
	switch provider {
	case ProviderResponses, ProviderAnthropic:
	default:
		provider = ProviderOpenAI
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		if provider == ProviderAnthropic {
			baseURL = DefaultAnthropicBaseURL
		} else {
			baseURL = DefaultBaseURL
		}
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if httpClient == nil {
		httpClient = NewDefaultHTTPClient()
	}
	return &Client{
		BaseURL:  baseURL,
		Provider: provider,
		Model:    strings.TrimSpace(model),
		APIKey:   strings.TrimSpace(apiKey),
		HTTP:     httpClient,
	}
}

type openAIChatRequest struct {
	Model    string          `json:"model"`
	Messages []openAIMessage `json:"messages"`
	Stream   bool            `json:"stream"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type openAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL string `json:"url"`
}

type responsesRequest struct {
	Model        string               `json:"model"`
	Instructions string               `json:"instructions,omitempty"`
	Input        []responsesInputItem `json:"input"`
	Stream       bool                 `json:"stream"`
}

type responsesInputItem struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type responsesContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Stream    bool               `json:"stream"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicContentBlock struct {
	Type   string                `json:"type"`
	Text   string                `json:"text,omitempty"`
	Source *anthropicImageSource `json:"source,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

var apiVersionSuffix = regexp.MustCompile(`/v[0-9]+$`)

// A versioned API root such as /api/paas/v4 already supplies the version.
func hasAPIVersion(base string) bool {
	u, err := url.Parse(base)
	return err == nil && apiVersionSuffix.MatchString(u.EscapedPath())
}

// Endpoint returns the resolved streaming endpoint URL.
func (c *Client) Endpoint() string {
	base := strings.TrimRight(c.BaseURL, "/")
	suffix := "/chat/completions"
	switch c.Provider {
	case ProviderResponses:
		suffix = "/responses"
	case ProviderAnthropic:
		suffix = "/messages"
	}
	if strings.HasSuffix(base, suffix) {
		return base
	}
	if !hasAPIVersion(base) {
		base += "/v1"
	}
	return base + suffix
}

// Check tests text generation using the configured protocol. Listing models
// alone doesn't establish that the selected model accepts chat requests.
func (c *Client) Check(ctx context.Context) error {
	var reply bool
	err := c.StreamChat(ctx, []Message{{Role: "user", Content: "Reply with just OK."}}, func(delta string) error {
		reply = reply || strings.TrimSpace(delta) != ""
		return nil
	})
	if err != nil {
		return err
	}
	if !reply {
		return errors.New("llm: empty reply")
	}
	return nil
}

// StreamChat sends messages and invokes onDelta for each incremental token.
// The request is bound to ctx; canceling ctx aborts the stream promptly.
func (c *Client) StreamChat(ctx context.Context, messages []Message, onDelta func(string) error) error {
	return c.streamChat(ctx, messages, onDelta, false)
}

// StreamComplete requires a terminal event when the caller is about to
// replace an existing document. EOF alone may be a truncated SSE response.
func (c *Client) StreamComplete(ctx context.Context, messages []Message, onDelta func(string) error) error {
	return c.streamChat(ctx, messages, onDelta, true)
}

func (c *Client) streamChat(ctx context.Context, messages []Message, onDelta func(string) error, requireComplete bool) error {
	if c == nil {
		return errors.New("llm: nil client")
	}
	if c.HTTP == nil {
		c.HTTP = NewDefaultHTTPClient()
	}
	if len(messages) == 0 {
		return errors.New("llm: empty messages")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	var body []byte
	var err error
	switch c.Provider {
	case ProviderResponses:
		body, err = c.encodeResponses(messages)
	case ProviderAnthropic:
		body, err = c.encodeAnthropic(messages)
	default:
		body, err = c.encodeOpenAI(messages)
	}
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint(), bytes.NewReader(body))
	if err != nil {
		return errors.New("llm: invalid request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.Provider == ProviderAnthropic {
		req.Header.Set("anthropic-version", AnthropicVersion)
		if key := strings.TrimSpace(c.APIKey); key != "" {
			req.Header.Set("x-api-key", key)
		}
	} else if key := strings.TrimSpace(c.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return errors.New("llm: request failed")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("llm: server returned HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") {
			continue
		}
		payload := line
		if strings.HasPrefix(payload, "data:") {
			payload = strings.TrimSpace(strings.TrimPrefix(payload, "data:"))
		}
		if payload == "" {
			continue
		}
		if payload == "[DONE]" {
			return nil
		}
		var (
			delta string
			done  bool
		)
		switch c.Provider {
		case ProviderResponses:
			delta, done, err = parseResponsesLine(payload, requireComplete)
		case ProviderAnthropic:
			delta, done, err = parseAnthropicLine(payload, requireComplete)
		default:
			delta, done, err = parseOpenAILine(payload, requireComplete)
		}
		if err != nil {
			return err
		}
		if delta != "" && onDelta != nil {
			if err := onDelta(delta); err != nil {
				return err
			}
		}
		if done {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return errors.New("llm: stream read failed")
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if requireComplete {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (c *Client) encodeOpenAI(messages []Message) ([]byte, error) {
	req := openAIChatRequest{Model: c.Model, Stream: true}
	for _, m := range messages {
		var content any
		if len(m.Images) == 0 {
			content = m.Content
		} else {
			parts := []openAIContentPart{{Type: "text", Text: m.Content}}
			for _, img := range m.Images {
				parts = append(parts, openAIContentPart{
					Type:     "image_url",
					ImageURL: &openAIImageURL{URL: "data:image/png;base64," + img},
				})
			}
			content = parts
		}
		req.Messages = append(req.Messages, openAIMessage{Role: m.Role, Content: content})
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, errors.New("llm: encode failed")
	}
	return data, nil
}

func (c *Client) encodeResponses(messages []Message) ([]byte, error) {
	req := responsesRequest{Model: c.Model, Stream: true}
	var instructions []string
	for _, m := range messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" && len(m.Images) == 0 {
			if text := strings.TrimSpace(m.Content); text != "" {
				instructions = append(instructions, text)
			}
			continue
		}
		if role == "" {
			role = "user"
		}
		var content any
		if len(m.Images) == 0 {
			content = m.Content
		} else {
			parts := []responsesContentPart{{Type: "input_text", Text: m.Content}}
			for _, img := range m.Images {
				parts = append(parts, responsesContentPart{
					Type:     "input_image",
					ImageURL: "data:image/png;base64," + img,
				})
			}
			content = parts
		}
		req.Input = append(req.Input, responsesInputItem{Role: role, Content: content})
	}
	if len(instructions) > 0 {
		req.Instructions = strings.Join(instructions, "\n\n")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, errors.New("llm: encode failed")
	}
	return data, nil
}

func (c *Client) encodeAnthropic(messages []Message) ([]byte, error) {
	req := anthropicRequest{Model: c.Model, MaxTokens: 4096, Stream: true}
	var sys []string
	for _, m := range messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" && len(m.Images) == 0 {
			if text := strings.TrimSpace(m.Content); text != "" {
				sys = append(sys, text)
			}
			continue
		}
		if role != "assistant" {
			role = "user"
		}
		var content any
		if len(m.Images) == 0 {
			content = m.Content
		} else {
			blocks := make([]anthropicContentBlock, 0, len(m.Images)+1)
			for _, img := range m.Images {
				blocks = append(blocks, anthropicContentBlock{
					Type: "image",
					Source: &anthropicImageSource{
						Type:      "base64",
						MediaType: "image/png",
						Data:      img,
					},
				})
			}
			blocks = append(blocks, anthropicContentBlock{Type: "text", Text: m.Content})
			content = blocks
		}
		req.Messages = append(req.Messages, anthropicMessage{Role: role, Content: content})
	}
	if len(sys) > 0 {
		req.System = strings.Join(sys, "\n\n")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, errors.New("llm: encode failed")
	}
	return data, nil
}

type openAIChunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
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

func parseOpenAILine(payload string, requireComplete bool) (string, bool, error) {
	var chunk openAIChunk
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return "", false, errors.New("llm: invalid stream JSON")
	}
	if chunk.Error != nil {
		return "", false, errors.New("llm: stream error")
	}
	if len(chunk.Choices) == 0 {
		return "", false, nil
	}
	delta := chunk.Choices[0].Delta.Content
	if delta == "" {
		delta = chunk.Choices[0].Message.Content
	}
	if requireComplete && chunk.Choices[0].FinishReason != "" {
		if chunk.Choices[0].FinishReason != "stop" {
			return "", false, io.ErrUnexpectedEOF
		}
		return delta, true, nil
	}
	return delta, false, nil
}

type responsesEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func parseResponsesLine(payload string, requireComplete bool) (string, bool, error) {
	var event responsesEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		return "", false, errors.New("llm: invalid stream JSON")
	}
	if event.Error != nil || event.Type == "error" || event.Type == "response.failed" {
		return "", false, errors.New("llm: stream error")
	}
	if requireComplete && event.Type == "response.incomplete" {
		return "", false, io.ErrUnexpectedEOF
	}
	switch event.Type {
	case "response.output_text.delta":
		return event.Delta, false, nil
	case "response.completed":
		return "", true, nil
	default:
		return "", false, nil
	}
}

type anthropicEvent struct {
	Type  string `json:"type"`
	Delta struct {
		Type       string `json:"type"`
		Text       string `json:"text"`
		StopReason string `json:"stop_reason"`
	} `json:"delta"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func parseAnthropicLine(payload string, requireComplete bool) (string, bool, error) {
	var event anthropicEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		return "", false, errors.New("llm: invalid stream JSON")
	}
	if event.Error != nil || event.Type == "error" {
		return "", false, errors.New("llm: stream error")
	}
	switch event.Type {
	case "content_block_delta":
		if event.Delta.Type == "text_delta" {
			return event.Delta.Text, false, nil
		}
		return "", false, nil
	case "message_delta":
		if requireComplete && event.Delta.StopReason != "" && event.Delta.StopReason != "end_turn" && event.Delta.StopReason != "stop_sequence" {
			return "", false, io.ErrUnexpectedEOF
		}
		return "", false, nil
	case "message_stop":
		return "", true, nil
	default:
		return "", false, nil
	}
}
