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
	for _, p := range []string{OpenAI, Gemini, Volc, MOSS} {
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
				case MOSS:
					if !strings.HasSuffix(r.URL.Path, "/v1/audio/speech") || r.Header.Get("Authorization") != "Bearer test" || r.Header.Get("Accept") != "text/event-stream" {
						t.Errorf("moss headers/path failed: path=%q auth=%q accept=%q", r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"))
					}
					if body["voice_id"] != DefaultService(MOSS).Voice || body["stream"] != true || body["response_format"] != "pcm" || body["stream_format"] != "sse" {
						t.Errorf("moss request failed: %v", body)
					}
					if _, hasLang := body["language"]; hasLang {
						t.Errorf("moss must omit language for server auto-detection: %v", body)
					}
					if _, hasVoice := body["voice"]; hasVoice {
						t.Errorf("moss must use voice_id, not voice: %v", body)
					}
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte(
						"data: {\"type\":\"speech.created\",\"usage\":{\"prompt_tokens\":7}}\n\n" +
							"data: {\"type\":\"speech.audio.delta\",\"audio\":\"YQ==\"}\n\n" +
							"data: {\"type\":\"speech.audio.delta\",\"audio\":\"Yg==\"}\n\n" +
							"data: {\"type\":\"speech.audio.done\",\"usage\":{\"total_tokens\":20}}\n\n",
					))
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
			err := Stream(context.Background(), p, svc, "test", Task{Text: "测试", Language: "zh-CN", Rate: 20}, func(a Audio) error { audio = a; return nil })
			if err != nil {
				t.Fatal(err)
			}
			if audio.Rate != 24000 {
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

func TestMOSSRawPCMAnd10ProFallback(t *testing.T) {
	t.Run("raw-pcm-header-rate", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["stream"] != true || body["response_format"] != "pcm" || body["stream_format"] != "audio" {
				t.Errorf("unexpected raw PCM request: %v", body)
			}
			if _, hasLang := body["language"]; hasLang {
				t.Errorf("moss raw PCM must omit language: %v", body)
			}
			if r.Header.Get("Accept") == "text/event-stream" {
				t.Errorf("raw PCM request should not send text/event-stream Accept")
			}
			w.Header().Set("Content-Type", "audio/pcm")
			w.Header().Set("X-Sample-Rate", "48000")
			w.Header().Set("X-Channels", "2")
			w.Header().Set("X-Bit-Depth", "16")
			_, _ = w.Write([]byte{0x10, 0x00, 0x30, 0x00, 0x20, 0x00, 0x20, 0x00})
		}))
		defer srv.Close()
		svc := DefaultService(MOSS)
		svc.Endpoint = srv.URL
		svc.StreamFormat = StreamFormatAudio
		var audio Audio
		err := Stream(context.Background(), MOSS, svc, "test", Task{Text: "hello", Language: "en-US"}, func(a Audio) error { audio = a; return nil })
		if err != nil || audio.Rate != 48000 || string(audio.Data) != "\x20\x00\x20\x00" {
			t.Fatalf("got rate=%d data=%x err=%v", audio.Rate, audio.Data, err)
		}
	})

	t.Run("1.0-pro-fallback-mp3-omits-language", func(t *testing.T) {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if _, hasLang := body["language"]; hasLang {
				t.Errorf("moss-tts-1.0-pro must omit language: %v", body)
			}
			if calls == 1 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body["response_format"] != "mp3" || body["delivery_method"] != "audio" {
				t.Errorf("expected mp3 + audio fallback: %v", body)
			}
			if _, hasStream := body["stream"]; hasStream {
				t.Errorf("fallback must not include stream: %v", body)
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("mp3data"))
		}))
		defer srv.Close()
		svc := DefaultService(MOSS)
		svc.Endpoint = srv.URL
		svc.Model = "moss-tts-1.0-pro"
		var audio Audio
		err := Stream(context.Background(), MOSS, svc, "test", Task{Text: "测试", Language: "zh-CN"}, func(a Audio) error { audio = a; return nil })
		if err != nil || calls != 2 || audio.Rate != 0 || string(audio.Data) != "mp3data" {
			t.Fatalf("fallback failed: calls=%d audio=%+v err=%v", calls, audio, err)
		}
	})
}
