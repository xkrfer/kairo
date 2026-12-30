package settings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/speechui"
)

// Build the request on the UI thread, before starting any background work.
type checkRequest func(context.Context, func(bridge.PlaybackState)) error

func (w *Window) modelLLMTest(d *modelDraft) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(8)).Children(func() {
		w.checkRow(false, func() {
			d.baseURL.Get()
			d.apiKey.Get()
			d.protocol.Get()
			d.model.Get()
		}, func() string {
			if strings.TrimSpace(d.model.Get()) == "" {
				return w.tr(i18n.SettingsCheckListHint)
			}
			return w.tr(i18n.SettingsCheckModelHint)
		}, func() (checkRequest, i18n.Key) {
			url, kind, id, key := strings.TrimSpace(d.baseURL.Peek()), d.protocol.Peek(), strings.TrimSpace(d.model.Peek()), strings.TrimSpace(d.apiKey.Peek())
			if url == "" || w.cb.TestProvider == nil {
				return nil, i18n.SettingsDetectFailed
			}
			return func(ctx context.Context, _ func(bridge.PlaybackState)) error {
				return w.cb.TestProvider(ctx, url, kind, id, key)
			}, ""
		})
	})
}

func (w *Window) modelTTSTest(d *modelDraft) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX)).Children(func() {
		w.checkRow(true, func() {
			d.protocol.Get()
			d.baseURL.Get()
			d.model.Get()
			d.voice.Get()
			d.streamFormat.Get()
			d.appID.Get()
			d.apiKey.Get()
			if d.previewRate != nil {
				d.previewRate.Get()
			}
		}, func() string { return w.tr(i18n.SettingsSpeechSample) }, func() (checkRequest, i18n.Key) {
			m := d.config()
			if w.cb.TestSpeech == nil || !m.ValidTTS() {
				return nil, i18n.SettingsSpeechInvalid
			}
			// Model modal preview uses its own independent preview speed, never mutating global speech speed.
			cfg := app.TTSConfig{ModelRef: m.ID}
			if d.previewRate != nil {
				cfg.Rate = d.previewRate.Peek()
			}
			text := w.trNow(i18n.SettingsSpeechSample)
			return func(ctx context.Context, playback func(bridge.PlaybackState)) error {
				return w.cb.TestSpeech(ctx, cfg, &m, text, playback)
			}, ""
		})
	})
}

func (w *Window) speechTest(modelRef string) {
	d := w.speech
	ui.Box().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX)).Children(func() {
		w.checkRow(true, func() {
			d.modelRef.Get()
			d.zh.Get()
			d.en.Get()
			d.rate.Get()
			d.pitch.Get()
			d.volume.Get()
			if w.modelsRev != nil {
				w.modelsRev.Get()
			}
			if md := w.findModelDraft(modelRef); md != nil {
				md.kind.Get()
				md.protocol.Get()
				md.baseURL.Get()
				md.model.Get()
				md.voice.Get()
				md.streamFormat.Get()
				md.appID.Get()
				md.apiKey.Get()
			}
		}, func() string { return w.tr(i18n.SettingsSpeechSample) }, func() (checkRequest, i18n.Key) {
			cfg := d.config()
			if w.cb.TestSpeech == nil {
				return nil, i18n.SettingsSpeechInvalid
			}
			var modelPtr *app.ModelConfig
			if modelRef != tts.System && modelRef != tts.Edge {
				md := w.findModelDraft(modelRef)
				if md == nil {
					return nil, i18n.SettingsSpeechInvalid
				}
				m := md.config()
				if !m.ValidTTS() {
					return nil, i18n.SettingsSpeechInvalid
				}
				modelPtr = &m
			}
			text := w.trNow(i18n.SettingsSpeechSample)
			return func(ctx context.Context, playback func(bridge.PlaybackState)) error {
				return w.cb.TestSpeech(ctx, cfg, modelPtr, text, playback)
			}, ""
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

// Never display an arbitrary provider response, URL, HTTP status code, or secret.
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
