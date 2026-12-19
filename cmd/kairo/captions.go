package main

import (
	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/settings"
)

func captionMenu(c *app.Coordinator, prefs *settings.Window, bundle *i18n.Manager, sc app.ShortcutConfig) *mygo.MenuItem {
	tr := func(zh, en string) string {
		if bundle.Locale() == i18n.LocaleZhCN {
			return zh
		}
		return en
	}
	item := func(id, label, key string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{ID: "captions-" + id, Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	root := &mygo.MenuItem{ID: "captions", Label: tr("实时字幕", "Live Captions")}
	if active, paused, locked := c.CaptionState(); active {
		pause, lock := tr("暂停字幕", "Pause Captions"), tr("锁定并穿透鼠标", "Lock and Pass Clicks Through")
		if paused {
			pause = tr("继续字幕", "Resume Captions")
		}
		if locked {
			lock = tr("解锁字幕", "Unlock Captions")
		}
		root.Submenu = []*mygo.MenuItem{
			item("pause", pause, sc.CaptionPause, c.PauseCaptions), item("stop", tr("停止字幕", "Stop Captions"), sc.Captions, c.ToggleCaptions), mygo.Separator(),
			item("mode", tr("切换原文、双语或译文", "Cycle Caption Mode"), sc.CaptionMode, c.CycleCaptions), item("lock", lock, sc.CaptionLock, c.LockCaptions),
		}
		if !locked {
			root.Submenu = append(root.Submenu,
				item("top", tr("顶部居中", "Top Center"), "", func() { bridge.CaptionPosition(1) }),
				item("bottom", tr("底部居中", "Bottom Center"), "", func() { bridge.CaptionPosition(2) }),
				item("reset", tr("重置位置和大小", "Reset Position and Size"), "", func() { bridge.CaptionPosition(3) }))
		}
	} else {
		root.Submenu = []*mygo.MenuItem{item("start", tr("开始实时字幕…", "Start Live Captions…"), sc.Captions, c.ToggleCaptions)}
		if c.ReviewingCaptions() {
			root.Submenu = append(root.Submenu, item("close", tr("关闭并清空字幕", "Close and Clear Captions"), "", c.CloseCaptionHistory))
		}
	}
	root.Submenu = append(root.Submenu, mygo.Separator(), item("settings", tr("字幕设置…", "Caption Settings…"), "", func() { prefs.ShowCaptions() }))
	return root
}
