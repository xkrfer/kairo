package settings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/speechui"
)

// Build the request on the UI thread, before starting any background work.
type checkRequest func(context.Context, func(bridge.PlaybackState)) error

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
	ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(8)).Children(func() {
		ui.Show(func() bool { d.modelsRev.Get(); return len(d.models) > 1 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.Text(func() string { return w.tr(i18n.SettingsCheckModel) }).Style(s.Width(tcFormLabelWidth), s.NoShrink(true), s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text))
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Basis(0)).Children(func() {
					w.searchableSelect(model, func() []field.SelectOption {
						d.modelsRev.Get()
						var opts []field.SelectOption
						for _, m := range d.models {
							opts = append(opts, field.SelectOption{Label: m.ID, Value: m.ID})
						}
						return opts
					}, func() string { return w.tr(i18n.SettingsCheckModel) }, func() string { return w.tr(i18n.SettingsNoModels) }, s.Fill)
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
			return func(ctx context.Context, _ func(bridge.PlaybackState)) error {
				return w.cb.TestProvider(ctx, url, kind, id, key)
			}, ""
		})
	})
}

func (w *Window) speechTest(provider string) {
	d := w.speech
	w.settingsCard(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX)).Children(func() {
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
				return func(ctx context.Context, playback func(bridge.PlaybackState)) error {
					return w.cb.TestSpeech(ctx, cfg, text, playback)
				}, ""
			})
		})
	})
}

func (w *Window) checkRow(speech bool, dependencies func(), hint func() string, prepare func() (checkRequest, i18n.Key)) {
	state := ui.NewSignal(bridge.PlaybackIdle)
	busy := ui.NewMemo(func() bool { return state.Get() != bridge.PlaybackIdle })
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
		state.Set(bridge.PlaybackIdle)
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
		state.Set(bridge.PlaybackPreparing)
		failed.Set(false)
		message.Set(w.trNow(i18n.SettingsChecking))
		post := ui.Current().Post
		go func() {
			defer stop()
			started := time.Now()
			err := request(ctx, func(next bridge.PlaybackState) {
				post(func() {
					if gen == generation {
						state.Set(next)
					}
				})
			})
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			elapsed := time.Since(started)
			post(func() {
				if gen != generation {
					return
				}
				generation++
				cancel = nil
				state.Set(bridge.PlaybackIdle)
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
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(func() string {
			if speech && state.Get() == bridge.PlaybackPlaying {
				return hint()
			}
			if message.Get() != "" {
				return message.Get()
			}
			return hint()
		}).Style(s.Grow(1), s.MinWidth(0), s.Basis(0), s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(func() s.Color {
			if message.Get() == "" || busy.Get() || failed.Get() {
				return tk.TextSecondary
			}
			return tk.Primary
		}))
		if speech {
			ui.DynamicOn(busy.Get, func(running bool) {
				label, click := i18n.SettingsTestSpeech, start
				if running {
					label, click = i18n.PanelStop, reset
				}
				w.ghostAction(nil, label, false, tcActionBtnWidth, click).Style(s.Reverse(true)).Children(func() {
					ui.DynamicOn(state.Get, speechui.Icon)
				})
			})
			return
		}
		ui.Show(busy, func() { w.ghostAction(lucide.SquareStop(), i18n.PanelStop, false, tcActionBtnWidth, reset) }, func() {
			w.ghostAction(lucide.PlugZap(), i18n.SettingsTestAI, true, tcActionBtnWidth, start)
		})
	})
}

// Never display an arbitrary provider response, URL, script, HTTP status code, or secret.
func (w *Window) checkError(err error, speech bool) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return w.trNow(i18n.SettingsCheckTimeout)
	}
	if errors.Is(err, tts.ErrAudioFormat) {
		return w.trNow(i18n.SettingsCheckAudio)
	}
	if speech {
		return w.trNow(i18n.SettingsSpeechFailed)
	}
	return w.trNow(i18n.SettingsCheckFailed)
}
