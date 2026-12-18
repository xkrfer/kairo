package capture

import (
	"errors"
	"image"
	"math"
)

// Point is a logical coordinate.
type Point struct {
	X, Y float64
}

// LogicalRect is a logical rectangle in screen points.
type LogicalRect struct {
	X, Y, Width, Height float64
}

// PixelRect is a top-left pixel rectangle in a physical image.
type PixelRect struct {
	X, Y, Width, Height int
}

// SelectionMapper maps overlay logical coordinates to physical pixels for one display.
type SelectionMapper struct {
	FrameWidth  int
	FrameHeight int
	Bounds      LogicalRect // display logical bounds in global screen coordinates
}

// NewSelectionMapper builds a mapper for a captured frame and its display bounds.
func NewSelectionMapper(frameWidth, frameHeight int, bounds LogicalRect, fallbackScale float64) SelectionMapper {
	if bounds.Width <= 0 && fallbackScale > 0 {
		bounds.Width = float64(frameWidth) / fallbackScale
	}
	if bounds.Height <= 0 && fallbackScale > 0 {
		bounds.Height = float64(frameHeight) / fallbackScale
	}
	return SelectionMapper{FrameWidth: frameWidth, FrameHeight: frameHeight, Bounds: bounds}
}

// ScaleX returns physical pixels per logical point horizontally.
func (m SelectionMapper) ScaleX() float64 {
	if m.Bounds.Width <= 0 {
		return 0
	}
	return float64(m.FrameWidth) / m.Bounds.Width
}

// ScaleY returns physical pixels per logical point vertically.
func (m SelectionMapper) ScaleY() float64 {
	if m.Bounds.Height <= 0 {
		return 0
	}
	return float64(m.FrameHeight) / m.Bounds.Height
}

// LocalPoint converts a global screen point to overlay-local logical coordinates.
func (m SelectionMapper) LocalPoint(global Point) Point {
	return Point{X: global.X - m.Bounds.X, Y: global.Y - m.Bounds.Y}
}

// NormalizeLogical returns a clamped, top-left normalized selection rectangle in overlay-local coordinates.
func (m SelectionMapper) NormalizeLogical(start, end Point) (LogicalRect, bool) {
	if m.Bounds.Width <= 0 || m.Bounds.Height <= 0 {
		return LogicalRect{}, false
	}
	x1 := clamp(start.X, 0, m.Bounds.Width)
	y1 := clamp(start.Y, 0, m.Bounds.Height)
	x2 := clamp(end.X, 0, m.Bounds.Width)
	y2 := clamp(end.Y, 0, m.Bounds.Height)
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if x2-x1 <= 0 || y2-y1 <= 0 {
		return LogicalRect{}, false
	}
	return LogicalRect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}, true
}

// PixelRect maps a local logical drag to a clamped physical pixel rectangle.
func (m SelectionMapper) PixelRect(start, end Point) (PixelRect, bool) {
	sel, ok := m.NormalizeLogical(start, end)
	if !ok {
		return PixelRect{}, false
	}
	return m.logicalToPixels(sel)
}

// PixelRectFromGlobal maps a global screen-coordinate drag to physical pixels.
func (m SelectionMapper) PixelRectFromGlobal(start, end Point) (PixelRect, bool) {
	return m.PixelRect(m.LocalPoint(start), m.LocalPoint(end))
}

func (m SelectionMapper) logicalToPixels(sel LogicalRect) (PixelRect, bool) {
	sx, sy := m.ScaleX(), m.ScaleY()
	if sx <= 0 || sy <= 0 || m.FrameWidth <= 0 || m.FrameHeight <= 0 {
		return PixelRect{}, false
	}
	x1 := int(math.Round(sel.X * sx))
	y1 := int(math.Round(sel.Y * sy))
	x2 := int(math.Round((sel.X + sel.Width) * sx))
	y2 := int(math.Round((sel.Y + sel.Height) * sy))
	x1 = clampInt(x1, 0, m.FrameWidth)
	y1 = clampInt(y1, 0, m.FrameHeight)
	x2 = clampInt(x2, 0, m.FrameWidth)
	y2 = clampInt(y2, 0, m.FrameHeight)
	if x2 <= x1 || y2 <= y1 {
		return PixelRect{}, false
	}
	return PixelRect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}, true
}

// CropPhysical returns a tightly packed copy of r from img.
func CropPhysical(img *image.NRGBA, r PixelRect) (*image.NRGBA, error) {
	if img == nil || img.Rect.Empty() {
		return nil, errors.New("capture: empty source image")
	}
	if r.Width <= 0 || r.Height <= 0 {
		return nil, errors.New("capture: empty selection")
	}
	origin := img.Rect.Min
	dstRect := image.Rect(origin.X+r.X, origin.Y+r.Y, origin.X+r.X+r.Width, origin.Y+r.Y+r.Height)
	if !dstRect.In(img.Rect) {
		return nil, errors.New("capture: selection out of bounds")
	}
	out := image.NewNRGBA(image.Rect(0, 0, r.Width, r.Height))
	for y := 0; y < r.Height; y++ {
		srcOff := img.PixOffset(dstRect.Min.X, dstRect.Min.Y+y)
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[srcOff:srcOff+r.Width*4])
	}
	return out, nil
}

// CropSelection maps the drag and crops the physical image in one step.
func CropSelection(img *image.NRGBA, m SelectionMapper, start, end Point) (*image.NRGBA, PixelRect, error) {
	r, ok := m.PixelRect(start, end)
	if !ok {
		return nil, PixelRect{}, errors.New("capture: invalid selection")
	}
	out, err := CropPhysical(img, r)
	if err != nil {
		return nil, PixelRect{}, err
	}
	return out, r, nil
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
