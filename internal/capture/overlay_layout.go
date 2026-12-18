package capture

import "github.com/egoist/mygo/ui"

func overlaps(a, b ui.Rect) bool {
	return b.W > 0 && b.H > 0 && a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// Try all four sides before hiding the loupe. Never cover the pointer, the
// size readout or an action button, even at a display corner.
func loupeBounds(x, y, w, h, screenW, screenH float32, toolbar, label ui.Rect) (ui.Rect, bool) {
	const gap, margin = 18, 6
	if screenW < w+2*margin || screenH < h+2*margin {
		return ui.Rect{}, false
	}
	xs := [2]float32{x + gap, x - w - gap}
	ys := []float32{y + gap, y - h - gap}
	if xs[0]+w+margin > screenW {
		xs[0], xs[1] = xs[1], xs[0]
	}
	if ys[0]+h+margin > screenH {
		ys[0], ys[1] = ys[1], ys[0]
	}
	// A short crop near the screen edge can leave the toolbar directly
	// across both candidate positions. Slide past it instead of blinking out.
	if toolbar.H > 0 {
		ys = append(ys, toolbar.Y+toolbar.H+margin, toolbar.Y-h-margin)
	}
	for _, top := range ys {
		for _, left := range xs {
			r := ui.Rect{X: max(margin, min(left, screenW-w-margin)), Y: max(margin, min(top, screenH-h-margin)), W: w, H: h}
			if overlaps(r, ui.Rect{X: x - 12, Y: y - 12, W: 24, H: 24}) || overlaps(r, toolbar) || overlaps(r, label) {
				continue
			}
			return r, true
		}
	}
	return ui.Rect{}, false
}

func sizeLabelBounds(sel, bar ui.Rect, w, h, screenW, screenH float32) ui.Rect {
	r := ui.Rect{X: max(4, min(sel.X, screenW-w-4)), Y: sel.Y - h - 7, W: w, H: h}
	if r.Y < 4 || overlaps(r, bar) {
		r.Y = min(sel.Y+8, screenH-h-4)
		if overlaps(r, bar) {
			r.Y = max(4, bar.Y-h-4)
		}
	}
	return r
}

// scrollCompactSize computes a compact floating bar size for scroll capture.
// Wide selections get a sleek single-row pill; narrow selections fold into a
// two-row card so the bar stays visually close to the selection width.
func scrollCompactSize(selW, screenW float32, canAuto, canEdit bool) (width, height int, stacked bool) {
	singleW := 256
	if canAuto {
		singleW += 102
	}
	if canEdit {
		singleW += 34
	}
	maxW := max(220, int(screenW)-16)
	if int(selW) < singleW && int(selW) > 0 {
		minStacked := 180
		if canAuto {
			minStacked += 92
		}
		if canEdit {
			minStacked += 32
		}
		w := max(minStacked, min(int(selW), min(340, maxW)))
		return min(w, maxW), 74, true
	}
	return min(singleW, maxW), 44, false
}

// scrollBarBoundsFor centers the scroll capture bar horizontally around the
// selection and avoids covering the live scrolling area whenever possible.
func scrollBarBoundsFor(sel ui.Rect, screenW, screenH, barW, barH float32) ui.Rect {
	const gap, margin = 10, 8
	clampX := func(x float32) float32 {
		return max(margin, min(x, screenW-barW-margin))
	}
	clampY := func(y float32) float32 {
		return max(margin, min(y, screenH-barH-margin))
	}
	centeredX := clampX(sel.X + (sel.W-barW)/2)
	// Prefer below selection.
	if below := sel.Y + sel.H + gap; below+barH+margin <= screenH {
		return ui.Rect{X: centeredX, Y: below, W: barW, H: barH}
	}
	// Next prefer above selection.
	if above := sel.Y - barH - gap; above >= margin {
		return ui.Rect{X: centeredX, Y: above, W: barW, H: barH}
	}
	// Tall selection: step outside to the right or left so scrolling stays unobstructed.
	if right := sel.X + sel.W + gap; right+barW+margin <= screenW {
		return ui.Rect{X: right, Y: clampY(sel.Y + sel.H - barH), W: barW, H: barH}
	}
	if left := sel.X - barW - gap; left >= margin {
		return ui.Rect{X: left, Y: clampY(sel.Y + sel.H - barH), W: barW, H: barH}
	}
	// Fallback inside screen bottom.
	return ui.Rect{X: centeredX, Y: clampY(screenH - barH - margin), W: barW, H: barH}
}
