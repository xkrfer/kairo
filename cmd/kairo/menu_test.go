package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestTrayMenuSlimNineItems(t *testing.T) {
	coord := &app.Coordinator{}
	cfg := app.DefaultConfig()
	coord.ApplyConfig(cfg)
	bundle := i18n.NewManager("zh-CN", nil)

	menu := buildTrayMenu(coord, nil, bundle)
	var ids []string
	for _, item := range menu.Items() {
		if item.Type == mygo.MenuItemSeparator {
			continue
		}
		if len(item.Submenu) > 0 {
			for _, sub := range item.Submenu {
				if sub.Type == mygo.MenuItemSeparator || sub.Disabled || len(sub.Submenu) > 0 {
					continue
				}
				if sub.Click == nil {
					t.Errorf("submenu %s missing handler", sub.ID)
				}
			}
			ids = append(ids, item.ID)
			continue
		}
		if item.Click == nil && !item.Disabled {
			t.Errorf("missing click handler: %s", item.ID)
		}
		ids = append(ids, item.ID)
	}
	liveMenu := menu.ItemByID("live-pin")
	if liveMenu == nil {
		t.Fatal("tray missing live-pin entry")
	}
	if len(liveMenu.Submenu) != 0 {
		t.Fatalf("live-pin should be a direct entry with no submenu; got %d subitems", len(liveMenu.Submenu))
	}
	if liveMenu.Click == nil {
		t.Fatal("live-pin entry missing click handler")
	}
	if liveMenu.Accelerator != cfg.Shortcuts.LivePin {
		t.Fatalf("live-pin accelerator = %q, want %q", liveMenu.Accelerator, cfg.Shortcuts.LivePin)
	}
	// Live-pin modes belong in the selection bar, notifications in preferences.
	for _, forbidden := range []string{"live-pin-region", "live-pin-window", "live-pin-display", "notifications"} {
		if slices.Contains(ids, forbidden) {
			t.Fatalf("unexpected tray entry %q in %v", forbidden, ids)
		}
	}
	if got := menu.ItemByID("record-area").Label; got != "录屏" {
		t.Fatalf("record-area label = %q, want 录屏", got)
	}
	// Core entries keep their order.
	core := []string{"capture", "pin-clipboard", "ocr", "record-area", "clipboard-history", "shelf", "live-pin", "preferences", "quit"}
	idx := 0
	for _, id := range ids {
		if idx < len(core) && id == core[idx] {
			idx++
		} else if slices.Contains(core, id) {
			t.Fatalf("core order broken at %q in %v", id, ids)
		}
	}
	if idx != len(core) {
		t.Fatalf("core entries missing: saw %d of %d in %v", idx, len(core), ids)
	}
}

func TestTrayLivePinBindingsRegistered(t *testing.T) {
	sc := app.DefaultShortcuts()
	keys := desiredBindings(&app.Coordinator{}, sc, nil)
	if keys[sc.LivePin] == nil {
		t.Fatal("live pin shortcut not bound")
	}
	if keys[sc.LivePinWindow] != nil || keys[sc.LivePinDisplay] != nil {
		t.Fatal("unconfigured live pin variants must stay unbound")
	}
	sc.LivePinWindow = "Alt+Shift+L"
	sc.LivePinDisplay = "Alt+Ctrl+L"
	keys = desiredBindings(&app.Coordinator{}, sc, nil)
	if keys["Alt+Shift+L"] == nil || keys["Alt+Ctrl+L"] == nil {
		t.Fatal("optional live pin variants not bound")
	}
}

// P0 #5 regression: with ONLY a click-through live pin (no static pins),
// the tray must offer "Restore Mouse Interaction".
func TestTrayShowsRestoreMouseWhenOnlyLivePinClickThrough(t *testing.T) {
	coord := &app.Coordinator{}
	coord.ApplyConfig(app.DefaultConfig())
	bundle := i18n.NewManager("zh-CN", nil)
	coord.SeedLivePinMenuForTest(app.LivePinMenuState{
		HasPins: true, Count: 1, SharedStreams: 1,
		Items:        []app.LivePinMenuItem{{ID: 7, Kind: "window_region", FPS: 15, ClickThrough: true}},
		ClickThrough: true,
	})
	menu := buildTrayMenu(coord, nil, bundle)
	item := menu.ItemByID("reset-click-through")
	if item == nil {
		t.Fatal("restore-mouse item missing when only live pin is click-through")
	}
	if item.Label != "恢复鼠标交互" {
		t.Fatalf("restore label = %q, want 恢复鼠标交互", item.Label)
	}
	if item.Click == nil {
		t.Fatal("restore-mouse item has no handler")
	}
	// And it disappears once nothing is click-through.
	coord.SeedLivePinMenuForTest(app.LivePinMenuState{HasPins: true, Count: 1})
	menu = buildTrayMenu(coord, nil, bundle)
	if menu.ItemByID("reset-click-through") != nil {
		t.Fatal("restore-mouse item shown with no click-through pins")
	}
}
