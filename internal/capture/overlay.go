package capture

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/spacing"
)

// OverlayMode selects what happens after a selection is released.
type OverlayMode int

const (
	ModeAnnotate OverlayMode = iota
	ModeTranslate
	ModeSilentOCR
	ModeAI
	ModeOCR
	ModeScroll
	ModeRecord
)

// OverlayOptions tunes the capture overlay behavior and appearance.
type OverlayOptions struct {
	Watermark      *image.NRGBA
	Templates      []BackdropTemplate
	Mode           OverlayMode
	Bundle         *i18n.Manager
	Windows        []bridge.WindowInfo
	History        *History
	BorderWidth    float32 // selection border width in pt (default 2)
	MaskOpacity    float32 // dim scrim opacity 0..1 (default 0.45)
	ShowAnchors    bool    // draw 8 selection corner/edge anchors
	CrosshairLines bool    // draw full-screen crosshair guide lines before selection
	ShowHints      bool    // show shortcut hints inside magnifier loupe
	HasDisplayOpts bool    // true when display booleans are explicitly configured
}

// Selection is a cropped physical-pixel selection plus annotation IR.
type Selection struct {
	SkipWatermark bool
	Watermark     *image.NRGBA
	Image         *image.NRGBA
	Annotations   []annotate.Annotation
	Rect          PixelRect
	ScaleFactor   float64
	DisplayID     uint32
	DisplayBounds LogicalRect
	ExportScale   int
	BackdropID    string
	Backdrop      BackdropOptions
}

func (s Selection) NeedsReview() bool {
	return slices.ContainsFunc(s.Annotations, func(a annotate.Annotation) bool {
		switch a.Kind {
		case annotate.KindMosaic, annotate.KindBlur, annotate.KindErase:
			return true
		}
		return false
	})
}

// Render composites the selection base image with its annotations, optional
// Beautiful Background, and optional export resize at physical resolution.
func (s Selection) Render() *image.NRGBA {
	if s.Image == nil || s.Image.Rect.Empty() {
		return nil
	}
	out := annotate.Composite(s.Image, s.Annotations)
	if stamp, at := fitWatermark(s.Watermark, out.Rect.Dx(), out.Rect.Dy()); !s.SkipWatermark && stamp != nil {
		draw.Draw(out, stamp.Rect.Add(at), stamp, image.Point{}, draw.Over)
	}
	if s.Backdrop.Enabled {
		out = ApplyBackdrop(out, s.Backdrop)
	} else if s.BackdropID != "" && s.BackdropID != "none" {
		out = ApplyBackdrop(out, BackdropOptions{PresetID: s.BackdropID})
	}
	if s.ExportScale > 0 && s.ExportScale != 100 {
		out = ResizeScalePercent(out, s.ExportScale)
	}
	return out
}

func fitWatermark(stamp *image.NRGBA, w, h int) (*image.NRGBA, image.Point) {
	if stamp == nil || w < 1 || h < 1 {
		return nil, image.Point{}
	}
	pad := min(12, w/12, h/12)
	factor := min(1, float64(w-2*pad)/float64(stamp.Rect.Dx()), float64(h-2*pad)/float64(stamp.Rect.Dy()))
	if factor < 1 {
		stamp = ResizeImage(stamp, max(1, int(float64(stamp.Rect.Dx())*factor)), max(1, int(float64(stamp.Rect.Dy())*factor)))
	}
	return stamp, image.Pt(w-pad-stamp.Rect.Dx(), h-pad-stamp.Rect.Dy())
}

// OverlayCallbacks are invoked on the main thread after a selection action.
type OverlayCallbacks struct {
	OnPinColor    func(color.NRGBA)
	OnRecord      func(uint32, image.Rectangle, float64)
	OnArea        func(Selection)
	OnPin         func(Selection)
	OnOCR         func(Selection)
	OnQR          func(Selection)
	OnTranslate   func(Selection)
	OnSilentOCR   func(Selection)
	OnAI          func(Selection)
	OnCopy        func(Selection)
	OnUpload      func(Selection)
	OnSave        func(Selection)
	OnLongCapture func(Selection)
	OnEdit        func(Selection)
	OnShelf       func(Selection)
	OnScrollStart func(*Overlay)
	OnCancel      func()
}

// Overlay is a full-display transparent selection window.
type Overlay struct {
	win       *mygo.Window
	frame     bridge.CaptureFrame
	mapper    SelectionMapper
	callbacks OverlayCallbacks
	mode      OverlayMode
	bundle    *i18n.Manager
	snapper   WindowSnapper
	history   *History
	opts      OverlayOptions

	mu           sync.Mutex
	closed       bool
	frameRev     uint64
	filterGen    uint64
	stack        *annotate.CommandStack
	repaint      func()
	scrollCancel context.CancelFunc
	scrollBar    *mygo.Window
}

type overlayColorPreset struct {
	color color.NRGBA
}

var overlayColorPresets = []overlayColorPreset{
	{color: color.NRGBA{R: 255, G: 59, B: 48, A: 255}},
	{color: color.NRGBA{R: 255, G: 204, B: 0, A: 255}},
	{color: color.NRGBA{R: 52, G: 199, B: 89, A: 255}},
	{color: color.NRGBA{R: 10, G: 132, B: 255, A: 255}},
	{color: color.NRGBA{R: 0, G: 0, B: 0, A: 255}},
	{color: color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
	{color: color.NRGBA{R: 0, G: 0, B: 0, A: 0}}, // Transparent
}

const (
	overlayToolbarMainH = 44
	overlayToolbarSubH  = 36
	overlayToolbarGap   = spacing.Related
	overlayToolbarMaxW  = 640
	toolbarButtonSize   = 30
	toolbarButtonGap    = spacing.Inline
)

// ShowOverlay opens a transparent overlay covering bounds and renders frame on a ui.Canvas.
func ShowOverlay(frame bridge.CaptureFrame, bounds LogicalRect, callbacks OverlayCallbacks, options ...OverlayOptions) (*Overlay, error) {
	if frame.Image == nil {
		return nil, fmt.Errorf("capture: empty frame")
	}
	mapper := NewSelectionMapper(frame.Width(), frame.Height(), bounds, frame.ScaleFactor)
	if mapper.ScaleX() <= 0 || mapper.ScaleY() <= 0 {
		return nil, fmt.Errorf("capture: invalid display bounds")
	}
	opts := OverlayOptions{}
	if len(options) > 0 {
		opts = options[0]
	}
	bundle := opts.Bundle
	if bundle == nil {
		bundle = i18n.NewManager(i18n.ModeAuto, nil)
	}
	if !opts.HasDisplayOpts {
		opts.BorderWidth = 2
		opts.MaskOpacity = 0.45
		opts.ShowAnchors = true
		opts.CrosshairLines = false
		opts.ShowHints = true
	}
	if opts.BorderWidth <= 0 {
		opts.BorderWidth = 2
	}
	if opts.MaskOpacity < 0 || opts.MaskOpacity > 0.85 {
		opts.MaskOpacity = 0.45
	}
	o := &Overlay{
		frame: frame, mapper: mapper, callbacks: callbacks, mode: opts.Mode, bundle: bundle,
		snapper: NewWindowSnapper(opts.Windows), history: opts.History, opts: opts,
		stack: annotate.NewCommandStack(),
	}
	cursor := mygo.Screen.CursorScreenPoint()
	initial := mapper.LocalPoint(Point{X: float64(cursor.X), Y: float64(cursor.Y)})
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Kairo Capture",
		Width:             int(bounds.Width),
		Height:            int(bounds.Height),
		Position:          &mygo.Point{X: int(bounds.X), Y: int(bounds.Y)},
		Frameless:         true,
		Transparent:       true,
		Panel:             true,
		Hidden:            true,
		DisableResize:     true,
		DisableMove:       true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableClose:      true,
		DisableFullScreen: true,
		AlwaysOnTop:       true,
		BackgroundColor:   "#00000000",
		Content:           ui.View(func() { o.view(initial) }),
	})
	o.win = win
	handle := win.NativeHandle()
	bridge.ConfigureOverlayWindow(handle)
	// Re-apply full display bounds after elevating window level above the menu bar
	// so AppKit does not constrain the overlay below the menu bar.
	win.SetBounds(mygo.Rectangle{
		X:      int(bounds.X),
		Y:      int(bounds.Y),
		Width:  int(bounds.Width),
		Height: int(bounds.Height),
	})
	win.Show()
	win.Focus()
	return o, nil
}

func (o *Overlay) currentFrame() (bridge.CaptureFrame, uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.frame, o.frameRev
}

func (o *Overlay) replaceFrame(frame bridge.CaptureFrame) {
	if o == nil || frame.Image == nil {
		return
	}
	o.mu.Lock()
	o.frame = frame
	o.frameRev++
	o.filterGen++
	o.mu.Unlock()
}

func (o *Overlay) filterGeneration() uint64 {
	if o == nil {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.filterGen
}

func (o *Overlay) setStack(stack *annotate.CommandStack) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.stack = stack
	o.mu.Unlock()
}

// applyRefreshedFrame replaces the base capture frame while preserving the
// active CommandStack annotations and selection, invalidating the local filter
// preview cache so mosaic/blur recompute against the fresh base image.
func (o *Overlay) applyRefreshedFrame(fresh bridge.CaptureFrame) bool {
	if o == nil || fresh.Image == nil {
		return false
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return false
	}
	o.frame = fresh
	o.frameRev++
	o.filterGen++
	o.mu.Unlock()
	o.triggerRepaint()
	return true
}

func (o *Overlay) setRepaint(fn func()) {
	o.mu.Lock()
	o.repaint = fn
	o.mu.Unlock()
}

func (o *Overlay) triggerRepaint() {
	o.mu.Lock()
	fn := o.repaint
	o.mu.Unlock()
	if fn != nil {
		mygo.RunOnMain(fn)
	}
}

// RefreshFrame recaptures the current display in the background and replaces
// the base frame while preserving the active selection and annotations.
func (o *Overlay) RefreshFrame() {
	if o == nil {
		return
	}
	frame, _ := o.currentFrame()
	if frame.Image == nil {
		return
	}
	displayID := frame.DisplayID
	go func() {
		fresh, err := bridge.CaptureDisplay(context.Background(), displayID)
		if err != nil || fresh.Image == nil {
			return
		}
		o.applyRefreshedFrame(fresh)
	}()
}

// Close hides and closes the overlay once.
func (o *Overlay) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.closed = true
	win := o.win
	cancelScroll := o.scrollCancel
	bar := o.scrollBar
	o.scrollBar = nil
	o.scrollCancel = nil
	o.mu.Unlock()
	if cancelScroll != nil {
		cancelScroll()
	}
	if bar != nil {
		bar.Destroy()
	}
	if win != nil {
		win.Hide()
		win.Close()
	}
}

func (o *Overlay) text(key i18n.Key) string {
	if o.bundle != nil {
		return o.bundle.T(key)
	}
	return i18n.Translate(i18n.LocaleEN, key)
}

func (o *Overlay) textNow(key i18n.Key) string {
	if o.bundle != nil {
		return o.bundle.TNow(key)
	}
	return i18n.Translate(i18n.LocaleEN, key)
}

func (o *Overlay) iconAction(svg *ui.SVG, key i18n.Key, active bool, onClick func()) ui.Element {
	return o.toolbarIcon(ui.ButtonBase(), svg, key, active).OnClick(onClick)
}

// Tint the surface, not the glyph. Keep icons at their native size on press.
func toolbarButtonStyle(dark bool, key i18n.Key, active bool) s.Attr {
	fg, blue := s.Hex("#182234"), s.Hex("#096BD8")
	green, red := s.Hex("#087D50"), s.Hex("#D92D36")
	if dark {
		fg, blue = s.Hex("#F5F7FC"), s.Hex("#82BDFF")
		green, red = s.Hex("#64DFA6"), s.Hex("#FF777E")
	}
	var tint float32
	switch {
	case active:
		fg, tint = blue, 0.11
	case key == i18n.ActionCopy:
		fg, tint = green, 0.09
	case key == i18n.ActionCancel:
		fg = red
	}
	return s.Of(s.TextColor(fg), s.Background(fg.Alpha(tint)), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(fg.Alpha(tint+0.055))), s.Pressed(s.Background(fg.Alpha(tint+0.105))),
		s.Disabled(s.Background(fg.Alpha(0)), s.TextColor(fg.Alpha(0.32)), s.Cursor(s.CursorDefault)))
}

func (o *Overlay) toolbarIcon(btn ui.Element, svg *ui.SVG, key i18n.Key, active bool) ui.Element {
	title := o.textNow(key)
	// Share a width deficit across all actions rather than clipping Copy.
	btn.Label(title).Style(s.Width(toolbarButtonSize), s.Height(toolbarButtonSize), s.Shrink(1), s.MinWidth(0), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
		toolbarButtonStyle(theme.TokensOf().Dark, key, active))
	btn.Children(func() { ui.Icon(svg).Style(s.FontSize(18)) })
	overlay.Tooltip(btn, title, overlay.TooltipProps{})
	return btn
}

func (o *Overlay) smallIconAction(svg *ui.SVG, key i18n.Key, onClick func()) ui.Element {
	return action.ActionIcon(svg, action.ActionIconProps{
		BlockSize: 24, GlyphSize: 16,
		Title: o.textNow(key),
	}).Style(s.TextColor(theme.TokensOf().Text)).OnClick(onClick)
}

func (o *Overlay) view(initial Point) {
	theme.Apply()
	tk := theme.TokensOf()
	physW, physH := o.frame.Width(), o.frame.Height()
	logicalW, logicalH := float32(o.mapper.Bounds.Width), float32(o.mapper.Bounds.Height)
	canvas := ui.NewCanvas(physW, physH)
	canvasReady := false

	selRect := ui.NewSignal(ui.Rect{})
	hasSel := ui.NewMemo(func() bool {
		r := selRect.Get()
		return r.W > 0 && r.H > 0
	})
	o.mu.Lock()
	if o.stack == nil {
		o.stack = annotate.NewCommandStack()
	}
	stack := o.stack
	o.mu.Unlock()
	stackRev := ui.NewSignal(0)
	activeTool := ui.NewSignal("")
	colorIndex := ui.NewSignal(0)
	opacitySig := ui.NewSignal(100)
	widthSig := ui.NewSignal(float64(3))
	fontSig := ui.NewSignal(float64(18))
	textEditing := ui.NewSignal(false)
	textDraft := ui.NewSignal("")

	var root ui.Element
	var dragStart Point
	draggingSel := false
	draggingSelSig := ui.NewSignal(false)
	var dragHit selectionHit
	var original, adjusted PixelRect
	var pendingReselect bool
	colorFormat := Hex
	shiftTap := false
	var drawing bool
	var draft annotate.Annotation
	var pendingTextPos annotate.Point
	var editingID string
	previewDirty := true
	var previewBitmap *ui.Bitmap
	canvasRev := ^uint64(0)
	filterGenSeen := o.filterGeneration()

	selectedID := ui.NewSignal("")
	moreMenuOpen := ui.NewSignal(false)
	scrolling := ui.NewSignal(false)
	backdropPanel := ui.NewSignal(false)
	backdropID := ui.NewSignal("none")
	templates := NormalizeTemplates(o.opts.Templates)
	exportScale := ui.NewSignal(100)
	hideStamp := ui.NewSignal(false)
	var copied annotate.Annotation
	colorStatus := ui.NewSignal("")
	var hoverRect ui.Rect
	var axRect ui.Rect
	var axHitAt time.Time
	hasHover := false
	var lastAXProbe time.Time
	var axProbeGen uint64
	cursorKnown := initial.X >= 0 && initial.Y >= 0 && initial.X < float64(logicalW) && initial.Y < float64(logicalH)
	cursorLocal := initial
	cursorShape := ui.NewSignal(s.CursorCrosshair)
	windowPressActive := false
	var windowPressRect ui.Rect
	var dragStartPhys, dragCurrentPhys annotate.Point
	draggingAnnotation := false
	movingID := ""
	var moveOriginal annotate.Annotation
	duplicating := false
	resizingAnnotation := false
	resizeHandle := annotate.HandleNone
	var resizeOriginal annotate.Annotation
	var resizeCurrentPhys annotate.Point

	showStyleBar := ui.NewMemo(func() bool {
		stackRev.Get()
		if !backdropPanel.Get() {
			if activeTool.Get() == string(annotate.KindSpotlight) {
				return false
			}
			if ann, ok := stack.Get(selectedID.Get()); ok && ann.Kind == annotate.KindSpotlight && activeTool.Get() == "" {
				return false
			}
		}
		return activeTool.Get() != "" || selectedID.Get() != "" || backdropPanel.Get()
	})
	// Keep the existing breakpoint for moving Upload into More Tools.
	uploadInline := o.callbacks.OnUpload != nil && logicalW >= 646
	toolbarBounds := ui.NewMemo(func() ui.Rect {
		if scrolling.Get() || o.mode != ModeAnnotate || draggingSelSig.Get() || !hasSel.Get() {
			return ui.Rect{}
		}
		h := float32(overlayToolbarMainH)
		if showStyleBar.Get() {
			h += overlayToolbarGap + overlayToolbarSubH
		}
		maxWidth := float32(overlayToolbarMaxW)
		if uploadInline {
			maxWidth += toolbarButtonSize + toolbarButtonGap
		}
		w := minFloat(maxWidth, maxF(220, logicalW-8))
		return toolbarBoundsFor(selRect.Get(), logicalW, logicalH, w, h)
	})
	overToolbar := func(x, y float32) bool {
		b := toolbarBounds.Get()
		return b.W > 0 && pointInRect(b, x, y)
	}
	selectionAt := func(x, y float32) selectionHit {
		if o.mode != ModeAnnotate || activeTool.Peek() != "" || textEditing.Peek() || moreMenuOpen.Peek() || overToolbar(x, y) {
			return 0
		}
		return hitSelection(selRect.Peek(), x, y)
	}
	updateCursor := func() {
		var shape s.CursorShape
		x, y := float32(cursorLocal.X), float32(cursorLocal.Y)
		switch {
		case !cursorKnown:
			shape = s.CursorDefault
		case draggingSel:
			shape = dragHit.cursor()
		case overToolbar(x, y) || moreMenuOpen.Peek():
			shape = s.CursorDefault
		case activeTool.Peek() == string(annotate.KindText) && pointInRect(selRect.Peek(), x, y):
			shape = s.CursorText
		default:
			shape = selectionAt(x, y).cursor()
		}
		cursorShape.Set(shape)
	}
	drawCursor := func(p *ui.Painter) {
		shape := cursorShape.Peek()
		if cursorKnown && (shape == s.CursorMove || shape == s.CursorCrosshair) {
			drawCaptureCursor(p, float32(cursorLocal.X), float32(cursorLocal.Y), shape == s.CursorMove)
		}
	}

	scaleX := o.mapper.ScaleX()
	scaleY := o.mapper.ScaleY()
	bumpStack := func() {
		colorStatus.Set("")
		stackRev.Set(stackRev.Peek() + 1)
		previewDirty = true
		root.Repaint()
	}
	resetStack := func() {
		copied = annotate.Annotation{}
		colorStatus.Set("")
		stack = annotate.NewCommandStack()
		o.setStack(stack)
	}

	currentStyle := func(kind annotate.Kind) annotate.Style {
		scale := (scaleX + scaleY) / 2
		if scale <= 0 {
			scale = 1
		}
		preset := overlayColorPresets[clampInt(colorIndex.Peek(), 0, len(overlayColorPresets)-1)]
		c := preset.color
		if c.A > 0 {
			pct := opacitySig.Peek()
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			c.A = uint8(math.Round(255 * float64(pct) / 100))
		}
		lineWidth := widthSig.Peek() * scale
		if kind == annotate.KindHighlighter {
			if c.A > 0 {
				c.A = uint8(math.Min(float64(c.A), 96))
			}
			lineWidth *= 3
			if lineWidth < 12*scale {
				lineWidth = 12 * scale
			}
		}
		return annotate.Style{
			Color:     c,
			LineWidth: lineWidth,
			FontSize:  fontSig.Peek() * scale,
		}
	}

	physicalPoint := func(sel ui.Rect, x, y float32) annotate.Point {
		return annotate.Point{
			X: (float64(x) - float64(sel.X)) * scaleX,
			Y: (float64(y) - float64(sel.Y)) * scaleY,
		}
	}
	averageScale := (scaleX + scaleY) / 2
	if averageScale <= 0 {
		averageScale = 1
	}
	styleColorFor := func(kind annotate.Kind, c color.NRGBA) color.NRGBA {
		if c.A == 0 {
			return c
		}
		pct := opacitySig.Peek()
		c.A = uint8(math.Round(255 * float64(pct) / 100))
		if kind == annotate.KindHighlighter && c.A > 96 {
			c.A = 96
		}
		return c
	}
	lineWidthFor := func(kind annotate.Kind, base float64) float64 {
		v := base * averageScale
		if kind == annotate.KindHighlighter {
			v *= 3
			if v < 12*averageScale {
				v = 12 * averageScale
			}
		}
		if v < 1 {
			v = 1
		}
		return v
	}
	mutateSelected := func(fn func(*annotate.Annotation)) bool {
		id := selectedID.Peek()
		if id == "" {
			return false
		}
		ann, ok := stack.Get(id)
		if !ok {
			selectedID.Set("")
			return false
		}
		fn(&ann)
		if !stack.Update(id, ann) {
			return false
		}
		bumpStack()
		return true
	}
	updateHover := func(x, y float32) {
		if selRect.Peek().W > 0 && selRect.Peek().H > 0 {
			hasHover = false
			return
		}
		global := Point{X: o.mapper.Bounds.X + float64(x), Y: o.mapper.Bounds.Y + float64(y)}
		if local, ok := o.snapper.HitLocal(global, o.mapper.Bounds, 0); ok {
			hoverRect = ui.Rect{X: float32(local.X), Y: float32(local.Y), W: float32(local.Width), H: float32(local.Height)}
			hasHover = true
		} else {
			hasHover = false
		}
		// Keep the last verified element while the next AX query is in flight.
		if time.Since(axHitAt) < 300*time.Millisecond && pointInRect(axRect, x, y) {
			hoverRect, hasHover = axRect, true
		}
		// Throttled non-blocking AX probe for sub-region UI elements (buttons, cards, sidebars).
		if o.win == nil || time.Since(lastAXProbe) < 60*time.Millisecond {
			return
		}
		lastAXProbe = time.Now()
		axProbeGen++
		gen := axProbeGen
		bounds := o.mapper.Bounds
		go func() {
			ex, ey, ew, eh, ok := bridge.ElementRectAt(context.Background(), global.X, global.Y)
			if !ok {
				return
			}
			// Clamp to current display bounds and convert to local coordinates.
			x1 := math.Max(bounds.X, ex)
			y1 := math.Max(bounds.Y, ey)
			x2 := math.Min(bounds.X+bounds.Width, ex+ew)
			y2 := math.Min(bounds.Y+bounds.Height, ey+eh)
			if x2-x1 < 12 || y2-y1 < 12 {
				return
			}
			localRect := ui.Rect{
				X: float32(x1 - bounds.X),
				Y: float32(y1 - bounds.Y),
				W: float32(x2 - x1),
				H: float32(y2 - y1),
			}
			mygo.RunOnMain(func() {
				o.mu.Lock()
				closed := o.closed
				o.mu.Unlock()
				if closed || axProbeGen != gen || !cursorKnown || draggingSel || selRect.Peek().W > 0 {
					return
				}
				if !pointInRect(localRect, float32(cursorLocal.X), float32(cursorLocal.Y)) {
					return
				}
				hoverRect = localRect
				axRect, axHitAt = localRect, time.Now()
				hasHover = true
				root.Repaint()
			})
		}()
	}
	applyHistory := func(older bool) {
		if o.history == nil || draggingSel {
			return
		}
		var (
			entry HistoryEntry
			ok    bool
		)
		if older {
			entry, ok = o.history.Older()
		} else {
			entry, ok = o.history.Newer()
		}
		if !ok || entry.Frame == nil || entry.Frame.Rect.Empty() {
			return
		}
		current, _ := o.currentFrame()
		if entry.DisplayID != current.DisplayID || entry.ScaleFactor != current.ScaleFactor || entry.Frame.Rect.Dx() != current.Width() || entry.Frame.Rect.Dy() != current.Height() {
			return
		}
		o.replaceFrame(bridge.CaptureFrame{Image: entry.Frame, DisplayID: entry.DisplayID, ScaleFactor: entry.ScaleFactor})
		lr := o.mapper.PixelRectToLogical(entry.Rect)
		if lr.Width <= 0 || lr.Height <= 0 {
			return
		}
		selRect.Set(ui.Rect{X: float32(lr.X), Y: float32(lr.Y), W: float32(lr.Width), H: float32(lr.Height)})
		resetStack()
		selectedID.Set("")
		previewBitmap = nil
		previewDirty = true
		stackRev.Set(stackRev.Peek() + 1)
		root.Repaint()
	}
	nudgeSelection := func(dx, dy int) {
		shiftTap = false
		if o.mode != ModeAnnotate || textEditing.Peek() || draggingSel {
			return
		}
		sel := selRect.Peek()
		if sel.W <= 0 || sel.H <= 0 {
			return
		}
		frame, _ := o.currentFrame()
		if frame.Image == nil {
			return
		}
		px, ok := o.mapper.PixelRect(Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
		if !ok {
			return
		}
		moved := NudgePixelRect(px, dx, dy, frame.Width(), frame.Height())
		lr := o.mapper.PixelRectToLogical(moved)
		if lr.Width <= 0 || lr.Height <= 0 {
			return
		}
		selRect.Set(ui.Rect{X: float32(lr.X), Y: float32(lr.Y), W: float32(lr.Width), H: float32(lr.Height)})
		previewDirty = true
		root.Repaint()
	}
	drawMagnifier := func(p *ui.Painter, label ui.Rect) {
		x, y := float32(cursorLocal.X), float32(cursorLocal.Y)
		if !cursorKnown || textEditing.Peek() || moreMenuOpen.Peek() || overToolbar(x, y) || (!draggingSel && (activeTool.Peek() != "" || draggingAnnotation || resizingAnnotation)) {
			return
		}
		frame, _ := o.currentFrame()
		if frame.Image == nil {
			return
		}
		px, py, ok := o.mapper.CursorPixel(cursorLocal)
		if !ok {
			return
		}
		current, ok := PixelAt(frame.Image, px, py)
		if !ok {
			return
		}
		const cell, cols, rows = 8, 21, 15
		const boxW, gridH = cols * cell, rows * cell
		footerH := float32(48)
		if o.opts.ShowHints {
			footerH = 86
		}
		box, ok := loupeBounds(x, y, boxW, gridH+footerH, logicalW, logicalH, toolbarBounds.Get(), label)
		if !ok {
			return
		}
		gx, gy := box.X, box.Y

		// Sample physical pixels from the frozen frame, never the tinted overlay.
		for row := range rows {
			sy := clampInt(py+row-rows/2, 0, frame.Height()-1)
			for col := range cols {
				sx := clampInt(px+col-cols/2, 0, frame.Width()-1)
				c := frame.Image.NRGBAAt(sx, sy)
				p.Fill(ui.Rect{
					X: gx + float32(col)*cell, Y: gy + float32(row)*cell,
					W: cell, H: cell,
				}, s.RGBA(c.R, c.G, c.B, 1), 0)
			}
		}
		crossColor := s.RGBA(48, 118, 255, 0.76)
		center := ui.Rect{X: gx + (cols/2)*cell, Y: gy + (rows/2)*cell, W: cell, H: cell}
		p.Fill(ui.Rect{X: center.X, Y: gy, W: cell, H: gridH}, crossColor, 0)
		p.Fill(ui.Rect{X: gx, Y: center.Y, W: boxW, H: cell}, crossColor, 0)
		p.Fill(center, s.RGB(current.R, current.G, current.B), 0)
		p.Border(ui.Rect{X: center.X - 1, Y: center.Y - 1, W: cell + 2, H: cell + 2}, s.RGB(18, 18, 18), 1, 0)
		p.Border(center, s.RGB(255, 255, 255), 1, 0)
		p.Border(ui.Rect{X: gx, Y: gy, W: boxW, H: gridH}, s.RGBA(255, 255, 255, 0.94), 1, 0)

		// Dark info footer with coordinates, color swatch + RGB/HEX, and optional shortcut hints.
		fy := gy + gridH
		p.Fill(ui.Rect{X: gx, Y: fy, W: boxW, H: footerH}, s.RGBA(12, 12, 14, 0.85), 0)

		coordText := fmt.Sprintf("(%d, %d)", px, py)
		coordLayout := p.ShapeText(coordText, s.FontSize(12), 0)
		p.Text(coordLayout, gx+(boxW-coordLayout.Width)/2, fy+6, s.RGBA(240, 242, 246, 0.96))

		colorText := colorFormat.Format(current)
		colorLayout := p.ShapeText(colorText, s.FontSize(12), 0)
		rowW := 14 + 6 + colorLayout.Width
		rowX := gx + (boxW-rowW)/2
		swatchY := fy + 24
		swatch := ui.Rect{X: rowX, Y: swatchY, W: 14, H: 14}
		p.Fill(swatch, s.RGB(current.R, current.G, current.B), 1)
		p.Border(swatch, s.RGB(255, 255, 255), 1, 1)
		p.Text(colorLayout, rowX+20, fy+23, s.RGB(255, 255, 255))

		if o.opts.ShowHints {
			for i, key := range []i18n.Key{i18n.ToolCopyColorHint, i18n.ToolColorFormatHint} {
				hint := p.ShapeText(o.textNow(key), s.FontSize(11), 0)
				p.Text(hint, gx+(boxW-hint.Width)/2, fy+45+float32(i)*18, s.RGB(236, 238, 242))
			}
		}
	}
	type overlayHandle struct {
		kind annotate.ResizeHandle
		x, y float32
	}
	selectionHandles := func(ann annotate.Annotation, sel ui.Rect) []overlayHandle {
		if ann.Kind == annotate.KindLine || ann.Kind == annotate.KindArrow {
			return []overlayHandle{
				{annotate.HandleStart, sel.X + float32(ann.Start.X/scaleX), sel.Y + float32(ann.Start.Y/scaleY)},
				{annotate.HandleEnd, sel.X + float32(ann.End.X/scaleX), sel.Y + float32(ann.End.Y/scaleY)},
			}
		}
		b := ann.Bounds()
		if b.W <= 0 || b.H <= 0 {
			return nil
		}
		lx := sel.X + float32(b.X/scaleX)
		ly := sel.Y + float32(b.Y/scaleY)
		lw := float32(b.W / scaleX)
		lh := float32(b.H / scaleY)
		return []overlayHandle{
			{annotate.HandleTL, lx, ly},
			{annotate.HandleTR, lx + lw, ly},
			{annotate.HandleBL, lx, ly + lh},
			{annotate.HandleBR, lx + lw, ly + lh},
		}
	}
	hitSelectionHandle := func(ann annotate.Annotation, sel ui.Rect, x, y float32) annotate.ResizeHandle {
		const hitRadius = 9.0
		for _, h := range selectionHandles(ann, sel) {
			if math.Hypot(float64(x-h.x), float64(y-h.y)) <= hitRadius {
				return h.kind
			}
		}
		return annotate.HandleNone
	}
	drawSelectionOverlay := func(p *ui.Painter, ann annotate.Annotation, sel ui.Rect) {
		if ann.Kind != annotate.KindLine && ann.Kind != annotate.KindArrow {
			b := ann.Bounds()
			lx := sel.X + float32(b.X/scaleX)
			ly := sel.Y + float32(b.Y/scaleY)
			lw := float32(b.W / scaleX)
			lh := float32(b.H / scaleY)
			if lw <= 0 || lh <= 0 {
				return
			}
			r := ui.Rect{X: lx, Y: ly, W: lw, H: lh}
			p.Border(r, s.RGBA(10, 132, 255, 0.95), 1.5, 0)
		}
		handle := float32(8)
		for _, h := range selectionHandles(ann, sel) {
			hr := ui.Rect{X: h.x - handle/2, Y: h.y - handle/2, W: handle, H: handle}
			p.Fill(hr, s.RGBA(255, 255, 255, 1), handle/2)
			p.Border(hr, s.RGBA(10, 132, 255, 1), 1.5, handle/2)
		}
	}

	ui.Shortcut(0, ui.KeyEscape, func() {
		if textEditing.Peek() {
			editingID = ""
			textEditing.Set(false)
			textDraft.Set("")
			return
		}
		o.finishCancel()
	})
	applyHistoryCommand := func(redo bool) {
		if textEditing.Peek() || scrolling.Peek() {
			return
		}
		if (redo && stack.Redo()) || (!redo && stack.Undo()) {
			if _, ok := stack.Get(selectedID.Peek()); !ok {
				selectedID.Set("")
			}
			bumpStack()
		}
	}
	undo := func() { applyHistoryCommand(false) }
	redo := func() { applyHistoryCommand(true) }
	ui.Shortcut(ui.Cmd, ui.KeyZ, undo)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, redo)
	deleteSelected := func() {
		if textEditing.Peek() {
			return
		}
		id := selectedID.Peek()
		if id == "" {
			return
		}
		if stack.Delete(id) {
			selectedID.Set("")
			bumpStack()
		}
	}
	ui.Shortcut(0, ui.KeyDelete, deleteSelected)
	ui.Shortcut(0, ui.KeyBackspace, deleteSelected)
	sampleColor := func(pin bool) {
		if textEditing.Peek() || !cursorKnown {
			return
		}
		frame, _ := o.currentFrame()
		if frame.Image == nil {
			return
		}
		px, py, ok := o.mapper.CursorPixel(cursorLocal)
		if !ok {
			return
		}
		c, ok := PixelAt(frame.Image, px, py)
		if !ok {
			return
		}
		if pin {
			if o.callbacks.OnPinColor != nil {
				o.callbacks.OnPinColor(c)
			}
			return
		}
		val := colorFormat.Format(c)
		if err := bridge.ClipboardWriteText(context.Background(), val); err != nil {
			colorStatus.Set(o.textNow(i18n.TrayStatusActionFailed))
		} else {
			colorStatus.Set(fmt.Sprintf(o.textNow(i18n.ToolColorCopied), val))
		}
		root.Repaint()
	}
	ui.Shortcut(0, ui.KeyC, func() { sampleColor(false) })
	ui.Shortcut(0, ui.KeyP, func() { sampleColor(true) })
	toggleColorFormat := func() {
		shiftTap = false
		if textEditing.Peek() {
			return
		}
		colorFormat = (colorFormat + 1) % formatCount
		root.Repaint()
	}
	ui.Shortcut(0, ui.KeyTab, toggleColorFormat)
	ui.Shortcut(ui.Shift, ui.KeyC, toggleColorFormat)
	ui.Watch(ui.Current().Modifiers, func(mods, prev ui.Modifiers) {
		if shiftTap && prev == ui.Shift && mods == 0 {
			toggleColorFormat()
		}
		shiftTap = prev == 0 && mods == ui.Shift && !textEditing.Peek()
	})
	ui.Effect(func() {
		if len(ui.Current().KeysDown()) != 0 {
			shiftTap = false
		}
	})
	ui.Shortcut(0, ui.KeyComma, func() {
		if textEditing.Peek() {
			return
		}
		applyHistory(true)
	})
	ui.Shortcut(0, ui.KeyPeriod, func() {
		if textEditing.Peek() {
			return
		}
		applyHistory(false)
	})
	ui.Shortcut(0, ui.KeyUp, func() { nudgeSelection(0, -1) })
	ui.Shortcut(0, ui.KeyDown, func() { nudgeSelection(0, 1) })
	ui.Shortcut(0, ui.KeyLeft, func() { nudgeSelection(-1, 0) })
	ui.Shortcut(0, ui.KeyRight, func() { nudgeSelection(1, 0) })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { nudgeSelection(0, -10) })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { nudgeSelection(0, 10) })
	ui.Shortcut(ui.Shift, ui.KeyLeft, func() { nudgeSelection(-10, 0) })
	ui.Shortcut(ui.Shift, ui.KeyRight, func() { nudgeSelection(10, 0) })

	commitText := func() {
		if !textEditing.Peek() {
			return
		}
		text := textDraft.Peek()
		id := editingID
		editingID = ""
		textEditing.Set(false)
		textDraft.Set("")
		if id != "" {
			if ann, ok := stack.Get(id); ok && text != ann.Text {
				if text == "" {
					stack.Delete(id)
					selectedID.Set("")
				} else {
					ann.Text = text
					stack.Update(id, ann)
				}
				bumpStack()
			}
			root.Repaint()
			return
		}
		if text == "" {
			root.Repaint()
			return
		}
		ann := annotate.Annotation{
			Kind:  annotate.KindText,
			Start: pendingTextPos,
			Text:  text,
			Style: currentStyle(annotate.KindText),
		}
		newID := stack.Add(ann)
		selectedID.Set(newID)
		bumpStack()
	}

	confirm := func(kind string, sel ui.Rect) {
		o.mu.Lock()
		closed := o.closed
		o.mu.Unlock()
		if closed {
			return
		}
		if textEditing.Peek() {
			commitText()
		}
		if sel.W <= 0 || sel.H <= 0 {
			return
		}
		start := Point{X: float64(sel.X), Y: float64(sel.Y)}
		end := Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)}
		currentFrame, _ := o.currentFrame()
		cropped, rect, err := CropSelection(currentFrame.Image, o.mapper, start, end)
		if err != nil {
			return
		}
		frame, _ := o.currentFrame()
		bdOpts := templateOptions(templates, backdropID.Peek(), frame.ScaleFactor)
		selection := Selection{
			SkipWatermark: hideStamp.Peek(),
			Watermark:     o.opts.Watermark,
			Image:         cropped,
			Annotations:   stack.Items(),
			Rect:          rect,
			ScaleFactor:   frame.ScaleFactor,
			DisplayID:     frame.DisplayID,
			DisplayBounds: o.mapper.Bounds,
			ExportScale:   exportScale.Peek(),
			BackdropID:    backdropID.Peek(),
			Backdrop:      bdOpts,
		}
		if o.callbacks.OnArea != nil {
			o.callbacks.OnArea(selection)
		}
		if o.history != nil && selection.NeedsReview() {
			o.history.Forget(frame.Image)
		} else if o.history != nil && kind != "shelf" {
			o.history.Push(HistoryEntry{
				Frame:       frame.Image,
				Rect:        rect,
				DisplayID:   frame.DisplayID,
				Bounds:      o.mapper.Bounds,
				ScaleFactor: frame.ScaleFactor,
			})
		}
		o.Close()
		switch kind {
		case "shelf":
			if o.callbacks.OnShelf != nil {
				o.callbacks.OnShelf(selection)
			}
		case "pin":
			if o.callbacks.OnPin != nil {
				o.callbacks.OnPin(selection)
			}
		case "ocr":
			if o.callbacks.OnOCR != nil {
				o.callbacks.OnOCR(selection)
			}
		case "qr":
			if o.callbacks.OnQR != nil {
				o.callbacks.OnQR(selection)
			}
		case "translate":
			if o.callbacks.OnTranslate != nil {
				o.callbacks.OnTranslate(selection)
			}
		case "silent-ocr":
			if o.callbacks.OnSilentOCR != nil {
				o.callbacks.OnSilentOCR(selection)
			}
		case "ai":
			if o.callbacks.OnAI != nil {
				o.callbacks.OnAI(selection)
			}
		case "save":
			if o.callbacks.OnSave != nil {
				o.callbacks.OnSave(selection)
			}
		case "copy":
			if o.callbacks.OnCopy != nil {
				o.callbacks.OnCopy(selection)
			}
		case "upload":
			if o.callbacks.OnUpload != nil {
				o.callbacks.OnUpload(selection)
			}
		}
	}

	duplicate := func(a annotate.Annotation) {
		if a.Kind == "" || textEditing.Peek() || !hasSel.Peek() || o.mode != ModeAnnotate {
			return
		}
		a.ID = ""
		if a.Kind == annotate.KindStep {
			a.StepNumber = stack.NextStepNumber()
		}
		r := a.Bounds()
		sel := selRect.Peek()
		dx, dy := 12*scaleX, 12*scaleY
		if r.X+r.W+dx > float64(sel.W)*scaleX {
			dx = -min(dx, max(0, r.X))
		}
		if r.Y+r.H+dy > float64(sel.H)*scaleY {
			dy = -min(dy, max(0, r.Y))
		}
		a = annotate.Translate(a, dx, dy)
		selectedID.Set(stack.Add(a))
		bumpStack()
		root.Repaint()
	}
	ui.Shortcut(ui.Cmd, ui.KeyD, func() {
		if a, ok := stack.Get(selectedID.Peek()); ok {
			duplicate(a)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		if textEditing.Peek() {
			return
		}
		if a, ok := stack.Get(selectedID.Peek()); ok {
			copied = a
		} else {
			confirm("copy", selRect.Peek())
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyV, func() { duplicate(copied) })
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !textEditing.Peek() {
			confirm("save", selRect.Peek())
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() {
		if !textEditing.Peek() {
			confirm("save", selRect.Peek())
		}
	})
	startRecording := func(sel ui.Rect) {
		if o.callbacks.OnRecord == nil || stack.Len() > 0 || textEditing.Peek() {
			return
		}
		r, ok := o.mapper.PixelRect(Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
		if !ok || min(r.Width, r.Height) < 32 {
			selRect.Set(ui.Rect{})
			colorStatus.Set(o.textNow(i18n.PanelCaptureFailed))
			root.Repaint()
			return
		}
		f, _ := o.currentFrame()
		o.callbacks.OnRecord(f.DisplayID, image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height), f.ScaleFactor)
	}
	startScrollCapture := func(sel ui.Rect, across bool) {
		if stack.Len() > 0 {
			return
		}
		if sel.W <= 0 || sel.H <= 0 {
			return
		}
		if textEditing.Peek() {
			return
		}
		initialFrame, _ := o.currentFrame()
		if initialFrame.Image == nil {
			return
		}
		pxRect, ok := o.mapper.PixelRect(
			Point{X: float64(sel.X), Y: float64(sel.Y)},
			Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)},
		)
		if !ok {
			return
		}
		baseCrop, err := CropPhysical(initialFrame.Image, pxRect)
		if err != nil {
			return
		}
		scrolling.Set(true)
		root.Repaint()
		initial := Selection{
			SkipWatermark: hideStamp.Peek(),
			Watermark:     o.opts.Watermark,
			Image:         baseCrop, Rect: pxRect, DisplayID: initialFrame.DisplayID,
			ScaleFactor: initialFrame.ScaleFactor, DisplayBounds: o.mapper.Bounds,
			ExportScale: exportScale.Peek(), Backdrop: templateOptions(templates, backdropID.Peek(), initialFrame.ScaleFactor),
		}
		o.startScroll(sel, initial, across)
	}

	updateSelectionDrag := func(at Point) {
		if dragHit != 0 {
			adjusted = o.mapper.adjustSelection(original, dragHit, dragStart, at)
			selRect.Set(o.mapper.overlayRect(adjusted))
		} else {
			r, ok := o.mapper.PixelRect(dragStart, at)
			if windowPressActive || pendingReselect {
				if math.Hypot(at.X-dragStart.X, at.Y-dragStart.Y) <= 4 || (pendingReselect && !ok) {
					return
				}
				windowPressActive, pendingReselect, hasHover = false, false, false
				resetStack()
				selectedID.Set("")
				activeTool.Set("")
				stackRev.Set(stackRev.Peek() + 1)
			}
			if ok {
				selRect.Set(o.mapper.overlayRect(r))
			} else {
				selRect.Set(ui.Rect{})
			}
		}
		previewBitmap = nil
		previewDirty = true
	}

	var stampBitmap *ui.Bitmap
	var stampRect image.Rectangle
	var stampSize image.Point
	root = ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
		s.Cursor(func() s.CursorShape {
			// AppKit's move cursor is a hand. Draw the four-way arrow and
			// the matching white crosshair at the exact sampling point.
			shape := cursorShape.Get()
			if shape == s.CursorMove || shape == s.CursorCrosshair {
				return s.CursorNone
			}
			return shape
		}),
	).Ref(&root).Draw(func(p *ui.Painter, r ui.Rect) {
		frame, frameRev := o.currentFrame()
		if gen := o.filterGeneration(); gen != filterGenSeen {
			filterGenSeen = gen
			previewDirty = true
			previewBitmap = nil
		}
		// Rasterize the captured frame into the offscreen Canvas once per frame revision.
		if frame.Image != nil && (!canvasReady || canvasRev != frameRev) {
			bitmap := ui.NewBitmap(frame.Image)
			canvas.Draw(p, func(cp *ui.Painter) {
				cp.Image(bitmap, ui.Rect{W: float32(frame.Width()), H: float32(frame.Height())}, ui.FillBox)
			})
			canvasRev = frameRev
			canvasReady = true
		}
		if canvasReady {
			p.Image(canvas.Bitmap(), ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, ui.FillBox)
		}

		drawStatus := func() {
			status := colorStatus.Peek()
			if status == "" {
				return
			}
			layout := p.ShapeText(status, s.FontSize(12), 0)
			bx := float32(12)
			by := logicalH - layout.Height - 20
			if by < 4 {
				by = 4
			}
			p.Fill(ui.Rect{X: bx, Y: by, W: layout.Width + 16, H: layout.Height + 8}, s.RGBA(0, 0, 0, 0.72), 4)
			p.Text(layout, bx+8, by+4, s.RGBA(255, 255, 255, 1))
		}

		sel := selRect.Peek()
		if sel.W <= 0 || sel.H <= 0 {
			// Subtle initial scrim makes active capture mode immediately obvious.
			p.Fill(ui.Rect{X: 0, Y: 0, W: logicalW, H: logicalH}, s.RGBA(0, 0, 0, 0.14), 0)
			if o.opts.CrosshairLines && cursorKnown {
				cx := float32(cursorLocal.X)
				cy := float32(cursorLocal.Y)
				guide := s.RGBA(10, 132, 255, 0.55)
				p.Fill(ui.Rect{X: 0, Y: cy, W: logicalW, H: 1}, guide, 0)
				p.Fill(ui.Rect{X: cx, Y: 0, W: 1, H: logicalH}, guide, 0)
			}
			if hasHover && hoverRect.W > 0 {
				p.Fill(hoverRect, s.RGBA(0, 0, 0, 0.10), 2)
				p.Border(hoverRect, s.RGBA(10, 132, 255, 0.95), o.opts.BorderWidth, 0)
			}
			drawMagnifier(p, ui.Rect{})
			drawStatus()
			drawCursor(p)
			return
		}
		dim := s.RGBA(0, 0, 0, o.opts.MaskOpacity)
		p.Fill(ui.Rect{X: 0, Y: 0, W: logicalW, H: sel.Y}, dim, 0)
		p.Fill(ui.Rect{X: 0, Y: sel.Y + sel.H, W: logicalW, H: maxF(0, logicalH-sel.Y-sel.H)}, dim, 0)
		p.Fill(ui.Rect{X: 0, Y: sel.Y, W: sel.X, H: sel.H}, dim, 0)
		p.Fill(ui.Rect{X: sel.X + sel.W, Y: sel.Y, W: maxF(0, logicalW-sel.X-sel.W), H: sel.H}, dim, 0)

		items := stack.Items()
		if dragHit&(leftEdge|topEdge) != 0 {
			for i := range items {
				items[i] = annotate.Translate(items[i], float64(original.X-adjusted.X), float64(original.Y-adjusted.Y))
			}
		}
		var filters []annotate.Annotation
		for _, ann := range items {
			if ann.Kind == annotate.KindMosaic || ann.Kind == annotate.KindBlur || ann.Kind == annotate.KindErase {
				filters = append(filters, ann)
			}
		}
		if len(filters) > 0 {
			pxRect, ok := o.mapper.PixelRect(Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
			if ok {
				if previewDirty || previewBitmap == nil {
					cropSource := frame.Image
					if crop, err := CropPhysical(cropSource, pxRect); err == nil {
						previewBitmap = ui.NewBitmap(annotate.Composite(crop, filters))
						previewDirty = false
					}
				}
				if previewBitmap != nil {
					p.Clip(sel, 0, func() {
						p.Image(previewBitmap, sel, ui.FillBox)
					})
				}
			}
		} else {
			previewBitmap = nil
		}

		var previewItems []annotate.Annotation
		for _, ann := range items {
			if textEditing.Peek() && ann.ID == editingID {
				continue
			}
			if draggingAnnotation && !duplicating && ann.ID == movingID {
				continue
			}
			if resizingAnnotation && ann.ID == resizeOriginal.ID {
				continue
			}
			previewItems = append(previewItems, ann)
		}
		if draggingAnnotation {
			previewItems = append(previewItems, annotate.Translate(
				moveOriginal,
				dragCurrentPhys.X-dragStartPhys.X,
				dragCurrentPhys.Y-dragStartPhys.Y,
			))
		}
		if resizingAnnotation {
			previewItems = append(previewItems, annotate.Resize(
				resizeOriginal,
				resizeHandle,
				resizeCurrentPhys,
			))
		}
		if drawing {
			previewItems = append(previewItems, draft)
		}
		if len(previewItems) > 0 {
			p.Clip(sel, 0, func() {
				for _, ann := range previewItems {
					drawAnnotationPreview(p, ann, sel, scaleX, scaleY)
				}
				drawSpotlights(p, sel, scaleX, scaleY, previewItems)
			})
		}
		if o.opts.Watermark != nil && !hideStamp.Peek() && o.mode == ModeAnnotate {
			size := image.Pt(int(math.Round(float64(sel.W)*scaleX)), int(math.Round(float64(sel.H)*scaleY)))
			if size != stampSize {
				stampSize = size
				stamp, at := fitWatermark(o.opts.Watermark, size.X, size.Y)
				if stamp != nil {
					stampBitmap = ui.NewBitmap(stamp)
					stampRect = stamp.Rect.Add(at)
				}
			}
			if stampBitmap != nil {
				p.Image(stampBitmap, ui.Rect{X: sel.X + float32(float64(stampRect.Min.X)/scaleX), Y: sel.Y + float32(float64(stampRect.Min.Y)/scaleY), W: float32(float64(stampRect.Dx()) / scaleX), H: float32(float64(stampRect.Dy()) / scaleY)}, ui.FillBox)
			}
		}
		if id := selectedID.Peek(); id != "" {
			for _, ann := range previewItems {
				if ann.ID == id {
					p.Clip(sel, 0, func() {
						drawSelectionOverlay(p, ann, sel)
					})
					break
				}
			}
		}
		blue := s.RGB(25, 125, 255)
		p.Border(sel, blue, o.opts.BorderWidth, 0)
		if o.opts.ShowAnchors && o.mode == ModeAnnotate && (!draggingSel || dragHit != 0) {
			aSize := float32(10)
			mx, my := sel.X+sel.W/2, sel.Y+sel.H/2
			anchors := [][2]float32{
				{sel.X, sel.Y}, {mx, sel.Y}, {sel.X + sel.W, sel.Y},
				{sel.X, my}, {sel.X + sel.W, my},
				{sel.X, sel.Y + sel.H}, {mx, sel.Y + sel.H}, {sel.X + sel.W, sel.Y + sel.H},
			}
			for _, pt := range anchors {
				ar := ui.Rect{X: pt[0] - aSize/2, Y: pt[1] - aSize/2, W: aSize, H: aSize}
				p.Fill(ar, blue, aSize/2)
				p.Border(ar, s.RGB(255, 255, 255), 1.5, aSize/2)
			}
		}

		label := fmt.Sprintf("%.5g × %.5g pt", sel.W, sel.H)
		layout := p.ShapeText(label, s.FontSize(12), 0)
		badge := sizeLabelBounds(sel, toolbarBounds.Get(), layout.Width+14, layout.Height+8, logicalW, logicalH)
		p.Fill(badge, s.RGBA(12, 12, 14, 0.72), 6)
		p.Border(badge, s.RGBA(255, 255, 255, 0.65), 1, 6)
		p.Text(layout, badge.X+7, badge.Y+4, s.RGB(255, 255, 255))
		drawMagnifier(p, badge)
		drawStatus()
		drawCursor(p)
	}).OnHover(func(inside bool) {
		if !inside && !draggingSel {
			cursorKnown, hasHover = false, false
			updateCursor()
			root.Repaint()
		}
	}).OnPointerMove(func(x, y float32) {
		// MyGo delivers unpressed motion separately from a captured drag.
		cursorKnown = true
		cursorLocal = Point{X: float64(x), Y: float64(y)}
		updateHover(x, y)
		updateCursor()
		root.Repaint()
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button == 1 && ev.Kind == ui.PointerPress {
			o.finishCancel()
			return
		}
		if ev.Button != 0 {
			return
		}
		if ev.Kind != ui.PointerCancel {
			cursorKnown = true
			cursorLocal = Point{X: float64(ev.X), Y: float64(ev.Y)}
		}
		defer updateCursor()
		switch ev.Kind {
		case ui.PointerPress:
			shiftTap = false
			if textEditing.Peek() {
				commitText()
				return
			}
			sel := selRect.Peek()
			if moreMenuOpen.Peek() || overToolbar(ev.X, ev.Y) {
				return
			}
			// The text tool reopens a label on click. In selection mode a
			// single press still drags it, while a double click edits in place.
			if pointInRect(sel, ev.X, ev.Y) && (activeTool.Peek() == string(annotate.KindText) || (activeTool.Peek() == "" && ev.Clicks == 2)) {
				if hit, ok := annotate.HitTest(stack.Items(), physicalPoint(sel, ev.X, ev.Y), 3*averageScale); ok && hit.Kind == annotate.KindText {
					editingID = hit.ID
					pendingTextPos = hit.Start
					selectedID.Set(hit.ID)
					textDraft.Set(hit.Text)
					textEditing.Set(true)
					root.Repaint()
					return
				}
			}
			// Always allow resizing the currently selected annotation via its handles,
			// even while a drawing tool is active.
			if sel.W > 0 && sel.H > 0 && o.mode == ModeAnnotate {
				if curID := selectedID.Peek(); curID != "" {
					if ann, ok := stack.Get(curID); ok {
						if h := hitSelectionHandle(ann, sel, ev.X, ev.Y); h != annotate.HandleNone {
							resizingAnnotation = true
							resizeHandle = h
							resizeOriginal = ann
							resizeCurrentPhys = physicalPoint(sel, ev.X, ev.Y)
							root.Repaint()
							return
						}
					}
				}
			}
			tool := activeTool.Peek()
			if sel.W > 0 && sel.H > 0 && o.mode == ModeAnnotate && tool != "" && pointInRect(sel, ev.X, ev.Y) {
				phys := physicalPoint(sel, ev.X, ev.Y)
				kind := annotate.Kind(tool)
				if kind == annotate.KindText {
					editingID = ""
					selectedID.Set("")
					pendingTextPos = phys
					textDraft.Set("")
					textEditing.Set(true)
					return
				}
				if kind == annotate.KindStep {
					ann := annotate.Annotation{
						Kind:       kind,
						Start:      phys,
						End:        phys,
						Style:      currentStyle(kind),
						StepNumber: stack.NextStepNumber(),
					}
					newID := stack.Add(ann)
					selectedID.Set(newID)
					bumpStack()
					return
				}
				drawing = true
				style := currentStyle(kind)
				draft = annotate.Annotation{
					Kind:   kind,
					Start:  phys,
					End:    phys,
					Style:  style,
					Points: nil,
				}
				scale := scaleX
				if scale <= 0 {
					scale = 1
				}
				physScale := averageScale
				switch kind {
				case annotate.KindBrush, annotate.KindHighlighter:
					draft.Points = []annotate.Point{phys}
				case annotate.KindMosaic:
					draft.BlockSize = maxInt(6, int(math.Round(10*physScale)))
				case annotate.KindBlur:
					draft.BlurRadius = maxInt(3, int(math.Round(8*physScale)))
				}
				_ = scale
				root.Repaint()
				return
			}
			if hitArea := selectionAt(ev.X, ev.Y); hitArea != 0 {
				if hitArea == moveSelection {
					phys := physicalPoint(sel, ev.X, ev.Y)
					if hit, ok := annotate.HitTest(stack.Items(), phys, 6*averageScale); ok {
						selectedID.Set(hit.ID)
						draggingAnnotation = true
						movingID = hit.ID
						moveOriginal = hit
						dragStartPhys = phys
						dragCurrentPhys = phys
						duplicating = ev.Mods&ui.Alt != 0
						root.Repaint()
						return
					}
				}
				r, ok := o.mapper.PixelRect(Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
				if !ok {
					return
				}
				selectedID.Set("")
				dragHit, original, adjusted = hitArea, r, r
				dragStart = cursorLocal
				draggingSel = true
				draggingSelSig.Set(true)
				root.Repaint()
				return
			}
			if sel.W > 0 && sel.H > 0 && pointInRect(sel, ev.X, ev.Y) {
				return
			}
			pendingReselect = sel.W > 0 && sel.H > 0
			windowPressActive = !pendingReselect && hasHover && hoverRect.W > 0
			windowPressRect = hoverRect
			dragStart = cursorLocal
			draggingSel = true
			draggingSelSig.Set(true)
			root.Repaint()
		case ui.PointerMove:
			sel := selRect.Peek()
			if drawing {
				if !(sel.W > 0 && sel.H > 0) {
					return
				}
				phys := physicalPoint(sel, ev.X, ev.Y)
				if draft.Kind == annotate.KindBrush || draft.Kind == annotate.KindHighlighter {
					if len(draft.Points) == 0 || math.Hypot(phys.X-draft.Points[len(draft.Points)-1].X, phys.Y-draft.Points[len(draft.Points)-1].Y) >= 1 {
						draft.Points = append(draft.Points, phys)
					}
				} else {
					draft.End = phys
				}
				root.Repaint()
				return
			}
			if draggingAnnotation {
				if sel.W > 0 && sel.H > 0 {
					dragCurrentPhys = physicalPoint(sel, ev.X, ev.Y)
				}
				root.Repaint()
				return
			}
			if resizingAnnotation {
				if sel.W > 0 && sel.H > 0 {
					resizeCurrentPhys = physicalPoint(sel, ev.X, ev.Y)
				}
				root.Repaint()
				return
			}
			if draggingSel {
				updateSelectionDrag(cursorLocal)
			}
			root.Repaint()
		case ui.PointerRelease, ui.PointerCancel:
			cancelled := ev.Kind == ui.PointerCancel
			if resizingAnnotation {
				resizingAnnotation = false
				if !cancelled && selRect.Peek().W > 0 && selRect.Peek().H > 0 {
					stack.Update(resizeOriginal.ID, annotate.Resize(resizeOriginal, resizeHandle, resizeCurrentPhys))
					bumpStack()
				}
				resizeHandle = annotate.HandleNone
				root.Repaint()
				return
			}
			if draggingAnnotation {
				draggingAnnotation = false
				if cancelled {
					duplicating = false
					movingID = ""
					root.Repaint()
					return
				}
				sel := selRect.Peek()
				if sel.W > 0 && sel.H > 0 {
					dx := dragCurrentPhys.X - dragStartPhys.X
					dy := dragCurrentPhys.Y - dragStartPhys.Y
					if duplicating {
						if math.Hypot(dx, dy) > 0.5 {
							clone := annotate.Translate(moveOriginal, dx, dy)
							clone.ID = ""
							if clone.Kind == annotate.KindStep {
								clone.StepNumber = stack.NextStepNumber()
							}
							newID := stack.Add(clone)
							selectedID.Set(newID)
							bumpStack()
						}
					} else if dx != 0 || dy != 0 {
						stack.Update(moveOriginal.ID, annotate.Translate(moveOriginal, dx, dy))
						bumpStack()
					}
				}
				duplicating = false
				movingID = ""
				root.Repaint()
				return
			}
			if drawing {
				drawing = false
				if !cancelled && annotationHasArea(draft) {
					newID := stack.Add(draft)
					selectedID.Set(newID)
					bumpStack()
				}
				draft = annotate.Annotation{}
				root.Repaint()
				return
			}
			if draggingSel {
				if !cancelled {
					updateSelectionDrag(cursorLocal)
				}
				draggingSel = false
				draggingSelSig.Set(false)
				if dragHit != 0 {
					if cancelled {
						selRect.Set(o.mapper.overlayRect(original))
						previewDirty = true
					} else if dragHit != moveSelection {
						stack.Rebase(float64(original.X-adjusted.X), float64(original.Y-adjusted.Y))
					}
					dragHit = 0
					root.Repaint()
					return
				}
				if pendingReselect {
					pendingReselect = false
					root.Repaint()
					return
				}
				if cancelled {
					windowPressActive = false
					selRect.Set(ui.Rect{})
					root.Repaint()
					return
				}
				if windowPressActive {
					windowPressActive = false
					selRect.Set(windowPressRect)
					resetStack()
					selectedID.Set("")
					bumpStack()
				}
				sel := selRect.Peek()
				if sel.W > 0 && sel.H > 0 && o.mode != ModeAnnotate {
					switch o.mode {
					case ModeTranslate:
						confirm("translate", sel)
					case ModeSilentOCR:
						confirm("silent-ocr", sel)
					case ModeAI:
						confirm("ai", sel)
					case ModeOCR:
						confirm("ocr", sel)
					case ModeScroll:
						startScrollCapture(sel, false)
					case ModeRecord:
						startRecording(sel)
					}
					return
				}
				root.Repaint()
			}
		}
	}).Children(func() {
		ui.Show(func() bool { return toolbarBounds.Get().W > 0 }, func() {
			selectTool := func(kind annotate.Kind) {
				if textEditing.Peek() {
					commitText()
				}
				backdropPanel.Set(false)
				if activeTool.Peek() == string(kind) {
					activeTool.Set("")
				} else {
					activeTool.Set(string(kind))
				}
				root.Repaint()
			}
			toolbarDivider := func() {
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(tk.Split), s.Margin(0, 4), s.NoShrink(true))
			}

			ui.Column().Style(
				s.Position(s.Absolute),
				s.Cursor(s.CursorDefault),
				s.Dynamic(func() s.Attr {
					b := toolbarBounds.Get()
					return s.Of(s.Left(b.X), s.Top(b.Y), s.Width(b.W))
				}),
				s.Gap(overlayToolbarGap),
				s.Align(s.Start),
			).Children(func() {
				// Main single-row compact icon toolbar (opaque floating bar).
				barBg := s.RGB(255, 255, 255)
				barRim := s.Hex("#D9E0EA")
				barShadow := s.Shadow(
					s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)},
					s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.08)},
				)
				if tk.Dark {
					barBg = s.Hex("#181E29")
					barRim = s.Hex("#465064")
					barShadow = s.Shadow(
						s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.45)},
						s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.25)},
					)
				}
				mainBar := ui.Row().Style(
					s.Width(s.Fill),
					s.Height(overlayToolbarMainH),
					s.Padding(0, 8),
					s.Gap(toolbarButtonGap),
					s.Radius(12),
					s.Align(s.Center),
					s.Background(barBg),
					s.BorderWidth(1),
					s.BorderColor(barRim),
					barShadow,
				)
				mainBar.Children(func() {
					// Select / Move tool + Core annotation tools.
					ui.DynamicOn(activeTool.Get, func(cur string) {
						o.iconAction(lucide.MousePointer2(), i18n.ToolSelect, cur == "", func() {
							if textEditing.Peek() {
								commitText()
							}
							activeTool.Set("")
							root.Repaint()
						})
						coreTools := []struct {
							kind annotate.Kind
							key  i18n.Key
							svg  func() *ui.SVG
						}{
							{annotate.KindRect, i18n.ToolRect, lucide.Square},
							{annotate.KindEllipse, i18n.ToolEllipse, lucide.Circle},
							{annotate.KindArrow, i18n.ToolArrow, lucide.MoveUpRight},
							{annotate.KindBrush, i18n.ToolBrush, lucide.Pencil},
							{annotate.KindText, i18n.ToolText, lucide.Type},
							{annotate.KindStep, i18n.ToolStep, lucide.Hash},
							{annotate.KindMosaic, i18n.ToolMosaic, lucide.Grid2x2},
						}
						for _, tool := range coreTools {
							tool := tool
							o.iconAction(tool.svg(), tool.key, cur == string(tool.kind), func() {
								selectTool(tool.kind)
							})
						}
					})

					// More tools & secondary actions dropdown.
					ui.Dynamic(func() {
						stackRev.Get()
						cur := activeTool.Get()
						isSecondaryActive := cur == string(annotate.KindLine) ||
							cur == string(annotate.KindSpotlight) ||
							cur == string(annotate.KindBlur) ||
							cur == string(annotate.KindErase) ||
							cur == string(annotate.KindHighlighter) ||
							backdropPanel.Get() ||
							backdropID.Get() != "none" ||
							exportScale.Get() != 100
						annotateItems := []overlay.MenuItem{
							{Key: "line", Label: o.textNow(i18n.ToolLine), Icon: lucide.Minus()},
							{Key: "highlighter", Label: o.textNow(i18n.ToolHighlighter), Icon: lucide.Highlighter()},
							{Key: "blur", Label: o.textNow(i18n.ToolBlur), Icon: lucide.Droplets()},
							{Key: "spotlight", Label: o.textNow(i18n.Spotlight), Icon: lucide.Sparkles()},
							{Key: "erase", Label: o.textNow(i18n.ToolErase), Icon: lucide.Wand2()},
						}
						if stack.CanRedo() || stack.Len() > 0 {
							annotateItems = append(annotateItems, overlay.MenuItem{Divider: true})
						}
						if stack.CanRedo() {
							annotateItems = append(annotateItems, overlay.MenuItem{Key: "redo", Label: o.textNow(i18n.ToolRedo), Icon: lucide.Redo2(), Hotkey: "mod+shift+z"})
						}
						if stack.Len() > 0 {
							annotateItems = append(annotateItems, overlay.MenuItem{Key: "clear", Label: o.textNow(i18n.ToolClear), Icon: lucide.Trash2(), Danger: true})
						}

						captureItems := []overlay.MenuItem{
							{Key: "backdrop", Label: o.textNow(i18n.ToolBackdrop), Icon: lucide.Image()},
						}
						if o.opts.Watermark != nil {
							label := i18n.HideStamp
							if hideStamp.Get() {
								label = i18n.ShowStamp
							}
							captureItems = append(captureItems, overlay.MenuItem{Key: "stamp", Label: o.textNow(label), Icon: lucide.Eye()})
						}
						captureItems = append(captureItems,
							overlay.MenuItem{Divider: true},
							overlay.MenuItem{Key: "scroll", Label: o.textNow(i18n.ToolScroll), Icon: lucide.ScrollText(), Disabled: stack.Len() > 0},
							overlay.MenuItem{Key: "across", Label: o.textNow(i18n.ScrollAcross), Icon: lucide.ScrollText(), Disabled: stack.Len() > 0},
						)
						if o.callbacks.OnRecord != nil {
							captureItems = append(captureItems, overlay.MenuItem{Key: "record", Label: o.textNow(i18n.RecordArea), Icon: lucide.Video(), Disabled: stack.Len() > 0 || textEditing.Get()})
						}
						captureItems = append(captureItems, overlay.MenuItem{Divider: true})
						captureItems = append(captureItems, overlay.MenuItem{Key: "qr", Label: o.textNow(i18n.ActionQR), Icon: lucide.QrCode()})
						if o.callbacks.OnShelf != nil {
							captureItems = append(captureItems, overlay.MenuItem{Key: "shelf", Label: o.textNow(i18n.AddShelf), Icon: lucide.Plus()})
						}
						if o.callbacks.OnUpload != nil && !uploadInline {
							captureItems = append(captureItems, overlay.MenuItem{Key: "upload", Label: o.textNow(i18n.ActionUpload), Icon: lucide.CloudUpload()})
						}

						groups := []moreMenuGroup{
							{title: o.textNow(i18n.MoreGroupAnnotate), width: 176, items: annotateItems},
							{title: o.textNow(i18n.MoreGroupCapture), width: 204, items: captureItems},
						}
						captureTools(moreMenuOpen, groups, logicalH-80, func(key string) {
							switch key {
							case "stamp":
								hideStamp.Set(!hideStamp.Peek())
								root.Repaint()
							case "record":
								startRecording(selRect.Peek())
							case "qr":
								confirm("qr", selRect.Peek())
							case "spotlight":
								selectTool(annotate.KindSpotlight)
							case "shelf":
								confirm("shelf", selRect.Peek())
							case "upload":
								confirm("upload", selRect.Peek())
							case "erase":
								selectTool(annotate.KindErase)
							case "line":
								selectTool(annotate.KindLine)
							case "blur":
								selectTool(annotate.KindBlur)
							case "highlighter":
								selectTool(annotate.KindHighlighter)
							case "backdrop":
								backdropPanel.Set(!backdropPanel.Peek())
								root.Repaint()
							case "scroll":
								startScrollCapture(selRect.Peek(), false)
							case "across":
								startScrollCapture(selRect.Peek(), true)
							case "redo":
								redo()
							case "clear":
								stack.Clear()
								selectedID.Set("")
								bumpStack()
							}
						}, func(trigger ui.Element) {
							o.toolbarIcon(trigger, lucide.Ellipsis(), i18n.ToolMore, isSecondaryActive || moreMenuOpen.Peek())
						})
					})

					toolbarDivider()

					// Undo.
					o.iconAction(lucide.Undo2(), i18n.ToolUndo, false, undo).Disabled(func() bool { stackRev.Get(); return !stack.CanUndo() })

					toolbarDivider()

					// Keep the output group against the right edge of the crop.
					ui.Box().Style(s.Grow(1))
					o.iconAction(lucide.ScanText(), i18n.ActionOCR, false, func() {
						confirm("ocr", selRect.Peek())
					})
					o.iconAction(lucide.Languages(), i18n.ActionTranslate, false, func() {
						confirm("translate", selRect.Peek())
					})
					o.iconAction(lucide.Sparkles(), i18n.ActionAI, false, func() {
						confirm("ai", selRect.Peek())
					})
					toolbarDivider()
					o.iconAction(lucide.X(), i18n.ActionCancel, false, o.finishCancel)
					o.iconAction(lucide.Pin(), i18n.ActionPin, false, func() {
						confirm("pin", selRect.Peek())
					})
					o.iconAction(lucide.Download(), i18n.ActionSave, false, func() {
						confirm("save", selRect.Peek())
					})
					if uploadInline {
						o.iconAction(lucide.CloudUpload(), i18n.ActionUpload, false, func() { confirm("upload", selRect.Peek()) })
					}
					o.iconAction(lucide.Copy(), i18n.ActionCopy, false, func() {
						confirm("copy", selRect.Peek())
					})
				})

				// Contextual style sub-bar: only shown when drawing, an annotation is selected, or Backdrop panel is open.
				ui.Show(showStyleBar, func() {
					subBar := ui.Column().Style(
						s.Padding(4, 12),
						s.Gap(4),
						s.Radius(10),
						s.Background(barBg),
						s.BorderWidth(1),
						s.BorderColor(barRim),
						barShadow,
					)
					subBar.Children(func() {
						ui.Show(backdropPanel, func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
								ui.Text("模板").Style(s.FontSize(10.5), s.TextColor(tk.TextSecondary), s.NoShrink(true))
								ui.Dynamic(func() {
									curID := backdropID.Get()
									for _, bp := range append([]BackdropTemplate{{ID: "none", Name: BackdropPresets[0].Name}}, templates...) {
										bp := bp
										selected := bp.ID == curID
										border := tk.Border
										bw := float32(1)
										if selected {
											border = s.Hex("#007AFF")
											bw = 2
										}
										bg := tk.BgContainer
										if bp.ID != "none" {
											bg = s.Hex(bp.Start)
										}
										swatch := ui.ButtonBase().Style(
											s.Width(17), s.Height(17), s.Radius(8.5),
											s.Background(bg),
											s.BorderWidth(bw), s.BorderColor(border),
											s.Align(s.Center), s.Justify(s.Center),
											s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.9)),
										).OnClick(func() {
											backdropID.Set(bp.ID)
											colorStatus.Set(bp.Name)
											root.Repaint()
										})
										overlay.Tooltip(swatch, bp.Name, overlay.TooltipProps{})
										if bp.ID == "none" {
											swatch.Children(func() {
												ui.Icon(lucide.Ban()).Style(s.FontSize(10), s.TextColor(tk.TextTertiary))
											})
										}
									}
								})
								toolbarDivider()
								ui.Text("缩放").Style(s.FontSize(10.5), s.TextColor(tk.TextSecondary), s.NoShrink(true))
								ui.Dynamic(func() {
									curScale := exportScale.Get()
									for _, pct := range []int{100, 75, 50, 25} {
										pct := pct
										ui.ButtonBase().Style(
											s.Height(21), s.Padding(0, 8), s.Radius(5),
											s.Align(s.Center), s.Justify(s.Center),
											toolbarButtonStyle(tk.Dark, i18n.ToolBackdrop, pct == curScale),
										).OnClick(func() {
											exportScale.Set(pct)
											root.Repaint()
										}).Children(func() {
											ui.Text(fmt.Sprintf("%d%%", pct)).Style(s.FontSize(10.5), s.FontWeight(500), s.SingleLine(true))
										})
									}
								})
							})
						}, func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
								ui.Dynamic(func() {
									selected := colorIndex.Get()
									for i, preset := range overlayColorPresets {
										i, preset := i, preset
										border := tk.Border
										bw := float32(1)
										if i == selected {
											border = s.Hex("#007AFF")
											bw = 2
										}
										c := preset.color
										isTransparent := c.A == 0
										bg := s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
										if isTransparent {
											bg = tk.BgContainer
										}
										btn := ui.ButtonBase().Style(
											s.Width(17), s.Height(17), s.Radius(8.5),
											s.Background(bg),
											s.BorderWidth(bw), s.BorderColor(border),
											s.Align(s.Center), s.Justify(s.Center),
											s.Cursor(s.CursorPointer),
											s.Pressed(s.Scale(0.9)),
										).OnClick(func() {
											colorIndex.Set(i)
											c := preset.color
											mutateSelected(func(a *annotate.Annotation) {
												a.Style.Color = styleColorFor(a.Kind, c)
											})
										})
										if isTransparent {
											btn.Children(func() {
												ui.Icon(lucide.Ban()).Style(s.FontSize(11), s.TextColor(s.Hex("#FF3B30")))
											})
										}
									}
								})
								// Opacity cycle pill (100% / 60% / 30%) for translucent annotations.
								ui.ButtonBase().Style(
									s.Height(22), s.Padding(0, 8), s.Radius(6),
									s.Background(tk.FillQuaternary),
									s.Align(s.Center), s.Justify(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(tk.FillTertiary)),
									s.Pressed(s.Scale(0.94)),
								).OnClick(func() {
									cur := opacitySig.Peek()
									next := 60
									switch cur {
									case 60:
										next = 30
									case 30:
										next = 100
									}
									opacitySig.Set(next)
									preset := overlayColorPresets[clampInt(colorIndex.Peek(), 0, len(overlayColorPresets)-1)]
									mutateSelected(func(a *annotate.Annotation) {
										a.Style.Color = styleColorFor(a.Kind, preset.color)
									})
								}).Children(func() {
									ui.Textf("%d%%", opacitySig).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true))
								})
								toolbarDivider()
								ui.Dynamic(func() {
									cur := activeTool.Get()
									selAnnKind := annotate.Kind("")
									if id := selectedID.Get(); id != "" {
										if ann, ok := stack.Get(id); ok {
											selAnnKind = ann.Kind
										}
									}
									if cur == string(annotate.KindText) || cur == string(annotate.KindStep) || selAnnKind == annotate.KindText || selAnnKind == annotate.KindStep {
										ui.Text(func() string { return o.text(i18n.ToolLabelFont) }).Style(s.FontSize(11), s.TextColor(tk.TextSecondary))
										action.ActionIcon(lucide.Minus(), action.ActionIconProps{Size: theme.Small}).OnClick(func() {
											next := math.Max(10, fontSig.Peek()-2)
											fontSig.Set(next)
											mutateSelected(func(a *annotate.Annotation) {
												a.Style.FontSize = next * averageScale
											})
										})
										ui.Textf("%.0f", fontSig).Style(s.FontSize(11), s.TextColor(tk.Text))
										action.ActionIcon(lucide.Plus(), action.ActionIconProps{Size: theme.Small}).OnClick(func() {
											next := math.Min(64, fontSig.Peek()+2)
											fontSig.Set(next)
											mutateSelected(func(a *annotate.Annotation) {
												a.Style.FontSize = next * averageScale
											})
										})
									} else {
										ui.Text(func() string { return o.text(i18n.ToolLabelWidth) }).Style(s.FontSize(11), s.TextColor(tk.TextSecondary))
										action.ActionIcon(lucide.Minus(), action.ActionIconProps{Size: theme.Small}).OnClick(func() {
											next := math.Max(1, widthSig.Peek()-1)
											widthSig.Set(next)
											mutateSelected(func(a *annotate.Annotation) {
												a.Style.LineWidth = lineWidthFor(a.Kind, next)
											})
										})
										ui.Textf("%.0f", widthSig).Style(s.FontSize(11), s.TextColor(tk.Text))
										action.ActionIcon(lucide.Plus(), action.ActionIconProps{Size: theme.Small}).OnClick(func() {
											next := math.Min(20, widthSig.Peek()+1)
											widthSig.Set(next)
											mutateSelected(func(a *annotate.Annotation) {
												a.Style.LineWidth = lineWidthFor(a.Kind, next)
											})
										})
									}
								})
								ui.DynamicOn(selectedID.Get, func(id string) {
									ann, ok := stack.Get(id)
									if !ok || !ann.Rotatable() {
										return
									}
									toolbarDivider()
									o.smallIconAction(lucide.RotateCcw(), i18n.ToolRotateLeft, func() {
										mutateSelected(func(a *annotate.Annotation) {
											a.Rotation = math.Mod(a.Rotation-15, 360)
										})
									})
									o.smallIconAction(lucide.RotateCw(), i18n.ToolRotateRight, func() {
										mutateSelected(func(a *annotate.Annotation) {
											a.Rotation = math.Mod(a.Rotation+15, 360)
										})
									})
								})
							})
						})
					})
				})
			})
		})
		ui.Show(textEditing, func() {
			pos := pendingTextPos
			sel := selRect.Peek()
			lx := sel.X + float32(pos.X/scaleX)
			ly := sel.Y + float32(pos.Y/scaleY)
			availW := maxF(140, sel.X+sel.W-lx-4)
			if availW > 480 {
				availW = 480
			}
			// Subtle translucent backing prevents subpixel caret/glyph aliasing over raw pixels.
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(lx-4), s.Top(ly-3), s.MinWidth(32), s.Width(availW),
				s.Background(s.RGBA(18, 18, 22, 0.22)),
				s.BorderWidth(1), s.BorderColor(s.RGBA(10, 132, 255, 0.5)),
				s.Radius(4),
				s.Padding(4),
				s.Cursor(s.CursorText),
			).Children(func() {
				ui.Dynamic(func() {
					fs := float32(math.Round(fontSig.Get()))
					if fs < 12 {
						fs = 12
					}
					if fs > 64 {
						fs = 64
					}
					preset := overlayColorPresets[clampInt(colorIndex.Get(), 0, len(overlayColorPresets)-1)]
					txtColor := s.RGBA(preset.color.R, preset.color.G, preset.color.B, float32(opacitySig.Get())/100)
					if preset.color.A == 0 {
						txtColor = s.RGBA(255, 59, 48, 1)
					}
					if ann, ok := stack.Get(editingID); ok {
						fs = float32(ann.FontSize() / averageScale)
						col := ann.Style.Color
						txtColor = s.RGBA(col.R, col.G, col.B, float32(col.A)/255)
					}
					ui.TextInput(textDraft).OnSubmit(commitText).OnTextKey(func(ev ui.TextKey) bool {
						if ev.Key == ui.KeyEscape {
							editingID = ""
							textEditing.Set(false)
							textDraft.Set("")
							root.Repaint()
							return true
						}
						return false
					}).AutoFocus().OnFocus(func(focused bool) {
						if !focused {
							commitText()
						}
					}).Style(
						s.Width(s.Fill),
						s.FontSize(fs),
						s.LineHeight(1.25),
						s.TextColor(txtColor),
						s.Background(s.Transparent),
						s.BorderWidth(0),
						s.Padding(0),
					)
				})
			})
		})
	})
	ui.Effect(func() {
		selRect.Get()
		activeTool.Get()
		moreMenuOpen.Get()
		textEditing.Get()
		toolbarBounds.Get()
		updateCursor()
		root.Repaint()
	})
	if cursorKnown {
		updateHover(float32(initial.X), float32(initial.Y))
	}
	o.setRepaint(func() { root.Repaint() })
}

type moreMenuGroup struct {
	title string
	width float32
	items []overlay.MenuItem
}

// Show every tool and action at once across three grouped columns without
// forcing scrolling on normal displays. Only fall back to a bounded scroll
// container when the display itself is shorter than the full menu.
func captureTools(open *ui.Signal[bool], groups []moreMenuGroup, maxHeight float32, onChoose func(string), trigger func(ui.Element)) {
	tk := theme.TokensOf()
	m := ui.MenuBase(open)
	trigger(m.Trigger)
	const rowH, headerH, divH = float32(28), float32(22), float32(9)
	var naturalH float32
	for _, g := range groups {
		h := headerH
		for _, it := range g.items {
			if it.Divider {
				h += divH
			} else {
				h += rowH
			}
		}
		if h > naturalH {
			naturalH = h
		}
	}
	renderGrid := func() {
		ui.Row().Style(s.Align(s.Stretch), s.Gap(8)).Children(func() {
			for idx, g := range groups {
				if idx > 0 {
					ui.Box().Style(s.Width(1), s.Background(tk.Split), s.Margin(4))
				}
				ui.Column().Style(s.Width(g.width)).Children(func() {
					ui.Text(g.title).Style(
						s.Height(headerH), s.Padding(4, 8),
						s.FontSize(11), s.FontWeight(600), s.TextColor(tk.TextTertiary),
						s.SingleLine(true),
					)
					for _, it := range g.items {
						if it.Divider {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.Margin(4, 8))
							continue
						}
						it := it
						fg := tk.Text
						if it.Danger {
							fg = tk.Error
						}
						if it.Disabled {
							fg = tk.TextDisabled
						}
						m.Item().Key(it.Key).Disabled(it.Disabled).Style(
							s.Width(s.Fill), s.Height(rowH), s.Padding(4, 8), s.Radius(6),
							s.Focused(s.Background(tk.FillTertiary)), s.Hover(s.Background(tk.FillTertiary)),
						).OnClick(func() { onChoose(it.Key) }).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Icon(it.Icon).Style(s.FontSize(13.5), s.TextColor(fg), s.NoShrink(true))
								ui.Text(it.Label).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
							})
						})
					}
				})
			}
		})
	}
	m.Popup(func(panel ui.Element) {
		tk.Elevate(panel, theme.BoxShadowSecondary)
		panel.Style(
			s.Padding(8), s.Radius(11),
			s.Background(tk.BgElevated),
			s.BorderWidth(1), s.BorderColor(tk.Split),
		).Children(func() {
			if maxHeight > 120 && naturalH+16 > maxHeight {
				layout.Configure(ui.ScrollView().Style(s.Height(maxHeight-16)), tk).Children(renderGrid)
			} else {
				renderGrid()
			}
		})
	}, ui.Placement{Offset: 6})
}

func (o *Overlay) finishCancel() {
	o.Close()
	if o.callbacks.OnCancel != nil {
		o.callbacks.OnCancel()
	}
}

func toolbarBoundsFor(sel ui.Rect, logicalW, logicalH, toolbarW, toolbarH float32) ui.Rect {
	left := sel.X + sel.W - toolbarW
	top := sel.Y + sel.H + 8
	if top+toolbarH+4 > logicalH {
		top = sel.Y - toolbarH - 8
	}
	if top < 4 {
		top = maxF(4, logicalH-toolbarH-8)
	}
	if left+toolbarW+4 > logicalW {
		left = logicalW - toolbarW - 4
	}
	if left < 4 {
		left = 4
	}
	return ui.Rect{X: float32(math.Round(float64(left))), Y: float32(math.Round(float64(top))), W: toolbarW, H: toolbarH}
}

func pointInRect(r ui.Rect, x, y float32) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func rotateLogicalPoint(x, y, cx, cy, degrees float64) (float32, float32) {
	if degrees == 0 {
		return float32(x), float32(y)
	}
	rad := degrees * math.Pi / 180
	sin, cos := math.Sin(rad), math.Cos(rad)
	dx, dy := x-cx, y-cy
	return float32(cx + dx*cos - dy*sin), float32(cy + dx*sin + dy*cos)
}

func drawSpotlights(p *ui.Painter, sel ui.Rect, scaleX, scaleY float64, items []annotate.Annotation) {
	for _, r := range annotate.SpotlightShade(image.Rect(0, 0, int(math.Round(float64(sel.W)*scaleX)), int(math.Round(float64(sel.H)*scaleY))), items) {
		p.Fill(ui.Rect{X: sel.X + float32(float64(r.Min.X)/scaleX), Y: sel.Y + float32(float64(r.Min.Y)/scaleY), W: float32(float64(r.Dx()) / scaleX), H: float32(float64(r.Dy()) / scaleY)}, s.RGBA(0, 0, 0, 145.0/255), 0)
	}
}

func drawAnnotationPreview(p *ui.Painter, ann annotate.Annotation, sel ui.Rect, scaleX, scaleY float64) {
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	toLogical := func(pt annotate.Point) (float32, float32) {
		return sel.X + float32(pt.X/scaleX), sel.Y + float32(pt.Y/scaleY)
	}
	c := ann.Style.Color
	if c.A == 0 {
		c.A = 255
	}
	col := s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	lineWidth := ann.Style.LineWidth
	if lineWidth <= 0 {
		lineWidth = 2
	}
	width := float32(lineWidth / ((scaleX + scaleY) / 2))
	if width < 1 {
		width = 1
	}
	switch ann.Kind {
	case annotate.KindRect:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		left, right := minFloat(x1, x2), maxF(x1, x2)
		top, bottom := minFloat(y1, y2), maxF(y1, y2)
		cx, cy := (float64(left)+float64(right))/2, (float64(top)+float64(bottom))/2
		corners := [][2]float32{{left, top}, {right, top}, {right, bottom}, {left, bottom}}
		if ann.Rotation != 0 {
			for i := range corners {
				corners[i][0], corners[i][1] = rotateLogicalPoint(float64(corners[i][0]), float64(corners[i][1]), cx, cy, ann.Rotation)
			}
		}
		for i := 0; i < len(corners); i++ {
			p.StrokePolyline([][2]float32{corners[i], corners[(i+1)%len(corners)]}, width, col)
		}
	case annotate.KindEllipse:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		cx := (float64(x1) + float64(x2)) / 2
		cy := (float64(y1) + float64(y2)) / 2
		rx := math.Abs(float64(x2-x1)) / 2
		ry := math.Abs(float64(y2-y1)) / 2
		if rx <= 0 || ry <= 0 {
			return
		}
		pts := make([][2]float32, 0, 97)
		for i := 0; i <= 96; i++ {
			a := 2 * math.Pi * float64(i) / 96
			px := cx + rx*math.Cos(a)
			py := cy + ry*math.Sin(a)
			if ann.Rotation != 0 {
				px, py = func() (float64, float64) {
					x, y := rotateLogicalPoint(px, py, cx, cy, ann.Rotation)
					return float64(x), float64(y)
				}()
			}
			pts = append(pts, [2]float32{float32(px), float32(py)})
		}
		p.StrokePolyline(pts, width, col)
	case annotate.KindLine:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		p.StrokePolyline([][2]float32{{x1, y1}, {x2, y2}}, width, col)
	case annotate.KindArrow:
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		p.StrokePolyline([][2]float32{{x1, y1}, {x2, y2}}, width, col)
		dx, dy := float64(x2-x1), float64(y2-y1)
		length := math.Hypot(dx, dy)
		if length < 0.5 {
			return
		}
		head := math.Max(12, float64(width)*4)
		angle := math.Atan2(dy, dx)
		const spread = math.Pi / 6
		for _, dir := range []float64{angle + math.Pi - spread, angle + math.Pi + spread} {
			tx := x2 + float32(math.Cos(dir)*head)
			ty := y2 + float32(math.Sin(dir)*head)
			p.StrokePolyline([][2]float32{{x2, y2}, {tx, ty}}, width, col)
		}
	case annotate.KindBrush, annotate.KindHighlighter:
		pts := make([][2]float32, 0, len(ann.Points))
		for _, pt := range ann.Points {
			x, y := toLogical(pt)
			pts = append(pts, [2]float32{x, y})
		}
		if len(pts) == 1 {
			r := width / 2
			p.Fill(ui.Rect{X: pts[0][0] - r, Y: pts[0][1] - r, W: width, H: width}, col, r)
		} else if len(pts) > 1 {
			p.StrokePolyline(pts, width, col)
		}
	case annotate.KindText:
		x, y := toLogical(ann.Start)
		size := float32(ann.FontSize() / scaleY)
		if size < 1 {
			size = 1
		}
		layout := p.ShapeText(ann.Text, s.FontSize(size), 0)
		p.Text(layout, x, y, col)
	case annotate.KindStep:
		x, y := toLogical(ann.Start)
		radius := float32(ann.StepRadius() / ((scaleX + scaleY) / 2))
		if radius < 4 {
			radius = 4
		}
		p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}, col, radius)
		p.Border(ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}, s.RGBA(255, 255, 255, 0.9), 1.5, radius)
		number := ann.StepNumber
		if number <= 0 {
			number = 1
		}
		size := radius * 1.1
		layout := p.ShapeText(strconv.Itoa(number), s.FontSize(size), 0)
		textColor := s.RGBA(255, 255, 255, 1)
		if c.R > 200 && c.G > 200 && c.B > 200 {
			textColor = s.RGBA(0, 0, 0, 1)
		}
		p.Text(layout, x-layout.Width/2, y-layout.Height/2, textColor)
	case annotate.KindMosaic, annotate.KindBlur:
		// Committed filters are drawn from the cached local preview bitmap.
		// Draft filters show an outline while dragging.
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		r := ui.Rect{X: minFloat(x1, x2), Y: minFloat(y1, y2), W: float32(math.Abs(float64(x2 - x1))), H: float32(math.Abs(float64(y2 - y1)))}
		if r.W > 0 && r.H > 0 {
			p.Border(r, col, width, 0)
		}
	case annotate.KindErase:
		// Show a clear translucent blue preview region while dragging Smart Erase.
		x1, y1 := toLogical(ann.Start)
		x2, y2 := toLogical(ann.End)
		r := ui.Rect{X: minFloat(x1, x2), Y: minFloat(y1, y2), W: float32(math.Abs(float64(x2 - x1))), H: float32(math.Abs(float64(y2 - y1)))}
		if r.W > 0 && r.H > 0 {
			p.Fill(r, s.RGBA(10, 132, 255, 0.18), 2)
			p.Border(r, s.RGBA(10, 132, 255, 0.95), 1.5, 2)
		}
	}
}

func annotationHasArea(a annotate.Annotation) bool {
	switch a.Kind {
	case annotate.KindBrush:
		return len(a.Points) > 0
	case annotate.KindText:
		return a.Text != ""
	default:
		b := a.Bounds()
		return b.W >= 1 && b.H >= 1
	}
}

func minFloat(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
