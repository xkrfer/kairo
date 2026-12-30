// Package tts implements the HTTP speech providers. API keys never enter the
// serialized settings.
package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	System            = "system"
	Edge              = "edge"
	OpenAI            = "openai"
	Gemini            = "gemini"
	Volc              = "volcengine"
	MOSS              = "moss"
	StreamFormatAudio = "audio"
	StreamFormatSSE   = "sse"
	maxResponse       = 32 << 20
)

type Service struct {
	APIKey       string `json:"-"`
	Endpoint     string `json:"endpoint"`
	Model        string `json:"model"`
	Voice        string `json:"voice"`
	AppID        string `json:"appID,omitempty"`
	StreamFormat string `json:"streamFormat,omitempty"`
}

var apiVersionSuffix = regexp.MustCompile(`/v[0-9]+$`)

func audioSpeechEndpoint(base, defaultBase string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultBase
	}
	if strings.HasSuffix(base, "/audio/speech") {
		return base
	}
	if u, err := url.Parse(base); err == nil && apiVersionSuffix.MatchString(u.EscapedPath()) {
		return base + "/audio/speech"
	}
	return base + "/v1/audio/speech"
}

// OpenAIEndpoint resolves a root, versioned, or full OpenAI audio speech URL.
func OpenAIEndpoint(base string) string {
	return audioSpeechEndpoint(base, "https://api.openai.com")
}

// MOSSEndpoint resolves a root, versioned, or full MOSS audio speech URL.
func MOSSEndpoint(base string) string {
	return audioSpeechEndpoint(base, "https://api.moss.cn")
}

func DefaultService(provider string) Service {
	switch provider {
	case OpenAI:
		return Service{Endpoint: "https://api.openai.com", Model: "gpt-4o-mini-tts", Voice: "alloy"}
	case Gemini:
		return Service{Endpoint: "https://generativelanguage.googleapis.com/v1beta", Model: "gemini-3.8-flash-tts", Voice: "Kore"}
	case Volc:
		return Service{Endpoint: "https://openspeech.bytedance.com/api/v3/tts/unidirectional", Model: "seed-tts-2.0", Voice: "zh_female_vv_uranus_bigtts"}
	case MOSS:
		return Service{
			Endpoint:     "https://api.moss.cn",
			Model:        "moss-tts-2.0-flash-preview",
			Voice:        "94aa4989-c7e9-5007-ae42-ab401823e6c9",
			StreamFormat: StreamFormatSSE,
		}
	}
	return Service{}
}

func (s Service) KeyRef(provider string) string {
	return fmt.Sprintf("tts.%s.%x", provider, sha256.Sum256([]byte(strings.TrimSpace(s.Endpoint))))
}

func (s Service) Valid(provider string) bool {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return false
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && (!local || u.Scheme != "http") {
		return false
	}
	return s.Model != "" && s.Voice != "" && (provider != Volc || s.AppID != "")
}

type Task struct {
	Text     string `json:"text"`
	Language string `json:"language"`
	Model    string `json:"model"`
	Voice    string `json:"voice"`
	Rate     int    `json:"rate"`
	Volume   int    `json:"volume"`
	Pitch    int    `json:"pitch"`
}

var errProvider = errors.New("speech provider failed")
var client = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Audio is a block of mono PCM16LE, or one complete encoded file (Rate == 0).
// The receiver owns Data and may queue it after the callback returns.
type Audio struct {
	Data []byte
	Rate int
}

func Stream(ctx context.Context, provider string, svc Service, secret string, task Task, emit func(Audio) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !svc.Valid(provider) || emit == nil {
		return errProvider
	}
	task.Model, task.Voice = svc.Model, svc.Voice
	err := request(ctx, provider, svc, secret, task, func(a Audio) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return emit(a)
	}, false)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func mossLanguage(model, lang string) string {
	// moss-tts-1.0-pro does not accept the language parameter.
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "moss-tts-1.0") {
		return ""
	}
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "zh"):
		return "Chinese"
	case strings.HasPrefix(l, "en"):
		return "English"
	default:
		return ""
	}
}

func request(ctx context.Context, provider string, svc Service, secret string, task Task, emit func(Audio) error, legacy bool) error {
	endpoint := strings.TrimSpace(svc.Endpoint)
	format := "pcm"
	if legacy {
		format = "mp3"
	}
	headers := make(http.Header)
	var body any
	switch provider {
	case OpenAI:
		endpoint = OpenAIEndpoint(endpoint)
		reqBody := map[string]any{"input": task.Text, "model": svc.Model, "voice": svc.Voice, "response_format": format, "speed": 1 + float64(task.Rate)/100}
		if !legacy && strings.EqualFold(strings.TrimSpace(svc.StreamFormat), StreamFormatSSE) {
			reqBody["stream_format"] = StreamFormatSSE
			headers.Set("Accept", "text/event-stream")
		}
		body = reqBody
		if secret != "" {
			headers.Set("Authorization", "Bearer "+secret)
		}
	case Gemini:
		endpoint = strings.TrimRight(endpoint, "/") + "/models/" + url.PathEscape(svc.Model)
		if legacy {
			endpoint += ":generateContent"
		} else {
			endpoint += ":streamGenerateContent?alt=sse"
		}
		headers.Set("x-goog-api-key", secret)
		body = map[string]any{
			"contents":         []any{map[string]any{"parts": []any{map[string]string{"text": task.Text}}}},
			"generationConfig": map[string]any{"responseModalities": []string{"AUDIO"}, "speechConfig": map[string]any{"voiceConfig": map[string]any{"prebuiltVoiceConfig": map[string]string{"voiceName": svc.Voice}}}},
		}
	case Volc:
		headers.Set("X-Api-App-Id", svc.AppID)
		headers.Set("X-Api-Access-Key", secret)
		headers.Set("X-Api-Resource-Id", svc.Model)
		headers.Set("X-Api-Request-Id", uuid.NewString())
		body = map[string]any{"user": map[string]string{"uid": "kairo"}, "req_params": map[string]any{"text": task.Text, "speaker": svc.Voice, "audio_params": map[string]any{"format": format, "sample_rate": 24000, "speech_rate": task.Rate}}}
	case MOSS:
		endpoint = MOSSEndpoint(endpoint)
		if secret != "" {
			headers.Set("Authorization", "Bearer "+secret)
		}
		reqBody := map[string]any{
			"model":    svc.Model,
			"input":    task.Text,
			"voice_id": svc.Voice,
		}
		if lang := mossLanguage(svc.Model, task.Language); lang != "" {
			reqBody["language"] = lang
		}
		if legacy {
			reqBody["response_format"] = "mp3"
			reqBody["delivery_method"] = "audio"
		} else {
			sf := strings.ToLower(strings.TrimSpace(svc.StreamFormat))
			if sf != StreamFormatAudio {
				sf = StreamFormatSSE
			}
			reqBody["stream"] = true
			reqBody["response_format"] = "pcm"
			reqBody["stream_format"] = sf
			if sf == StreamFormatSSE {
				headers.Set("Accept", "text/event-stream")
			}
		}
		body = reqBody
	default:
		return errProvider
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return errProvider
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return errProvider
	}
	req.Header = headers
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return errProvider
	}
	if res.StatusCode/100 != 2 {
		_ = res.Body.Close()
		// Some compatible endpoints only implement the original request.
		// Never retry after delivering any audio or on auth/rate-limit errors.
		switch res.StatusCode {
		case 400, 404, 405, 415, 422, 501:
			if !legacy && ctx.Err() == nil {
				return request(ctx, provider, svc, secret, task, emit, true)
			}
		}
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	defer func() { _ = res.Body.Close() }()
	if res.ContentLength > maxResponse {
		return errProvider
	}
	return readAudioHeaders(res.Body, res.Header, provider, legacy, emit)
}
