package settings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

// Build the request on the UI thread, before starting any background work.
type checkRequest func(context.Context) error

func (w *Window) providerTest(d *providerDraft) {
	model := ui.NewSignal("")
	ui.Watch(d.modelsRev.Get, func(_, _ int) {
		for _, m := range d.models {
			if model.Peek() == m.ID {
				return
			}
		}
		if len(d.models) == 0 {
			model.Set("")
			return
		}
		model.Set(d.models[0].ID)
	})
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(8)).Children(func() {
		ui.Show(func() bool { d.modelsRev.Get(); return len(d.models) > 1 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(func() string { return w.tr(i18n.SettingsCheckModel) }).Style(s.Width(68), s.FontSize(12.5), s.TextColor(theme.TokensOf().TextSecondary))
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Basis(0)).Children(func() {
					w.compactSelect(model, func() []field.SelectOption {
						d.modelsRev.Get()
						var opts []field.SelectOption
						for _, m := range d.models {
							opts = append(opts, field.SelectOption{Label: m.ID, Value: m.ID})
						}
						return opts
					}, nil, s.Fill)
				})
			})
		})
		w.checkRow(false, func() { d.baseURL.Get(); d.apiKey.Get(); d.providerType.Get(); model.Get() }, func() string {
			if model.Get() == "" {
				return w.tr(i18n.SettingsCheckListHint)
			}
			return w.tr(i18n.SettingsCheckModelHint)
		}, func() (checkRequest, i18n.Key) {
			url, kind, id, key := strings.TrimSpace(d.baseURL.Peek()), d.providerType.Peek(), model.Peek(), strings.TrimSpace(d.apiKey.Peek())
			if url == "" || w.cb.TestProvider == nil {
				return nil, i18n.SettingsDetectFailed
			}
			return func(ctx context.Context) error { return w.cb.TestProvider(ctx, url, kind, id, key) }, ""
		})
	})
}

func (w *Window) speechTest(provider string) {
	d := w.speech
	w.settingsCard(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(12, 16)).Children(func() {
			w.checkRow(true, func() {
				d.zh.Get()
				d.en.Get()
				d.rate.Get()
				d.pitch.Get()
				d.volume.Get()
				if svc, ok := d.services[provider]; ok {
					svc.endpoint.Get()
					svc.model.Get()
					svc.voice.Get()
					svc.appID.Get()
					svc.script.Get()
					svc.secret.Get()
				}
			}, func() string { return w.tr(i18n.SettingsSpeechSample) }, func() (checkRequest, i18n.Key) {
				cfg := d.config()
				if w.cb.TestSpeech == nil || (provider != tts.System && provider != tts.Edge && !cfg.Service().Valid(provider)) {
					return nil, i18n.SettingsSpeechInvalid
				}
				text := w.trNow(i18n.SettingsSpeechSample)
				return func(ctx context.Context) error { return w.cb.TestSpeech(ctx, cfg, text) }, ""
			})
		})
	})
}

func (w *Window) checkRow(speech bool, dependencies func(), hint func() string, prepare func() (checkRequest, i18n.Key)) {
	busy := ui.NewSignal(false)
	message := ui.NewSignal("")
	failed := ui.NewSignal(false)
	var cancel context.CancelFunc
	var generation uint64
	reset := func() {
		generation++
		if cancel != nil {
			cancel()
			cancel = nil
		}
		busy.Set(false)
		message.Set("")
	}
	// A draft edit invalidates even an in-flight test. Watch applies its
	// callback untracked, so resetting these signals cannot rerun the watch.
	ui.WatchFunc(func() struct{} {
		dependencies()
		return struct{}{}
	}, func(_, _ struct{}) { reset() }, nil)
	if w.win != nil {
		ui.OnCleanup(w.win.OnHide(reset))
	}
	ui.OnCleanup(func() {
		generation++
		if cancel != nil {
			cancel()
		}
	})
	start := func() {
		if busy.Peek() {
			return
		}
		request, problem := prepare()
		if request == nil {
			failed.Set(true)
			message.Set(w.trNow(problem))
			return
		}
		generation++
		gen := generation
		ctx, stop := context.WithTimeout(w.ctx, 60*time.Second)
		cancel = stop
		busy.Set(true)
		failed.Set(false)
		message.Set(w.trNow(i18n.SettingsChecking))
		post := ui.Current().Post
		go func() {
			defer stop()
			started := time.Now()
			err := request(ctx)
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			elapsed := time.Since(started)
			post(func() {
				if gen != generation {
					return
				}
				cancel = nil
				busy.Set(false)
				if errors.Is(err, context.Canceled) {
					message.Set("")
					return
				}
				failed.Set(err != nil)
				if err != nil {
					message.Set(w.checkError(err, speech))
					return
				}
				if speech {
					message.Set(w.trNow(i18n.SettingsSpeechPlayed))
				} else {
					message.Set(fmt.Sprintf("%s · %d ms", w.trNow(i18n.SettingsCheckOK), elapsed.Milliseconds()))
				}
			})
		}()
	}
	tk := theme.TokensOf()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(func() string {
			if message.Get() != "" {
				return message.Get()
			}
			return hint()
		}).Style(s.Grow(1), s.MinWidth(0), s.Basis(0), s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(func() s.Color {
			if message.Get() == "" || busy.Get() {
				return tk.TextSecondary
			}
			if failed.Get() {
				return tk.Error
			}
			return tk.Success
		}))
		ui.Show(busy, func() { w.iconButton(lucide.SquareStop(), i18n.PanelStop, action.Default, reset) }, func() {
			if speech {
				w.iconButton(lucide.CirclePlay(), i18n.SettingsTestSpeech, action.Default, start)
			} else {
				w.iconButton(lucide.PlugZap(), i18n.SettingsTestAI, action.Default, start)
			}
		})
	})
}

// Never display an arbitrary provider response, URL, script or secret.
func (w *Window) checkError(err error, speech bool) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return w.trNow(i18n.SettingsCheckTimeout)
	}
	if errors.Is(err, tts.ErrAudioFormat) {
		return w.trNow(i18n.SettingsCheckAudio)
	}
	msg := w.trNow(i18n.SettingsCheckFailed)
	if speech {
		msg = w.trNow(i18n.SettingsSpeechFailed)
	}
	if _, code, ok := strings.Cut(err.Error(), "HTTP "); ok && len(code) == 3 && strings.Trim(code, "0123456789") == "" {
		return "HTTP " + code + " · " + msg
	}
	return msg
}
