package settings

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/loader"
)

type modelDraft struct {
	id            string
	name          *ui.Signal[string]
	kind          *ui.Signal[string]
	protocol      *ui.Signal[string]
	baseURL       *ui.Signal[string]
	apiKey        *ui.Signal[string]
	appID         *ui.Signal[string]
	model         *ui.Signal[string]
	voice         *ui.Signal[string]
	streamFormat  *ui.Signal[string]
	previewRate   *ui.Signal[int]
	vision        *ui.Signal[bool]
	catalog       []ai.Model
	catalogRev    *ui.Signal[int]
	catalogOpen   *ui.Signal[bool]
	catalogSearch *ui.Signal[string]
	fetching      *ui.Signal[bool]
	fetchLoader   *ui.Signal[loader.State]
	fetchStatus   *ui.Signal[string]
}

func (d *modelDraft) config() app.ModelConfig {
	kind := strings.TrimSpace(d.kind.Peek())
	if kind != app.ModelKindTTS {
		kind = app.ModelKindLLM
	}
	protocol := strings.TrimSpace(d.protocol.Peek())
	if kind == app.ModelKindTTS {
		switch protocol {
		case tts.Gemini, tts.Volc, tts.MOSS:
		default:
			protocol = tts.OpenAI
		}
	} else {
		switch protocol {
		case app.ProviderResponses, app.ProviderAnthropic:
		default:
			protocol = app.ProviderOpenAI
		}
	}
	cfg := app.ModelConfig{
		ID:       d.id,
		Name:     strings.TrimSpace(d.name.Peek()),
		Kind:     kind,
		Protocol: protocol,
		BaseURL:  strings.TrimRight(strings.TrimSpace(d.baseURL.Peek()), "/"),
		APIKey:   strings.TrimSpace(d.apiKey.Peek()),
		Model:    strings.TrimSpace(d.model.Peek()),
	}
	if kind == app.ModelKindLLM {
		cfg.Vision = d.vision.Peek()
	} else {
		cfg.Voice = strings.TrimSpace(d.voice.Peek())
		if protocol == tts.Volc {
			cfg.AppID = strings.TrimSpace(d.appID.Peek())
		}
		if protocol == tts.MOSS {
			sf := strings.ToLower(strings.TrimSpace(d.streamFormat.Peek()))
			if sf != tts.StreamFormatAudio {
				sf = tts.StreamFormatSSE
			}
			cfg.StreamFormat = sf
		}
	}
	return cfg
}

func cloneModelDraft(src *modelDraft, id, name string) *modelDraft {
	return &modelDraft{
		id:            id,
		name:          ui.NewSignal(name),
		kind:          ui.NewSignal(src.kind.Peek()),
		protocol:      ui.NewSignal(src.protocol.Peek()),
		baseURL:       ui.NewSignal(src.baseURL.Peek()),
		apiKey:        ui.NewSignal(src.apiKey.Peek()),
		appID:         ui.NewSignal(src.appID.Peek()),
		model:         ui.NewSignal(src.model.Peek()),
		voice:         ui.NewSignal(src.voice.Peek()),
		streamFormat:  ui.NewSignal(src.streamFormat.Peek()),
		previewRate:   ui.NewSignal(0),
		vision:        ui.NewSignal(src.vision.Peek()),
		catalog:       append([]ai.Model(nil), src.catalog...),
		catalogRev:    ui.NewSignal(0),
		catalogOpen:   ui.NewSignal(false),
		catalogSearch: ui.NewSignal(""),
		fetching:      ui.NewSignal(false),
		fetchLoader:   ui.NewSignal(loader.StateIdle),
		fetchStatus:   ui.NewSignal(""),
	}
}

func (w *Window) resetModelDrafts(models []app.ModelConfig) {
	drafts := make([]*modelDraft, 0, len(models))
	for _, m := range models {
		kind := m.Kind
		if kind != app.ModelKindTTS {
			kind = app.ModelKindLLM
		}
		sf := strings.TrimSpace(m.StreamFormat)
		if kind == app.ModelKindTTS && m.Protocol == tts.MOSS && sf != tts.StreamFormatAudio {
			sf = tts.StreamFormatSSE
		}
		drafts = append(drafts, &modelDraft{
			id:            m.ID,
			name:          ui.NewSignal(m.Name),
			kind:          ui.NewSignal(kind),
			protocol:      ui.NewSignal(m.Protocol),
			baseURL:       ui.NewSignal(m.BaseURL),
			apiKey:        ui.NewSignal(m.APIKey),
			appID:         ui.NewSignal(m.AppID),
			model:         ui.NewSignal(m.Model),
			voice:         ui.NewSignal(m.Voice),
			streamFormat:  ui.NewSignal(sf),
			previewRate:   ui.NewSignal(0),
			vision:        ui.NewSignal(m.Vision),
			catalogRev:    ui.NewSignal(0),
			catalogOpen:   ui.NewSignal(false),
			catalogSearch: ui.NewSignal(""),
			fetching:      ui.NewSignal(false),
			fetchLoader:   ui.NewSignal(loader.StateIdle),
			fetchStatus:   ui.NewSignal(""),
		})
	}
	w.modelDrafts = drafts
	if w.selectedModelID != nil {
		if w.findModelDraft(w.selectedModelID.Peek()) == nil {
			if len(drafts) > 0 {
				w.selectedModelID.Set(drafts[0].id)
			} else {
				w.selectedModelID.Set("")
			}
		}
	}
	if w.modelsRev != nil {
		w.modelsRev.Set(w.modelsRev.Peek() + 1)
	}
}

func (w *Window) nextModelID() string {
	used := make(map[string]bool)
	// A removed model can still be referenced by an unavailable translation or speech row.
	if w.translationModels != nil {
		for _, row := range w.translationModels.Peek() {
			used[row.ref] = true
			if pid, _, ok := app.ParseModelRef(row.ref); ok {
				used[pid] = true
			}
		}
	}
	if w.speech.modelRef != nil {
		used[w.speech.modelRef.Peek()] = true
	}
	for _, draft := range w.modelDrafts {
		used[draft.id] = true
	}
	for {
		w.modelSeq++
		id := fmt.Sprintf("model-%d", w.modelSeq)
		if !used[id] {
			return id
		}
	}
}

func (w *Window) newModelDraft(kind string) *modelDraft {
	if kind != app.ModelKindTTS {
		kind = app.ModelKindLLM
	}
	id := w.nextModelID()
	protocol := app.ProviderOpenAI
	baseURL := app.DefaultBaseURL
	modelID := ""
	voice := ""
	if kind == app.ModelKindTTS {
		def := tts.DefaultService(tts.OpenAI)
		protocol = tts.OpenAI
		baseURL = def.Endpoint
		modelID = def.Model
		voice = def.Voice
	}
	return &modelDraft{
		id:            id,
		name:          ui.NewSignal(""),
		kind:          ui.NewSignal(kind),
		protocol:      ui.NewSignal(protocol),
		baseURL:       ui.NewSignal(baseURL),
		apiKey:        ui.NewSignal(""),
		appID:         ui.NewSignal(""),
		model:         ui.NewSignal(modelID),
		voice:         ui.NewSignal(voice),
		streamFormat:  ui.NewSignal(tts.StreamFormatSSE),
		previewRate:   ui.NewSignal(0),
		vision:        ui.NewSignal(false),
		catalogRev:    ui.NewSignal(0),
		catalogOpen:   ui.NewSignal(false),
		catalogSearch: ui.NewSignal(""),
		fetching:      ui.NewSignal(false),
		fetchLoader:   ui.NewSignal(loader.StateIdle),
		fetchStatus:   ui.NewSignal(""),
	}
}

func (w *Window) duplicateModelDraft(src *modelDraft) *modelDraft {
	if src == nil {
		return nil
	}
	id := w.nextModelID()
	name := strings.TrimSpace(src.name.Peek())
	suffix := w.trNow(i18n.SettingsModelCopySuffix)
	if name == "" {
		name = strings.TrimSpace(src.model.Peek())
	}
	if name != "" {
		name = name + " (" + suffix + ")"
	}
	dup := cloneModelDraft(src, id, name)
	idx := -1
	for i, d := range w.modelDrafts {
		if d == src {
			idx = i
			break
		}
	}
	if idx >= 0 {
		next := make([]*modelDraft, 0, len(w.modelDrafts)+1)
		next = append(next, w.modelDrafts[:idx+1]...)
		next = append(next, dup)
		next = append(next, w.modelDrafts[idx+1:]...)
		w.modelDrafts = next
	} else {
		w.modelDrafts = append(w.modelDrafts, dup)
	}
	w.modelsErr.Set("")
	w.selectedModelID.Set(dup.id)
	w.bumpModelsRev()
	return dup
}

func (w *Window) addModelDraft(kind string) *modelDraft {
	draft := w.newModelDraft(kind)
	w.modelDrafts = append(w.modelDrafts, draft)
	w.modelsErr.Set("")
	w.selectedModelID.Set(draft.id)
	if filter := w.modelFilter.Peek(); filter != "" && filter != kind {
		w.modelFilter.Set("")
	}
	w.bumpModelsRev()
	return draft
}

func (w *Window) deleteModelDraft(draft *modelDraft) {
	if draft == nil {
		return
	}
	removedIdx := -1
	next := make([]*modelDraft, 0, len(w.modelDrafts))
	for i, d := range w.modelDrafts {
		if d == draft {
			removedIdx = i
			continue
		}
		next = append(next, d)
	}
	w.modelDrafts = next
	if w.selectedModelID.Peek() == draft.id {
		if len(next) == 0 {
			w.selectedModelID.Set("")
		} else {
			sel := min(removedIdx, len(next)-1)
			if sel < 0 {
				sel = 0
			}
			w.selectedModelID.Set(next[sel].id)
		}
	}
	w.modelsErr.Set("")
	w.bumpModelsRev()
}

func (w *Window) bumpModelsRev() {
	update := func() {
		if w.modelsRev != nil {
			w.modelsRev.Set(w.modelsRev.Peek() + 1)
		}
	}
	if w.win != nil {
		w.win.Update(update)
	} else {
		update()
	}
}

func (w *Window) findModelDraft(id string) *modelDraft {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for _, d := range w.modelDrafts {
		if d.id == id {
			return d
		}
	}
	return nil
}

func (w *Window) isDefaultModel(d *modelDraft) bool {
	if d == nil {
		return false
	}
	if d.kind.Get() == app.ModelKindTTS {
		return w.speech.modelRef.Get() == d.id
	}
	return w.defaultTextModel.Get() == d.id
}

func (w *Window) setDefaultModel(d *modelDraft) {
	if d == nil {
		return
	}
	if d.kind.Peek() == app.ModelKindTTS {
		w.speech.modelRef.Set(d.id)
		return
	}
	w.defaultTextModel.Set(d.id)
	if d.vision.Peek() {
		w.defaultVisionModel.Set(d.id)
	}
}

func (w *Window) activeEditorDraft() *modelDraft {
	if !w.modelEditorIsNew.Peek() {
		return w.modelEditorDraft
	}
	if w.modelEditorKind.Peek() == app.ModelKindTTS {
		return w.modelEditorTTSDraft
	}
	return w.modelEditorLLMDraft
}

func (w *Window) openNewModelModal(initialKind string) {
	if initialKind != app.ModelKindTTS && initialKind != app.ModelKindLLM {
		if w.modelFilter.Peek() == app.ModelKindTTS {
			initialKind = app.ModelKindTTS
		} else {
			initialKind = app.ModelKindLLM
		}
	}
	// Keep completely independent drafts for LLM and TTS while adding.
	w.modelEditorLLMDraft = w.newModelDraft(app.ModelKindLLM)
	w.modelEditorTTSDraft = w.newModelDraft(app.ModelKindTTS)
	w.modelEditorDraft = nil
	w.modelEditorTargetID = ""
	w.modelEditorKind.Set(initialKind)
	w.modelEditorIsNew.Set(true)
	w.modelEditorErr.Set("")
	w.modelEditorOpen.Set(true)
}

func (w *Window) openEditModelModal(target *modelDraft) {
	if target == nil {
		return
	}
	w.modelEditorDraft = cloneModelDraft(target, target.id, target.name.Peek())
	w.modelEditorLLMDraft = nil
	w.modelEditorTTSDraft = nil
	w.modelEditorTargetID = target.id
	w.modelEditorKind.Set(target.kind.Peek())
	w.modelEditorIsNew.Set(false)
	w.modelEditorErr.Set("")
	w.modelEditorOpen.Set(true)
}

func (w *Window) requestDeleteModel(target *modelDraft) {
	if target == nil {
		return
	}
	w.modelDeleteTarget = target
	w.modelDeleteOpen.Set(true)
}

func (w *Window) commitModelEditor() {
	ed := w.activeEditorDraft()
	if ed == nil {
		w.modelEditorOpen.Set(false)
		return
	}
	name := strings.TrimSpace(ed.name.Peek())
	mid := strings.TrimSpace(ed.model.Peek())
	if name == "" && mid == "" {
		w.modelEditorErr.Set(w.trNow(i18n.SettingsProviderErrorName))
		return
	}
	ed.name.Set(name)
	ed.model.Set(mid)
	w.modelEditorErr.Set("")
	if w.modelEditorIsNew.Peek() {
		w.modelDrafts = append(w.modelDrafts, ed)
		w.selectedModelID.Set(ed.id)
		if ed.kind.Peek() == app.ModelKindLLM && strings.TrimSpace(w.defaultTextModel.Peek()) == "" {
			w.defaultTextModel.Set(ed.id)
			if ed.vision.Peek() {
				w.defaultVisionModel.Set(ed.id)
			}
		}
		if filter := w.modelFilter.Peek(); filter != "" && filter != ed.kind.Peek() {
			w.modelFilter.Set("")
		}
	} else if target := w.findModelDraft(w.modelEditorTargetID); target != nil {
		// Kind is locked while editing an existing model.
		target.name.Set(strings.TrimSpace(ed.name.Peek()))
		target.protocol.Set(ed.protocol.Peek())
		target.baseURL.Set(strings.TrimRight(strings.TrimSpace(ed.baseURL.Peek()), "/"))
		target.apiKey.Set(strings.TrimSpace(ed.apiKey.Peek()))
		target.appID.Set(strings.TrimSpace(ed.appID.Peek()))
		target.model.Set(strings.TrimSpace(ed.model.Peek()))
		target.voice.Set(strings.TrimSpace(ed.voice.Peek()))
		target.streamFormat.Set(strings.TrimSpace(ed.streamFormat.Peek()))
		target.vision.Set(ed.vision.Peek())
		target.catalog = append([]ai.Model(nil), ed.catalog...)
	}
	w.modelsErr.Set("")
	w.modelEditorOpen.Set(false)
	w.bumpModelsRev()
}

func (w *Window) openModelForEdit(id, filter string) {
	w.modelFilter.Set(filter)
	w.navigate(sectionModel)
	if id != "" {
		w.selectedModelID.Set(id)
		if d := w.findModelDraft(id); d != nil {
			w.openEditModelModal(d)
		}
	}
}

func (w *Window) protocolLabel(kind, protocol string) string {
	if kind == app.ModelKindTTS {
		switch protocol {
		case tts.Gemini:
			return "Gemini"
		case tts.Volc:
			return w.tr(i18n.SettingsSpeechVolc)
		case tts.MOSS:
			return "MOSS"
		default:
			return "OpenAI"
		}
	}
	if protocol == app.ProviderAnthropic {
		return "Anthropic"
	}
	return "OpenAI"
}

func (w *Window) fetchModelsForDraft(draft *modelDraft) {
	if draft == nil {
		return
	}
	discover := w.cb.DiscoverProviderModels
	if discover == nil && w.cb.DiscoverModels != nil {
		discover = func(ctx context.Context, baseURL, _, _ string) ([]ai.Model, error) {
			return w.cb.DiscoverModels(ctx, baseURL)
		}
	}
	if discover == nil {
		return
	}
	w.cancelRunning()
	ctx, cancel := context.WithTimeout(w.ctx, 6*time.Second)
	w.trackCancel(cancel)
	baseURL := strings.TrimSpace(draft.baseURL.Peek())
	protocol := strings.TrimSpace(draft.protocol.Peek())
	apiKey := strings.TrimSpace(draft.apiKey.Peek())
	w.runUI(func() {
		draft.fetching.Set(true)
		draft.fetchLoader.Set(loader.StateWorking)
		draft.fetchStatus.Set("")
		w.saveStatus.Set("")
		w.saveIsError.Set(false)
	})
	go func() {
		defer cancel()
		started := time.Now()
		models, err := discover(ctx, baseURL, protocol, apiKey)
		if ctx.Err() != nil {
			w.runUI(func() {
				draft.fetching.Set(false)
				draft.fetchLoader.Set(loader.StateIdle)
			})
			return
		}
		if elapsed := time.Since(started); elapsed < 250*time.Millisecond {
			time.Sleep(250*time.Millisecond - elapsed)
		}
		w.runUI(func() {
			draft.fetching.Set(false)
			if err != nil {
				draft.fetchLoader.Set(loader.StateIdle)
				w.modelEditorErr.Set(w.trNow(i18n.SettingsDetectFailed))
				return
			}
			if len(models) == 0 {
				draft.fetchLoader.Set(loader.StateDone)
				w.modelEditorErr.Set(w.trNow(i18n.SettingsNoModels))
				return
			}
			w.modelEditorErr.Set("")
			draft.catalog = models
			draft.fetchLoader.Set(loader.StateDone)
			draft.fetchStatus.Set(fmt.Sprintf(w.trNow(i18n.SettingsDetectedCount), len(models)))
			draft.catalogRev.Set(draft.catalogRev.Peek() + 1)
			draft.catalogOpen.Set(true)
		})
	}()
}

func (w *Window) switchLLMProvider(draft *modelDraft, nextVendor string) {
	if draft == nil {
		return
	}
	curURL := strings.TrimRight(strings.TrimSpace(draft.baseURL.Peek()), "/")
	if nextVendor == app.ProviderAnthropic {
		draft.protocol.Set(app.ProviderAnthropic)
		if curURL == "" || curURL == app.DefaultBaseURL {
			draft.baseURL.Set(app.DefaultAnthropicBaseURL)
		}
		return
	}
	if draft.protocol.Peek() != app.ProviderResponses {
		draft.protocol.Set(app.ProviderOpenAI)
	}
	if curURL == "" || curURL == app.DefaultAnthropicBaseURL {
		draft.baseURL.Set(app.DefaultBaseURL)
	}
}

func (w *Window) switchTTSProtocol(draft *modelDraft, prevProto, nextProto string) {
	if draft == nil || prevProto == nextProto {
		return
	}
	prevDef := tts.DefaultService(prevProto)
	nextDef := tts.DefaultService(nextProto)
	curURL := strings.TrimRight(strings.TrimSpace(draft.baseURL.Peek()), "/")
	if curURL == "" || curURL == prevDef.Endpoint || (prevProto == tts.OpenAI && curURL == "https://api.openai.com/v1/audio/speech") {
		draft.baseURL.Set(nextDef.Endpoint)
	}
	curModel := strings.TrimSpace(draft.model.Peek())
	if curModel == "" || curModel == prevDef.Model {
		draft.model.Set(nextDef.Model)
	}
	curVoice := strings.TrimSpace(draft.voice.Peek())
	if curVoice == "" || curVoice == prevDef.Voice {
		draft.voice.Set(nextDef.Voice)
	}
	if nextProto == tts.MOSS {
		sf := strings.ToLower(strings.TrimSpace(draft.streamFormat.Peek()))
		if sf != tts.StreamFormatAudio {
			draft.streamFormat.Set(tts.StreamFormatSSE)
		}
	}
}

func (w *Window) visibleModelDrafts() []*modelDraft {
	filter := w.modelFilter.Get()
	q := strings.ToLower(strings.TrimSpace(w.modelSearch.Get()))
	out := make([]*modelDraft, 0, len(w.modelDrafts))
	for _, d := range w.modelDrafts {
		if filter != "" && d.kind.Get() != filter {
			continue
		}
		if q != "" {
			hay := strings.ToLower(d.name.Get() + " " + d.model.Get() + " " + d.protocol.Get() + " " + d.voice.Get() + " " + d.baseURL.Get())
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, d)
	}
	return out
}

func (w *Window) modelsSection() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		// Top bar: kind filter + search + borderless accent "+ Add Model" (consistent with Translate/Actions).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			w.segmentedSelect(w.modelFilter, []selectOption{
				{"", i18n.SettingsModelKindAll},
				{app.ModelKindLLM, i18n.SettingsModelKindLLM},
				{app.ModelKindTTS, i18n.SettingsModelKindTTS},
			}, 0)
			ui.Box().Style(s.Grow(1), s.MinWidth(120)).Children(func() {
				ui.Dynamic(func() {
					_ = w.tr(i18n.SettingsModelsSearchPlaceholder)
					field.SearchBar(w.modelSearch, field.SearchBarProps{
						Placeholder: w.trNow(i18n.SettingsModelsSearchPlaceholder),
						Size:        theme.Small,
						Variant:     field.InputFilled,
					})
				})
			})
			w.ghostAction(lucide.Plus(), i18n.SettingsProviderAdd, true, 0, func() {
				w.openNewModelModal("")
			})
		})

		// Kairo card-styled multi-column table with inline row actions.
		tk := theme.TokensOf()
		colDivider := func() {
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(tk.Split), s.NoShrink(true))
		}
		w.settingsCard(func() {
			ui.Dynamic(func() {
				_ = w.modelsRev.Get()
				rows := w.visibleModelDrafts()
				tk := theme.TokensOf()
				if len(w.modelDrafts) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(32, 24), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(lucide.Sparkles()).Style(s.FontSize(22), s.TextColor(tk.TextTertiary))
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmptyTitle) }).Style(
							s.FontSize(14), s.FontWeight(600), s.TextColor(tk.Text), s.Margin(4, 0, 0, 0),
						)
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmpty) }).Style(
							s.FontSize(12), s.TextColor(tk.TextSecondary),
						)
						ui.Box().Style(s.Margin(8, 0, 0, 0)).Children(func() {
							w.accentButton(lucide.Plus(), i18n.SettingsProviderAdd, func() {
								w.openNewModelModal("")
							})
						})
					})
					return
				}

				// Table header row.
				ui.Row().Style(
					s.Width(s.Fill), s.Height(30), s.Padding(0, tcCardPadX), s.Gap(8),
					s.Align(s.Center), s.NoShrink(true),
				).Children(func() {
					hdr := func(key i18n.Key, attr ...s.Attr) {
						ui.Text(func() string { return w.tr(key) }).Style(
							append([]s.Attr{s.FontSize(11.5), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true)}, attr...)...,
						)
					}
					hdr(i18n.SettingsModelColName, s.Grow(1.2), s.Basis(0), s.MinWidth(88))
					colDivider()
					hdr(i18n.SettingsModelColKind, s.Width(38), s.NoShrink(true))
					colDivider()
					hdr(i18n.SettingsModelColProvider, s.Width(64), s.NoShrink(true))
					colDivider()
					hdr(i18n.SettingsModelColID, s.Grow(1.4), s.Basis(0), s.MinWidth(96))
					colDivider()
					hdr(i18n.SettingsModelColDefault, s.Width(36), s.TextAlign(s.Center), s.NoShrink(true))
					ui.Box().Style(s.Width(76), s.NoShrink(true))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))

				if len(rows) == 0 {
					ui.Box().Style(s.Width(s.Fill), s.Padding(28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(func() string { return w.tr(i18n.SettingsModelsEmpty) }).Style(
							s.FontSize(12.5), s.TextColor(tk.TextTertiary),
						)
					})
					return
				}

				for i, d := range rows {
					if i > 0 {
						w.cardDivider()
					}
					w.modelTableRow(d)
				}
			})
		})

		w.cardFooter(i18n.SettingsProviderHint)
		ui.Show(func() bool { return w.modelsErr.Get() != "" }, func() {
			ui.Text(w.modelsErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary))
		})
	})

	// Modal dialogs for adding / editing and delete confirmation.
	w.modelEditorModal()
	w.modelDeleteModal()
}

func (w *Window) modelTableRow(d *modelDraft) {
	ui.Dynamic(func() {
		tk := theme.TokensOf()
		kind := d.kind.Get()
		proto := d.protocol.Get()
		name := strings.TrimSpace(d.name.Get())
		modelID := strings.TrimSpace(d.model.Get())
		if name == "" {
			name = modelID
		}
		if name == "" {
			name = w.protocolLabel(kind, proto)
		}
		idDisplay := modelID
		if kind == app.ModelKindTTS {
			if vn := voiceDisplayName(proto, modelID, d.voice.Get()); vn != "" {
				if idDisplay != "" {
					idDisplay += " · " + vn
				} else {
					idDisplay = vn
				}
			}
		}
		if idDisplay == "" {
			idDisplay = "—"
		}
		isDef := w.isDefaultModel(d)

		ui.Row().Style(
			s.Width(s.Fill), s.Height(38), s.Padding(0, tcCardPadX), s.Gap(8),
			s.Align(s.Center), s.Hover(s.Background(tk.FillQuaternary)),
		).Children(func() {
			// Clickable info columns (double-click to edit).
			info := ui.ButtonBase().Style(
				s.Grow(1), s.MinWidth(0), s.Height(38), s.Align(s.Center), s.Gap(8),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				now := time.Now()
				if w.lastModelClickID == d.id && now.Sub(w.lastModelClickAt) < 400*time.Millisecond {
					w.lastModelClickID = ""
					w.selectedModelID.Set(d.id)
					w.openEditModelModal(d)
					return
				}
				w.lastModelClickID = d.id
				w.lastModelClickAt = now
				w.selectedModelID.Set(d.id)
			})
			info.Children(func() {
				// Col 1: Model Name (+ subtle Eye icon for Vision LLMs)
				ui.Row().Style(s.Grow(1.2), s.Basis(0), s.MinWidth(88), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(name).Style(s.MinWidth(0), s.FontSize(12.5), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
					if kind == app.ModelKindLLM && d.vision.Get() {
						ui.Icon(lucide.Eye()).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.NoShrink(true))
					}
				})
				ui.Box().Style(s.Width(1), s.NoShrink(true))

				// Col 2: Kind (LLM / TTS)
				kindLabel := w.tr(i18n.SettingsModelKindLLM)
				if kind == app.ModelKindTTS {
					kindLabel = w.tr(i18n.SettingsModelKindTTS)
				}
				ui.Text(kindLabel).Style(s.Width(38), s.NoShrink(true), s.FontSize(12), s.TextColor(tk.TextSecondary), s.SingleLine(true))
				ui.Box().Style(s.Width(1), s.NoShrink(true))

				// Col 3: Provider
				ui.Text(w.protocolLabel(kind, proto)).Style(s.Width(64), s.NoShrink(true), s.FontSize(12.5), s.TextColor(tk.Text), s.SingleLine(true))
				ui.Box().Style(s.Width(1), s.NoShrink(true))

				// Col 4: Model ID (monospace muted)
				idText := ui.Text(idDisplay).Style(
					s.Grow(1.4), s.Basis(0), s.MinWidth(96),
					s.Font("monospace"), s.FontSize(12), s.TextColor(tk.TextSecondary), s.SingleLine(true),
				)
				overlay.Tooltip(idText, idDisplay, overlay.TooltipProps{})
			})

			ui.Box().Style(s.Width(1), s.NoShrink(true))

			// Col 5: Default toggle
			ui.Box().Style(s.Width(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				action.ActionIcon(lucide.Check(), action.ActionIconProps{
					Size:   theme.Small,
					Active: isDef,
					Title:  w.trNow(i18n.SettingsModelSetDefault),
				}).OnClick(func() {
					w.setDefaultModel(d)
				})
			})

			// Col 6: Inline quiet row actions (Edit, Copy, Delete)
			ui.Row().Style(s.Width(76), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(2)).Children(func() {
				action.ActionIcon(lucide.Pencil(), action.ActionIconProps{
					Size:  theme.Small,
					Title: w.trNow(i18n.SettingsModelEditBtn),
				}).OnClick(func() {
					w.selectedModelID.Set(d.id)
					w.openEditModelModal(d)
				})
				action.ActionIcon(lucide.Copy(), action.ActionIconProps{
					Size:  theme.Small,
					Title: w.trNow(i18n.SettingsModelCopyBtn),
				}).OnClick(func() {
					w.duplicateModelDraft(d)
				})
				action.ActionIcon(lucide.Trash2(), action.ActionIconProps{
					Size:  theme.Small,
					Title: w.trNow(i18n.SettingsProviderDelete),
				}).OnClick(func() {
					w.requestDeleteModel(d)
				})
			})
		})
	})
}

func (w *Window) modelEditorModal() {
	ui.Dynamic(func() {
		if !w.modelEditorOpen.Get() {
			return
		}
		isNew := w.modelEditorIsNew.Get()
		if !isNew && w.modelEditorDraft == nil {
			return
		}
		if isNew && (w.modelEditorLLMDraft == nil || w.modelEditorTTSDraft == nil) {
			return
		}
		title := w.trNow(i18n.SettingsProviderAdd)
		if !isNew {
			kindTag := w.trNow(i18n.SettingsModelKindLLM)
			if w.modelEditorDraft.kind.Peek() == app.ModelKindTTS {
				kindTag = w.trNow(i18n.SettingsModelKindTTS)
			}
			title = w.trNow(i18n.SettingsModelEdit) + " · " + kindTag
		}
		feedback.Modal(w.modelEditorOpen, feedback.ModalProps{
			Title:      title,
			Width:      540,
			OkText:     w.trNow(i18n.SettingsModelConfirm),
			CancelText: w.trNow(i18n.ActionCancel),
			OnConfirm:  w.commitModelEditor,
		}, func() {
			if !isNew {
				w.modelEditorBody(w.modelEditorDraft)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(492), s.Gap(12)).Children(func() {
				// Level 1 (Add mode only): independent LLM vs TTS switcher.
				w.segmentedSelect(w.modelEditorKind, []selectOption{
					{app.ModelKindLLM, i18n.SettingsModelAddLLM},
					{app.ModelKindTTS, i18n.SettingsModelAddTTS},
				}, s.Fill)
				ui.DynamicOn(w.modelEditorKind.Get, func(kind string) {
					w.modelEditorErr.Set("")
					if kind == app.ModelKindTTS {
						w.modelEditorBody(w.modelEditorTTSDraft)
					} else {
						w.modelEditorBody(w.modelEditorLLMDraft)
					}
				})
			})
		})
	})
}

func (w *Window) modelDeleteModal() {
	ui.Dynamic(func() {
		if !w.modelDeleteOpen.Get() || w.modelDeleteTarget == nil {
			return
		}
		target := w.modelDeleteTarget
		name := strings.TrimSpace(target.name.Peek())
		if name == "" {
			name = strings.TrimSpace(target.model.Peek())
		}
		if name == "" {
			name = target.id
		}
		feedback.Modal(w.modelDeleteOpen, feedback.ModalProps{
			Title:      w.trNow(i18n.SettingsProviderDelete),
			Width:      380,
			OkText:     w.trNow(i18n.ClipboardActionDelete),
			CancelText: w.trNow(i18n.ActionCancel),
			OnConfirm: func() {
				w.modelDeleteOpen.Set(false)
				w.modelDeleteTarget = nil
				w.deleteModelDraft(target)
			},
		}, func() {
			tk := theme.TokensOf()
			ui.Text(w.bundle.TF(i18n.SettingsModelDeleteConfirm, name)).Style(
				s.FontSize(13), s.LineHeight(1.5), s.TextColor(tk.TextSecondary),
			)
		})
	})
}

func (w *Window) modelEditorBody(draft *modelDraft) {
	if draft == nil {
		return
	}
	clampRunes(draft.name, maxProviderNameLen)
	clampRunes(draft.baseURL, maxBaseURLLen)
	clampRunes(draft.model, maxModelIDLen)
	clearKeyOnEndpointChange(draft.baseURL, draft.apiKey)

	kind := draft.kind.Peek()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		w.settingsCard(func() {
			if kind == app.ModelKindTTS {
				serviceRow(w.tr(i18n.SettingsModelColProvider), func() {
					protoProxy := ui.NewSignal(draft.protocol.Peek())
					prevProto := draft.protocol.Peek()
					ui.Watch(protoProxy.Get, func(cur, _ string) {
						if cur != prevProto {
							draft.protocol.Set(cur)
							w.switchTTSProtocol(draft, prevProto, cur)
							prevProto = cur
						}
					})
					w.compactSelect(protoProxy, func() []field.SelectOption {
						return []field.SelectOption{
							{Value: tts.OpenAI, Label: "OpenAI"},
							{Value: tts.Gemini, Label: "Gemini"},
							{Value: tts.Volc, Label: w.tr(i18n.SettingsSpeechVolc)},
							{Value: tts.MOSS, Label: "MOSS"},
						}
					}, func() string { return w.tr(i18n.SettingsModelColProvider) }, s.Fill)
				})
				ui.Show(func() bool { return draft.protocol.Get() == tts.MOSS }, func() {
					w.cardDivider()
					serviceRow(w.tr(i18n.SettingsSpeechStreamFormat), func() {
						w.compactSelect(draft.streamFormat, func() []field.SelectOption {
							return []field.SelectOption{
								{Value: tts.StreamFormatSSE, Label: w.tr(i18n.SettingsSpeechStreamSSE)},
								{Value: tts.StreamFormatAudio, Label: w.tr(i18n.SettingsSpeechStreamRawPCM)},
							}
						}, func() string { return w.tr(i18n.SettingsSpeechStreamFormat) }, s.Fill)
					})
				})
			} else {
				initVendor := app.ProviderOpenAI
				if draft.protocol.Peek() == app.ProviderAnthropic {
					initVendor = app.ProviderAnthropic
				}
				vendorSig := ui.NewSignal(initVendor)
				ui.Watch(vendorSig.Get, func(cur, prev string) {
					if cur != prev {
						w.switchLLMProvider(draft, cur)
					}
				})
				serviceRow(w.tr(i18n.SettingsModelColProvider), func() {
					w.compactSelect(vendorSig, func() []field.SelectOption {
						return []field.SelectOption{
							{Value: app.ProviderOpenAI, Label: "OpenAI"},
							{Value: app.ProviderAnthropic, Label: "Anthropic"},
						}
					}, func() string { return w.tr(i18n.SettingsModelColProvider) }, s.Fill)
				})
				ui.Show(func() bool { return vendorSig.Get() == app.ProviderOpenAI }, func() {
					w.cardDivider()
					serviceRow(w.tr(i18n.SettingsModelAPIFormat), func() {
						w.compactSelect(draft.protocol, func() []field.SelectOption {
							return []field.SelectOption{
								{Value: app.ProviderOpenAI, Label: w.tr(i18n.SettingsProviderOpenAI)},
								{Value: app.ProviderResponses, Label: w.tr(i18n.SettingsProviderResponses)},
							}
						}, func() string { return w.tr(i18n.SettingsModelAPIFormat) }, s.Fill)
					})
				})
			}
			w.cardDivider()

			// Display Name
			serviceRow(w.tr(i18n.SettingsProviderName), func() {
				field.Input(draft.name, field.InputProps{
					Placeholder: w.trNow(i18n.SettingsProviderNamePlaceholder),
					Size:        theme.Small,
				}).Label(w.tr(i18n.SettingsProviderName)).Style(s.Width(s.Fill))
			})
			w.cardDivider()

			// Dynamic protocol-specific fields.
			ui.DynamicOn(draft.protocol.Get, func(proto string) {
				w.modelCardFields(draft, kind, proto)
			})
		})

		ui.Show(func() bool { return w.modelEditorErr.Get() != "" }, func() {
			ui.Text(w.modelEditorErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary))
		})
	})
}

func (w *Window) modelCardFields(draft *modelDraft, kind, proto string) {
	urlPlaceholder := app.DefaultBaseURL
	if kind == app.ModelKindTTS {
		urlPlaceholder = tts.DefaultService(proto).Endpoint
	} else if proto == app.ProviderAnthropic {
		urlPlaceholder = app.DefaultAnthropicBaseURL
	}
	serviceRow(w.tr(i18n.SettingsBaseURL), func() {
		field.Input(draft.baseURL, field.InputProps{
			Placeholder: urlPlaceholder,
			Size:        theme.Small,
		}).Label(w.tr(i18n.SettingsBaseURL)).Style(s.Width(s.Fill))
	})
	w.cardDivider()

	if kind == app.ModelKindTTS && proto == tts.Volc {
		serviceRow("App ID", func() {
			field.Input(draft.appID, field.InputProps{
				Placeholder: w.trNow(i18n.SettingsSpeechAppIDPlaceholder),
				Size:        theme.Small,
			}).Label("App ID").Style(s.Width(s.Fill))
		})
		w.cardDivider()
	}

	keyLabel := w.tr(i18n.SettingsEngineKey)
	keyPlaceholder := w.tr(i18n.SettingsEngineKeyPlaceholder)
	if kind == app.ModelKindTTS && proto == tts.Volc {
		keyLabel = "Access Token"
		keyPlaceholder = w.tr(i18n.SettingsSpeechTokenPlaceholder)
	}
	serviceRow(keyLabel, func() {
		field.InputPassword(draft.apiKey, field.InputProps{
			Placeholder: keyPlaceholder,
			Prefix:      lucide.KeyRound(),
			Size:        theme.Small,
		}).Label(keyLabel).Style(s.Width(s.Fill), s.Padding(0, 24, 0, 0))
		ui.Show(func() bool { return draft.apiKey.Get() != "" }, func() {
			action.ActionIcon(lucide.CircleX(), action.ActionIconProps{
				BlockSize: 20, GlyphSize: 14, Title: w.tr(i18n.SettingsEngineKeyClear),
			}).Style(s.Position(s.Absolute), s.Right(29), s.Top(3)).OnClick(func() { draft.apiKey.Set("") })
		})
	})
	w.cardDivider()

	if kind == app.ModelKindLLM {
		w.modelLLMFields(draft)
	} else {
		w.modelTTSFields(draft, proto)
	}
}

func (w *Window) modelLLMFields(draft *modelDraft) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(16)).Children(func() {
		ui.Text(func() string { return w.tr(i18n.SettingsModelID) }).Style(
			s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.Width(tcFormLabelWidth), s.NoShrink(true), s.SingleLine(true),
		)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Grow(1), s.MinWidth(140)).Children(func() {
				input := field.Input(draft.model, field.InputProps{
					Placeholder: w.trNow(i18n.SettingsProviderModelPlaceholder),
					Size:        theme.Small,
				}).Label(w.tr(i18n.SettingsModelID)).Style(s.Width(s.Fill))
				input.OnClick(func() {
					if len(draft.catalog) > 0 {
						draft.catalogOpen.Set(true)
					}
				})

				ui.PopoverBase(input, draft.catalogOpen, func(panel ui.Element) {
					tk := theme.TokensOf()
					panel.Style(
						s.Width(320), s.Padding(10), s.Radius(tk.BorderRadius),
						s.Background(tk.BgElevated), s.TextColor(tk.Text), s.FontSize(tk.FontSize),
					)
					tk.Elevate(panel, theme.BoxShadowSecondary)
					panel.Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							field.SearchBar(draft.catalogSearch, field.SearchBarProps{
								Placeholder: w.trNow(i18n.SettingsModelsSearchPlaceholder),
								Size:        theme.Small,
								Variant:     field.InputFilled,
							})
							layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.Dynamic(func() {
										_ = draft.catalogRev.Get()
										q := strings.ToLower(strings.TrimSpace(draft.catalogSearch.Get()))
										tk := theme.TokensOf()
										if len(draft.catalog) == 0 {
											ui.Text(func() string { return w.tr(i18n.SettingsNoModels) }).Style(
												s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(10, 8),
											)
											return
										}
										cur := strings.TrimSpace(draft.model.Get())
										for _, m := range draft.catalog {
											m := m
											lbl := m.DisplayName
											if lbl == "" {
												lbl = m.Name
											}
											if q != "" && !strings.Contains(strings.ToLower(m.Name), q) && !strings.Contains(strings.ToLower(lbl), q) {
												continue
											}
											selected := cur == m.Name
											ui.ButtonBase().Style(
												s.Width(s.Fill), s.Padding(8), s.Radius(6),
												s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
												s.Cursor(s.CursorPointer),
												s.Hover(s.Background(tk.FillTertiary)),
											).OnClick(func() {
												draft.model.Set(m.Name)
												draft.vision.Set(m.Vision)
												if strings.TrimSpace(draft.name.Peek()) == "" && lbl != m.Name {
													draft.name.Set(lbl)
												}
												draft.catalogOpen.Set(false)
											}).Children(func() {
												ui.Text(lbl).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true))
												if m.Vision {
													ui.Icon(lucide.Eye()).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.NoShrink(true))
												}
												if selected {
													ui.Icon(lucide.Check()).Style(s.FontSize(12), s.TextColor(tk.Primary), s.NoShrink(true))
												}
											})
										}
									})
								})
							}).Style(s.Width(s.Fill), s.MaxHeight(200))
							ui.Show(func() bool { return draft.fetchStatus.Get() != "" }, func() {
								ui.Text(draft.fetchStatus).Style(s.FontSize(11), s.TextColor(theme.TokensOf().TextTertiary), s.Padding(0, 4))
							})
						})
					})
				}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
			})

			tk := theme.TokensOf()
			b := ui.ButtonBase().Style(
				s.Height(tcControlHeight), s.Padding(0, 8), s.Radius(6), s.Gap(4),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(tk.TextSecondary),
				s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
				s.Pressed(s.Background(tk.FillSecondary)),
			)
			b.Disabled(draft.fetching).OnClick(func() { w.fetchModelsForDraft(draft) })
			b.Children(func() {
				ui.Show(func() bool { return draft.fetchLoader.Get() != loader.StateIdle }, func() {
					loader.View(draft.fetchLoader, loader.Props{
						Size:    15,
						Surface: buttonSurfaceRGB,
					})
				})
				ui.Show(func() bool { return draft.fetchLoader.Get() == loader.StateIdle }, func() {
					ui.Icon(lucide.RefreshCw()).Style(s.FontSize(13))
				})
				ui.Text(func() string {
					if draft.fetching.Get() {
						return w.tr(i18n.SettingsDetecting)
					}
					return w.tr(i18n.SettingsDetectModels)
				}).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
			})
		})
	})
	w.cardDivider()

	w.settingRow(i18n.SettingsProviderModelVision, "", func() {
		choice.Switch(draft.vision, choice.SwitchProps{Size: theme.Small}).Label(w.tr(i18n.SettingsProviderModelVision))
	})
	w.cardDivider()
	w.modelLLMTest(draft)
}

func (w *Window) modelTTSFields(draft *modelDraft, proto string) {
	example := tts.DefaultService(proto)
	modelLabel := w.tr(i18n.SettingsModelID)
	if proto == tts.Volc {
		modelLabel = "Resource ID"
	}
	serviceRow(modelLabel, func() {
		field.Input(draft.model, field.InputProps{
			Placeholder: example.Model,
			Size:        theme.Small,
		}).Label(modelLabel).Style(s.Width(s.Fill))
	})
	w.cardDivider()

	voiceLabel := w.tr(i18n.SettingsSpeechVoice)
	if proto == tts.MOSS {
		voiceLabel = w.tr(i18n.SettingsSpeechVoiceID)
	}
	serviceRow(voiceLabel, func() {
		voicePicker(proto, draft.model, draft.voice, voiceLabel, example.Voice)
	})
	if draft.previewRate != nil {
		w.cardDivider()
		w.speechRateRowWithLabel(i18n.SettingsSpeechPreviewRate, draft.previewRate)
	}
	w.cardDivider()
	w.modelTTSTest(draft)
}
