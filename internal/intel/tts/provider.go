// Package tts implements the HTTP speech providers. API keys never enter the
// serialized settings or the JavaScript runtime.
package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	System      = "system"
	Edge        = "edge"
	OpenAI      = "openai"
	Gemini      = "gemini"
	Volc        = "volcengine"
	Custom      = "custom"
	maxResponse = 32 << 20
)

type Service struct {
	APIKey   string `json:"-"`
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	Voice    string `json:"voice"`
	AppID    string `json:"appID,omitempty"`
	Script   string `json:"script,omitempty"`
}

func DefaultService(provider string) Service {
	switch provider {
	case OpenAI:
		return Service{Endpoint: "https://api.openai.com/v1/audio/speech", Model: "gpt-4o-mini-tts", Voice: "alloy"}
	case Gemini:
		return Service{Endpoint: "https://generativelanguage.googleapis.com/v1beta", Model: "gemini-3.8-flash-tts", Voice: "Kore"}
	case Volc:
		return Service{Endpoint: "https://openspeech.bytedance.com/api/v3/tts/unidirectional", Model: "seed-tts-2.0", Voice: "zh_female_vv_uranus_bigtts"}
	case Custom:
		return Service{Script: ExampleScript, Model: "tts-1", Voice: "alloy"}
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
	if provider == Custom {
		return validScript(s.Script)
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

func request(ctx context.Context, provider string, svc Service, secret string, task Task, emit func(Audio) error, legacy bool) error {
	endpoint := strings.TrimSpace(svc.Endpoint)
	format := "pcm"
	if legacy {
		format = "mp3"
	}
	headers := make(http.Header)
	var body any
	var custom requestSpec
	switch provider {
	case OpenAI:
		if strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/v1") {
			endpoint = strings.TrimRight(endpoint, "/") + "/audio/speech"
		}
		body = map[string]any{"input": task.Text, "model": svc.Model, "voice": svc.Voice, "response_format": format, "speed": 1 + float64(task.Rate)/100}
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
	case Custom:
		var err error
		custom, err = buildCustom(ctx, svc.Script, task)
		if err != nil {
			return errProvider
		}
		body = custom.Body
		for k, v := range custom.Headers {
			headers.Set(k, strings.ReplaceAll(v, "${API_KEY}", secret))
		}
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
			if !legacy && provider != Custom && ctx.Err() == nil {
				return request(ctx, provider, svc, secret, task, emit, true)
			}
		}
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	defer func() { _ = res.Body.Close() }()
	if res.ContentLength > maxResponse {
		return errProvider
	}
	return readAudio(res.Body, res.Header.Get("Content-Type"), provider, custom, legacy, emit)
}

func audioField(data []byte, path string) ([]byte, error) {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return nil, errProvider
	}
	for _, part := range strings.Split(path, ".") {
		switch obj := v.(type) {
		case map[string]any:
			v = obj[part]
		case []any:
			if part != "0" || len(obj) == 0 {
				return nil, errProvider
			}
			v = obj[0]
		default:
			return nil, errProvider
		}
	}
	encoded, _ := v.(string)
	audio, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(audio) == 0 {
		return nil, errProvider
	}
	return audio, nil
}
