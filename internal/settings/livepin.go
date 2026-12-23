package settings

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func (w *Window) resetLivePinDraft(c app.LivePinConfig) {
	w.lpFPS = ui.NewSignal(strconv.Itoa(c.DefaultFPS))
	w.lpOpacity = ui.NewSignal(c.DefaultOpacity)
	w.lpCornerRadius = ui.NewSignal(c.CornerRadius)
	w.lpAlwaysOnTopSig = ui.NewSignal(c.AlwaysOnTop)
	w.lpAutoHide = ui.NewSignal(c.AutoHide)
	w.lpShowPill = ui.NewSignal(c.ShowPill)
	w.lpArrangeCorner = ui.NewSignal(c.ArrangeCorner)
	w.lpAdaptiveScale = ui.NewSignal(c.AdaptiveScale)
	w.lpMaxConcurrent = ui.NewSignal(c.MaxConcurrent)
	w.lpL2Space = ui.NewSignal(c.L2Space)
	w.lpL2Occlusion = ui.NewSignal(c.L2Occlusion)
}

// livePinConfig builds the persisted LivePinConfig from drafts.
func (w *Window) livePinConfig() app.LivePinConfig {
	if w.lpFPS == nil {
		return app.DefaultLivePinConfig()
	}
	fps, _ := strconv.Atoi(w.lpFPS.Peek())
	return app.LivePinConfig{
		DefaultFPS:     fps,
		DefaultOpacity: w.lpOpacity.Peek(),
		CornerRadius:   w.lpCornerRadius.Peek(),
		AlwaysOnTop:    w.lpAlwaysOnTopSig.Peek(),
		FollowSpaces:   w.lpAlwaysOnTopSig.Peek(),
		AutoHide:       w.lpAutoHide.Peek(),
		ShowPill:       w.lpShowPill.Peek(),
		ArrangeCorner:  w.lpArrangeCorner.Peek(),
		AdaptiveScale:  w.lpAdaptiveScale.Peek(),
		MaxConcurrent:  w.lpMaxConcurrent.Peek(),
		L2Space:        w.lpL2Space.Peek(),
		L2Occlusion:    w.lpL2Occlusion.Peek(),
	}
}

func (w *Window) livePinSection() {
	if w.lpFPS == nil {
		w.resetLivePinDraft(app.DefaultLivePinConfig())
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		w.plainHeader(w.tr(i18n.SettingsLivePin))
		w.settingsCard(func() {
			w.plainRow(w.tr(i18n.SettingsLivePinFPS), "", func() {
				w.segmentedTextSelect(w.lpFPS,
					[]string{"1", "5", "15", "30", "60"},
					[]string{"1", "5", "15", "30", "60"}, 180)
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinOpacity), "", func() {
				tk := theme.TokensOf()
				ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					choice.Slider(w.lpOpacity, choice.SliderProps{Min: 0.15, Max: 1.0, Step: 0.05}).Style(s.Grow(1))
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(w.lpOpacity.Get()*100+0.5))
					}).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Width(38), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
				})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinCornerRadius), "", func() {
				tk := theme.TokensOf()
				ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					choice.Slider(w.lpCornerRadius, choice.SliderProps{Min: 0, Max: 24, Step: 1}).Style(s.Grow(1))
					ui.Text(func() string {
						return fmt.Sprintf("%.0f pt", w.lpCornerRadius.Get())
					}).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Width(44), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
				})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinArrangeCorner), "", func() {
				w.inlineSelect(w.lpArrangeCorner, []selectOption{
					{app.LivePinTopLeft, i18n.SettingsLivePinTopLeft},
					{app.LivePinTopRight, i18n.SettingsLivePinTopRight},
					{app.LivePinBottomLeft, i18n.SettingsLivePinBottomLeft},
					{app.LivePinBottomRight, i18n.SettingsLivePinBottomRight},
				}, 150)
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinShowPill), w.tr(i18n.SettingsLivePinPillHint), func() {
				choice.Switch(w.lpShowPill, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinAlwaysOnTop), "", func() {
				choice.Switch(w.lpAlwaysOnTopSig, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinAutoHide), "", func() {
				choice.Switch(w.lpAutoHide, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinAdaptiveScale), w.tr(i18n.SettingsLivePinAdaptiveHint), func() {
				choice.Switch(w.lpAdaptiveScale, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinMaxConcurrent), "", func() {
				w.intStepper(w.lpMaxConcurrent, 1, 12, 1, "")
			})
		})

		// L2 capabilities: probed at runtime via SkyLight dlopen; enabled
		// automatically when symbols are present, disabled cleanly otherwise.
		caps, _ := bridge.LivePinCapabilitiesJSON()
		w.plainHeader(w.tr(i18n.SettingsLivePinL2Title))
		w.settingsCard(func() {
			w.plainRow(w.tr(i18n.SettingsLivePinL2Space), w.tr(i18n.SettingsLivePinL2SpaceHint), func() {
				sw := choice.Switch(w.lpL2Space, choice.SwitchProps{Size: theme.Small})
				if !caps.L2Space {
					sw.Disabled(true)
				}
			})
			w.rowDivider()
			w.plainRow(w.tr(i18n.SettingsLivePinL2Occlusion), w.tr(i18n.SettingsLivePinL2OcclusionHint), func() {
				sw := choice.Switch(w.lpL2Occlusion, choice.SwitchProps{Size: theme.Small})
				if !caps.L2Occlusion {
					sw.Disabled(true)
				}
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			w.smallButton(w.tr(i18n.SettingsShortcutsReset), func() {
				def := app.DefaultLivePinConfig()
				w.lpFPS.Set(strconv.Itoa(def.DefaultFPS))
				w.lpOpacity.Set(def.DefaultOpacity)
				w.lpCornerRadius.Set(def.CornerRadius)
				w.lpAlwaysOnTopSig.Set(def.AlwaysOnTop)
				w.lpAutoHide.Set(def.AutoHide)
				w.lpShowPill.Set(def.ShowPill)
				w.lpArrangeCorner.Set(def.ArrangeCorner)
				w.lpAdaptiveScale.Set(def.AdaptiveScale)
				w.lpMaxConcurrent.Set(def.MaxConcurrent)
				w.lpL2Space.Set(def.L2Space)
				w.lpL2Occlusion.Set(def.L2Occlusion)
			})
		})
	})
}
