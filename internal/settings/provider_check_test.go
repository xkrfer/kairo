package settings

import (
	"context"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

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
		w.cb.TestSpeech = func(ctx context.Context, config app.TTSConfig, _ string) error {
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
