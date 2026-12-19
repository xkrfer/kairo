package settings

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/asr"
	"github.com/xkrfer/kairo/internal/subtitle"
)

func TestCaptionRecognitionProvider(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageEN
	locales := []bridge.SpeechLocale{
		{ID: "en-US", Name: "English (US)", Available: true},
		{ID: "zh-CN", Name: "Mandarin (China)", Available: true},
		{ID: "fr-FR", Name: "French (France)"},
	}
	w := newWindowState(cfg, Callbacks{AppleSpeechLocales: func() []bridge.SpeechLocale { return locales }})
	defer w.Close()
	w.navigate(sectionCaptions)
	v := ui.NewTester(w.view, 920, 840)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Advance(300 * time.Millisecond)
	}
	const apple, realtime = "Apple Speech (on device)", "OpenAI Realtime / compatible"
	if got := w.captions.config().ASR; got.Provider != asr.Apple || got.AppleLocale != "en-US" || !v.HasText(apple) || !v.HasText("Audio stays on this Mac") {
		t.Fatal("expected on-device recognition in US English by default", v.Texts())
	}
	for _, text := range []string{"WebSocket URL", "API Key", "Speech model", "Enter an API key", "sends the selected system audio"} {
		if v.HasText(text) {
			t.Errorf("Apple Speech shows %q", text)
		}
	}
	click("English (US)")
	if v.HasText("French (France)") || v.HasText("Auto-detect") {
		t.Fatal("offered an unavailable or automatic language")
	}
	click("Mandarin (China)")
	click(apple)
	click(realtime)
	if !v.HasText("WebSocket URL") || !v.HasText("Enter an API key") || !v.HasText("sends the selected system audio") || v.HasText("Source language") {
		t.Fatal("missing Realtime fields or warnings", v.Texts())
	}
	click("WebSocket URL")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("wss://custom.example/asr")
	click("Speech model")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("custom-model")
	click("API Key")
	v.Type("test-only")
	click("Language")
	v.Type("ja")
	click(realtime)
	click(apple)
	want := cfg.Captions.ASR
	want.Endpoint, want.Model = "wss://custom.example/asr", "custom-model"
	want.AppleLocale, want.APIKey, want.Language = "zh-CN", "test-only", "ja"
	if w.captions.config().ASR != want || !v.HasText("Mandarin (China)") || v.HasText("WebSocket URL") {
		t.Fatal("switching to Apple Speech changed the saved locale or Realtime settings")
	}
	locales = locales[:1]
	click("Mandarin (China)")
	if !v.HasText("zh-CN") || !v.HasText("On-device recognition is unavailable") || w.captions.config().ASR != want {
		t.Fatal("a missing locale must remain selected until the user chooses a replacement")
	}
	click("English (US)")
	if v.HasText("On-device recognition is unavailable") {
		t.Fatal("warning remained after selecting an installed language")
	}
	click(apple)
	click(realtime)
	want.Provider, want.AppleLocale = asr.Realtime, "en-US"
	if w.captions.config().ASR != want || v.HasText("Enter an API key") {
		t.Fatal("switching back to Realtime lost the key or language preferences")
	}
}

func TestCaptionPreferences(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageEN
	cfg.Providers = []app.AIProvider{{ID: "local", Name: "Local", Models: []app.ProviderModel{{ID: "editor"}, {ID: "translate"}}}}
	cfg.TranslationModels = []app.TranslationModel{
		{ModelRef: app.SystemDictionary, Enabled: true}, {ModelRef: "local/editor", Enabled: false},
		{ModelRef: "removed/model", Enabled: true}, {ModelRef: "local/translate", Enabled: true}, {ModelRef: app.AppleTranslation, Enabled: true},
	}
	cfg.Captions.ASR.Provider, cfg.Captions.ASR.APIKey = asr.Realtime, "test-only"
	w := newWindowState(cfg, Callbacks{CaptionApplications: func() []bridge.CaptionApplication {
		return []bridge.CaptionApplication{{ID: "com.apple.Safari", Name: "Safari"}}
	}})
	defer w.Close()
	w.navigate(sectionCaptions)
	v := ui.NewTester(w.view, 920, 1680)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Advance(300 * time.Millisecond)
	}
	if w.captions.config() != cfg.Captions || !v.HasText("First available · Local / translate") {
		t.Fatal(v.Texts())
	}
	click("First available · Local / translate")
	if v.HasText("Dictionary") || v.HasText("Local / editor") || v.HasText("removed/model") {
		t.Fatal("an unavailable translator was offered")
	}
	click("Local / translate")
	click("Original and translation")
	click("Original only (translation off)")
	if v.HasExactText("Target language") || v.HasText("欢迎回来！") || !v.HasText("Welcome back!") {
		t.Fatal("original-only mode still shows translation controls or text")
	}
	click("Polish captions with AI")
	click("Default text model · Local / editor")
	click("Local / editor")
	click("Additional instructions")
	v.Type("Keep product names.")
	click("System audio (all apps)")
	click("Safari")
	click("Language")
	v.Type("en")
	click("Bold text")
	click("Original")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("#112233")
	w.SyncCaptionStyle(subtitle.Style{Mode: "both", OriginalSize: 27, TranslationSize: 35, Reverse: true})
	v.Frame()
	want := cfg.Captions
	want.ASR.Language = "en"
	want.Application = "com.apple.Safari"
	want.Polish, want.PolishModel, want.Prompt = true, "local/editor", "Keep product names."
	want.Translator = "local/translate"
	want.Style.Bold, want.Style.OriginalColor = true, "#112233"
	want.Style.OriginalSize, want.Style.TranslationSize, want.Style.Reverse = 27, 35, true
	if got := w.captions.config(); got != want {
		t.Fatal("floating controls overwrote pending caption changes")
	}
	click("Original")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("#ZZZ")
	if got := w.captions.config().Style.OriginalColor; got != want.Style.OriginalColor {
		t.Fatalf("incomplete color reached autosave: %q", got)
	}
	first, ok := v.Find("欢迎回来！")
	second, ok2 := v.Find("Welcome back!")
	if !ok || !ok2 || first.Y >= second.Y {
		t.Fatal("floating controls did not reverse preview lines")
	}
	click("Original and translation")
	click("Translation only")
	click("Reset caption style")
	want.Style = subtitle.DefaultConfig().Style
	want.Style.Mode = "translation"
	if got := w.captions.config(); got != want || v.HasText("Welcome back!") || !v.HasText("欢迎回来！") {
		t.Fatal("reset changed mode, service, or credentials")
	}
	click("WebSocket URL")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("https://wrong.example")
	if w.captions.config().ASR.APIKey != "" || !v.HasText("Check the WebSocket URL") {
		t.Fatal("changing endpoint must drop the old key and flag an invalid URL")
	}
}

func TestCaptionSourceRefreshDoesNotBroadenCapture(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.Captions.Application = "com.apple.Safari"
	var running []bridge.CaptionApplication
	w := newWindowState(cfg, Callbacks{CaptionApplications: func() []bridge.CaptionApplication { return running }})
	defer w.Close()
	w.navigate(sectionCaptions)
	v := ui.NewTester(w.view, 760, 600)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err)
		}
		v.Advance(300 * time.Millisecond)
	}
	missing := w.trNow(i18n.CaptionAppUnavailable)
	if !v.HasText(missing) || w.captions.config().Application != cfg.Captions.Application {
		t.Fatal("unavailable app must stay selected")
	}
	running = []bridge.CaptionApplication{{ID: "org.videolan.vlc", Name: "VLC"}}
	click(missing)
	click("VLC")
	if w.captions.config().Application != "org.videolan.vlc" || v.HasText("org.videolan.vlc") {
		t.Fatal("choose by name and persist by ID")
	}
	running = nil
	click("VLC")
	if w.captions.config().Application != "org.videolan.vlc" {
		t.Fatal("refresh widened audio scope")
	}
	click(w.trNow(i18n.CaptionAllApps))
	if w.captions.config().Application != "" {
		t.Fatal("system audio must be selectable explicitly")
	}
}

func TestCaptionAutoSave(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageEN
	path := filepath.Join(t.TempDir(), "config.json")
	w := newWindowState(cfg, Callbacks{SaveConfig: func(next app.Config) error {
		if err := app.SaveConfigTo(path, next); err != nil {
			t.Fatal(err)
		}
		return nil
	}})
	defer w.Close()
	w.navigate(sectionCaptions)
	v := ui.NewTester(w.view, 920, 1680)
	defer v.Close()
	if err := v.Click("Bold text"); err != nil {
		t.Fatal(err)
	}
	w.flushAutoSave()
	loaded, err := app.LoadConfigFrom(path)
	if err != nil || !loaded.Captions.Style.Bold {
		t.Fatal("default caption setup blocked style save", err)
	}
	w.captions.endpoint.Set(" wss://custom.example/recognize?mode=asr ")
	v.Frame()
	w.captions.key.Set("test-only")
	w.captions.model.Set("my-asr")
	w.captions.language.Set(" JA ")
	w.captions.appleLocale.Set("zh-CN")
	w.captions.application.Set(" com.apple.Safari ")
	w.captions.target.Set(app.LanguageFR)
	w.captions.translator.Set(app.AppleTranslation)
	w.captions.opacity.Set(0)
	w.captions.background.Set("#121212")
	w.captions.translationColor.Set("#FEEEEE")
	w.captions.outline.Set(false)
	w.flushAutoSave()
	loaded, err = app.LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened := newWindowState(loaded, Callbacks{})
	defer reopened.Close()
	want := cfg.Captions
	want.ASR.Endpoint, want.ASR.Model, want.ASR.Language, want.ASR.APIKey = "wss://custom.example/recognize?mode=asr", "my-asr", "ja", "test-only"
	want.ASR.AppleLocale = "zh-CN"
	want.Application, want.Translator, want.Target = "com.apple.Safari", app.AppleTranslation, app.LanguageFR
	want.Style.Opacity, want.Style.BackgroundColor, want.Style.TranslationColor, want.Style.Outline = 0, "#121212", "#FEEEEE", false
	want.Style.Bold = true
	if reopened.captions.config() != want {
		t.Fatal("autosaved caption settings did not survive reopening")
	}
}

func TestCaptionNavigation(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	v := ui.NewTester(w.view, 760, 600)
	defer v.Close()
	w.search.Set("asr")
	v.Frame()
	if err := v.Click("实时字幕"); err != nil || !v.HasText("Apple Speech（本机）") || !v.HasText("所有应用的声音") {
		t.Fatal(err, v.Texts())
	}
	if !v.HasText("en-US") || !v.HasText("本机暂时无法识别所选语言") || v.HasText("WebSocket 地址") {
		t.Fatal("missing locale information should leave Apple Speech selected and show a warning", v.Texts())
	}
	w.navigate(sectionShortcuts)
	v.Frame()
	for _, label := range []string{"开始或停止实时字幕", "暂停或继续实时字幕", "锁定或解锁字幕窗口", "切换字幕显示模式"} {
		if !v.HasText(label) {
			t.Errorf("missing shortcut %s", label)
		}
	}
}
