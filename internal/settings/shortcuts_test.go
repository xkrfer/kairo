package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

func TestRecordControlBackquote(t *testing.T) {
	cfg := app.DefaultConfig()
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	sig := w.shortcuts[app.ShortcutCapture]
	v := ui.NewTester(func() {
		w.shortcutRecorder(sig, false, func() []string {
			return w.shortcutConflicts(app.ShortcutCapture, nil)
		}, w.shortcutErr, i18n.SettingsShortcutConflict)
	}, 150, 40)
	defer v.Close()
	v.ClickAt(ui.Point{X: 40, Y: 14})
	v.HoldModifiers(ui.Ctrl)
	v.Key(ui.Ctrl, ui.KeyBackquote)
	if sig.Peek() != "ctrl+`" || !v.HasText("`") || w.shortcutErr.Peek() != "" {
		t.Fatalf("recorded %q: %s", sig.Peek(), w.shortcutErr.Peek())
	}
	cfg.Shortcuts.Capture = sig.Peek()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := app.SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := app.LoadConfigFrom(path)
	if err != nil || loaded.Shortcuts.Capture != "Ctrl+`" {
		t.Fatalf("reloaded %q: %v", loaded.Shortcuts.Capture, err)
	}
	actions := []ai.Action{{Name: "Test", Prompt: "Test", Shortcut: "Control+Backtick"}}
	if err := ai.ValidateCustomActions(actions, []string{loaded.Shortcuts.Capture}); !errors.Is(err, ai.ErrActionShortcutConflict) {
		t.Fatalf("missed conflict with custom action: %v", err)
	}
	v.Key(ui.Ctrl, ui.KeyEscape)
	if sig.Peek() != "ctrl+escape" {
		t.Fatal("Ctrl+Escape must remain distinct from Ctrl+backquote")
	}
	w.shortcuts[app.ShortcutSilentOCR].Set("ctrl+`")
	v.Key(ui.Ctrl, ui.KeyBackquote)
	if sig.Peek() != "ctrl+escape" || w.shortcutErr.Peek() == "" {
		t.Fatal("conflicting shortcut replaced the existing binding")
	}
}

func TestBackquoteWithoutPrintableCharacter(t *testing.T) {
	for _, ev := range []ui.KeyEvent{
		{Mods: ui.Ctrl, Code: ui.CodeBackquote},
		{Mods: ui.Ctrl, Physical: ui.KeyBackquote},
	} {
		if raw := recordedShortcut(ev); raw != "ctrl+`" {
			t.Errorf("event %+v: recorded %q", ev, raw)
		}
	}
}
