// Package tts implements the HTTP speech providers. API keys never enter the
// serialized settings or the JavaScript runtime.
package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// Synthesize returns MP3 or a complete WAV file suitable for afplay.
func Synthesize(ctx context.Context, provider string, svc Service, secret string, task Task) ([]byte, error) {
	if !svc.Valid(provider) || ctx.Err() != nil {
		return nil, errProvider
	}
	task.Model, task.Voice = svc.Model, svc.Voice
	endpoint := strings.TrimSpace(svc.Endpoint)
	headers := make(http.Header)
	var body any
	var custom requestSpec
	switch provider {
	case OpenAI:
		if strings.HasSuffix(strings.TrimRight(endpoint, "/"), "/v1") {
			endpoint = strings.TrimRight(endpoint, "/") + "/audio/speech"
		}
		body = map[string]any{"input": task.Text, "model": svc.Model, "voice": svc.Voice, "response_format": "mp3", "speed": 1 + float64(task.Rate)/100}
		if secret != "" {
			headers.Set("Authorization", "Bearer "+secret)
		}
	case Gemini:
		endpoint = strings.TrimRight(endpoint, "/") + "/models/" + url.PathEscape(svc.Model) + ":generateContent"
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
		body = map[string]any{"user": map[string]string{"uid": "kairo"}, "req_params": map[string]any{"text": task.Text, "speaker": svc.Voice, "audio_params": map[string]any{"format": "mp3", "sample_rate": 24000, "speech_rate": task.Rate}}}
	case Custom:
		var err error
		custom, err = buildCustom(ctx, svc.Script, task)
		if err != nil {
			return nil, errProvider
		}
		body = custom.Body
		for k, v := range custom.Headers {
			headers.Set(k, strings.ReplaceAll(v, "${API_KEY}", secret))
		}
	default:
		return nil, errProvider
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, errProvider
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, errProvider
	}
	req.Header = headers
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, errProvider
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) == 0 || len(data) > maxResponse {
		return nil, errProvider
	}
	switch provider {
	case Gemini:
		return geminiAudio(data)
	case Volc:
		return volcAudio(data)
	case Custom:
		if custom.AudioPath != "" {
			return audioField(data, custom.AudioPath)
		}
	}
	return data, nil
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

func volcAudio(data []byte) ([]byte, error) {
	var audio bytes.Buffer
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		line = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(line), []byte("data:")))
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var item struct {
			Code int
			Data []byte
		}
		if json.Unmarshal(line, &item) != nil || (item.Code != 0 && item.Code != 20000000) {
			return nil, errProvider
		}
		audio.Write(item.Data)
	}
	if audio.Len() == 0 {
		return nil, errProvider
	}
	return audio.Bytes(), nil
}

func wav(pcm []byte, rate int) []byte {
	data := make([]byte, 44+len(pcm))
	copy(data, "RIFF")
	copy(data[8:], "WAVEfmt ")
	copy(data[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(data[4:], uint32(len(pcm)+36))
	le.PutUint32(data[16:], 16)
	le.PutUint16(data[20:], 1)
	le.PutUint16(data[22:], 1)
	le.PutUint32(data[24:], uint32(rate))
	le.PutUint32(data[28:], uint32(rate*2))
	le.PutUint16(data[32:], 2)
	le.PutUint16(data[34:], 16)
	le.PutUint32(data[40:], uint32(len(pcm)))
	copy(data[44:], pcm)
	return data
}
