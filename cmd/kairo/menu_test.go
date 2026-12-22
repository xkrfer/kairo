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
		if len(item.Submenu) > 0 {
			t.Fatalf("unexpected submenu in slim tray menu: %s (%s)", item.ID, item.Label)
		}
		if item.Type == mygo.MenuItemSeparator {
			continue
		}
		if item.Click == nil {
			t.Errorf("missing click handler: %s", item.ID)
		}
		if item.Accelerator == "" {
			t.Errorf("menu item %s (%s) must display a shortcut", item.ID, item.Label)
		}
		ids = append(ids, item.ID)
	}
	want := []string{
		"capture",
		"pin-clipboard",
		"ocr",
		"record-area",
		"clipboard-history",
		"shelf",
		"preferences",
		"notifications",
		"quit",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("tray menu items = %v, want %v", ids, want)
	}
	if got := menu.ItemByID("record-area").Label; got != "录屏" {
		t.Fatalf("record-area label = %q, want 录屏", got)
	}
}
