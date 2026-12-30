package tts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeechProviders(t *testing.T) {
	for _, p := range []string{OpenAI, Gemini, Volc, Custom} {
		t.Run(p, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				switch p {
				case Gemini:
					if r.Header.Get("x-goog-api-key") != "test" || !strings.HasSuffix(r.URL.Path, ":streamGenerateContent") || r.URL.Query().Get("alt") != "sse" {
						t.Error("gemini request")
					}
					_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"data":"AQI="}}]}}]}`))
				case Volc:
					if body["req_params"].(map[string]any)["audio_params"].(map[string]any)["format"] != "pcm" {
						t.Error("missing PCM request")
					}
					if r.Header.Get("X-Api-Access-Key") != "test" || r.Header.Get("X-Api-App-Id") != "app" {
						t.Error("volc request")
					}
					_, _ = w.Write([]byte("data: {\"code\":0,\"data\":\"YQ==\"}\n{\"code\":0,\"data\":\"Yg==\"}\n{\"code\":20000000}"))
				default:
					if p == OpenAI && body["response_format"] != "pcm" {
						t.Error("missing PCM request")
					}
					if body["input"] != "测试" || body["speed"] != 1.2 || r.Header.Get("Authorization") != "Bearer test" {
						t.Errorf("request failed: %v", body)
					}
					w.Header().Set("Content-Type", "application/octet-stream")
					_, _ = w.Write([]byte("ab"))
				}
			}))
			defer srv.Close()
			svc := DefaultService(p)
			svc.Endpoint = srv.URL
			svc.AppID = "app"
			var audio Audio
			err := Stream(context.Background(), p, svc, "test", Task{Text: "测试", Rate: 20}, func(a Audio) error { audio = a; return nil })
			if err != nil {
				t.Fatal(err)
			}
			if (p != Custom && audio.Rate != 24000) || (p == Custom && audio.Rate != 0) {
				t.Fatal("bad sample rate", audio.Rate)
			}
			if p == Gemini {
				if string(audio.Data) != "\x01\x02" {
					t.Fatal("bad PCM")
				}
			} else if string(audio.Data) != "ab" {
				t.Fatal("bad audio")
			}
		})
	}
}

func TestScriptTimeout(t *testing.T) {
	_, err := buildCustom(context.Background(), `export function buildRequest(){while(true){}}`, Task{})
	if err == nil {
		t.Fatal("infinite script was not interrupted")
	}
}
