package app

import (
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
)

func (c *Coordinator) ClearHistory() {
	c.dismissFeedback()
	c.history.Clear()
	c.reportStatusKey(i18n.ClearHistory)
}

func (c *Coordinator) StartLongShot() { c.startCapture(capture.ModeScroll) }

func (c *Coordinator) StartRecording() {
	if !bridge.FocusRecording() {
		c.startCapture(capture.ModeRecord)
	}
}
