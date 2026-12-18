package settings

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
)

func TestTranslationPreferenceList(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = "zh-CN"
	cfg.Providers = []app.AIProvider{{ID: "local", Name: "Local", Models: []app.ProviderModel{{ID: "first"}, {ID: "second"}, {ID: "third"}}}}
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
	if v.HasText("Anthropic") || v.HasText("DeepL") {
		t.Fatal("retired translation services are still offered")
	}
	click("Local / second")
	if !v.HasText("已启用 2 个服务，默认使用首个可用服务") {
		t.Fatal(v.Texts())
	}
	click("Local / first")
	click("添加翻译服务")
	if !v.HasText("已添加") {
		t.Fatal(v.Texts())
	}
	click("Local / third")
	w.addTranslationModel("local/first")
	rows := w.selectedTranslationModels()
	if len(rows) != 3 || rows[0].Enabled || !rows[1].Enabled || !rows[2].Enabled || !cfg.TranslationModels[0].Enabled {
		t.Fatalf("draft/selection mismatch: %+v", rows)
	}
	click("从翻译列表移除")
	if len(w.selectedTranslationModels()) != 2 || len(w.providerDrafts[0].models) != 3 {
		t.Fatal("removal must only affect translation list")
	}
	click("添加翻译服务")
	click("Apple / 离线翻译 (macOS 15+)")
	if got := w.selectedTranslationModels(); len(got) != 3 || got[2].ModelRef != app.AppleTranslation {
		t.Fatal(got)
	}
	w.translationModels.Set(translationDrafts([]app.TranslationModel{{ModelRef: "provider-1/first", Enabled: true}}))
	v.Frame()
	if !v.HasText("不可用") || w.nextProviderID() == "provider-1" {
		t.Fatal("dangling model should stay unavailable")
	}
}
