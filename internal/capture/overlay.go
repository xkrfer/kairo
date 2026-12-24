package capture

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/layout"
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
	ModeLivePin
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
	LivePinMode    LivePinSubMode // initial tab for ModeLivePin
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
	// Windows is the visible-window snapshot at capture time (Live Pin
	// region attribution). It is not rendered into the selection image.
	Windows []bridge.WindowInfo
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
	OnLivePin       func(Selection, bool)
	OnLivePinWindow func(bridge.WindowInfo)
	OnLivePinDisplay func(uint32, LogicalRect)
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

const (
	overlayToolbarMainH = 38
	overlayToolbarSubH  = 36
	overlayToolbarGap   = 6
	overlayToolbarMaxW  = 524
	toolbarButtonSize   = 28
	toolbarButtonGap    = 2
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

func (o *Overlay) textNow(key i18n.Key) string {
	if o.bundle != nil {
		return o.bundle.TNow(key)
	}
	return i18n.Translate(i18n.LocaleEN, key)
}

func (o *Overlay) iconAction(svg *ui.SVG, key i18n.Key, active bool, onClick func()) ui.Element {
	return o.toolbarIcon(ui.ButtonBase(), svg, key, active).OnClick(onClick)
}

func (o *Overlay) annotationIconAction(svg *ui.SVG, key i18n.Key, active bool, hasGroup bool, onClick func()) ui.Element {
	title := o.textNow(key)
	pt := pixpinPalette(theme.TokensOf().Dark)
	btn := ui.ButtonBase().Label(title).Style(
		s.Width(toolbarButtonSize), s.Height(toolbarButtonSize), s.Shrink(1), s.MinWidth(0), s.Radius(7),
		s.Align(s.Center), s.Justify(s.Center),
		pixpinToolbarButtonStyle(theme.TokensOf().Dark, key, active, true),
	).OnClick(onClick)
	btn.Children(func() {
		ui.Icon(svg).Style(s.FontSize(16))
		if hasGroup {
			dotCol := pt.TextSecondary.Alpha(0.45)
			if active {
				dotCol = pt.ActiveCoralFg.Alpha(0.75)
			}
			ui.Box().Style(
				s.Position(s.Absolute), s.Right(3), s.Bottom(3),
				s.Width(3), s.Height(3), s.Radius(1.5),
				s.Background(dotCol),
			)
		}
	})
	overlay.Tooltip(btn, title, overlay.TooltipProps{})
	return btn
}

// Tint the surface, not the glyph. Keep icons at their native size on press.
func toolbarButtonStyle(dark bool, key i18n.Key, active bool) s.Attr {
	return pixpinToolbarButtonStyle(dark, key, active, false)
}

func (o *Overlay) toolbarIcon(btn ui.Element, svg *ui.SVG, key i18n.Key, active bool) ui.Element {
	title := o.textNow(key)
	// Share a width deficit across all actions rather than clipping Copy.
	btn.Label(title).Style(s.Width(toolbarButtonSize), s.Height(toolbarButtonSize), s.Shrink(1), s.MinWidth(0), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
		toolbarButtonStyle(theme.TokensOf().Dark, key, active))
	btn.Children(func() { ui.Icon(svg).Style(s.FontSize(16)) })
	overlay.Tooltip(btn, title, overlay.TooltipProps{})
	return btn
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
	sub := newPixPinSubBarState(o.bundle == nil || o.bundle.Locale() == i18n.LocaleZhCN)
	picker := sub.picker
	colorHistory := o.history
	if colorHistory == nil {
		colorHistory = &History{}
	}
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
	var polylineActive bool
	var draft annotate.Annotation
	var pendingTextPos annotate.Point
	var editingID string
	previewDirty := true
	var previewBitmap *ui.Bitmap
	canvasRev := ^uint64(0)
	filterGenSeen := o.filterGeneration()

	scaleX := o.mapper.ScaleX()
	scaleY := o.mapper.ScaleY()
	averageScale := (scaleX + scaleY) / 2
	if averageScale <= 0 {
		averageScale = 1
	}
	physicalPoint := func(sel ui.Rect, x, y float32) annotate.Point {
		return annotate.Point{
			X: (float64(x) - float64(sel.X)) * scaleX,
			Y: (float64(y) - float64(sel.Y)) * scaleY,
		}
	}

	selectedID := ui.NewSignal("")
	setSelected := func(id string) {
		selectedID.Set(id)
		if id == "" {
			return
		}
		if ann, ok := stack.Get(id); ok {
			sub.syncSelected(ann, averageScale)
		}
	}
	subBarKind := ui.NewMemo(func() annotate.Kind {
		if cur := annotate.Kind(activeTool.Get()); cur != "" {
			return cur
		}
		if id := selectedID.Get(); id != "" {
			if ann, ok := stack.Get(id); ok {
				return ann.Kind
			}
		}
		return ""
	})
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
		return activeTool.Get() != "" || selectedID.Get() != "" || backdropPanel.Get()
	})
	// Keep the existing breakpoint for moving Upload into More Tools.
	uploadInline := o.callbacks.OnUpload != nil && logicalW >= 646
	toolbarBounds := ui.NewMemo(func() ui.Rect {
		if scrolling.Get() || draggingSelSig.Get() || !hasSel.Get() {
			return ui.Rect{}
		}
		if o.mode == ModeLivePin {
			return ui.Rect{}
		}
		if o.mode != ModeAnnotate {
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
		w := minFloat(maxWidth, maxF(240, logicalW-8))
		return toolbarBoundsFor(selRect.Get(), logicalW, logicalH, w, h)
	})
	livePinSub := ui.NewSignal(o.opts.LivePinMode)
	livePinSelectionFor := func(sel ui.Rect) Selection {
		frame, _ := o.currentFrame()
		scale := frame.ScaleFactor
		if scale <= 0 {
			scale = 1
		}
		return Selection{
			Rect: PixelRect{
				X:      int(math.Round(float64(sel.X) * scale)),
				Y:      int(math.Round(float64(sel.Y) * scale)),
				Width:  int(math.Round(float64(sel.W) * scale)),
				Height: int(math.Round(float64(sel.H) * scale)),
			},
			ScaleFactor:   scale,
			DisplayID:     frame.DisplayID,
			DisplayBounds: o.mapper.Bounds,
			Windows:       o.opts.Windows,
		}
	}
	livePinBarBounds := ui.NewMemo(func() ui.Rect {
		if o.mode != ModeLivePin || scrolling.Get() || draggingSelSig.Get() || !hasSel.Get() {
			return ui.Rect{}
		}
		if livePinSub.Get() != LivePinSubRegion {
			return ui.Rect{}
		}
		sel := selRect.Get()
		opts := LivePinAdaptiveOptions(livePinSelectionFor(sel))
		estW := float32(280)
		if len(opts) > 0 {
			estW = float32(len(opts)*148 + 56)
		}
		w := minFloat(estW, maxF(240, logicalW-16))
		return toolbarBoundsFor(sel, logicalW, logicalH, w, float32(overlayToolbarMainH+4))
	})
	overToolbar := func(x, y float32) bool {
		if b := toolbarBounds.Get(); b.W > 0 && pointInRect(b, x, y) {
			return true
		}
		if b := livePinBarBounds.Get(); b.W > 0 && pointInRect(b, x, y) {
			return true
		}
		return false
	}
	selectionAt := func(x, y float32) selectionHit {
		if (o.mode != ModeAnnotate && o.mode != ModeLivePin) || activeTool.Peek() != "" || textEditing.Peek() || moreMenuOpen.Peek() || overToolbar(x, y) {
			return 0
		}
		return hitSelection(selRect.Peek(), x, y)
	}
	updateCursor := func() {
		var shape s.CursorShape
		x, y := float32(cursorLocal.X), float32(cursorLocal.Y)
		switch {
		case !cursorKnown || picker.open.Peek():
			shape = s.CursorDefault
		case draggingSel:
			shape = dragHit.cursor()
		case overToolbar(x, y) || moreMenuOpen.Peek():
			shape = s.CursorDefault
		case activeTool.Peek() == string(annotate.KindText) && pointInRect(selRect.Peek(), x, y):
			if _, ok := annotate.HitTest(stack.Items(), physicalPoint(selRect.Peek(), x, y), 6*averageScale); ok {
				shape = s.CursorMove
			} else {
				shape = s.CursorText
			}
		case activeTool.Peek() == string(annotate.KindAutoMosaic) && pointInRect(selRect.Peek(), x, y):
			if hit, ok := annotate.HitTest(stack.Items(), physicalPoint(selRect.Peek(), x, y), 6*averageScale); ok && hit.Kind == annotate.KindMosaic && hit.AutoCategory != "" {
				shape = s.CursorPointer
			} else {
				shape = s.CursorDefault
			}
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

	syncAutoPrivacySummary := func() {
		stats, masked, total := summarizeAutoCategories(stack.Items())
		sub.setAutoSummary(stats)
		if total > 0 {
			if masked == total {
				sub.autoStatus.Set(fmt.Sprintf(sub.tr("已打码 %d 处", "Masked %d"), total))
			} else {
				sub.autoStatus.Set(fmt.Sprintf(sub.tr("已打码 %d/%d", "Masked %d/%d"), masked, total))
			}
		}
	}
	bumpStack := func() {
		colorStatus.Set("")
		stackRev.Set(stackRev.Peek() + 1)
		previewDirty = true
		syncAutoPrivacySummary()
		root.Repaint()
	}
	resetStack := func() {
		copied = annotate.Annotation{}
		colorStatus.Set("")
		stack = annotate.NewCommandStack()
		o.setStack(stack)
		sub.setAutoSummary(nil)
		sub.autoStatus.Set("")
	}

	currentStyle := func(kind annotate.Kind) annotate.Style {
		return sub.currentStyle(kind, averageScale)
	}
	commitPolyline := func() {
		if !polylineActive {
			return
		}
		polylineActive = false
		drawing = false
		if len(draft.Points) >= 2 {
			newID := stack.Add(draft)
			selectedID.Set(newID)
			bumpStack()
		}
		draft = annotate.Annotation{}
		root.Repaint()
	}
	applyWatermarkLayer := func() {
		sel := selRect.Peek()
		if sel.W <= 0 || sel.H <= 0 {
			return
		}
		txt := sub.watermarkText.Peek()
		if txt == "" {
			return
		}
		// Update existing watermark annotation if present, otherwise add a new one.
		for _, it := range stack.Items() {
			if it.Kind == annotate.KindWatermark {
				it.Text = txt
				it.WatermarkLayout = sub.watermarkLayout.Peek()
				it.WatermarkOpacity = sub.watermarkOpacity.Peek()
				it.Style = currentStyle(annotate.KindWatermark)
				stack.Update(it.ID, it)
				selectedID.Set(it.ID)
				bumpStack()
				return
			}
		}
		ann := annotate.Annotation{
			Kind:  annotate.KindWatermark,
			Start: annotate.Point{X: 0, Y: 0},
			End:   annotate.Point{X: float64(sel.W) * scaleX, Y: float64(sel.H) * scaleY},
			Style: currentStyle(annotate.KindWatermark),
		}
		sub.applyToolProps(&ann, averageScale)
		newID := stack.Add(ann)
		selectedID.Set(newID)
		bumpStack()
	}
	var autoScanGen uint64
	toggleAutoCategory := func(group string) {
		items := stack.Items()
		anyMasked := false
		for _, a := range items {
			if a.Kind != annotate.KindMosaic || a.AutoCategory == "" {
				continue
			}
			g, _, _ := autoCategoryGroup(a.AutoCategory)
			if g == group && !a.AutoUnmasked {
				anyMasked = true
				break
			}
		}
		targetUnmasked := anyMasked
		var updates []annotate.Annotation
		for _, a := range items {
			if a.Kind != annotate.KindMosaic || a.AutoCategory == "" {
				continue
			}
			g, _, _ := autoCategoryGroup(a.AutoCategory)
			if g == group && a.AutoUnmasked != targetUnmasked {
				a.AutoUnmasked = targetUnmasked
				updates = append(updates, a)
			}
		}
		if len(updates) > 0 && stack.UpdateBatch(updates) {
			bumpStack()
		}
	}
	changeAutoStyle := func(style annotate.MosaicStyle) {
		items := stack.Items()
		var updates []annotate.Annotation
		for _, a := range items {
			if a.Kind != annotate.KindMosaic || a.AutoCategory == "" || a.AutoCategory == "avatar" || a.AutoCategory == "face" {
				continue
			}
			if a.MosaicStyle != style {
				a.MosaicStyle = style
				updates = append(updates, a)
			}
		}
		if len(updates) > 0 && stack.UpdateBatch(updates) {
			bumpStack()
		}
	}
	runAutoMosaicScan := func() {
		if sub.autoScanning.Peek() {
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
		crop, _, err := CropSelection(frame.Image, o.mapper, Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
		if err != nil || crop == nil {
			return
		}
		opts := sub.autoMosaicOptions(averageScale)
		existingItems := stack.Items()
		autoScanGen++
		gen := autoScanGen
		sub.autoScanning.Set(true)
		sub.autoStatus.Set("")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			scan, scanErr := bridge.ScanPrivacy(ctx, crop)
			var masks []annotate.Annotation
			if scanErr == nil {
				masks = annotate.DetectPrivacyRegions(scan, crop, opts)
				// Filter out regions already covered by existing masks on re-scan.
				if len(existingItems) > 0 && len(masks) > 0 {
					masks = filterNewAutoMasks(masks, existingItems)
				}
			}
			mygo.RunOnMain(func() {
				o.mu.Lock()
				closed := o.closed
				o.mu.Unlock()
				if closed || gen != autoScanGen {
					return
				}
				sub.autoScanning.Set(false)
				if scanErr != nil {
					sub.autoStatus.Set(sub.tr("扫描失败", "Scan failed"))
					return
				}
				if len(masks) > 0 {
					stack.AddBatch(masks)
					bumpStack()
				} else {
					syncAutoPrivacySummary()
					if _, _, total := summarizeAutoCategories(stack.Items()); total == 0 {
						sub.autoStatus.Set(sub.tr("未检测到敏感信息", "No sensitive items found"))
					}
				}
			})
			// Pass 2: Asynchronous on-device macOS 26 FoundationModels semantic enhancement.
			if scanErr != nil || !scan.SemanticAvailable || !opts.Person || len(scan.Lines) == 0 {
				return
			}
			semInput := make([]bridge.PrivacySemanticLineInput, 0, len(scan.Lines))
			for idx, l := range scan.Lines {
				semInput = append(semInput, bridge.PrivacySemanticLineInput{LineIdx: idx, Text: l.Text})
			}
			semCtx, semCancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer semCancel()
			semRes, semErr := bridge.ScanPrivacySemantic(semCtx, semInput)
			if semErr != nil || !semRes.Available || len(semRes.SpanHits) == 0 {
				return
			}
			mygo.RunOnMain(func() {
				o.mu.Lock()
				closed := o.closed
				o.mu.Unlock()
				if closed || gen != autoScanGen {
					return
				}
				extra := annotate.BuildSemanticPrivacyAnnotations(scan.Lines, semRes.SpanHits, stack.Items(), crop, opts)
				if len(extra) > 0 {
					stack.AddBatch(extra)
					bumpStack()
				}
			})
		}()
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
	canAdjustSelectionByKeyboard := func() bool {
		if textEditing.Peek() || draggingSel || scrolling.Peek() {
			return false
		}
		if o.mode == ModeAnnotate {
			return true
		}
		return o.mode == ModeLivePin && livePinSub.Peek() == LivePinSubRegion
	}
	applyPixelSelection := func(adjust func(px PixelRect, frameW, frameH int) PixelRect) {
		shiftTap = false
		if !canAdjustSelectionByKeyboard() {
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
		next := adjust(px, frame.Width(), frame.Height())
		lr := o.mapper.PixelRectToLogical(next)
		if lr.Width <= 0 || lr.Height <= 0 {
			return
		}
		selRect.Set(ui.Rect{X: float32(lr.X), Y: float32(lr.Y), W: float32(lr.Width), H: float32(lr.Height)})
		previewDirty = true
		root.Repaint()
	}
	nudgeSelection := func(dx, dy int) {
		applyPixelSelection(func(px PixelRect, frameW, frameH int) PixelRect {
			return NudgePixelRect(px, dx, dy, frameW, frameH)
		})
	}
	resizeSelection := func(dw, dh int) {
		applyPixelSelection(func(px PixelRect, frameW, frameH int) PixelRect {
			return ResizePixelRect(px, dw, dh, frameW, frameH)
		})
	}
	drawMagnifier := func(p *ui.Painter, label ui.Rect) {
		x, y := float32(cursorLocal.X), float32(cursorLocal.Y)
		sampling := picker.sampling.Peek()
		busy := !draggingSel && (activeTool.Peek() != "" || draggingAnnotation || resizingAnnotation)
		if !cursorKnown || (!sampling && (busy || picker.open.Peek() || textEditing.Peek() || moreMenuOpen.Peek() || overToolbar(x, y))) {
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
		const cell, cols, rows = 8, 19, 13
		const boxW, gridH = cols * cell, rows * cell
		footerH := float32(46)
		if o.opts.ShowHints {
			footerH = 66
		}
		box, ok := loupeBounds(x, y, boxW, gridH+footerH, logicalW, logicalH, toolbarBounds.Get(), label)
		if !ok {
			return
		}
		gx, gy := box.X, box.Y

		p.Clip(box, 10, func() {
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
			crossColor := s.RGBA(43, 124, 255, 0.42)
			center := ui.Rect{X: gx + (cols/2)*cell, Y: gy + (rows/2)*cell, W: cell, H: cell}
			p.Fill(ui.Rect{X: center.X, Y: gy, W: cell, H: gridH}, crossColor, 0)
			p.Fill(ui.Rect{X: gx, Y: center.Y, W: boxW, H: cell}, crossColor, 0)
			p.Fill(center, s.RGB(current.R, current.G, current.B), 0)
			p.Border(ui.Rect{X: center.X - 1, Y: center.Y - 1, W: cell + 2, H: cell + 2}, s.RGB(18, 18, 18), 1, 0)
			p.Border(center, s.RGB(255, 255, 255), 1, 0)

			// Sleek dark frosted info footer.
			fy := gy + gridH
			p.Fill(ui.Rect{X: gx, Y: fy, W: boxW, H: footerH}, s.RGBA(20, 23, 30, 0.92), 0)

			coordText := fmt.Sprintf("(%d, %d)", px, py)
			coordLayout := p.ShapeText(coordText, s.FontSize(11), 0)
			p.Text(coordLayout, gx+(boxW-coordLayout.Width)/2, fy+5, s.RGBA(203, 213, 225, 0.96))

			colorText := colorFormat.Format(current)
			colorLayout := p.ShapeText(colorText, s.FontSize(11.5), 0)
			rowW := 12 + 6 + colorLayout.Width
			rowX := gx + (boxW-rowW)/2
			swatchY := fy + 23
			swatch := ui.Rect{X: rowX, Y: swatchY, W: 12, H: 12}
			p.Fill(swatch, s.RGB(current.R, current.G, current.B), 2)
			p.Border(swatch, s.RGB(255, 255, 255), 1, 2)
			p.Text(colorLayout, rowX+18, fy+21, s.RGB(255, 255, 255))

			if o.opts.ShowHints {
				text := o.textNow(i18n.ToolCopyColorHint)
				if sampling {
					text = sub.tr("点击吸色 · Esc 取消", "Click to pick · Esc to cancel")
				}
				hint := p.ShapeText(text, s.FontSize(10), 0)
				p.Text(hint, gx+(boxW-hint.Width)/2, fy+44, s.RGBA(148, 163, 184, 0.95))
			}
		})
		p.Border(box, s.RGBA(255, 255, 255, 0.35), 1, 10)
	}
	type overlayHandle struct {
		kind annotate.ResizeHandle
		x, y float32
	}
	selectionHandles := func(ann annotate.Annotation, sel ui.Rect) []overlayHandle {
		if ann.Kind == annotate.KindLine {
			return []overlayHandle{
				{annotate.HandleStart, sel.X + float32(ann.Start.X/scaleX), sel.Y + float32(ann.Start.Y/scaleY)},
				{annotate.HandleEnd, sel.X + float32(ann.End.X/scaleX), sel.Y + float32(ann.End.Y/scaleY)},
			}
		}
		if ann.Kind == annotate.KindArrow {
			mid := annotate.Point{X: (ann.Start.X + ann.End.X) / 2, Y: (ann.Start.Y + ann.End.Y) / 2}
			if ann.CurvePoint != nil {
				mid = *ann.CurvePoint
			}
			return []overlayHandle{
				{annotate.HandleStart, sel.X + float32(ann.Start.X/scaleX), sel.Y + float32(ann.Start.Y/scaleY)},
				{annotate.HandleCurve, sel.X + float32(mid.X/scaleX), sel.Y + float32(mid.Y/scaleY)},
				{annotate.HandleEnd, sel.X + float32(ann.End.X/scaleX), sel.Y + float32(ann.End.Y/scaleY)},
			}
		}
		if ann.Kind == annotate.KindMagnifier {
			src, loupe := annotate.MagnifierGeometry(ann)
			lx, ly := sel.X+float32(src.X/scaleX), sel.Y+float32(src.Y/scaleY)
			lw, lh := float32(src.W/scaleX), float32(src.H/scaleY)
			lcx := sel.X + float32((loupe.X+loupe.W/2)/scaleX)
			lcy := sel.Y + float32((loupe.Y+loupe.H/2)/scaleY)
			return []overlayHandle{
				{annotate.HandleLoupe, lcx, lcy},
				{annotate.HandleTL, lx, ly},
				{annotate.HandleTR, lx + lw, ly},
				{annotate.HandleBL, lx, ly + lh},
				{annotate.HandleBR, lx + lw, ly + lh},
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
		if ann.Kind == annotate.KindText {
			lx -= 4
			ly -= 3
			lw += 8
			lh += 6
		}
		handles := []overlayHandle{
			{annotate.HandleTL, lx, ly},
			{annotate.HandleTR, lx + lw, ly},
			{annotate.HandleBL, lx, ly + lh},
			{annotate.HandleBR, lx + lw, ly + lh},
		}
		if ann.Kind == annotate.KindStep && ann.StepStyle == annotate.StepArrow {
			handles = append(handles, overlayHandle{annotate.HandleEnd, sel.X + float32(ann.End.X/scaleX), sel.Y + float32(ann.End.Y/scaleY)})
		}
		return handles
	}
	hitSelectionHandle := func(ann annotate.Annotation, sel ui.Rect, x, y float32) annotate.ResizeHandle {
		const hitRadius = 6.5
		for _, h := range selectionHandles(ann, sel) {
			r := hitRadius
			if h.kind == annotate.HandleLoupe {
				r = 22.0
			}
			if math.Hypot(float64(x-h.x), float64(y-h.y)) <= r {
				return h.kind
			}
		}
		return annotate.HandleNone
	}
	drawSelectionOverlay := func(p *ui.Painter, ann annotate.Annotation, sel ui.Rect) {
		if ann.Kind != annotate.KindLine && ann.Kind != annotate.KindArrow && ann.Kind != annotate.KindMagnifier {
			b := ann.Bounds()
			lx := sel.X + float32(b.X/scaleX)
			ly := sel.Y + float32(b.Y/scaleY)
			lw := float32(b.W / scaleX)
			lh := float32(b.H / scaleY)
			if lw <= 0 || lh <= 0 {
				return
			}
			if ann.Kind == annotate.KindText {
				lx -= 4
				ly -= 3
				lw += 8
				lh += 6
			}
			r := ui.Rect{X: lx, Y: ly, W: lw, H: lh}
			p.Border(r, s.Hex("#2B7CFF"), 1.25, 2)
		}
		for _, h := range selectionHandles(ann, sel) {
			handle := float32(7)
			fill := s.RGB(255, 255, 255)
			border := s.Hex("#2B7CFF")
			if ann.Kind == annotate.KindArrow && (h.kind == annotate.HandleStart || h.kind == annotate.HandleEnd) {
				handle = 6.5
			}
			if h.kind == annotate.HandleCurve || h.kind == annotate.HandleLoupe {
				handle = 8
				fill = s.Hex("#2B7CFF")
				border = s.RGB(255, 255, 255)
			}
			hr := ui.Rect{X: h.x - handle/2, Y: h.y - handle/2, W: handle, H: handle}
			p.Fill(hr, fill, handle/2)
			p.Border(hr, border, 1.5, handle/2)
		}
	}

	ui.Shortcut(0, ui.KeyEscape, func() {
		if polylineActive {
			commitPolyline()
			return
		}
		if textEditing.Peek() {
			editingID = ""
			textEditing.Set(false)
			textDraft.Set("")
			return
		}
		if activeTool.Peek() != "" || selectedID.Peek() != "" {
			activeTool.Set("")
			selectedID.Set("")
			root.Repaint()
			return
		}
		o.finishCancel()
	})
	// confirm is declared later in view(); live-pin key handlers are bound
	// after that declaration.
	var confirmLivePin func(forceDisplay bool)
	var dispatchLivePinOption func(opt LivePinOption, sel ui.Rect)
	// PixPin Shift+key quick annotation switching.
	bindToolKey := func(k ui.Key, kind annotate.Kind) {
		ui.Shortcut(ui.Shift, k, func() {
			if textEditing.Peek() || !hasSel.Peek() || o.mode != ModeAnnotate {
				return
			}
			if polylineActive {
				commitPolyline()
			}
			backdropPanel.Set(false)
			sub.rememberTool(kind)
			activeTool.Set(string(kind))
			if kind == annotate.KindAutoMosaic {
				runAutoMosaicScan()
			}
			root.Repaint()
		})
	}
	bindToolKey(ui.Key1, annotate.KindRect)
	bindToolKey(ui.Key2, annotate.KindPolyline)
	bindToolKey(ui.Key3, annotate.KindArrow)
	bindToolKey(ui.Key4, annotate.KindStep)
	bindToolKey(ui.Key5, annotate.KindBrush)
	bindToolKey(ui.Key6, annotate.KindHighlighter)
	bindToolKey(ui.Key7, annotate.KindMosaic)
	bindToolKey(ui.Key8, annotate.KindText)
	bindToolKey(ui.Key9, annotate.KindMagnifier)
	bindToolKey(ui.Key0, annotate.KindSpotlight)
	bindToolKey(ui.KeyMinus, annotate.KindWatermark)
	applyHistoryCommand := func(redo bool) {
		if textEditing.Peek() || scrolling.Peek() {
			return
		}
		if (redo && stack.Redo()) || (!redo && stack.Undo()) {
			if ann, ok := stack.Get(selectedID.Peek()); ok {
				sub.syncSelected(ann, averageScale)
			} else {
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
	ui.Shortcut(ui.Alt, ui.KeyUp, func() { resizeSelection(0, -1) })
	ui.Shortcut(ui.Alt, ui.KeyDown, func() { resizeSelection(0, 1) })
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() { resizeSelection(-1, 0) })
	ui.Shortcut(ui.Alt, ui.KeyRight, func() { resizeSelection(1, 0) })
	ui.Shortcut(ui.Alt|ui.Shift, ui.KeyUp, func() { resizeSelection(0, -10) })
	ui.Shortcut(ui.Alt|ui.Shift, ui.KeyDown, func() { resizeSelection(0, 10) })
	ui.Shortcut(ui.Alt|ui.Shift, ui.KeyLeft, func() { resizeSelection(-10, 0) })
	ui.Shortcut(ui.Alt|ui.Shift, ui.KeyRight, func() { resizeSelection(10, 0) })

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
		sub.applyToolProps(&ann, averageScale)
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
		if polylineActive {
			commitPolyline()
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
			Windows:       o.opts.Windows,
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
		case "livepin":
			if o.callbacks.OnLivePin != nil {
				o.callbacks.OnLivePin(selection, false)
			}
		case "livepin-display":
			if o.callbacks.OnLivePin != nil {
				o.callbacks.OnLivePin(selection, true)
			}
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
		setSelected(stack.Add(a))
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
	dispatchLivePinOption = func(opt LivePinOption, sel ui.Rect) {
		switch opt.Kind {
		case "window_region":
			confirm("livepin", sel)
		case "display_region":
			confirm("livepin-display", sel)
		case "window":
			if o.callbacks.OnLivePinWindow != nil {
				o.Close()
				o.callbacks.OnLivePinWindow(opt.Window)
			}
		case "display":
			if o.callbacks.OnLivePinDisplay != nil {
				f, _ := o.currentFrame()
				o.Close()
				o.callbacks.OnLivePinDisplay(f.DisplayID, o.mapper.Bounds)
			}
		}
	}
	confirmLivePin = func(forceDisplay bool) {
		if o.mode != ModeLivePin || textEditing.Peek() {
			return
		}
		// Display sub-mode confirms the whole screen even with no box drawn:
		// Return there means "this display", not "this selection".
		if livePinSub.Peek() == LivePinSubDisplay {
			if o.callbacks.OnLivePinDisplay != nil {
				f, _ := o.currentFrame()
				o.Close()
				o.callbacks.OnLivePinDisplay(f.DisplayID, o.mapper.Bounds)
			}
			return
		}
		if !hasSel.Peek() {
			return
		}
		sel := selRect.Peek()
		if livePinSub.Peek() == LivePinSubWindow {
			cx := o.mapper.Bounds.X + float64(sel.X+sel.W/2)
			cy := o.mapper.Bounds.Y + float64(sel.Y+sel.H/2)
			if win, ok := o.snapper.Hit(Point{X: cx, Y: cy}, 0); ok && o.callbacks.OnLivePinWindow != nil {
				o.Close()
				o.callbacks.OnLivePinWindow(win)
			} else {
				f, _ := o.currentFrame()
				bridge.ShowToast(f.DisplayID, o.textNow(i18n.LivePinNoWindowHere), true)
			}
			return
		}
		if forceDisplay {
			confirm("livepin-display", sel)
			return
		}
		opts := LivePinAdaptiveOptions(livePinSelectionFor(sel))
		if len(opts) == 0 {
			f, _ := o.currentFrame()
			bridge.ShowToast(f.DisplayID, o.textNow(i18n.LivePinSelectionTooSmall), true)
			return
		}
		dispatchLivePinOption(opts[0], sel)
	}
	ui.Shortcut(0, ui.KeyEnter, func() {
		if polylineActive {
			commitPolyline()
			return
		}
		if o.mode == ModeLivePin {
			confirmLivePin(false)
			return
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyEnter, func() {
		if o.mode == ModeLivePin && livePinSub.Peek() == LivePinSubRegion {
			confirmLivePin(true)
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
	ui.Shortcut(0, ui.KeyG, func() {
		sel := selRect.Peek()
		if sel.W > 0 && sel.H > 0 && !textEditing.Peek() {
			startRecording(sel)
		}
	})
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
		// Preview on the draw copy only. Dragging through the palette must
		// neither create undo entries nor discard the redo stack.
		if picker.open.Peek() && !polylineActive && selectedID.Peek() != "" {
			for i := range items {
				if items[i].ID == selectedID.Peek() {
					items[i].Style.Color = picker.withAlpha(items[i].Style.Color.A)
					break
				}
			}
		}
		if dragHit&(leftEdge|topEdge) != 0 {
			for i := range items {
				items[i] = annotate.Translate(items[i], float64(original.X-adjusted.X), float64(original.Y-adjusted.Y))
			}
		}
		var rasterLayers []annotate.Annotation
		for _, ann := range items {
			switch ann.Kind {
			case annotate.KindMosaic, annotate.KindBlur, annotate.KindErase, annotate.KindMagnifier, annotate.KindWatermark:
				rasterLayers = append(rasterLayers, ann)
			case annotate.KindSpotlight:
				if ann.SpotlightShape == annotate.SpotlightEllipse {
					rasterLayers = append(rasterLayers, ann)
				}
			}
		}
		if len(rasterLayers) > 0 {
			pxRect, ok := o.mapper.PixelRect(Point{X: float64(sel.X), Y: float64(sel.Y)}, Point{X: float64(sel.X + sel.W), Y: float64(sel.Y + sel.H)})
			if ok {
				if previewDirty || previewBitmap == nil {
					cropSource := frame.Image
					if crop, err := CropPhysical(cropSource, pxRect); err == nil {
						previewBitmap = ui.NewBitmap(annotate.Composite(crop, rasterLayers))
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
			if polylineActive {
				live := draft
				if picker.open.Peek() {
					live.Style.Color = picker.withAlpha(live.Style.Color.A)
				} else if cursorKnown {
					live.Points = append(append([]annotate.Point(nil), draft.Points...), physicalPoint(sel, float32(cursorLocal.X), float32(cursorLocal.Y)))
				}
				previewItems = append(previewItems, live)
			} else {
				previewItems = append(previewItems, draft)
			}
		}
		if len(previewItems) > 0 {
			p.Clip(sel, 0, func() {
				var rectSpotlights []annotate.Annotation
				for _, ann := range previewItems {
					if ann.Kind == annotate.KindSpotlight && ann.SpotlightShape == annotate.SpotlightRect {
						rectSpotlights = append(rectSpotlights, ann)
					}
					// Committed magnifiers/watermarks/filters are already in previewBitmap; only draw draft or active resize/drag outline.
					isCommittedRaster := (ann.Kind == annotate.KindMagnifier || ann.Kind == annotate.KindWatermark) && ann.ID != "" && !draggingAnnotation && !resizingAnnotation
					if isCommittedRaster {
						continue
					}
					drawPixPinAnnotationPreview(p, ann, sel, scaleX, scaleY)
				}
				if len(rectSpotlights) > 0 {
					drawSpotlights(p, sel, scaleX, scaleY, rectSpotlights)
				}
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
		showAnchors := o.opts.ShowAnchors && o.mode == ModeAnnotate && (!draggingSel || dragHit != 0)
		badge := drawPixPinSelectionChrome(p, sel, toolbarBounds.Get(), o.opts.BorderWidth, showAnchors, logicalW, logicalH)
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
			// Double-clicking a text annotation reopens it for inline editing in any mode.
			if pointInRect(sel, ev.X, ev.Y) && ev.Clicks >= 2 {
				if hit, ok := annotate.HitTest(stack.Items(), physicalPoint(sel, ev.X, ev.Y), 8*averageScale); ok && hit.Kind == annotate.KindText {
					editingID = hit.ID
					pendingTextPos = hit.Start
					setSelected(hit.ID)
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
			// Clicking inside an existing text annotation (while Text tool is active) or
			// inside the currently selected annotation immediately drags/moves it.
			if sel.W > 0 && sel.H > 0 && o.mode == ModeAnnotate && pointInRect(sel, ev.X, ev.Y) {
				phys := physicalPoint(sel, ev.X, ev.Y)
				toolNow := activeTool.Peek()
				if hit, ok := annotate.HitTest(stack.Items(), phys, 8*averageScale); ok {
					// In Auto-Mosaic mode, clicking any detected privacy box toggles its mask
					// between redacted and green-outline revealed state.
					if toolNow == string(annotate.KindAutoMosaic) && hit.Kind == annotate.KindMosaic && hit.AutoCategory != "" {
						hit.AutoUnmasked = !hit.AutoUnmasked
						if stack.Update(hit.ID, hit) {
							bumpStack()
						}
						return
					}
					canDrag := toolNow == "" ||
						(toolNow == string(annotate.KindText) && hit.Kind == annotate.KindText) ||
						hit.ID == selectedID.Peek()
					if canDrag {
						setSelected(hit.ID)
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
			}
			tool := activeTool.Peek()
			if sel.W > 0 && sel.H > 0 && o.mode == ModeAnnotate && tool != "" && pointInRect(sel, ev.X, ev.Y) {
				phys := physicalPoint(sel, ev.X, ev.Y)
				kind := annotate.Kind(tool)
				if kind == annotate.KindWatermark {
					applyWatermarkLayer()
					return
				}
				if kind == annotate.KindAutoMosaic {
					if _, _, total := summarizeAutoCategories(stack.Items()); total == 0 {
						runAutoMosaicScan()
					}
					return
				}
				if kind == annotate.KindPolyline {
					if !polylineActive {
						polylineActive = true
						drawing = true
						draft = annotate.Annotation{
							Kind:   annotate.KindPolyline,
							Points: []annotate.Point{phys},
							Style:  currentStyle(kind),
						}
						sub.applyToolProps(&draft, averageScale)
					} else {
						draft.Points = append(draft.Points, phys)
						if ev.Clicks >= 2 {
							commitPolyline()
							return
						}
					}
					root.Repaint()
					return
				}
				if kind == annotate.KindText {
					editingID = ""
					selectedID.Set("")
					pendingTextPos = phys
					textDraft.Set("")
					textEditing.Set(true)
					return
				}
				if kind == annotate.KindStep {
					num := maxInt(sub.stepNext.Peek(), stack.NextStepNumber())
					if sub.stepStyle.Peek() == annotate.StepArrow {
						drawing = true
						draft = annotate.Annotation{
							Kind:       kind,
							Start:      phys,
							End:        phys,
							Style:      currentStyle(kind),
							StepNumber: num,
						}
						sub.applyToolProps(&draft, averageScale)
						root.Repaint()
						return
					}
					ann := annotate.Annotation{
						Kind:       kind,
						Start:      phys,
						End:        phys,
						Style:      currentStyle(kind),
						StepNumber: num,
					}
					sub.applyToolProps(&ann, averageScale)
					newID := stack.Add(ann)
					sub.stepNext.Set(num + 1)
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
				sub.applyToolProps(&draft, averageScale)
				switch kind {
				case annotate.KindBrush, annotate.KindHighlighter:
					draft.Points = []annotate.Point{phys}
				case annotate.KindMosaic:
					if sub.mosaicBrushMode.Peek() {
						draft.Points = []annotate.Point{phys}
					}
				}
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
				if polylineActive {
					root.Repaint()
					return
				}
				phys := physicalPoint(sel, ev.X, ev.Y)
				if draft.Kind == annotate.KindBrush || draft.Kind == annotate.KindHighlighter || (draft.Kind == annotate.KindMosaic && len(draft.Points) > 0) {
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
				if polylineActive {
					return
				}
				drawing = false
				if !cancelled && annotationHasArea(draft) {
					if draft.Kind == annotate.KindStep {
						sub.stepNext.Set(draft.StepNumber + 1)
					}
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
					case ModeLivePin:
						if livePinSub.Peek() == LivePinSubWindow {
							cx := o.mapper.Bounds.X + float64(sel.X+sel.W/2)
							cy := o.mapper.Bounds.Y + float64(sel.Y+sel.H/2)
							if win, ok := o.snapper.Hit(Point{X: cx, Y: cy}, 0); ok && o.callbacks.OnLivePinWindow != nil {
								o.Close()
								o.callbacks.OnLivePinWindow(win)
							} else {
								f, _ := o.currentFrame()
								bridge.ShowToast(f.DisplayID, o.textNow(i18n.LivePinNoWindowHere), true)
							}
						} else if livePinSub.Peek() == LivePinSubDisplay {
							if o.callbacks.OnLivePinDisplay != nil {
								f, _ := o.currentFrame()
								o.Close()
								o.callbacks.OnLivePinDisplay(f.DisplayID, o.mapper.Bounds)
							}
						}
						// Region mode reveals the floating adaptive mode bar right below sel.
					}
					if o.mode == ModeLivePin && livePinSub.Peek() == LivePinSubRegion {
						root.Repaint()
					}
					return
				}
				root.Repaint()
			}
		}
	}).Children(func() {
		// Live Pin guidance pill shown before a selection is drawn.
		ui.Show(func() bool { return o.mode == ModeLivePin && !hasSel.Get() }, func() {
			pt := pixpinPalette(tk.Dark)
			guideKey := i18n.LivePinGuideRegion
			switch livePinSub.Get() {
			case LivePinSubWindow:
				guideKey = i18n.LivePinGuideWindow
			case LivePinSubDisplay:
				guideKey = i18n.LivePinGuideDisplay
			}
			ui.Row().Style(
				s.Position(s.Absolute), s.Top(64), s.Left(0), s.Width(s.Fill),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Row().Style(
					s.Height(36), s.Padding(0, 14), s.Radius(18),
					s.Align(s.Center), s.Gap(8),
					s.Background(pt.BadgeBg), s.BorderWidth(1), s.BorderColor(pt.Rim), pt.Shadow,
				).Children(func() {
					ui.Icon(lucide.PictureInPicture2()).Style(s.FontSize(14), s.TextColor(s.Hex("#7CC0FF")))
					ui.Text(o.textNow(guideKey)).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true))
				})
			})
		})
		// Live Pin post-selection adaptive bar: shows ONLY compatible modes
		// for the selected area right below the selection.
		ui.Show(func() bool { return livePinBarBounds.Get().W > 0 }, func() {
			pt := pixpinPalette(tk.Dark)
			b := livePinBarBounds.Get()
			sel := selRect.Get()
			opts := LivePinAdaptiveOptions(livePinSelectionFor(sel))
			ui.Row().Style(
				s.Position(s.Absolute), s.Left(b.X), s.Top(b.Y),
				s.Height(42), s.Padding(0, 8), s.Gap(6), s.Radius(11),
				s.Align(s.Center),
				s.Background(pt.Surface), s.BorderWidth(1), s.BorderColor(pt.Rim), pt.Shadow,
				s.Cursor(s.CursorDefault),
			).Children(func() {
				if len(opts) == 0 {
					ui.Text(o.textNow(i18n.LivePinSelectionTooSmall)).Style(
						s.FontSize(12), s.FontWeight(500), s.TextColor(pt.DangerFg), s.SingleLine(true),
					)
				} else {
					for _, opt := range opts {
						opt := opt
						var labelKey i18n.Key
						var iconFn func() *ui.SVG
						switch opt.Kind {
						case "window_region":
							labelKey, iconFn = i18n.LivePinWindowRegionHint, lucide.Scan
						case "display_region":
							labelKey, iconFn = i18n.LivePinDisplayRegionHint, lucide.Scan
						case "window":
							labelKey, iconFn = i18n.LivePinWholeWindow, lucide.AppWindow
						case "display":
							labelKey, iconFn = i18n.LivePinWholeDisplay, lucide.Monitor
						}
						labelText := o.textNow(labelKey)
						bg := pt.PillBg
						hoverBg := pt.HoverBg
						fg := pt.Text
						if opt.Primary {
							bg = pt.SelectionBlue
							hoverBg = s.Hex("#1D6CEB")
							fg = s.RGB(255, 255, 255)
						}
						ui.ButtonBase().Label(labelText).Style(
							s.Height(28), s.Padding(0, 10), s.Radius(7), s.Gap(5),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							s.Background(bg), s.TextColor(fg), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(hoverBg)),
						).OnClick(func() {
							dispatchLivePinOption(opt, selRect.Peek())
						}).Children(func() {
							ui.Icon(iconFn()).Style(s.FontSize(14))
							ui.Text(labelText).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
						})
					}
				}
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(pt.Divider), s.Margin(0, 2), s.NoShrink(true))
				ui.ButtonBase().Label(o.textNow(i18n.ActionCancel)).Style(
					s.Width(28), s.Height(28), s.Radius(7),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Background(s.Transparent), s.TextColor(pt.DangerFg), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pt.HoverBg)),
				).OnClick(func() { o.finishCancel() }).Children(func() {
					ui.Icon(lucide.X()).Style(s.FontSize(15))
				})
			})
		})
		ui.Show(func() bool { return toolbarBounds.Get().W > 0 }, func() {
			selectTool := func(kind annotate.Kind) {
				if polylineActive {
					commitPolyline()
				}
				if textEditing.Peek() {
					commitText()
				}
				backdropPanel.Set(false)
				if activeTool.Peek() == string(kind) {
					activeTool.Set("")
				} else {
					sub.rememberTool(kind)
					activeTool.Set(string(kind))
					if kind == annotate.KindAutoMosaic {
						runAutoMosaicScan()
					}
				}
				root.Repaint()
			}
			switchTool := func(kind annotate.Kind) {
				if polylineActive {
					commitPolyline()
				}
				if textEditing.Peek() {
					commitText()
				}
				backdropPanel.Set(false)
				sub.rememberTool(kind)
				activeTool.Set(string(kind))
				if kind == annotate.KindAutoMosaic {
					runAutoMosaicScan()
				}
				root.Repaint()
			}
			pt := pixpinPalette(tk.Dark)
			toolbarDivider := func() {
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(pt.Divider), s.Margin(0, 3), s.NoShrink(true))
			}

			ui.Column().Style(
				s.Position(s.Absolute),
				s.Cursor(s.CursorDefault),
				s.Dynamic(func() s.Attr {
					b := toolbarBounds.Get()
					return s.Of(s.Left(b.X), s.Top(b.Y), s.Width(b.W))
				}),
				s.Gap(overlayToolbarGap),
				s.Align(s.End),
			).Children(func() {
				// Compact PixPin-style floating main toolbar (~524px, zero wasted gap).
				mainBar := ui.Row().Style(
					s.Width(s.Fill),
					s.Height(overlayToolbarMainH),
					s.Padding(0, 6),
					s.Gap(toolbarButtonGap),
					s.Radius(10),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(pt.Surface),
					s.BorderWidth(1),
					s.BorderColor(pt.Rim),
					pt.Shadow,
				)
				mainBar.Children(func() {
					// 7 PixPin annotation groups covering all 13 tools (active icon follows sub-tool).
					ui.Dynamic(func() {
						cur := annotate.Kind(activeTool.Get())
						for _, slot := range sub.primarySlots() {
							slot := slot
							shownKind := slot.current()
							isActive := slices.Contains(slot.kinds, cur)
							if isActive {
								shownKind = cur
							}
							key, svgFn := toolMetaFor(shownKind)
							o.annotationIconAction(svgFn(), key, isActive, slot.hasGroup, func() {
								if isActive {
									selectTool(cur)
								} else {
									switchTool(shownKind)
								}
							})
						}
					})

					toolbarDivider()

					// Undo + More tools menu (Redo, Clear, LongShot, Record, Backdrop, Shelf, QR).
					o.iconAction(lucide.Undo2(), i18n.ToolUndo, false, undo).Disabled(func() bool { stackRev.Get(); return !stack.CanUndo() })

					ui.Dynamic(func() {
						stackRev.Get()
						isSecondaryActive := backdropPanel.Get() ||
							backdropID.Get() != "none" ||
							exportScale.Get() != 100
						var menuItems []overlay.MenuItem
						if stack.CanRedo() || stack.Len() > 0 {
							menuItems = append(menuItems, overlay.MenuItem{Key: "redo", Label: o.textNow(i18n.ToolRedo), Icon: lucide.Redo2(), Disabled: !stack.CanRedo()})
							if stack.Len() > 0 {
								menuItems = append(menuItems, overlay.MenuItem{Key: "clear", Label: o.textNow(i18n.ToolClear), Icon: lucide.Trash2(), Danger: true})
							}
							menuItems = append(menuItems, overlay.MenuItem{Divider: true})
						}
						menuItems = append(menuItems, overlay.MenuItem{Key: "backdrop", Label: o.textNow(i18n.ToolBackdrop), Icon: lucide.Image()})
						if o.opts.Watermark != nil {
							label := i18n.HideStamp
							if hideStamp.Get() {
								label = i18n.ShowStamp
							}
							menuItems = append(menuItems, overlay.MenuItem{Key: "stamp", Label: o.textNow(label), Icon: lucide.Eye()})
						}
						menuItems = append(menuItems,
							overlay.MenuItem{Divider: true},
							overlay.MenuItem{Key: "scroll", Label: o.textNow(i18n.ToolScroll), Icon: lucide.ScrollText(), Disabled: stack.Len() > 0},
							overlay.MenuItem{Key: "across", Label: o.textNow(i18n.ScrollAcross), Icon: lucide.ScrollText(), Disabled: stack.Len() > 0},
						)
						if o.callbacks.OnRecord != nil {
							menuItems = append(menuItems, overlay.MenuItem{Key: "record", Label: o.textNow(i18n.TrayRecord), Icon: lucide.Video(), Disabled: stack.Len() > 0 || textEditing.Get()})
						}
						menuItems = append(menuItems, overlay.MenuItem{Divider: true})
						menuItems = append(menuItems, overlay.MenuItem{Key: "qr", Label: o.textNow(i18n.ActionQR), Icon: lucide.QrCode()})
						if o.callbacks.OnShelf != nil {
							menuItems = append(menuItems, overlay.MenuItem{Key: "shelf", Label: o.textNow(i18n.AddShelf), Icon: lucide.Plus()})
						}
						if o.callbacks.OnUpload != nil && !uploadInline {
							menuItems = append(menuItems, overlay.MenuItem{Key: "upload", Label: o.textNow(i18n.ActionUpload), Icon: lucide.CloudUpload()})
						}

						groups := []moreMenuGroup{
							{width: 184, items: menuItems},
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
							case "shelf":
								confirm("shelf", selRect.Peek())
							case "upload":
								confirm("upload", selRect.Peek())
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

					// Smart intelligence & output cluster right next to tools (no empty void).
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

				// Single-row PixPin contextual secondary property bar (with group switcher).
				ui.Show(showStyleBar, func() {
					subBar := ui.Row().Style(
						s.Height(overlayToolbarSubH),
						s.Padding(0, 10),
						s.Radius(10),
						s.Align(s.Center),
						s.Background(pt.Surface),
						s.BorderWidth(1),
						s.BorderColor(pt.Rim),
						pt.SubShadow,
					)
					subBar.Children(func() {
						ui.Show(backdropPanel, func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
								ui.Text("模板").Style(s.FontSize(10.5), s.TextColor(pt.TextSecondary), s.NoShrink(true))
								ui.Dynamic(func() {
									curID := backdropID.Get()
									for _, bp := range append([]BackdropTemplate{{ID: "none", Name: BackdropPresets[0].Name}}, templates...) {
										bp := bp
										selected := bp.ID == curID
										border := pt.Rim
										bw := float32(1)
										if selected {
											border = pt.SelectionBlue
											bw = 2
										}
										bg := pt.SubSurface
										if bp.ID != "none" {
											bg = s.Hex(bp.Start)
										}
										swatch := ui.ButtonBase().Style(
											s.Width(17), s.Height(17), s.Radius(8.5),
											s.Background(bg),
											s.BorderWidth(bw), s.BorderColor(border),
											s.Align(s.Center), s.Justify(s.Center),
											s.Cursor(s.CursorPointer),
										).OnClick(func() {
											backdropID.Set(bp.ID)
											colorStatus.Set(bp.Name)
											root.Repaint()
										})
										overlay.Tooltip(swatch, bp.Name, overlay.TooltipProps{})
										if bp.ID == "none" {
											swatch.Children(func() {
												ui.Icon(lucide.Ban()).Style(s.FontSize(10), s.TextColor(pt.TextSecondary))
											})
										}
									}
								})
								toolbarDivider()
								ui.Text("缩放").Style(s.FontSize(10.5), s.TextColor(pt.TextSecondary), s.NoShrink(true))
								ui.Dynamic(func() {
									curScale := exportScale.Get()
									for _, pct := range []int{100, 75, 50, 25} {
										pct := pct
										pixpinChip(fmt.Sprintf("%d%%", pct), pct == curScale, func() {
											exportScale.Set(pct)
											root.Repaint()
										})
									}
								})
							})
						}, func() {
							ui.DynamicOn(subBarKind.Get, func(cur annotate.Kind) {
								sub.render(cur, subBarCallbacks{
									averageScale:   averageScale,
									mutateSelected: mutateSelected,
									selectedAnn: func() (annotate.Annotation, bool) {
										return stack.Get(selectedID.Peek())
									},
									selectedID:   selectedID,
									onSwitchTool:      switchTool,
									onApplyWM:         applyWatermarkLayer,
									onAutoMosaic:      runAutoMosaicScan,
									onToggleAutoCat:   toggleAutoCategory,
									onChangeAutoStyle: changeAutoStyle,
									onRotate: func(delta float64) {
										mutateSelected(func(a *annotate.Annotation) {
											a.Rotation = math.Mod(a.Rotation+delta, 360)
										})
									},
								})
							})
						})
					})
				})
			})
		})
		ui.Show(picker.open, func() {
			sub.showColorPicker(toolbarBounds.Get(), logicalW, logicalH, colorHistory, func() {
				if polylineActive {
					draft.Style.Color = picker.withAlpha(draft.Style.Color.A)
					return
				}
				mutateSelected(func(a *annotate.Annotation) {
					a.Style.Color = picker.withAlpha(a.Style.Color.A)
				})
			}, func(x, y float32) {
				cursorKnown = true
				cursorLocal = Point{X: float64(x), Y: float64(y)}
				root.Repaint()
			}, func(at ui.Point) (color.NRGBA, bool) {
				frame, _ := o.currentFrame()
				x, y, ok := o.mapper.CursorPixel(Point{X: float64(at.X), Y: float64(at.Y)})
				if !ok {
					return color.NRGBA{}, false
				}
				return PixelAt(frame.Image, x, y)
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
				s.BorderWidth(1), s.BorderColor(s.RGBA(43, 124, 255, 0.55)),
				s.Radius(5),
				s.Padding(4),
				s.Cursor(s.CursorText),
			).Children(func() {
				ui.Dynamic(func() {
					fs := float32(math.Round(sub.textFontSize.Get()))
					if fs < 12 {
						fs = 12
					}
					if fs > 64 {
						fs = 64
					}
					c := picker.color.Get()
					txtColor := s.RGBA(c.R, c.G, c.B, float32(sub.opacity.Get())/100)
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
		picker.open.Get()
		picker.sampling.Get()
		picker.color.Get()
		if ann, ok := stack.Get(selectedID.Get()); ok && ann.Kind == annotate.KindMagnifier {
			previewDirty = true
		}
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
		var h float32
		if g.title != "" {
			h = headerH
		}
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
					if g.title != "" {
						ui.Text(g.title).Style(
							s.Height(headerH), s.Padding(4, 8),
							s.FontSize(11), s.FontWeight(600), s.TextColor(tk.TextTertiary),
							s.SingleLine(true),
						)
					}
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
	dim := float32(145.0 / 255.0)
	for _, a := range items {
		if a.Kind == annotate.KindSpotlight {
			dim = float32(a.EffectiveSpotlightDim()) / 255.0
		}
	}
	for _, r := range annotate.SpotlightShade(image.Rect(0, 0, int(math.Round(float64(sel.W)*scaleX)), int(math.Round(float64(sel.H)*scaleY))), items) {
		p.Fill(ui.Rect{X: sel.X + float32(float64(r.Min.X)/scaleX), Y: sel.Y + float32(float64(r.Min.Y)/scaleY), W: float32(float64(r.Dx()) / scaleX), H: float32(float64(r.Dy()) / scaleY)}, s.RGBA(0, 0, 0, dim), 0)
	}
}

func drawAnnotationPreview(p *ui.Painter, ann annotate.Annotation, sel ui.Rect, scaleX, scaleY float64) {
	drawPixPinAnnotationPreview(p, ann, sel, scaleX, scaleY)
}

func annotationHasArea(a annotate.Annotation) bool {
	switch a.Kind {
	case annotate.KindBrush, annotate.KindHighlighter:
		return len(a.Points) > 0
	case annotate.KindPolyline:
		return len(a.Points) >= 2
	case annotate.KindMosaic:
		if len(a.Points) > 0 {
			return true
		}
		b := a.Bounds()
		return b.W >= 1 && b.H >= 1
	case annotate.KindText, annotate.KindWatermark:
		return a.Text != ""
	case annotate.KindStep:
		return true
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
