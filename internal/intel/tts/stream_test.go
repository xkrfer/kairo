package tts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAudioBeforeResponseCompletes(t *testing.T) {
	pcm := bytes.Repeat([]byte{1, 2}, 4800)
	encoded := base64.StdEncoding.EncodeToString(pcm)
	for _, tc := range []struct{ provider, kind, body string }{
		{OpenAI, "application/octet-stream", string(pcm)},
		{OpenAI, "text/event-stream", `: ping` + "\n\nevent: speech.audio.delta\ndata: {\"type\":\"speech.audio.delta\",\ndata: \"delta\":\"" + encoded + "\"}\n\n"},
		{OpenAI, "text/event-stream", "data: {\"type\":\"speech.audio.delta\",\"audio\":\"" + encoded + "\"}\n\ndata: {\"type\":\"speech.audio.done\"}\n\n"},
		{Gemini, "text/event-stream", `data: {"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;rate=24000","data":"` + encoded + `"}}]}}]}` + "\n\n"},
		{Volc, "application/json", `{"code":0,"data":"` + encoded + `"}` + "\n"},
		{MOSS, "text/event-stream", "data: {\"type\":\"speech.created\"}\n\ndata: {\"type\":\"speech.audio.delta\",\"audio\":\"" + encoded + "\"}\n\ndata: {\"type\":\"speech.audio.done\"}\n\n"},
		{MOSS, "application/octet-stream", string(pcm)},
	} {
		t.Run(tc.provider+"/"+tc.kind, func(t *testing.T) {
			played := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.kind)
				_, _ = w.Write([]byte(tc.body))
				w.(http.Flusher).Flush()
				select {
				case <-played:
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
					t.Error("buffered the whole response")
				}
			}))
			defer srv.Close()
			svc := DefaultService(tc.provider)
			svc.AppID = "app"
			svc.Endpoint = srv.URL
			var got []byte
			err := Stream(t.Context(), tc.provider, svc, "", Task{Text: "x"}, func(a Audio) error {
				if len(got) == 0 {
					close(played)
				}
				if a.Rate != 24000 || len(a.Data)%2 != 0 {
					t.Fatal("invalid frame format")
				}
				got = append(got, a.Data...)
				return nil
			})
			if err != nil || len(got) != len(pcm) || !bytes.Equal(got[720:len(got)-720], pcm[720:len(pcm)-720]) {
				t.Fatal(len(got), err)
			}
		})
	}
}

func TestLegacyRequests(t *testing.T) {
	for _, provider := range []string{OpenAI, Gemini, Volc, MOSS} {
		t.Run(provider, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				switch provider {
				case Gemini:
					if !strings.HasSuffix(r.URL.Path, ":generateContent") || r.URL.RawQuery != "" {
						t.Error(r.URL)
					}
					_, _ = fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"inlineData":{"data":"YWI="}}]}}]}`)
				case Volc:
					if body["req_params"].(map[string]any)["audio_params"].(map[string]any)["format"] != "mp3" {
						t.Error("missing MP3 retry")
					}
					_, _ = fmt.Fprint(w, `{"code":0,"data":"YWI="}`)
				case MOSS:
					if body["response_format"] != "mp3" || body["delivery_method"] != "audio" {
						t.Error("missing MOSS MP3 retry")
					}
					w.Header().Set("Content-Type", "audio/mpeg")
					_, _ = fmt.Fprint(w, "ab")
				default:
					if body["response_format"] != "mp3" {
						t.Error("missing MP3 retry")
					}
					w.Header().Set("Content-Type", "audio/mpeg")
					_, _ = fmt.Fprint(w, "ab")
				}
			}))
			defer srv.Close()
			svc := DefaultService(provider)
			svc.Endpoint, svc.AppID = srv.URL, "app"
			var got Audio
			err := Stream(t.Context(), provider, svc, "", Task{}, func(a Audio) error { got = a; return nil })
			if err != nil || calls.Load() != 2 || string(got.Data) != "ab" || (provider == Gemini) != (got.Rate > 0) {
				t.Fatal(err, got)
			}
		})
	}
}

func TestStreamCancelWhileWaitingForPCM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/pcm")
		_, _ = w.Write(make([]byte, 4096))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	svc := DefaultService(OpenAI)
	svc.Endpoint = srv.URL
	err := Stream(ctx, OpenAI, svc, "", Task{}, func(Audio) error { cancel(); return nil })
	if err == nil || ctx.Err() != context.Canceled {
		t.Fatal(err, ctx.Err())
	}
}

func TestAudioCompatibility(t *testing.T) {
	for _, tc := range []struct {
		provider, kind, body, want string
		rate                       int
	}{
		{OpenAI, "audio/mpeg", "encoded", "encoded", 0},
		{OpenAI, "application/octet-stream", "RIFF...", "RIFF...", 0},
		{OpenAI, "audio/pcm;rate=16000", "abcd", "abcd", 16000},
		{OpenAI, "audio/pcm;rate=48000;channels=2", "\x10\x00\x30\x00", "\x20\x00", 48000},
		{MOSS, "text/event-stream", "data: {\"type\":\"speech.created\",\"format\":\"pcm\",\"sample_rate\":48000,\"channels\":2,\"bit_depth\":16}\n\ndata: {\"type\":\"speech.audio.delta\",\"audio\":\"EAAwAA==\"}\n\ndata: {\"type\":\"speech.audio.done\"}\n\n", "\x20\x00", 48000},
		{OpenAI, "text/event-stream", "data: {\"data\":{\"audio\":\"YWJjZA==\",\"sample_rate\":22050}}\n\n", "abcd", 22050},
	} {
		var got Audio
		err := readAudio(strings.NewReader(tc.body), tc.kind, tc.provider, false, func(a Audio) error { got = a; return nil })
		if err != nil || string(got.Data) != tc.want || got.Rate != tc.rate {
			t.Fatal(tc.kind, got, err)
		}
	}
}

func TestStreamRejectsInvalidAudio(t *testing.T) {
	for _, tc := range []struct{ kind, body string }{
		{"audio/pcm", "abc"}, {"audio/pcm;channels=3", "abcd"}, {"audio/pcm;channels=2", "abc"},
		{"text/event-stream", "data: {\"data\":\"YWI=\"}\n\nevent: error\n"},
		{"text/event-stream", `data: {"code":123}`},
		{"text/event-stream", `data: {"delta":"bad"}`},
		{"text/event-stream", `data: {"audio":"bad"}`},
		{"text/event-stream", `data: {"type":"speech.failed"}`},
		{"text/event-stream", `data: {"type":"speech.created","bit_depth":32}`},
		{"text/event-stream", `data: {"data":`},
		{"application/json", `{"error":{"code":"failed"}}`},
	} {
		err := readAudio(strings.NewReader(tc.body), tc.kind, OpenAI, false, func(Audio) error { t.Fatal("played invalid response"); return nil })
		if err == nil {
			t.Fatal(tc.kind, tc.body)
		}
	}
}
