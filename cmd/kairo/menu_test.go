package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/pin"
)

func TestTrayPinActionsAreContextual(t *testing.T) {
	coord := &app.Coordinator{}
	cfg := app.DefaultConfig()
	cfg.Shortcuts.ScreenshotTranslate = "Alt+Shift+S"
	coord.ApplyConfig(cfg)
	bundle := i18n.NewManager("zh-CN", nil)
	for _, tc := range []struct {
		state pin.MenuState
		want  []string
	}{
		{pin.MenuState{}, nil},
		{pin.MenuState{HasPins: true}, []string{"隐藏全部贴图", "关闭全部贴图"}},
		{pin.MenuState{HasPins: true, Hidden: true}, []string{"显示全部贴图", "关闭全部贴图"}},
		{pin.MenuState{HasPins: true, ClickThrough: true}, []string{"隐藏全部贴图", "恢复鼠标交互", "关闭全部贴图"}},
	} {
		menu := buildTrayMenu(coord, nil, bundle, tc.state)
		if got := menu.ItemByID("translate-capture").Accelerator; got != cfg.Shortcuts.ScreenshotTranslate {
			t.Fatalf("custom shortcut lost: %q", got)
		}
		var actions []string
		for _, item := range menu.Items() {
			if item.ID == "captions" {
				if len(item.Submenu) != 3 || item.Submenu[0].ID != "captions-start" || item.Submenu[2].ID != "captions-settings" {
					t.Fatal("idle captions should offer start and settings")
				}
				continue
			}
			if item.ID == "capture-extra" {
				if len(item.Submenu) < 3 || item.Submenu[0].Label != "延时截图 · 3 秒" || item.Submenu[2].Label != "延时截图 · 10 秒" {
					t.Fatal("missing capture timers")
				}
				continue
			}
			if len(item.Submenu) > 0 {
				t.Fatalf("unexpected submenu: %s", item.Label)
			}
			if item.Type != mygo.MenuItemSeparator && item.Click == nil {
				t.Errorf("missing action: %s", item.Label)
			}
			switch item.ID {
			case "pin-toggle-hidden", "pin-click-through", "pin-close":
				actions = append(actions, item.Label)
			}
		}
		if !slices.Equal(actions, tc.want) {
			t.Errorf("state %+v: got %v, want %v", tc.state, actions, tc.want)
		}
	}
}
