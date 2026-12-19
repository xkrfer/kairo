package settings

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/asr"
)

func TestCaptionLanguageDownload(t *testing.T) {
	for _, outcome := range []string{"success", "cancel", "provider", "locale", "failure", "limit"} {
		t.Run(outcome, func(t *testing.T) {
			cfg := app.DefaultConfig()
			cfg.Language = app.LanguageEN
			var installed atomic.Bool
			started := make(chan func(int), 1)
			finish := make(chan error, 1)
			cancelled := make(chan struct{})
			var saved string
			w := newWindowState(cfg, Callbacks{
				AppleSpeechLocales: func() []bridge.SpeechLocale {
					return []bridge.SpeechLocale{
						{ID: "en-US", Name: "English", Available: true},
						{ID: "zh-CN", Name: "Mandarin", Available: true},
						{ID: "ja-JP", Name: "Japanese", Available: installed.Load(), Reserved: installed.Load()},
						{ID: "ko-KR", Name: "Korean"},
					}
				},
				UpdateSpeechAsset: func(ctx context.Context, id string, release bool, progress func(int)) error {
					if id != "ja-JP" || release {
						t.Error("unexpected request", id, release)
					}
					started <- progress
					select {
					case <-ctx.Done():
						close(cancelled)
						return nil
					case err := <-finish:
						installed.Store(err == nil)
						return err
					}
				},
				SaveConfig: func(next app.Config) error { saved = next.Captions.ASR.AppleLocale; return nil },
			})
			defer w.Close()
			w.navigate(sectionCaptions)
			v := ui.NewTester(w.view, 920, 920)
			defer v.Close()
			click := func(text string) {
				t.Helper()
				if err := v.Click(text); err != nil {
					t.Fatal(err, v.Texts())
				}
				v.Advance(250 * time.Millisecond)
			}
			click("Download languages")
			if !v.HasExactText("Japanese") || !v.HasExactText("Installed") || len(started) > 0 {
				t.Fatal(v.Texts())
			}
			w.speechAssets.search.Set("JA-jp")
			v.Frame()
			if v.HasExactText("Korean") || !v.HasExactText("Japanese") {
				t.Fatal("filter failed")
			}
			click("Download and use")
			var report func(int)
			select {
			case report = <-started:
			case <-time.After(time.Second):
				t.Fatal("download not started")
			}
			report(37)
			v.Frame()
			if !v.HasText("37%") || w.captions.appleLocale.Peek() != "en-US" {
				t.Fatal("premature switch or missing progress", v.Texts())
			}
			want := "en-US"
			switch outcome {
			case "cancel":
				click("Cancel")
			case "provider":
				w.captions.provider.Set(asr.Realtime)
				v.Frame()
			case "locale":
				want = "zh-CN"
				w.captions.appleLocale.Set(want)
				v.Frame()
			case "failure":
				finish <- bridge.ErrSpeechAssetFailed
			case "limit":
				finish <- bridge.ErrSpeechAssetLimit
			case "success":
				want = "ja-JP"
				finish <- nil
			}
			if outcome == "cancel" || outcome == "provider" || outcome == "locale" {
				select {
				case <-cancelled:
				case <-time.After(time.Second):
					t.Fatal("download not cancelled")
				}
				report(99)
			}
			for deadline := time.Now().Add(time.Second); w.speechAssets.busy.Peek() != "" && time.Now().Before(deadline); {
				v.Frame()
			}
			v.Frame()
			if w.captions.appleLocale.Peek() != want || w.speechAssets.busy.Peek() != "" || v.HasText("99%") {
				t.Fatal("completion changed wrong selection", v.Texts())
			}
			if outcome == "failure" && !v.HasExactText("Retry") || outcome == "limit" && !v.HasText("Reservation limit") {
				t.Fatal(v.Texts())
			}
			if outcome == "success" {
				w.flushAutoSave()
				if saved != want || !v.HasText("Japanese · Installed") || v.HasExactText("Download and use") {
					t.Fatal("download not persisted", saved, v.Texts())
				}
			}
		})
	}
}
