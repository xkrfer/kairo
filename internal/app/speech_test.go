package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestWaveformFollowsSystemPlayback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		playing := func() bool {
			elapsed := time.Since(start)
			return elapsed >= 200*time.Millisecond && elapsed < 800*time.Millisecond
		}
		var states []bridge.PlaybackState
		err := waitForSpeech(t.Context(), playing, func(state bridge.PlaybackState) {
			if !playing() {
				t.Error("animation appeared before speech")
			}
			states = append(states, state)
		})
		if err != nil || time.Since(start) < 800*time.Millisecond || !slices.Equal(states, []bridge.PlaybackState{bridge.PlaybackPlaying}) {
			t.Fatal(states, err)
		}
	})
}

type testSpeechPlayer struct {
	blocks []string
	until  time.Time
	closed bool
}

func (p *testSpeechPlayer) Write(data []byte, _ int) error {
	p.blocks = append(p.blocks, string(data))
	p.until = time.Now().Add(time.Second)
	p.closed = false
	return nil
}

func (p *testSpeechPlayer) Pending() int { return max(0, int(time.Until(p.until).Milliseconds())) }
func (p *testSpeechPlayer) Close()       { p.closed = true; p.until = time.Time{} }

func TestSpeechPrefetchAndDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := new(testSpeechPlayer)
		start := time.Now()
		first := strings.Repeat("一", 110) + "。"
		second := strings.Repeat("二", 400)
		synth := func(ctx context.Context, text string, emit func(tts.Audio) error) error {
			if text == second && time.Since(start) >= time.Second {
				t.Error("next request waited until playback ended")
			}
			return emit(tts.Audio{Data: []byte(text)})
		}
		remaining, err := playSpeech(t.Context(), first+second, nil, p, synth)
		if err != nil || remaining != "" || !slices.Equal(p.blocks, []string{first, second}) || !p.closed || time.Since(start) != 2*time.Second {
			t.Fatal(remaining, err, p, time.Since(start))
		}
	})
}

func TestSpeechCancelStopsCurrentAndPrefetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		p := new(testSpeechPlayer)
		done := make(chan struct{}, 2)
		synth := func(ctx context.Context, text string, emit func(tts.Audio) error) error {
			defer func() { done <- struct{}{} }()
			if len(text) == 120 {
				if err := emit(tts.Audio{Data: []byte("ok"), Rate: 24000}); err != nil {
					return err
				}
			} else {
				cancel()
			}
			<-ctx.Done()
			return ctx.Err()
		}
		_, err := playSpeech(ctx, strings.Repeat("a", 500), nil, p, synth)
		synctest.Wait()
		if !errors.Is(err, context.Canceled) || !p.closed || len(done) != 2 || !slices.Equal(p.blocks, []string{"ok"}) {
			t.Fatal(err, p, len(done))
		}
	})
}

func TestSpeechFailedPrefetchPreservesTail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := new(testSpeechPlayer)
		start := time.Now()
		first, second := strings.Repeat("a", 120), strings.Repeat("b", 400)
		failure := errors.New("offline")
		synth := func(ctx context.Context, text string, emit func(tts.Audio) error) error {
			if text == second {
				return failure
			}
			return emit(tts.Audio{Data: []byte("ok"), Rate: 24000})
		}
		remaining, err := playSpeech(t.Context(), first+second, nil, p, synth)
		if !errors.Is(err, failure) || remaining != second || time.Since(start) != time.Second || !p.closed {
			t.Fatal(err, remaining, time.Since(start))
		}
	})
}

func TestSpeechCancellationAndSynthesisFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, cancel)
		unexpected := func(bridge.PlaybackState) { t.Error("animation started without playback") }
		if err := waitForSpeech(ctx, func() bool { return false }, unexpected); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if err := waitForSpeech(t.Context(), func() bool { return false }, unexpected); err == nil {
			t.Fatal("unavailable system voice reported success")
		}
		remaining, err := playSpeech(t.Context(), "test", unexpected, &bridge.SpeechPlayer{}, func(context.Context, string, func(tts.Audio) error) error { return errors.New("offline") })
		if err == nil || remaining != "test" {
			t.Fatal("lost fallback speech")
		}
	})
}

// Exercise the full HTTP -> native output path with silence. The server never
// completes its response, so waiting for EOF cannot pass this test.
func TestNativeOnlineSpeechStartsBeforeEOF(t *testing.T) {
	if os.Getenv("KAIRO_TEST_AUDIO") != "1" {
		t.Skip("set KAIRO_TEST_AUDIO=1 with an audio output device")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/pcm")
		_, _ = w.Write(make([]byte, 4800))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	model := ModelConfig{ID: "tts-1", Kind: ModelKindTTS, Protocol: tts.OpenAI, BaseURL: srv.URL, Model: "gpt-4o-mini-tts", Voice: "alloy"}
	cfg := normalizeTTS(TTSConfig{ModelRef: model.ID}, []ModelConfig{model})
	started := false
	_, err := playOnlineSpeech(ctx, cfg, model, true, "test", "en-US", func(state bridge.PlaybackState) {
		if state == bridge.PlaybackPlaying {
			started = true
			cancel()
		}
	})
	if !started || !errors.Is(err, context.Canceled) {
		t.Fatal(started, err)
	}
}
