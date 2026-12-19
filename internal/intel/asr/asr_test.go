package asr_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xkrfer/kairo/internal/intel/asr"
)

func TestLocalAndUnknownProvidersNeverDialRealtime(t *testing.T) {
	endpoint := mockServer(t, func(*websocket.Conn, *http.Request) { t.Error("unexpected network connection") })
	cfg := asr.Config{Provider: asr.Apple, AppleLocale: "en-US", Endpoint: endpoint, Language: "invalid-cloud-language"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{asr.Apple, "unknown", ""} {
		cfg.Provider = provider
		cfg.Language = ""
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		err := cfg.Stream(ctx, nil, func(asr.Event) { t.Error("unexpected cloud transcript") })
		cancel()
		if err == nil {
			t.Fatal("wrong provider routed to realtime")
		}
	}
	cfg.Provider = asr.Apple
	cfg.AppleLocale = ""
	if cfg.Validate() == nil {
		t.Fatal("Apple Speech requires a fixed spoken language")
	}
}

func TestConfig(t *testing.T) {
	for _, c := range []asr.Config{
		{APIKey: "secret"},
		{Endpoint: "wss://example.org/custom?version=1", Model: "custom", Language: "zh"},
		{Endpoint: "ws://localhost:9000", Language: "EN"},
		{Endpoint: "ws://127.0.0.1"},
		{Endpoint: "ws://[::1]"},
	} {
		c.Provider = asr.Realtime
		if err := c.Validate(); err != nil {
			t.Error(err)
		}
		b, err := json.Marshal(c)
		if err != nil || strings.Contains(string(b), "secret") {
			t.Error("failed to serialize public configuration")
		}
	}
	for _, c := range []asr.Config{
		{}, {APIKey: "secret\r\nAnother: header"},
		{Endpoint: "https://example.org"}, {Endpoint: "wss:///empty"},
		{Endpoint: "ws://localhost.example.org"}, {Endpoint: "ws://192.168.1.2"},
		{Endpoint: "wss://secret@example.org"}, {Endpoint: "wss://example.org/#secret"},
		{Endpoint: "ws://localhost:70000"}, {Endpoint: "wss://%zz/secret"},
		{APIKey: "secret", Language: "en-US"}, {APIKey: "secret", Language: "zz"},
		{APIKey: "secret", Model: "gpt-realtime-whisper"},
	} {
		c.Provider = asr.Realtime
		if err := c.Validate(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("unsafe configuration returned %v", err)
		}
	}
}

func mockServer(t *testing.T, serve func(*websocket.Conn, *http.Request)) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrade websocket.Upgrader
		ws, err := upgrade.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.Close()
		ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		serve(ws, r)
	}))
	t.Cleanup(s.Close)
	return "ws" + strings.TrimPrefix(s.URL, "http") + "/custom?version=1"
}

func TestStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	endpoint := mockServer(t, func(ws *websocket.Conn, r *http.Request) {
		if r.URL.RequestURI() != "/custom?version=1" || r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("OpenAI-Beta") != "" {
			t.Error("incorrect handshake")
		}
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"session.created"}`))
		var got, want any
		if err := ws.ReadJSON(&got); err != nil {
			t.Error(err)
			return
		}
		json.Unmarshal([]byte(`{
			"type":"session.update",
			"session":{"type":"transcription","audio":{"input":{
				"format":{"type":"audio/pcm","rate":24000},
				"transcription":{"model":"gpt-4o-mini-transcribe","language":"en"},
				"turn_detection":{"type":"server_vad"}
			}}}
		}`), &want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("session update = %v", got)
		}
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"session.updated"}`))
		var frame struct{ Type, Audio string }
		if err := ws.ReadJSON(&frame); err != nil || frame.Type != "input_audio_buffer.append" || frame.Audio != "AID/fw==" {
			t.Errorf("PCM frame = %v, err = %v", frame, err)
			return
		}
		for _, event := range []string{
			`{"type":"input_audio_buffer.speech_started","item_id":"a"}`,
			`{"type":"input_audio_buffer.committed","item_id":"a"}`,
			`{"type":"conversation.item.input_audio_transcription.delta","item_id":"a","delta":"Hello"}`,
			`{"type":"input_audio_buffer.speech_started","item_id":"b"}`,
			`{"type":"conversation.item.input_audio_transcription.delta","item_id":"b","delta":"你好"}`,
			`{"type":"conversation.item.input_audio_transcription.delta","item_id":"a","delta":" there"}`,
			`{"type":"conversation.item.input_audio_transcription.completed","item_id":"b","transcript":"你好！"}`,
			`{"type":"conversation.item.input_audio_transcription.completed","item_id":"a","transcript":"Hello, there!"}`,
		} {
			if err := ws.WriteMessage(websocket.TextMessage, []byte(event)); err != nil {
				t.Error(err)
				return
			}
		}
		ws.ReadMessage()
	})
	pcm := make(chan []byte, 1)
	pcm <- []byte{0, 128, 255, 127}
	cfg := asr.Config{Provider: asr.Realtime, Endpoint: endpoint, APIKey: "secret", Language: "EN", Model: "gpt-4o-mini-transcribe"}
	var got []asr.Event
	err := cfg.Stream(ctx, pcm, func(e asr.Event) {
		got = append(got, e)
		if e.Final && e.ID == "a" {
			cancel()
		}
	})
	want := []asr.Event{
		{ID: "a"}, {ID: "a", Text: "Hello"}, {ID: "b"}, {ID: "b", Text: "你好"},
		{ID: "a", Text: "Hello there"}, {ID: "b", Text: "你好！", Final: true},
		{ID: "a", Text: "Hello, there!", Final: true},
	}
	if !errors.Is(err, context.Canceled) || !slices.Equal(got, want) {
		t.Fatalf("events = %+v, err = %v", got, err)
	}
}

func TestLiveTranscriptionCommitsAtPause(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	endpoint := mockServer(t, func(ws *websocket.Conn, _ *http.Request) {
		_, update, err := ws.ReadMessage()
		if err != nil || !bytes.Contains(update, []byte(`"turn_detection":null`)) || !bytes.Contains(update, []byte(`"languages":["ja"]`)) || !bytes.Contains(update, []byte(`"model":"gpt-live-transcribe"`)) {
			t.Errorf("unexpected session %s", update)
			return
		}
		_ = ws.WriteJSON(map[string]string{"type": "session.updated"})
		for i := 0; i < 7; i++ {
			var frame struct{ Type string }
			if err := ws.ReadJSON(&frame); err != nil {
				t.Error(err)
				return
			}
			if i < 6 && frame.Type != "input_audio_buffer.append" || i == 6 && frame.Type != "input_audio_buffer.commit" {
				t.Errorf("frame %d: %s", i, frame.Type)
				return
			}
		}
		_ = ws.WriteJSON(map[string]string{"type": "input_audio_buffer.committed", "item_id": "one"})
		_ = ws.WriteJSON(map[string]string{"type": "conversation.item.input_audio_transcription.completed", "item_id": "one", "transcript": "こんばんは"})
		_, _, _ = ws.ReadMessage()
	})
	samples := make(chan []byte, 6)
	for range 3 {
		samples <- bytes.Repeat([]byte{0, 12}, 2400)
	}
	for range 3 {
		samples <- make([]byte, 4800)
	}
	var got []asr.Event
	err := (asr.Config{Provider: asr.Realtime, Endpoint: endpoint, Language: "ja"}).Stream(ctx, samples, func(e asr.Event) {
		got = append(got, e)
		if e.Final {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(got, []asr.Event{{ID: "one"}, {ID: "one", Text: "こんばんは", Final: true}}) {
		t.Fatal(got, err)
	}
}

func TestDelayedCommitAcknowledgment(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	endpoint := mockServer(t, func(ws *websocket.Conn, _ *http.Request) {
		_, _, _ = ws.ReadMessage()
		_ = ws.WriteJSON(map[string]string{"type": "session.updated"})
		_, _, _ = ws.ReadMessage()
		var msg struct{ Type string }
		if ws.ReadJSON(&msg) != nil || msg.Type != "input_audio_buffer.commit" {
			t.Error("missing last commit")
			return
		}
		<-time.After(1100 * time.Millisecond)
		_ = ws.WriteJSON(map[string]string{"type": "input_audio_buffer.committed", "item_id": "last"})
		_ = ws.WriteJSON(map[string]string{"type": "conversation.item.input_audio_transcription.completed", "item_id": "last", "transcript": "done"})
		_, _, _ = ws.ReadMessage()
	})
	pcm := make(chan []byte, 1)
	pcm <- bytes.Repeat([]byte{0, 12}, 2400)
	close(pcm)
	var last asr.Event
	err := (asr.Config{Provider: asr.Realtime, Endpoint: endpoint}).Stream(ctx, pcm, func(e asr.Event) { last = e })
	if err != nil || !last.Final || last.Text != "done" {
		t.Fatal(last, err)
	}
}

func TestDrainOnClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	endpoint := mockServer(t, func(ws *websocket.Conn, r *http.Request) {
		_, update, err := ws.ReadMessage()
		if err != nil || r.Header.Get("Authorization") != "" || !bytes.Contains(update, []byte(`"model":"other"`)) || bytes.Contains(update, []byte("language")) {
			t.Error("expected anonymous custom model with automatic language detection")
			return
		}
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"session.updated"}`))
		var frame struct {
			Type  string
			Audio []byte
		}
		if ws.ReadJSON(&frame) != nil || !bytes.Equal(frame.Audio, []byte{1, 2}) {
			t.Error("missing last audio frame")
			return
		}
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"input_audio_buffer.speech_started","item_id":"last"}`))
		if ws.ReadJSON(&frame) != nil || frame.Type != "input_audio_buffer.append" || len(frame.Audio) < 24000 || !bytes.Equal(frame.Audio, make([]byte, len(frame.Audio))) {
			t.Error("missing VAD silence after EOF")
			return
		}
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"conversation.item.input_audio_transcription.completed","item_id":"last","transcript":"bye"}`))
		ws.ReadMessage()
	})
	pcm := make(chan []byte, 1)
	pcm <- []byte{1, 2}
	close(pcm)
	var got []asr.Event
	cfg := asr.Config{Provider: asr.Realtime, Endpoint: endpoint, Model: "other"}
	err := cfg.Stream(ctx, pcm, func(e asr.Event) { got = append(got, e) })
	want := []asr.Event{{ID: "last"}, {ID: "last", Text: "bye", Final: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("events = %+v, err = %v", got, err)
	}
}

func TestRedirectRejected(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("followed redirect")
	}))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"?secret", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	cfg := asr.Config{Provider: asr.Realtime, Endpoint: "ws" + strings.TrimPrefix(s.URL, "http") + "/secret", APIKey: "secret"}
	err := cfg.Stream(t.Context(), nil, func(asr.Event) {})
	if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "307") {
		t.Fatalf("handshake error = %v", err)
	}
}

func TestCancelDuringUpgrade(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stop := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-stop
	}))
	defer s.Close()
	defer close(stop)
	cfg := asr.Config{Provider: asr.Realtime, Endpoint: "ws" + strings.TrimPrefix(s.URL, "http")}
	result := make(chan error, 1)
	go func() { result <- cfg.Stream(ctx, nil, func(asr.Event) {}) }()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not interrupt the upgrade")
	}
}

func TestLimitPendingSpeech(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	endpoint := mockServer(t, func(ws *websocket.Conn, _ *http.Request) {
		ws.ReadMessage()
		ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"session.updated"}`))
		for id := range 64 {
			if ws.WriteJSON(map[string]string{"type": "input_audio_buffer.speech_started", "item_id": fmt.Sprint(id)}) != nil {
				return
			}
		}
		ws.ReadMessage()
	})
	count := 0
	err := (asr.Config{Provider: asr.Realtime, Endpoint: endpoint}).Stream(ctx, nil, func(asr.Event) { count++ })
	if err == nil || ctx.Err() != nil || count == 0 || count >= 64 {
		t.Fatalf("accepted %d pending turns, err = %v", count, err)
	}
}

func TestRejectServerErrorsAndBoundMemory(t *testing.T) {
	for name, message := range map[string]string{
		"api":           `{"type":"error","error":{"message":"secret"}}`,
		"failed":        `{"type":"conversation.item.input_audio_transcription.failed","item_id":"a","error":{"message":"secret"}}`,
		"invalid":       `{"type":"conversation.item.input_audio_transcription.completed","transcript":"secret"}`,
		"large delta":   fmt.Sprintf(`{"type":"conversation.item.input_audio_transcription.delta","item_id":"a","delta":"%s"}`, strings.Repeat("x", 128<<10)),
		"large message": fmt.Sprintf(`{"type":"ignored","data":"%s"}`, strings.Repeat("x", 2<<20)),
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			endpoint := mockServer(t, func(ws *websocket.Conn, _ *http.Request) {
				ws.ReadMessage()
				ws.WriteMessage(websocket.TextMessage, []byte(message))
				ws.ReadMessage()
			})
			cfg := asr.Config{Provider: asr.Realtime, Endpoint: endpoint, APIKey: "secret"}
			err := cfg.Stream(ctx, nil, func(asr.Event) { t.Error("unexpected event") })
			if err == nil || ctx.Err() != nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("server error = %v", err)
			}
		})
	}
}
