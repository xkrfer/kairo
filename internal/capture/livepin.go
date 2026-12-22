package capture

import "github.com/xkrfer/kairo/internal/bridge"

// LivePinSubMode is the initial entry mode of the Live Pin overlay.
type LivePinSubMode int

const (
	LivePinSubWindow LivePinSubMode = iota
	LivePinSubRegion
	LivePinSubDisplay
)

// LivePinOption describes one compatible floating mode for a user selection.
// Only modes that genuinely fit the selection are returned by
// LivePinAdaptiveOptions.
type LivePinOption struct {
	Kind    string // "window_region" | "display_region" | "window" | "display"
	Primary bool
	Window  bridge.WindowInfo
}

const (
	livePinMinLogicalSize = 16.0
	livePinCoverRatio     = 0.90
)

// LivePinWindowForSelection decides whether a completed region belongs to a
// single topmost visible window. It returns the window and true only when
// the selection (converted to global logical coords) lies fully inside one
// layer-0 window and that window is the topmost hit at its center.
// forceDisplay always yields a display region.
func LivePinWindowForSelection(sel Selection, forceDisplay bool) (bridge.WindowInfo, bool) {
	if forceDisplay {
		return bridge.WindowInfo{}, false
	}
	scale := sel.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	lx := sel.DisplayBounds.X + float64(sel.Rect.X)/scale
	ly := sel.DisplayBounds.Y + float64(sel.Rect.Y)/scale
	lw := float64(sel.Rect.Width) / scale
	lh := float64(sel.Rect.Height) / scale
	if lw <= 0 || lh <= 0 {
		return bridge.WindowInfo{}, false
	}
	cx, cy := lx+lw/2, ly+lh/2
	snap := NewWindowSnapper(sel.Windows)
	win, ok := snap.Hit(Point{X: cx, Y: cy}, 0)
	if !ok {
		return bridge.WindowInfo{}, false
	}
	// Selection must lie fully inside the window (small tolerance).
	const tol = 1.0
	if lx < win.X-tol || ly < win.Y-tol || lx+lw > win.X+win.W+tol || ly+lh > win.Y+win.H+tol {
		return bridge.WindowInfo{}, false
	}
	return win, true
}

// LivePinKindForSelection maps a selection to its bridge kind string.
func LivePinKindForSelection(sel Selection, forceDisplay bool) string {
	if _, isWindow := LivePinWindowForSelection(sel, forceDisplay); isWindow {
		return "window_region"
	}
	return "display_region"
}

// LivePinAdaptiveOptions evaluates a user-selected area and returns ONLY the
// Live Pin display modes compatible with that area:
//   - Selection smaller than 16x16 logical pt -> nil (too small).
//   - Covers >= 90% of the display -> Whole Display (+ Whole Window if a
//     single fullscreen window also matches >= 90%).
//   - Matches >= 90% of a single unoccluded window -> Whole Window (primary)
//     + Fixed Region (omits redundant Window Region and Whole Display).
//   - Strictly inside a single unoccluded window -> Window Region (primary)
//     + Whole Window + Fixed Region (omits Whole Display).
//   - Crosses multiple windows or lands on desktop wallpaper -> Fixed Region
//     (primary) + Whole Display (omits Window / Window Region).
func LivePinAdaptiveOptions(sel Selection) []LivePinOption {
	scale := sel.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	lw := float64(sel.Rect.Width) / scale
	lh := float64(sel.Rect.Height) / scale
	if lw < livePinMinLogicalSize || lh < livePinMinLogicalSize {
		return nil
	}

	coversDisplay := sel.DisplayBounds.Width > 0 && sel.DisplayBounds.Height > 0 &&
		lw >= sel.DisplayBounds.Width*livePinCoverRatio &&
		lh >= sel.DisplayBounds.Height*livePinCoverRatio

	win, inWindow := LivePinWindowForSelection(sel, false)
	coversWindow := inWindow && win.W > 0 && win.H > 0 &&
		lw >= win.W*livePinCoverRatio && lh >= win.H*livePinCoverRatio

	switch {
	case coversDisplay:
		opts := []LivePinOption{{Kind: "display", Primary: true}}
		if coversWindow {
			opts = append(opts, LivePinOption{Kind: "window", Window: win})
		}
		return opts
	case coversWindow:
		return []LivePinOption{
			{Kind: "window", Primary: true, Window: win},
			{Kind: "display_region"},
		}
	case inWindow:
		return []LivePinOption{
			{Kind: "window_region", Primary: true, Window: win},
			{Kind: "window", Window: win},
			{Kind: "display_region"},
		}
	default:
		return []LivePinOption{
			{Kind: "display_region", Primary: true},
			{Kind: "display"},
		}
	}
}
