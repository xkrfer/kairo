package capture

// NudgePixelRect moves r by (dx, dy) physical pixels while keeping its width
// and height and clamping its position inside the frame. Positive dx moves
// right and positive dy moves down. If r exceeds the frame it is clipped to it.
func NudgePixelRect(r PixelRect, dx, dy, frameW, frameH int) PixelRect {
	if frameW <= 0 || frameH <= 0 || r.Width <= 0 || r.Height <= 0 {
		return r
	}
	if r.Width > frameW {
		r.Width = frameW
	}
	if r.Height > frameH {
		r.Height = frameH
	}
	maxX := frameW - r.Width
	maxY := frameH - r.Height
	r.X = clampInt(r.X+dx, 0, maxX)
	r.Y = clampInt(r.Y+dy, 0, maxY)
	return r
}

// PixelRectToLogical converts a clamped physical rect back to overlay-local
// logical coordinates using the mapper's scale.
func (m SelectionMapper) PixelRectToLogical(r PixelRect) LogicalRect {
	sx, sy := m.ScaleX(), m.ScaleY()
	if sx <= 0 || sy <= 0 {
		return LogicalRect{}
	}
	return LogicalRect{
		X:      float64(r.X) / sx,
		Y:      float64(r.Y) / sy,
		Width:  float64(r.Width) / sx,
		Height: float64(r.Height) / sy,
	}
}
