package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xkrfer/kairo/internal/bridge"
)

func TestToolbarWaveformFollowsSystemPlayback(t *testing.T) {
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

func TestToolbarSpeechCancellationAndSynthesisFailure(t *testing.T) {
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
		remaining, err := playSpeech(t.Context(), "test", unexpected, func(string) ([]byte, error) { return nil, errors.New("offline") })
		if err == nil || remaining != "test" {
			t.Fatal("lost fallback speech")
		}
	})
}
