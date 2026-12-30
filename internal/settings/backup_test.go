package settings

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

func TestOCREngineSelectionAndModelRestore(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.Models = []app.ModelConfig{{
		ID:       "demo/vision",
		Name:     "Demo",
		Kind:     app.ModelKindLLM,
		Protocol: app.ProviderOpenAI,
		BaseURL:  "https://example.invalid",
		Model:    "vision",
		Vision:   true,
	}}
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionOCR)
	v := ui.NewTester(func() { applyAppearance(w.appearance.Peek()); w.contentPane() }, 688, 610)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(label, err)
		}
		v.Advance(300 * time.Millisecond)
	}
	click("Apple Vision（系统离线）")
	click("Demo")
	if w.ocrEngine.Peek() != "demo/vision" {
		t.Fatal("Vision model selection failed")
	}
	w.stageBackup(app.Backup{Capture: &cfg.Capture})
	if w.ocrEngine.Peek() != "demo/vision" {
		t.Fatal("unrelated import lost OCR selection")
	}
	cfg.OCREngine = app.EngineSystem
	w.stageBackup(app.NewBackup(cfg, nil))
	if w.ocrEngine.Peek() != app.EngineSystem {
		t.Fatal("model backup did not restore OCR engine")
	}
}

func TestBackupSelectionAndPartialRestore(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.Capture.MaskOpacity = 23
	w := newWindowState(cfg, Callbacks{
		CurrentConfig: func() app.Config { return cfg },
		Actions:       func() []ai.Action { return nil },
	})
	defer w.Close()
	w.navigate(sectionBackup)
	view := ui.NewTester(func() {
		applyAppearance(w.appearance.Peek())
		w.contentPane()
	}, 688, 680)
	defer view.Close()
	for _, label := range []string{"取消全选", "截屏", "自定义动作"} {
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "partial.kairo")
	if err := w.selectedBackup().Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := app.LoadBackup(path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if b.General != nil || b.Models != nil || b.Speech != nil || b.Pin != nil || b.Output != nil || b.Shortcuts != nil || b.Actions == nil || b.Capture == nil {
		t.Fatal("exported groups differ from selection")
	}
	w.capMaskOpacity.Set(70)
	w.pinOpacity.Set(.5)
	w.resetActionDrafts([]ai.Action{{ID: "custom-1"}})
	w.stageBackup(b)
	if w.capMaskOpacity.Peek() != 23 || w.pinOpacity.Peek() != .5 || len(w.actionDrafts) != 0 {
		t.Fatal("partial import failed to preserve unrelated edits or restore an empty actions list")
	}
}
