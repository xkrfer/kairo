package capture

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Corners combine two edges. Keep the hit from pointer-down until release,
// even when the pointer crosses the opposite edge or leaves the display.
type selectionHit uint8

const (
	leftEdge selectionHit = 1 << iota
	rightEdge
	topEdge
	bottomEdge
	moveSelection
)

func hitSelection(r ui.Rect, x, y float32) selectionHit {
	const reach = 6
	if r.W <= 0 || r.H <= 0 || x < r.X-reach || x > r.X+r.W+reach || y < r.Y-reach || y > r.Y+r.H+reach {
		return 0
	}
	// Leave a draggable center even on a very small crop.
	var hit selectionHit
	dx, dy := min(float32(reach), r.W/4), min(float32(reach), r.H/4)
	if x <= r.X+dx {
		hit |= leftEdge
	} else if x >= r.X+r.W-dx {
		hit |= rightEdge
	}
	if y <= r.Y+dy {
		hit |= topEdge
	} else if y >= r.Y+r.H-dy {
		hit |= bottomEdge
	}
	if hit == 0 {
		return moveSelection
	}
	return hit
}

func (h selectionHit) cursor() s.CursorShape {
	switch h {
	case leftEdge, rightEdge:
		return s.CursorResizeEW
	case topEdge, bottomEdge:
		return s.CursorResizeNS
	case leftEdge | topEdge, rightEdge | bottomEdge:
		return s.CursorResizeNWSE
	case rightEdge | topEdge, leftEdge | bottomEdge:
		return s.CursorResizeNESW
	case moveSelection:
		return s.CursorMove
	default:
		return s.CursorCrosshair
	}
}

func drawCaptureCursor(p *ui.Painter, x, y float32, move bool) {
	var path ui.Path
	path.MoveTo(x-10, y).LineTo(x+10, y)
	path.MoveTo(x, y-10).LineTo(x, y+10)
	if !move {
		p.StrokePath(&path, 3, s.RGBA(0, 0, 0, 0.42))
		p.StrokePath(&path, 1.5, s.RGB(255, 255, 255))
		return
	}
	for _, d := range []float32{-1, 1} {
		path.MoveTo(x+6*d, y-4).LineTo(x+10*d, y).LineTo(x+6*d, y+4)
		path.MoveTo(x-4, y+6*d).LineTo(x, y+10*d).LineTo(x+4, y+6*d)
	}
	p.StrokePath(&path, 3.5, s.RGB(255, 255, 255))
	p.StrokePath(&path, 1.5, s.RGB(20, 20, 20))
}

func (m SelectionMapper) adjustSelection(r PixelRect, hit selectionHit, start, at Point) PixelRect {
	dx := int(math.Round((at.X - start.X) * m.ScaleX()))
	dy := int(math.Round((at.Y - start.Y) * m.ScaleY()))
	if hit == moveSelection {
		return NudgePixelRect(r, dx, dy, m.FrameWidth, m.FrameHeight)
	}
	x1, y1, x2, y2 := r.X, r.Y, r.X+r.Width, r.Y+r.Height
	if hit&leftEdge != 0 {
		x1 = clampInt(x1+dx, 0, x2-1)
	}
	if hit&rightEdge != 0 {
		x2 = clampInt(x2+dx, x1+1, m.FrameWidth)
	}
	if hit&topEdge != 0 {
		y1 = clampInt(y1+dy, 0, y2-1)
	}
	if hit&bottomEdge != 0 {
		y2 = clampInt(y2+dy, y1+1, m.FrameHeight)
	}
	return PixelRect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}
}

func (m SelectionMapper) overlayRect(r PixelRect) ui.Rect {
	l := m.PixelRectToLogical(r)
	return ui.Rect{X: float32(l.X), Y: float32(l.Y), W: float32(l.Width), H: float32(l.Height)}
}
