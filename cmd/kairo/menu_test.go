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
		var groups []string
		var actions []string
		for _, item := range menu.Items() {
			if item.ID == "capture-extra" {
				if len(item.Submenu) < 3 || item.Submenu[0].Label != "延时截图 · 3 秒" || item.Submenu[2].Label != "延时截图 · 10 秒" {
					t.Fatal("missing capture timers")
				}
				if menu.ItemByID("delay-cancel") != nil {
					t.Fatal("cancel should be hidden when no delayed capture is active")
				}
				continue
			}
			if len(item.Submenu) > 0 {
				switch item.ID {
				case "translation-tools":
					groups = append(groups, item.Label)
					if got := item.Submenu[0].Accelerator; got != cfg.Shortcuts.ScreenshotTranslate {
						t.Fatalf("custom shortcut lost: %q", got)
					}
				case "recognition-tools":
					groups = append(groups, item.Label)
				default:
					t.Fatalf("unexpected submenu: %s", item.Label)
				}
				continue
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
		if !slices.Equal(groups, []string{"翻译", "识别与 AI"}) {
			t.Errorf("unexpected menu groups: %v", groups)
		}
	}
}
