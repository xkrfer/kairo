package app

import (
	"net/url"
	"strings"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func (c *Coordinator) ConfigureToolbar(prompt bool) {
	if !c.Config().SelectionToolbar {
		_ = bridge.SelectionToolbar(false, nil)
		return
	}
	if err := bridge.SelectionToolbar(c.bundle.Locale() == i18n.LocaleZhCN, c.toolbarAction); err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
		return
	}
	if prompt {
		if p, err := bridge.PermissionStatus(c.ctx); err == nil && !p.Accessibility {
			c.showPermissionPrompt(false, 0)
		}
	}
}

func selectionSearch(text string) string {
	return "https://www.google.com/search?q=" + url.QueryEscape(text)
}

func (c *Coordinator) toolbarAction(action int32, text string, id uint64) {
	if c.ctx.Err() != nil || !c.Config().SelectionToolbar {
		return
	}
	if action == 5 {
		c.StopSpeaking()
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	var err error
	switch action {
	case 1:
		err = bridge.ClipboardWriteText(c.ctx, text)
	case 2:
		display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).ID
		c.translateSession(text, "", display, id, "", false)
	case 3:
		err = bridge.OpenURL(c.ctx, selectionSearch(text))
	case 4:
		c.speakText(text, bridge.SelectionPlayback)
	}
	if err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
	}
}
