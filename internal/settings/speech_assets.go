package settings

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/asr"
)

// Window-owned state lets the download continue when preferences are hidden
// or the user visits another pane. Only the selected locale is persisted.
type speechAssetState struct {
	locales           *ui.Signal[[]bridge.SpeechLocale]
	loading, expanded *ui.Signal[bool]
	search, busy      *ui.Signal[string]
	progress          *ui.Signal[int]
	message           *ui.Signal[i18n.Key]
	last              bridge.SpeechLocale
	release           bool
	cancel            context.CancelFunc
	request, refresh  uint64
}

func newSpeechAssetState() speechAssetState {
	return speechAssetState{
		locales: ui.NewSignalFunc[[]bridge.SpeechLocale](nil, nil), loading: ui.NewSignal(false), expanded: ui.NewSignal(false),
		search: ui.NewSignal(""), busy: ui.NewSignal(""), progress: ui.NewSignal(0), message: ui.NewSignal(i18n.Key("")),
	}
}

func (w *Window) refreshSpeechAssets() {
	a := &w.speechAssets
	load := w.cb.AppleSpeechLocales
	if load == nil {
		return
	}
	a.refresh++
	gen := a.refresh
	apply := func(locales []bridge.SpeechLocale) {
		if gen != a.refresh || w.ctx.Err() != nil {
			return
		}
		if locales != nil {
			a.locales.Set(locales)
		}
		a.loading.Set(false)
	}
	if w.win == nil {
		apply(load())
		return
	}
	a.loading.Set(true)
	post := ui.Current().Post
	go func() {
		rows := load()
		post(func() { apply(rows) })
	}()
}

func (w *Window) cancelSpeechAsset() {
	a := &w.speechAssets
	if a.cancel == nil {
		return
	}
	a.request++
	a.cancel()
	a.cancel = nil
	a.busy.Set("")
	a.message.Set("")
	w.refreshSpeechAssets()
}

func (w *Window) updateSpeechAsset(locale bridge.SpeechLocale, release bool) {
	a := &w.speechAssets
	update := w.cb.UpdateSpeechAsset
	if update == nil || a.cancel != nil || w.captions.provider.Peek() != asr.Apple {
		return
	}
	selected := w.captions.appleLocale.Peek()
	if release && (!locale.Reserved || locale.Available && locale.ID == selected) {
		return
	}
	ctx, stop := context.WithTimeout(w.ctx, 30*time.Minute)
	a.request++
	gen := a.request
	a.cancel = stop
	a.last, a.release = locale, release
	a.progress.Set(0)
	a.message.Set("")
	a.busy.Set(locale.Name)
	post := ui.Current().Post
	go func() {
		defer stop()
		err := update(ctx, locale.ID, release, func(n int) {
			post(func() {
				if gen == a.request {
					a.progress.Set(n)
				}
			})
		})
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		post(func() {
			if gen != a.request || w.ctx.Err() != nil {
				return
			}
			a.request++
			a.cancel = nil
			a.busy.Set("")
			switch {
			case errors.Is(err, bridge.ErrSpeechAssetLimit):
				a.message.Set(i18n.CaptionAssetLimit)
			case errors.Is(err, bridge.ErrSpeechAssetUnavailable):
				a.message.Set(i18n.CaptionAppleUnavailable)
			case err != nil:
				a.message.Set(i18n.CaptionAssetFailed)
			case release:
				a.message.Set(i18n.CaptionAssetReleased)
			default:
				a.message.Set(i18n.CaptionInstalled)
				if w.captions.provider.Peek() == asr.Apple && w.captions.appleLocale.Peek() == selected {
					w.captions.appleLocale.Set(locale.ID)
				}
			}
			w.refreshSpeechAssets()
		})
	}()
}

func (w *Window) captionLocalePicker() {
	a := &w.speechAssets
	w.refreshSpeechAssets()
	selected := w.captions.appleLocale
	options := func() []field.SelectOption {
		var rows []field.SelectOption
		for _, locale := range a.locales.Get() {
			if locale.Available && locale.ID != "" {
				rows = append(rows, field.SelectOption{Value: locale.ID, Label: locale.Name})
			}
		}
		return rows
	}
	serviceRow(w.tr(i18n.CaptionSourceLanguage), func() {
		open := w.compactSelect(selected, options, selected.Get, s.Fill)
		ui.Watch(open.Get, func(expanded, _ bool) {
			if expanded {
				w.refreshSpeechAssets()
			}
		})
	})
	tk := theme.TokensOf()
	ui.Show(func() bool {
		id := selected.Get()
		return !a.loading.Get() && !slices.ContainsFunc(a.locales.Get(), func(l bridge.SpeechLocale) bool { return l.Available && l.ID == id })
	}, func() {
		ui.Text(w.tr(i18n.CaptionAppleUnavailable)).Style(s.FontSize(12), s.TextColor(tk.Error), s.Padding(0, tcCardPadX, 11))
	})
	if w.cb.UpdateSpeechAsset == nil {
		return
	}
	ui.Show(func() bool {
		return a.busy.Get() != "" || slices.ContainsFunc(a.locales.Get(), func(l bridge.SpeechLocale) bool { return !l.Available || l.Reserved })
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(0, tcCardPadX, 10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				w.ghostAction(lucide.CloudDownload(), i18n.CaptionLanguages, true, 0, func() {
					a.expanded.Set(!a.expanded.Peek())
					if a.expanded.Peek() {
						w.refreshSpeechAssets()
					}
				})
				ui.Show(a.expanded, func() { w.ghostAction(lucide.RefreshCw(), i18n.CaptionAssetRefresh, false, 0, w.refreshSpeechAssets) })
			})
			ui.DynamicOn(a.busy.Get, func(name string) {
				if name == "" {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					key := i18n.CaptionDownloading
					if a.release {
						key = i18n.CaptionAssetRelease
					}
					ui.Text(w.tr(key)+" · "+name).Style(s.FontSize(12), s.Grow(1), s.TextColor(tk.Text))
					if !a.release {
						w.ghostAction(nil, i18n.ActionCancel, false, 0, w.cancelSpeechAsset)
					}
				})
				if !a.release {
					feedback.ProgressValue(func() float32 { return float32(a.progress.Get()) }, feedback.ProgressProps{ShowInfo: true, Size: theme.Middle})
				}
			})
			ui.DynamicOn(a.message.Get, func(key i18n.Key) {
				if key == "" {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					color := tk.Error
					if key == i18n.CaptionInstalled || key == i18n.CaptionAssetReleased {
						color = tk.Primary
					}
					ui.Text(a.last.Name+" · "+w.tr(key)).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.FontSize(12), s.TextColor(color))
					if key == i18n.CaptionAssetFailed {
						w.ghostAction(nil, i18n.PanelRetry, true, 0, func() { w.updateSpeechAsset(a.last, a.release) })
					}
				})
			})
			ui.Show(a.expanded, w.speechAssetList)
		})
	})
}

func (w *Window) speechAssetList() {
	a := &w.speechAssets
	tk := theme.TokensOf()
	ui.Text(w.tr(i18n.CaptionAssetHint)).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary), s.LineHeight(1.4))
	label := w.tr(i18n.CaptionSearchLanguage)
	field.Input(a.search, field.InputProps{Size: theme.Small, Prefix: lucide.Search(), Placeholder: label}).Label(label).Style(s.Width(s.Fill))
	layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Dynamic(func() {
				search := strings.ToLower(strings.TrimSpace(a.search.Get()))
				busy := a.busy.Get() != ""
				found := false
				for _, locale := range a.locales.Get() {
					if locale.ID == "" || !strings.Contains(strings.ToLower(locale.Name+" "+locale.ID), search) {
						continue
					}
					found = true
					ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(6), s.Padding(0, 5), s.Radius(5), s.Hover(s.Background(tk.FillTertiary))).Children(func() {
						ui.Text(locale.Name).Style(s.FontSize(12.5), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Text(locale.ID).Style(s.FontSize(11), s.TextColor(tk.TextTertiary))
						if locale.Available {
							ui.Text(w.tr(i18n.CaptionInstalled)).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Padding(0, 8))
						} else {
							w.ghostAction(lucide.Download(), i18n.CaptionDownload, true, 0, func() { w.updateSpeechAsset(locale, false) }).Disabled(busy)
						}
						if locale.Reserved && (!locale.Available || locale.ID != w.captions.appleLocale.Get()) {
							w.ghostAction(nil, i18n.CaptionAssetRelease, false, 0, func() { w.updateSpeechAsset(locale, true) }).Disabled(busy)
						}
					})
				}
				if !found {
					ui.Text(w.tr(i18n.CaptionNoLanguage)).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Padding(8))
				}
			})
		})
	}).Style(s.Width(s.Fill), s.MaxHeight(190))
}
