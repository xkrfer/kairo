package settings

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestLivePinSectionRendersAndSaves(t *testing.T) {
	cfg := app.DefaultConfig()
	saved := app.Config{}
	w := newWindowState(cfg, Callbacks{
		Bundle: i18n.NewManager("zh-CN", nil),
		SaveConfig: func(next app.Config) error {
			saved = next
			return nil
		},
		CurrentConfig: func() app.Config { return cfg },
	})
	defer w.Close()
	if w.lpFPS == nil {
		t.Fatal("live pin drafts not initialized")
	}
	w.lpFPS.Set("30")
	w.lpOpacity.Set(0.5)
	w.lpCornerRadius.Set(12)
	w.lpShowPill.Set(false)
	w.lpArrangeCorner.Set(app.LivePinBottomRight)
	w.lpMaxConcurrent.Set(4)
	w.lpL2Space.Set(false)
	w.lpL2Occlusion.Set(true)

	v := ui.NewTester(func() { w.livePinSection() }, 760, 800)
	defer v.Close()
	for _, text := range []string{"默认帧率", "默认画面不透明度", "浮窗圆角半径", "自动排版位置", "右下角", "默认显示 LIVE 标签", "最大并发浮窗数", "启用固定桌面（Space）浮窗", "保持源窗口后台渲染"} {
		if !v.HasText(text) {
			t.Fatalf("live pin section missing %q; texts=%v", text, v.Texts())
		}
	}
	got := w.livePinConfig()
	if got.DefaultFPS != 30 || got.DefaultOpacity != 0.5 || got.CornerRadius != 12 || got.MaxConcurrent != 4 || got.L2Space || !got.L2Occlusion {
		t.Fatalf("draft config = %+v", got)
	}
	// Save path persists normalized values (0600 file).
	path := filepath.Join(t.TempDir(), "config.json")
	next := cfg
	next.LivePin = got
	if err := app.SaveConfigTo(path, next); err != nil {
		t.Fatal(err)
	}
	loaded, err := app.LoadConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LivePin.DefaultFPS != 30 || loaded.LivePin.MaxConcurrent != 4 || loaded.LivePin.ShowPill || loaded.LivePin.ArrangeCorner != app.LivePinBottomRight {
		t.Fatalf("saved livePin = %+v", loaded.LivePin)
	}
	_ = saved
	_ = bridge.LivePinCapabilities{}
}

func TestLivePinShortcutConflictBlocksSaveDraft(t *testing.T) {
	cfg := app.DefaultConfig()
	w := newWindowState(cfg, Callbacks{Bundle: i18n.NewManager("zh-CN", nil)})
	defer w.Close()
	// Point the live-pin shortcut at the capture shortcut: validation must
	// reject the draft set before save.
	w.shortcuts[app.ShortcutLivePin].Set(toHotkeyDisplay(cfg.Shortcuts.Capture))
	sc := app.ShortcutConfig{}
	for _, f := range app.ShortcutFieldOrder {
		sc.Set(f, w.shortcuts[f].Peek())
	}
	if err := app.ValidateShortcuts(sc); err == nil {
		t.Fatal("conflicting live pin shortcut accepted")
	}
	// Distinct value validates.
	w.shortcuts[app.ShortcutLivePin].Set(toHotkeyDisplay("Alt+Shift+L"))
	sc = app.ShortcutConfig{}
	for _, f := range app.ShortcutFieldOrder {
		sc.Set(f, w.shortcuts[f].Peek())
	}
	if err := app.ValidateShortcuts(sc); err != nil {
		t.Fatalf("distinct live pin shortcut rejected: %v", err)
	}
}
