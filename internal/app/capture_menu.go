package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
)

// Countdown state is confined to the main thread. Every callback checks
// identity because Stop cannot retract an already queued main-thread tick.
type countdown struct {
	deadline time.Time
	timer    *time.Timer
	escape   bool
}

func (c *Coordinator) CancelDelay() {
	if d := c.delay; d != nil {
		c.delay = nil
		if d.timer != nil {
			d.timer.Stop()
		}
		if d.escape {
			mygo.GlobalShortcut.Unregister("Escape")
		}
		if c.OnCountdown != nil {
			c.OnCountdown(0)
		}
	}
}

// DelayActive reports whether a delayed capture is currently running.
func (c *Coordinator) DelayActive() bool {
	return c.delay != nil
}

func (c *Coordinator) DelayCapture(seconds int) {
	c.captureGen.Add(1)
	c.CancelDelay()
	d := &countdown{deadline: time.Now().Add(time.Duration(seconds) * time.Second)}
	c.delay = d
	d.escape = mygo.GlobalShortcut.Register("Escape", func() {
		if c.delay == d {
			c.CancelDelay()
		}
	}) == nil
	c.tickDelay(d)
}

func (c *Coordinator) tickDelay(d *countdown) {
	if c.delay != d || c.ctx.Err() != nil {
		return
	}
	left := time.Until(d.deadline)
	if left <= 0 {
		c.CancelDelay()
		// Wait for the menu bar to redraw before capturing any display.
		c.afterMenu(c.StartCapture)
		return
	}
	if c.OnCountdown != nil {
		c.OnCountdown(int((left + time.Second - 1) / time.Second))
	}
	d.timer = time.AfterFunc(min(left, time.Second), func() { mygo.RunOnMain(func() { c.tickDelay(d) }) })
}

func (c *Coordinator) afterMenu(fn func()) {
	gen := c.captureGen.Add(1)
	time.AfterFunc(150*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if c.ctx.Err() == nil && c.captureGen.Load() == gen && c.delay == nil {
				fn()
			}
		})
	})
}

func (c *Coordinator) QuickCapture(save bool) {
	c.CancelDelay()
	c.closeOverlays()
	c.dismissFeedback()
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	c.afterMenu(func() {
		gen := c.captureGen.Load()
		go func() {
			frame, err := bridge.CaptureDisplay(c.ctx, uint32(d.ID))
			if c.ctx.Err() != nil || gen != c.captureGen.Load() {
				return
			}
			if err != nil || frame.Image == nil {
				c.showStatusKey(i18n.TrayCapture, i18n.PanelCaptureFailed)
				return
			}
			action := actionCopy
			if save {
				action = actionSave
			}
			c.handleSelection(capture.Selection{Image: frame.Image, DisplayID: frame.DisplayID, ScaleFactor: frame.ScaleFactor}, action)
		}()
	})
}

func (c *Coordinator) ClearHistory() {
	c.dismissFeedback()
	c.lastArea = nil
	c.history.Clear()
	c.reportStatusKey(i18n.ClearHistory)
}

// Never hold a frame or an output action for repeat capture.
type captureTarget struct {
	display uint32
	bounds  capture.LogicalRect
	scale   float64
	area    capture.PixelRect
	review  bool
}

func (c *Coordinator) rememberArea(s capture.Selection) {
	t := &captureTarget{display: s.DisplayID, bounds: s.DisplayBounds, scale: s.ScaleFactor, area: s.Rect}
	t.review = s.NeedsReview()
	c.lastArea = t
}
func (t captureTarget) crop(f bridge.CaptureFrame) (capture.Selection, bool) {
	if f.DisplayID != t.display || f.ScaleFactor != t.scale || f.Image == nil || f.Width() != int(t.bounds.Width*t.scale+.5) || f.Height() != int(t.bounds.Height*t.scale+.5) {
		return capture.Selection{}, false
	}
	img, err := capture.CropPhysical(f.Image, t.area)
	return capture.Selection{Image: img, DisplayID: t.display, DisplayBounds: t.bounds, ScaleFactor: t.scale, Rect: t.area}, err == nil
}
func (c *Coordinator) RepeatCapture() {
	c.CancelDelay()
	c.dismissFeedback()
	c.closeOverlays()
	t := c.lastArea
	c.afterMenu(func() {
		if t == nil || t != c.lastArea {
			c.StartCapture()
			return
		}
		gen := c.captureGen.Load()
		for _, d := range mygo.Screen.Displays() {
			if uint32(d.ID) != t.display || t.bounds != (capture.LogicalRect{X: float64(d.Bounds.X), Y: float64(d.Bounds.Y), Width: float64(d.Bounds.Width), Height: float64(d.Bounds.Height)}) {
				continue
			}
			go func() {
				f, err := bridge.CaptureDisplay(c.ctx, t.display)
				sel, ok := t.crop(f)
				mygo.RunOnMain(func() {
					if c.ctx.Err() != nil || gen != c.captureGen.Load() || c.lastArea != t {
						return
					}
					if err != nil || !ok {
						c.StartCapture()
						return
					}
					if t.review {
						c.editImage(sel.Image)
						return
					}
					c.handleSelection(sel, actionCopy)
				})
			}()
			return
		}
		c.StartCapture()
	})
}

func (c *Coordinator) StartLongShot() { c.startCapture(capture.ModeScroll) }

func (c *Coordinator) StartRecording() {
	if !bridge.FocusRecording() {
		c.startCapture(capture.ModeRecord)
	}
}
