package settings

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
)

func TestTranslationPreferenceList(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = "zh-CN"
	cfg.Models = []app.ModelConfig{
		{ID: "local/first", Name: "First Model", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "first"},
		{ID: "local/second", Name: "Second Model", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "second"},
		{ID: "local/third", Name: "Third Model", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "third"},
		{ID: "local/tts", Name: "Local TTS", Kind: app.ModelKindTTS, Protocol: "openai", Model: "gpt-4o-mini-tts", Voice: "alloy"},
	}
	cfg.TranslationModels = []app.TranslationModel{{ModelRef: "local/first", Enabled: true}}
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionTranslate)
	v := ui.NewTester(func() { applyAppearance(w.appearance.Peek()); w.contentPane() }, 688, 600)
	defer v.Close()
	click := func(s string) {
		t.Helper()
		if err := v.Click(s); err != nil {
			t.Fatal(err)
		}
		v.Advance(300 * time.Millisecond)
	}
	click("添加翻译服务")
	if v.HasText("Anthropic") || v.HasText("DeepL") || v.HasText("Local TTS") {
		t.Fatal("retired or TTS services should not be offered in translation")
	}
	toggleSwitch := func(name string) {
		t.Helper()
		sw, ok := v.AccessByRole(ui.RoleSwitch, name)
		if !ok {
			t.Fatalf("missing switch %q", name)
		}
		v.ClickAt(sw.Bounds.Center())
		v.Advance(300 * time.Millisecond)
	}
	click("Second Model")
	if !v.HasText("已启用 2 个服务，默认使用首个可用服务") {
		t.Fatal(v.Texts())
	}
	toggleSwitch("First Model")
	click("添加翻译服务")
	if !v.HasText("已添加") {
		t.Fatal(v.Texts())
	}
	click("Third Model")
	w.addTranslationModel("local/first")
	rows := w.selectedTranslationModels()
	if len(rows) != 3 || rows[0].Enabled || !rows[1].Enabled || !rows[2].Enabled || !cfg.TranslationModels[0].Enabled {
		t.Fatalf("draft/selection mismatch: %+v", rows)
	}
	click("从翻译列表移除")
	if len(w.selectedTranslationModels()) != 2 || len(w.modelDrafts) != 4 {
		t.Fatal("removal must only affect translation list")
	}
	click("添加翻译服务")
	click("Apple / 离线翻译")
	if got := w.selectedTranslationModels(); len(got) != 3 || got[2].ModelRef != app.AppleTranslation {
		t.Fatal(got)
	}
	w.translationModels.Set(translationDrafts([]app.TranslationModel{{ModelRef: "model-1", Enabled: true}}))
	v.Frame()
	if !v.HasText("不可用") || w.nextModelID() == "model-1" {
		t.Fatal("dangling model should stay unavailable")
	}
}

func TestTranslationPreferenceDragReorder(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = "zh-CN"
	cfg.Models = []app.ModelConfig{
		{ID: "magpie/DeepSeek V4.1 Flash", Name: "DeepSeek V4.1 Flash", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "deepseek/deepseek-flash"},
		{ID: "magpie/Muse Ember 1.1", Name: "Muse Ember 1.1", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "muse/ember-1.1"},
		{ID: "magpie/Qwen3 Max", Name: "Qwen3 Max", Kind: app.ModelKindLLM, Protocol: app.ProviderOpenAI, Model: "qwen/qwen3-max"},
	}
	cfg.TranslationModels = []app.TranslationModel{
		{ModelRef: "magpie/DeepSeek V4.1 Flash", Enabled: true},
		{ModelRef: "magpie/Muse Ember 1.1", Enabled: false},
		{ModelRef: "magpie/Qwen3 Max", Enabled: true},
	}
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionTranslate)
	v := ui.NewTester(func() { applyAppearance(w.appearance.Peek()); w.contentPane() }, 688, 600)
	defer v.Close()
	v.Frame()

	rowRect := func(name string) ui.Rect {
		t.Helper()
		r, ok := v.Find(name)
		if !ok {
			t.Fatalf("missing row %q in %v", name, v.Texts())
		}
		return r
	}

	// Drag first row ("DeepSeek V4.1 Flash") below the last row ("Qwen3 Max").
	rFirst := rowRect("DeepSeek V4.1 Flash")
	rLast := rowRect("Qwen3 Max")
	v.Drag(rFirst.Center(), ui.Point{X: rLast.Center().X, Y: rLast.Y + rLast.H + 4})
	v.Advance(350 * time.Millisecond)

	want := []app.TranslationModel{
		{ModelRef: "magpie/Muse Ember 1.1", Enabled: false},
		{ModelRef: "magpie/Qwen3 Max", Enabled: true},
		{ModelRef: "magpie/DeepSeek V4.1 Flash", Enabled: true},
	}
	if got := w.selectedTranslationModels(); !slices.Equal(got, want) {
		t.Fatalf("after drag down = %+v, want %+v", got, want)
	}

	// Drag the now-last row ("DeepSeek V4.1 Flash") back above the first row ("Muse Ember 1.1").
	rDeep := rowRect("DeepSeek V4.1 Flash")
	rMuse := rowRect("Muse Ember 1.1")
	v.Drag(rDeep.Center(), ui.Point{X: rMuse.Center().X, Y: rMuse.Y - 4})
	v.Advance(350 * time.Millisecond)

	wantBack := []app.TranslationModel{
		{ModelRef: "magpie/DeepSeek V4.1 Flash", Enabled: true},
		{ModelRef: "magpie/Muse Ember 1.1", Enabled: false},
		{ModelRef: "magpie/Qwen3 Max", Enabled: true},
	}
	if got := w.selectedTranslationModels(); !slices.Equal(got, wantBack) {
		t.Fatalf("after drag up = %+v, want %+v", got, wantBack)
	}

	// Dropping a row on itself is a no-op.
	rMuse = rowRect("Muse Ember 1.1")
	v.Drag(rMuse.Center(), ui.Point{X: rMuse.Center().X, Y: rMuse.Center().Y + 2})
	v.Advance(100 * time.Millisecond)
	if got := w.selectedTranslationModels(); !slices.Equal(got, wantBack) {
		t.Fatalf("self-drop changed order: %+v", got)
	}

	// Toggling switch after reorder updates the right item.
	sw, ok := v.AccessByRole(ui.RoleSwitch, "Muse Ember 1.1")
	if !ok {
		t.Fatal("missing switch for Muse Ember 1.1")
	}
	v.ClickAt(sw.Bounds.Center())
	v.Advance(100 * time.Millisecond)
	if got := w.selectedTranslationModels(); !got[1].Enabled {
		t.Fatalf("switch toggle after reorder missed item: %+v", got)
	}

	// Drag second row ("Muse Ember 1.1") to top, then remove first row and verify right item is removed.
	rMuse = rowRect("Muse Ember 1.1")
	rDeep = rowRect("DeepSeek V4.1 Flash")
	v.Drag(rMuse.Center(), ui.Point{X: rDeep.Center().X, Y: rDeep.Y - 4})
	v.Advance(350 * time.Millisecond)
	if err := v.Click("从翻译列表移除"); err != nil {
		t.Fatal(err)
	}
	v.Advance(100 * time.Millisecond)
	wantAfterRemove := []app.TranslationModel{
		{ModelRef: "magpie/DeepSeek V4.1 Flash", Enabled: true},
		{ModelRef: "magpie/Qwen3 Max", Enabled: true},
	}
	if got := w.selectedTranslationModels(); !slices.Equal(got, wantAfterRemove) {
		t.Fatalf("after reorder + remove = %+v, want %+v", got, wantAfterRemove)
	}
}
