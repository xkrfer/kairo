package settings

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

func TestUnifiedModelsTableAddEditDuplicateAndDeleteConfirm(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionModel)
	v := ui.NewTester(func() { applyAppearance(w.appearance.Peek()); w.contentPane() }, 760, 680)
	defer v.Close()

	// 1. Open Add Model modal and verify LLM & TTS drafts are completely isolated.
	if err := v.Click("新增模型"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if !w.modelEditorOpen.Peek() || w.modelEditorLLMDraft == nil || w.modelEditorTTSDraft == nil {
		t.Fatal("expected add modal with independent LLM and TTS drafts")
	}
	w.modelEditorLLMDraft.name.Set("OpenAI 主力")
	w.modelEditorLLMDraft.baseURL.Set("https://proxy.example.com")
	w.modelEditorLLMDraft.apiKey.Set("sk-llm-only")
	w.modelEditorLLMDraft.model.Set("gpt-4o-mini")
	w.modelEditorLLMDraft.vision.Set(true)
	v.Frame()

	// Switch to TTS tab in Add modal: must NOT share LLM's Name, BaseURL, APIKey, or Model.
	if err := v.Click("TTS 模型"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Frame()
	if w.modelEditorTTSDraft.name.Peek() != "" ||
		w.modelEditorTTSDraft.baseURL.Peek() == "https://proxy.example.com" ||
		w.modelEditorTTSDraft.apiKey.Peek() != "" ||
		w.modelEditorTTSDraft.model.Peek() == "gpt-4o-mini" {
		t.Fatalf("TTS draft leaked LLM fields: %+v", w.modelEditorTTSDraft.config())
	}

	// Switch back to LLM tab and save the LLM model.
	if err := v.Click("LLM 模型"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Frame()
	if err := v.Click("确定"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if w.modelEditorOpen.Peek() || len(w.modelDrafts) != 1 {
		t.Fatalf("expected 1 model added, open=%v len=%d", w.modelEditorOpen.Peek(), len(w.modelDrafts))
	}
	llm := w.modelDrafts[0]
	if w.defaultTextModel.Peek() != llm.id {
		t.Fatalf("first LLM should be default: got %q want %q", w.defaultTextModel.Peek(), llm.id)
	}

	// 2. Edit an existing LLM model: must NOT show TTS switcher and cannot change kind.
	w.openEditModelModal(llm)
	v.Advance(150 * time.Millisecond)
	if v.HasExactText("TTS 模型") {
		t.Fatalf("edit modal for LLM must hide TTS switcher: %v", v.Texts())
	}
	w.modelEditorDraft.name.Set("OpenAI 主力 v2")
	if err := v.Click("确定"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if llm.name.Peek() != "OpenAI 主力 v2" || llm.kind.Peek() != app.ModelKindLLM {
		t.Fatalf("edit failed: %+v", llm.config())
	}

	// 3. Duplicate the LLM model via inline Copy button.
	if err := v.Click("拷贝"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if len(w.modelDrafts) != 2 {
		t.Fatalf("expected 2 models after duplicate, got %d", len(w.modelDrafts))
	}
	dup := w.modelDrafts[1]
	if dup.id == llm.id || dup.name.Peek() != "OpenAI 主力 v2 (副本)" ||
		dup.baseURL.Peek() != "https://proxy.example.com" || dup.apiKey.Peek() != "sk-llm-only" {
		t.Fatalf("duplicate did not preserve fields: %+v", dup.config())
	}

	// 4. Add a TTS model via Add modal, verify filter isolation across Speech/Translate/OCR.
	w.openNewModelModal(app.ModelKindTTS)
	v.Frame()
	w.modelEditorTTSDraft.name.Set("OpenAI 语音")
	w.modelEditorTTSDraft.baseURL.Set("https://api.openai.com")
	w.modelEditorTTSDraft.apiKey.Set("sk-tts-only")
	w.modelEditorTTSDraft.model.Set("gpt-4o-mini-tts")
	w.modelEditorTTSDraft.voice.Set("nova")
	w.commitModelEditor()
	v.Frame()
	ttsModel := w.modelDrafts[2]

	// Edit TTS model: must NOT show LLM switcher.
	w.openEditModelModal(ttsModel)
	v.Frame()
	if v.HasExactText("LLM 模型") {
		t.Fatalf("edit modal for TTS must hide LLM switcher: %v", v.Texts())
	}
	w.modelEditorOpen.Set(false)
	v.Frame()

	// Filter table by TTS and set default TTS.
	w.modelFilter.Set(app.ModelKindTTS)
	v.Frame()
	if v.HasText("OpenAI 主力 v2") || !v.HasText("OpenAI 语音") {
		t.Fatalf("TTS filter failed: %v", v.Texts())
	}
	if err := v.Click("设为默认"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(100 * time.Millisecond)
	if w.speech.modelRef.Peek() != ttsModel.id {
		t.Fatalf("set default TTS failed: got %q want %q", w.speech.modelRef.Peek(), ttsModel.id)
	}
	w.modelFilter.Set("")
	v.Frame()

	// Cross-page filtering isolation.
	speechOpts := w.speechModelOptions()
	if len(speechOpts) != 3 || speechOpts[2].Value != ttsModel.id {
		t.Fatalf("speech options should exclude LLM models: %+v", speechOpts)
	}
	transOpts, _ := w.translationOptions(nil)
	if len(transOpts) != 4 || transOpts[2].ref != llm.id || transOpts[3].ref != dup.id {
		t.Fatalf("translation options should exclude TTS models: %+v", transOpts)
	}
	ocrOpts := w.allModelSelectOptions(app.EngineSystem, true)
	if len(ocrOpts) != 3 || ocrOpts[1].Value != llm.id {
		t.Fatalf("OCR options should exclude TTS models: %+v", ocrOpts)
	}

	// 5. Delete requires secondary confirmation: Cancel keeps the model, Delete removes it.
	w.requestDeleteModel(dup)
	v.Advance(150 * time.Millisecond)
	if !w.modelDeleteOpen.Peek() || len(w.modelDrafts) != 3 {
		t.Fatal("delete should wait for confirmation")
	}
	if err := v.Click("取消"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if w.modelDeleteOpen.Peek() || len(w.modelDrafts) != 3 {
		t.Fatal("canceling delete confirmation should keep the model")
	}
	w.requestDeleteModel(dup)
	v.Advance(150 * time.Millisecond)
	if err := v.Click("删除"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if w.modelDeleteOpen.Peek() || len(w.modelDrafts) != 2 {
		t.Fatalf("confirming delete should remove the model, len=%d", len(w.modelDrafts))
	}

	// 6. Verify OpenAI <-> Anthropic LLM provider switching in Add modal.
	w.openNewModelModal(app.ModelKindLLM)
	v.Frame()
	if !v.HasText("接口形式") {
		t.Fatalf("OpenAI LLM editor should show API Format selector: %v", v.Texts())
	}
	w.switchLLMProvider(w.modelEditorLLMDraft, app.ProviderAnthropic)
	v.Frame()
	if w.modelEditorLLMDraft.protocol.Peek() != app.ProviderAnthropic || w.modelEditorLLMDraft.baseURL.Peek() != app.DefaultAnthropicBaseURL {
		t.Fatalf("switching to Anthropic failed: proto=%q url=%q", w.modelEditorLLMDraft.protocol.Peek(), w.modelEditorLLMDraft.baseURL.Peek())
	}
	w.modelEditorLLMDraft.name.Set("Claude Sonnet")
	w.modelEditorLLMDraft.model.Set("claude-sonnet-4-5")
	w.commitModelEditor()
	v.Frame()
	if !v.HasText("Anthropic") || !v.HasText("Claude Sonnet") {
		t.Fatalf("Anthropic model missing from table: %v", v.Texts())
	}

	// Volcengine TTS validation sanity check.
	volc := w.addModelDraft(app.ModelKindTTS)
	volc.name.Set("豆包女声")
	w.switchTTSProtocol(volc, tts.OpenAI, tts.Volc)
	volc.protocol.Set(tts.Volc)
	volc.appID.Set("app-123")
	volc.apiKey.Set("token-xyz")
	if !volc.config().ValidTTS() || volc.config().Protocol != tts.Volc {
		t.Fatalf("volcengine TTS model invalid: %+v", volc.config())
	}

	// MOSS TTS validation and SSE / raw PCM streamFormat switching.
	w.openNewModelModal(app.ModelKindTTS)
	v.Frame()
	w.switchTTSProtocol(w.modelEditorTTSDraft, tts.OpenAI, tts.MOSS)
	w.modelEditorTTSDraft.protocol.Set(tts.MOSS)
	v.Frame()
	if !v.HasText("显示名称") || !v.HasText("模型 ID") || !v.HasText("流式方式") || !v.HasText("音色 ID") || !v.HasText("试听倍速") {
		t.Fatalf("MOSS TTS editor should show display name, model ID, stream format, voice ID and preview speed fields: %v", v.Texts())
	}
	// Leave display name blank: must stay blank in config instead of copying model ID.
	w.modelEditorTTSDraft.apiKey.Set("sk-moss-test")
	w.modelEditorTTSDraft.streamFormat.Set(tts.StreamFormatAudio)
	w.commitModelEditor()
	v.Frame()
	moss := w.modelDrafts[len(w.modelDrafts)-1]
	mossCfg := moss.config()
	if !mossCfg.ValidTTS() || mossCfg.Protocol != tts.MOSS || mossCfg.StreamFormat != tts.StreamFormatAudio || mossCfg.BaseURL != "https://api.moss.cn" || mossCfg.Name != "" {
		t.Fatalf("MOSS TTS model invalid: %+v", mossCfg)
	}
	if mossCfg.DisplayName() != "moss-tts-2.0-flash-preview" {
		t.Fatalf("DisplayName fallback failed: got %q", mossCfg.DisplayName())
	}
}

func TestModelDropdownPopoversRenderOptionsAndEmptyNotice(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()

	// 1. OCR with 0 custom vision models: shows Apple Vision + 暂无模型.
	w.navigate(sectionOCR)
	v := ui.NewTester(func() { applyAppearance(w.appearance.Peek()); w.contentPane() }, 760, 680)
	defer v.Close()
	if err := v.Click("Apple Vision（系统离线）"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if !v.HasText("暂无模型") {
		t.Fatalf("OCR dropdown without vision models should show 暂无模型: %v", v.Texts())
	}

	// 2. Speech with 0 custom TTS models: shows macOS, Edge TTS + 暂无模型.
	w.navigate(sectionSpeech)
	v.Frame()
	if err := v.Click("macOS"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if !v.HasText("Edge TTS") || !v.HasText("暂无模型") {
		t.Fatalf("Speech dropdown without TTS models should show Edge TTS and 暂无模型: %v", v.Texts())
	}

	// 3. Add a Vision LLM and a MOSS TTS model: dropdowns show formatted model info and can select them.
	visionLLM := w.addModelDraft(app.ModelKindLLM)
	visionLLM.name.Set("DeepSeek 视觉")
	visionLLM.model.Set("deepseek-vl")
	visionLLM.vision.Set(true)

	mossTTS := w.addModelDraft(app.ModelKindTTS)
	w.switchTTSProtocol(mossTTS, tts.OpenAI, tts.MOSS)
	mossTTS.protocol.Set(tts.MOSS)
	mossTTS.apiKey.Set("sk-moss")
	v.Frame()

	// Check Speech dropdown selects MOSS model (display name only, falls back to model ID when display name is empty).
	if err := v.Click("moss-tts-2.0-flash-preview"); err != nil {
		t.Fatal("Speech dropdown missing MOSS option:", err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if w.speech.modelRef.Peek() != mossTTS.id {
		t.Fatalf("expected Speech modelRef=%q, got %q", mossTTS.id, w.speech.modelRef.Peek())
	}

	// Check OCR dropdown renders and selects Vision LLM model.
	w.navigate(sectionOCR)
	v.Frame()
	if err := v.Click("Apple Vision（系统离线）"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if v.HasText("暂无模型") {
		t.Fatalf("OCR dropdown with vision model should not show empty notice: %v", v.Texts())
	}
	if err := v.Click("DeepSeek 视觉"); err != nil {
		t.Fatal("OCR dropdown missing formatted Vision LLM option:", err, v.Texts())
	}
	v.Advance(150 * time.Millisecond)
	if w.ocrEngine.Peek() != visionLLM.id {
		t.Fatalf("expected OCR engine=%q, got %q", visionLLM.id, w.ocrEngine.Peek())
	}
}
