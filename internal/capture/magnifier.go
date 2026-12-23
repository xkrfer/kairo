package capture

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// PixelAt returns the physical pixel at (x, y) or false when out of bounds.
func PixelAt(img *image.NRGBA, x, y int) (color.NRGBA, bool) {
	if img == nil || img.Rect.Empty() {
		return color.NRGBA{}, false
	}
	if x < img.Rect.Min.X || y < img.Rect.Min.Y || x >= img.Rect.Max.X || y >= img.Rect.Max.Y {
		return color.NRGBA{}, false
	}
	return img.NRGBAAt(x, y), true
}

// FormatHex formats an opaque color as uppercase #RRGGBB.
func FormatHex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// FormatRGB formats a color as RGB(r, g, b).
func FormatRGB(c color.NRGBA) string {
	return fmt.Sprintf("RGB(%d, %d, %d)", c.R, c.G, c.B)
}

type ColorFormat int

const (
	Hex ColorFormat = iota
	RGB
	HSL
	HSV
	formatCount
)

func (f ColorFormat) Format(c color.NRGBA) string {
	if f == Hex {
		return FormatHex(c)
	}
	if f == RGB {
		return FormatRGB(c)
	}
	hue, chroma, v := colorComponents(c)
	h := int(math.Round(hue*360)) % 360
	saturation := 0.0
	if f == HSV {
		if v > 0 {
			saturation = chroma / v
		}
		return fmt.Sprintf("HSV(%d, %.0f%%, %.0f%%)", h, saturation*100, v*100)
	}
	light := v - chroma/2
	if chroma > 0 {
		saturation = chroma / (1 - math.Abs(2*light-1))
	}
	return fmt.Sprintf("HSL(%d, %.0f%%, %.0f%%)", h, saturation*100, light*100)
}

// colorComponents returns hue in turns, chroma and value, all in [0, 1].
func colorComponents(c color.NRGBA) (hue, chroma, v float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	v, lo := max(r, g, b), min(r, g, b)
	chroma = v - lo
	if chroma > 0 {
		switch v {
		case r:
			hue = (g - b) / chroma
		case g:
			hue = 2 + (b-r)/chroma
		case b:
			hue = 4 + (r-g)/chroma
		}
		if hue < 0 {
			hue += 6
		}
	}
	return hue / 6, chroma, v
}

// SampleNeighborhood samples a square grid centered at (centerX, centerY) with
// the given radius (grid dimension is 2*radius+1). Out-of-bounds coordinates
// are clamped to the image edges. Rows are returned top to bottom.
func SampleNeighborhood(img *image.NRGBA, centerX, centerY, radius int) [][]color.NRGBA {
	if img == nil || img.Rect.Empty() || radius < 0 {
		return nil
	}
	size := radius*2 + 1
	grid := make([][]color.NRGBA, size)
	minX, maxX := img.Rect.Min.X, img.Rect.Max.X-1
	minY, maxY := img.Rect.Min.Y, img.Rect.Max.Y-1
	for row := 0; row < size; row++ {
		grid[row] = make([]color.NRGBA, size)
		y := clampInt(centerY-radius+row, minY, maxY)
		for col := 0; col < size; col++ {
			x := clampInt(centerX-radius+col, minX, maxX)
			grid[row][col] = img.NRGBAAt(x, y)
		}
	}
	return grid
}

// CursorPixel maps an overlay-local logical cursor position to a clamped
// physical pixel coordinate inside the captured frame.
func (m SelectionMapper) CursorPixel(local Point) (x, y int, ok bool) {
	if m.FrameWidth <= 0 || m.FrameHeight <= 0 || m.Bounds.Width <= 0 || m.Bounds.Height <= 0 {
		return 0, 0, false
	}
	sx, sy := m.ScaleX(), m.ScaleY()
	if sx <= 0 || sy <= 0 {
		return 0, 0, false
	}
	px := int(math.Floor(clamp(local.X, 0, m.Bounds.Width-1e-9) * sx))
	py := int(math.Floor(clamp(local.Y, 0, m.Bounds.Height-1e-9) * sy))
	px = clampInt(px, 0, m.FrameWidth-1)
	py = clampInt(py, 0, m.FrameHeight-1)
	return px, py, true
}
