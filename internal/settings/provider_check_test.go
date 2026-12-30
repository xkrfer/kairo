package settings

import (
	"bytes"
	"context"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestSpeechPreviewPlayback(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.TTS.ModelRef = tts.System
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	started := make(chan func(bridge.PlaybackState), 1)
	stopped := make(chan struct{}, 1)
	w.cb.TestSpeech = func(ctx context.Context, _ app.TTSConfig, _ *app.ModelConfig, _ string, playback func(bridge.PlaybackState)) error {
		started <- playback
		<-ctx.Done()
		stopped <- struct{}{}
		return ctx.Err()
	}
	tt := ui.NewTester(func() {
		theme.Apply()
		ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(w.speechSection)
	}, 500, 480)
	start := func() func(bridge.PlaybackState) {
		t.Helper()
		if err := tt.Click("测试朗读"); err != nil {
			t.Fatal(err)
		}
		select {
		case playback := <-started:
			return playback
		case <-time.After(time.Second):
			t.Fatal("preview did not start")
			return nil
		}
	}
	waitForStop := func() {
		t.Helper()
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("preview was not cancelled")
		}
	}
	playback := start()
	tt.MoveTo(ui.Point{})
	tt.Advance(300 * time.Millisecond)
	waiting := tt.Image()
	tt.Advance(200 * time.Millisecond)
	if !tt.HasExactText("停止") || !bytes.Equal(waiting.Pix, tt.Image().Pix) {
		t.Fatal("preview should be stoppable and still while preparing")
	}
	playback(bridge.PlaybackPlaying)
	tt.Frame()
	playing := tt.Image()
	tt.Advance(200 * time.Millisecond)
	if !tt.HasExactText("停止") || bytes.Equal(playing.Pix, tt.Image().Pix) {
		t.Fatal("preview should be stoppable and animate during playback")
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	waitForStop()
	playback(bridge.PlaybackPlaying)
	tt.Frame()
	if !tt.HasExactText("测试朗读") {
		t.Fatal("a late playback update restarted the stopped preview")
	}
	previous := start()
	w.speech.modelRef.Set(tts.Edge)
	tt.Frame()
	waitForStop()
	previous(bridge.PlaybackPlaying)
	tt.Frame()
	if !tt.HasExactText("测试朗读") {
		t.Fatal("a late playback update affected the new service")
	}
	start()
	tt.Close()
	waitForStop()
}

func TestProviderChecksUseDraftAndCancel(t *testing.T) {
	for _, speech := range []bool{false, true} {
		cfg := app.DefaultConfig()
		cfg.Language = app.LanguageZhCN
		cfg.Models = []app.ModelConfig{
			{ID: "llm-1", Name: "OpenAI", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, BaseURL: "https://api.openai.com", Model: "selected"},
			{ID: "tts-1", Name: "Gemini TTS", Kind: app.ModelKindTTS, Protocol: tts.Gemini, BaseURL: "https://generativelanguage.googleapis.com/v1beta", Model: "unsaved", Voice: "Kore"},
		}
		cfg.TTS.ModelRef = "tts-1"
		w := newWindowState(cfg, Callbacks{})
		defer w.Close()
		started := make(chan string, 1)
		stopped := make(chan struct{})
		check := func(ctx context.Context, model string) error {
			started <- model
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}
		w.cb.TestProvider = func(ctx context.Context, _, _, model, _ string) error { return check(ctx, model) }
		w.cb.TestSpeech = func(ctx context.Context, _ app.TTSConfig, model *app.ModelConfig, _ string, _ func(bridge.PlaybackState)) error {
			return check(ctx, model.Model)
		}
		tt := ui.NewTester(func() {
			theme.Apply()
			ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				if speech {
					w.speechSection()
				} else {
					w.modelEditorBody(w.modelDrafts[0])
				}
			})
		}, 620, 620)
		label, want := "测试连接", "selected"
		if speech {
			label, want = "测试朗读", "unsaved"
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-started:
			if got != want {
				t.Fatalf("model %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("test did not start")
		}
		if speech {
			w.modelDrafts[1].voice.Set("another")
			tt.Frame()
		} else if err := tt.Click("停止"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("test did not cancel")
		}
		tt.Frame()
		if _, ok := tt.Find(label); !ok {
			t.Fatal("test button did not reset")
		}
		tt.Close()
	}
}

func TestModelTTSTestUsesNeutralRateIndependentOfGlobalSpeechRate(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.TTS.Rate = 50 // 1.5x global speech speed
	cfg.Models = []app.ModelConfig{
		{ID: "tts-1", Name: "MOSS", Kind: app.ModelKindTTS, Protocol: tts.MOSS, BaseURL: "https://api.moss.cn", Model: "moss-tts-2.0-flash-preview", Voice: "v1"},
	}
	cfg.TTS.ModelRef = "tts-1"
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()

	gotRate := make(chan int, 2)
	w.cb.TestSpeech = func(ctx context.Context, scfg app.TTSConfig, _ *app.ModelConfig, _ string, _ func(bridge.PlaybackState)) error {
		gotRate <- scfg.Rate
		return nil
	}

	// Model modal preview uses its own independent preview rate (defaults to 0 = 1.0x, ignores global 50).
	ttModal := ui.NewTester(func() {
		theme.Apply()
		w.modelEditorBody(w.modelDrafts[0])
	}, 620, 620)
	if err := ttModal.Click("测试朗读"); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-gotRate:
		if r != 0 {
			t.Fatalf("model modal default preview rate = %d, want 0 (1.0x)", r)
		}
	case <-time.After(time.Second):
		t.Fatal("model modal preview did not run")
	}
	// Adjusting modal previewRate affects modal preview only, not global speech.rate.
	w.modelDrafts[0].previewRate.Set(30)
	ttModal.Frame()
	if w.speech.rate.Peek() != 50 {
		t.Fatalf("global speech rate mutated: got %d, want 50", w.speech.rate.Peek())
	}
	if err := ttModal.Click("测试朗读"); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-gotRate:
		if r != 30 {
			t.Fatalf("model modal preview rate = %d, want 30 (1.3x)", r)
		}
	case <-time.After(time.Second):
		t.Fatal("model modal preview did not run with updated previewRate")
	}
	ttModal.Close()

	// Speech section preview must use global speech rate (50 = 1.5x).
	ttSpeech := ui.NewTester(func() {
		theme.Apply()
		w.speechSection()
	}, 620, 620)
	if err := ttSpeech.Click("测试朗读"); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-gotRate:
		if r != 50 {
			t.Fatalf("speech section preview rate = %d, want 50 (1.5x)", r)
		}
	case <-time.After(time.Second):
		t.Fatal("speech section preview did not run")
	}
	ttSpeech.Close()
}
