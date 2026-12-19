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
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestSpeechPreviewPlayback(t *testing.T) {
	cfg := app.DefaultConfig().TTS
	cfg.Provider = tts.System
	w := Window{ctx: t.Context(), bundle: i18n.NewManager("zh-CN", nil), speech: newSpeechDraft(cfg)}
	started := make(chan func(bridge.PlaybackState), 1)
	stopped := make(chan struct{}, 1)
	w.cb.TestSpeech = func(ctx context.Context, _ app.TTSConfig, _ string, playback func(bridge.PlaybackState)) error {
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
	w.speech.provider.Set(tts.Edge)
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
		cfg := app.DefaultConfig().TTS
		cfg.Provider = tts.Gemini
		w := Window{ctx: t.Context(), bundle: i18n.NewManager("zh-CN", nil), speech: newSpeechDraft(cfg)}
		d := w.newProviderDraft()
		d.models = []app.ProviderModel{{ID: "selected"}, {ID: "second"}}
		started := make(chan string, 1)
		stopped := make(chan struct{})
		check := func(ctx context.Context, model string) error {
			started <- model
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}
		w.cb.TestProvider = func(ctx context.Context, _, _, model, _ string) error { return check(ctx, model) }
		w.cb.TestSpeech = func(ctx context.Context, config app.TTSConfig, _ string, _ func(bridge.PlaybackState)) error {
			return check(ctx, config.Service().Model)
		}
		w.speech.services[tts.Gemini].model.Set("unsaved")
		tt := ui.NewTester(func() {
			theme.Apply()
			ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				if speech {
					w.speechSection()
				} else {
					w.providerCard(d)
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
			w.speech.services[tts.Gemini].voice.Set("another")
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
