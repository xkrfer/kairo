package settings

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
)

type templateDraft struct {
	id                            string
	name, start, end, shadow      *ui.Signal[string]
	gradient                      *ui.Signal[bool]
	padding, radius, blur, offset *ui.Signal[int]
}

func newTemplateDrafts(saved []capture.BackdropTemplate) []templateDraft {
	var drafts []templateDraft
	for _, t := range capture.NormalizeTemplates(saved) {
		drafts = append(drafts, templateDraft{id: t.ID, name: ui.NewSignal(t.Name), start: ui.NewSignal(t.Start), end: ui.NewSignal(t.End), shadow: ui.NewSignal(t.ShadowColor),
			gradient: ui.NewSignal(t.Gradient), padding: ui.NewSignal(t.Padding), radius: ui.NewSignal(t.Radius), blur: ui.NewSignal(t.ShadowBlur), offset: ui.NewSignal(t.ShadowOffset)})
	}
	return drafts
}

func (w *Window) readTemplates() ([]capture.BackdropTemplate, bool) {
	var saved []capture.BackdropTemplate
	for _, d := range w.templates {
		t := capture.BackdropTemplate{ID: d.id, Name: strings.TrimSpace(d.name.Peek()), Start: d.start.Peek(), End: d.end.Peek(), ShadowColor: d.shadow.Peek(),
			Gradient: d.gradient.Peek(), Padding: d.padding.Peek(), Radius: d.radius.Peek(), ShadowBlur: d.blur.Peek(), ShadowOffset: d.offset.Peek()}
		if t.Name == "" {
			return nil, false
		}
		for _, v := range []string{t.Start, t.End, t.ShadowColor} {
			if _, ok := capture.ParseHexColor(v); !ok {
				return nil, false
			}
		}
		saved = append(saved, t)
	}
	return saved, true
}

func (w *Window) templateSection() {
	current := ui.NewSignal(w.templates[0].id)
	w.plainHeader(w.tr(i18n.SettingsTemplates))
	w.settingsCard(func() {
		w.settingRow(i18n.SettingsTemplates, "", func() {
			w.compactSelect(current, func() []field.SelectOption {
				var opts []field.SelectOption
				for _, d := range w.templates {
					opts = append(opts, field.SelectOption{Value: d.id, Label: d.name.Get()})
				}
				return opts
			}, nil, 210)
		})
		ui.DynamicOn(current.Get, func(id string) {
			for i, d := range w.templates {
				if d.id != id {
					continue
				}
				w.templateFields(d, capture.NormalizeTemplates(nil)[i])
				break
			}
		})
	})
}

func (w *Window) templateFields(d templateDraft, def capture.BackdropTemplate) {
	row := func(label i18n.Key, build func()) { w.cardDivider(); w.settingRow(label, "", build) }
	input := func(sig *ui.Signal[string], width float32) {
		ui.Box().Style(s.Width(width)).Children(func() { field.Input(sig, field.InputProps{Size: theme.Small}).Style(s.FontSize(12.5)) })
	}
	colorInput := func(sig *ui.Signal[string]) {
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1), s.BorderColor(surfaceCardBorder(theme.TokensOf())), s.Dynamic(func() s.Attr {
			col, ok := capture.ParseHexColor(sig.Get())
			if !ok {
				return s.Background(theme.TokensOf().FillSecondary)
			}
			return s.Background(s.RGB(col.R, col.G, col.B))
		}))
		input(sig, 92)
	}
	row(i18n.SettingsTemplateName, func() { input(d.name, 210) })
	row(i18n.SettingsTemplateGradient, func() { choice.Switch(d.gradient, choice.SwitchProps{Size: theme.Small}) })
	row(i18n.SettingsTemplateColors, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			colorInput(d.start)
			ui.Show(d.gradient, func() { colorInput(d.end) })
		})
	})
	row(i18n.SettingsTemplatePadding, func() { w.intStepper(d.padding, 0, 140, 4, " pt") })
	row(i18n.SettingsTemplateRadius, func() { w.intStepper(d.radius, 0, 40, 2, " pt") })
	row(i18n.SettingsTemplateBlur, func() { w.intStepper(d.blur, 0, 64, 4, " pt") })
	row(i18n.SettingsTemplateOffset, func() { w.intStepper(d.offset, 0, 32, 2, " pt") })
	row(i18n.SettingsTemplateShadow, func() { ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() { colorInput(d.shadow) }) })
	w.cardDivider()
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(tcCardPadY, tcCardPadX)).Children(func() {
		w.smallButton(w.tr(i18n.SettingsTemplateReset), func() {
			d.name.Set(def.Name)
			d.gradient.Set(def.Gradient)
			d.start.Set(def.Start)
			d.end.Set(def.End)
			d.shadow.Set(def.ShadowColor)
			d.padding.Set(def.Padding)
			d.radius.Set(def.Radius)
			d.blur.Set(def.ShadowBlur)
			d.offset.Set(def.ShadowOffset)
		})
	})
}
