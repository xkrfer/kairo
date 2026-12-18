package capture

import "github.com/xkrfer/kairo/internal/bridge"

// WindowSnapper performs smart window snapping for a capture overlay using
// windows ordered from front to back.
type WindowSnapper struct {
	Windows []bridge.WindowInfo
}

// NewWindowSnapper builds a snapper from the visible normal-layer windows.
func NewWindowSnapper(windows []bridge.WindowInfo) WindowSnapper {
	return WindowSnapper{Windows: windows}
}

// Hit returns the topmost visible normal-layer window containing the global
// logical point (expanded by tolerance on each side).
func (s WindowSnapper) Hit(global Point, tolerance float64) (bridge.WindowInfo, bool) {
	for _, w := range s.Windows {
		if w.Layer != 0 || w.W <= 0 || w.H <= 0 {
			continue
		}
		if global.X >= w.X-tolerance && global.X <= w.X+w.W+tolerance &&
			global.Y >= w.Y-tolerance && global.Y <= w.Y+w.H+tolerance {
			return w, true
		}
	}
	return bridge.WindowInfo{}, false
}

// LocalRect converts a window's global logical rectangle into overlay-local
// logical coordinates clamped to bounds.
func (s WindowSnapper) LocalRect(w bridge.WindowInfo, bounds LogicalRect) (LogicalRect, bool) {
	if bounds.Width <= 0 || bounds.Height <= 0 || w.W <= 0 || w.H <= 0 {
		return LogicalRect{}, false
	}
	x1 := clamp(w.X-bounds.X, 0, bounds.Width)
	y1 := clamp(w.Y-bounds.Y, 0, bounds.Height)
	x2 := clamp(w.X+w.W-bounds.X, 0, bounds.Width)
	y2 := clamp(w.Y+w.H-bounds.Y, 0, bounds.Height)
	if x2-x1 <= 0 || y2-y1 <= 0 {
		return LogicalRect{}, false
	}
	return LogicalRect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}, true
}

// HitLocal returns the overlay-local logical rectangle of the topmost window at
// the given global logical point.
func (s WindowSnapper) HitLocal(global Point, bounds LogicalRect, tolerance float64) (LogicalRect, bool) {
	win, ok := s.Hit(global, tolerance)
	if !ok {
		return LogicalRect{}, false
	}
	return s.LocalRect(win, bounds)
}
