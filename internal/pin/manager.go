package pin

import (
	"context"
	"errors"
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"golang.org/x/image/draw"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

// Callbacks are invoked from the pin window's main-thread handlers.
type Callbacks struct {
	OnDrag          func(*image.NRGBA) transfer.Data
	OnEdit          func(*image.NRGBA)
	OnShelf         func(*image.NRGBA)
	OnCopy          func(*image.NRGBA)
	OnCopyText      func(text string)
	OnTranslateText func(text string)
	OnOCR           func(img *image.NRGBA)
	OnTranslate     func(img *image.NRGBA)
	OnAI            func(img *image.NRGBA)
	OnSave          func(img *image.NRGBA)
	OnAction        func(actionID string, img *image.NRGBA)
	OnClosed        func(id int64)
	Recognize       func(context.Context, *image.NRGBA) (bridge.OCRResult, error)
}

// Options configures a new floating pin window.
type Options struct {
	Image       *image.NRGBA
	ScaleFactor float64 // display scale used to convert physical pixels to logical size
	X, Y        int     // logical screen position of the top-left corner
	Opacity     float64
	Callbacks   Callbacks
}

// Pin is a single always-on-top image window.
type Pin struct {
	id      int64
	win     *mygo.Window
	barWin  *mygo.Window
	image   *image.NRGBA
	manager *Manager
	cb      Callbacks

	imgVersion        *ui.Signal[int]
	overlayRev        *ui.Signal[int]
	barRev            *ui.Signal[int]
	ocrLines          *ui.Signal[[]ocrLine]
	marks             *ui.Signal[[]TextMark]
	selection         *ui.Signal[textSelection]
	selectionMenuOpen *ui.Signal[bool]
	textEnabled       *ui.Signal[bool]

	mu                 sync.Mutex
	ocrCancel          context.CancelFunc
	hideTimer          *time.Timer
	pinHovered         bool
	barHovered         bool
	toolbarPinned      bool
	deviceScale        float64
	zoom               float64
	fitZoom            float64
	zoomBeforeCollapse float64
	opacity            float64
	beforeCompare      float64
	clickThrough       bool
	followSpaces       bool
	collapsed          bool
	hidden             bool
	closed             bool
}

// Manager owns pin windows.
type Manager struct {
	mu           sync.Mutex
	nextID       int64
	pins         map[int64]*Pin
	onChange     func()
	bundle       *i18n.Manager
	hidden       bool
	followSpaces bool
	actions      func() []ai.Action
}

// NewManager creates a pin manager with an optional i18n bundle for its
// localized context menu.
func NewManager(bundle ...*i18n.Manager) *Manager {
	b := (*i18n.Manager)(nil)
	if len(bundle) > 0 {
		b = bundle[0]
	}
	return &Manager{pins: make(map[int64]*Pin), bundle: b, followSpaces: true}
}

// MenuState describes the actions available for the current set of pins.
type MenuState struct {
	HasPins, Hidden, ClickThrough bool
}

func (m *Manager) MenuState() MenuState {
	pins := m.pinsSnapshot()
	state := MenuState{HasPins: len(pins) > 0, Hidden: m.Hidden()}
	for _, p := range pins {
		if p.ClickThrough() {
			state.ClickThrough = true
			break
		}
	}
	return state
}

func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// The menu rebuild reads pin state, so invoke it outside both locks.
func (m *Manager) notifyChange() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *Manager) tr(key i18n.Key) string {
	if m != nil && m.bundle != nil {
		return m.bundle.TNow(key)
	}
	return i18n.Translate(i18n.LocaleEN, key)
}

// SetActionsProvider installs the dynamic AI action source used by pin context menus.
func (m *Manager) SetActionsProvider(fn func() []ai.Action) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.actions = fn
	m.mu.Unlock()
}

func (m *Manager) actionList() []ai.Action {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	fn := m.actions
	m.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func (m *Manager) actionLabel(a ai.Action) string {
	switch a.ID {
	case "explain":
		return m.tr(i18n.PanelExplain)
	case "summarize":
		return m.tr(i18n.PanelSummarize)
	case "polish":
		return m.tr(i18n.PanelPolish)
	case "code":
		return m.tr(i18n.PanelCode)
	default:
		return a.Name
	}
}

// Create opens a frameless transparent panel window with the floating level.
func (m *Manager) Create(opts Options) (*Pin, error) {
	if opts.Image == nil || opts.Image.Rect.Empty() {
		return nil, errors.New("pin: empty image")
	}
	scale := opts.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	opacity := clampOpacity(opts.Opacity)
	if opts.Opacity == 0 {
		opacity = 1
	}
	baseW := float64(opts.Image.Rect.Dx()) / scale
	baseH := float64(opts.Image.Rect.Dy()) / scale
	if baseW < 1 {
		baseW = 1
	}
	if baseH < 1 {
		baseH = 1
	}

	m.mu.Lock()
	m.nextID++
	id := m.nextID
	followSpaces := m.followSpaces
	hidden := m.hidden
	m.mu.Unlock()

	p := &Pin{
		id:                id,
		image:             opts.Image,
		manager:           m,
		cb:                opts.Callbacks,
		deviceScale:       scale,
		zoom:              1,
		opacity:           opacity,
		followSpaces:      followSpaces,
		hidden:            hidden,
		imgVersion:        ui.NewSignal(0),
		overlayRev:        ui.NewSignal(0),
		barRev:            ui.NewSignal(0),
		ocrLines:          ui.NewSignalFunc[[]ocrLine](nil, nil),
		marks:             ui.NewSignalFunc[[]TextMark](nil, nil),
		selection:         ui.NewSignal(textSelection{}),
		selectionMenuOpen: ui.NewSignal(false),
		textEnabled:       ui.NewSignal(true),
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Kairo Pin",
		Width:             int(math.Round(baseW)),
		Height:            int(math.Round(baseH)),
		Position:          &mygo.Point{X: opts.X, Y: opts.Y},
		Frameless:         true,
		Transparent:       true,
		Panel:             true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "#00000000",
		Content:           ui.View(p.view),
	})
	p.win = win
	bridge.ConfigurePinWindowWithSpaces(win.NativeHandle(), followSpaces)
	bridge.SetWindowAlpha(win.NativeHandle(), opacity)
	win.OnMove(p.repositionToolbarIfVisible)
	win.OnResize(p.repositionToolbarIfVisible)
	win.OnHide(p.hideToolbarNow)
	win.OnClosed(func() {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		p.closed = true
		cancel := p.ocrCancel
		p.ocrCancel = nil
		p.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		p.closeToolbarWindow()
		m.remove(id)
		if p.cb.OnClosed != nil {
			p.cb.OnClosed(id)
		}
	})
	m.mu.Lock()
	m.pins[id] = p
	m.mu.Unlock()
	if hidden {
		win.Hide()
	} else {
		win.Show()
	}
	p.startAutoOCR()
	m.notifyChange()
	return p, nil
}

func (m *Manager) remove(id int64) {
	m.mu.Lock()
	_, had := m.pins[id]
	delete(m.pins, id)
	if len(m.pins) == 0 {
		m.hidden = false
	}
	m.mu.Unlock()
	if had {
		m.notifyChange()
	}
}

// Count returns the number of open pins.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pins)
}

func (m *Manager) pinsSnapshot() []*Pin {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Pin, 0, len(m.pins))
	for _, p := range m.pins {
		out = append(out, p)
	}
	return out
}

// CloseAll closes every pin window.
func (m *Manager) CloseAll() {
	for _, p := range m.pinsSnapshot() {
		p.Close()
	}
}

// ResetClickThrough disables click-through on every pin so mouse input can return.
func (m *Manager) ResetClickThrough() {
	for _, p := range m.pinsSnapshot() {
		p.SetClickThrough(false)
	}
}

// Hidden reports whether all pins are currently hidden.
func (m *Manager) Hidden() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hidden
}

// HideAll hides every pin window while preserving its state.
func (m *Manager) HideAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if len(m.pins) == 0 || m.hidden {
		m.mu.Unlock()
		return
	}
	m.hidden = true
	m.mu.Unlock()
	for _, p := range m.pinsSnapshot() {
		p.setHidden(true)
	}
	m.notifyChange()
}

// ShowAll restores every hidden pin window.
func (m *Manager) ShowAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.hidden = false
	m.mu.Unlock()
	for _, p := range m.pinsSnapshot() {
		p.setHidden(false)
	}
	m.notifyChange()
}

// ToggleHidden toggles visibility of all pins and returns the new hidden state.
func (m *Manager) ToggleHidden() bool {
	if m.Hidden() {
		m.ShowAll()
		return false
	}
	m.HideAll()
	return m.Hidden()
}

// FollowSpaces reports the cross-Space configuration.
func (m *Manager) FollowSpaces() bool {
	if m == nil {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.followSpaces
}

// SetFollowSpaces updates collectionBehavior on existing pins and future pins.
func (m *Manager) SetFollowSpaces(follow bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.followSpaces = follow
	m.mu.Unlock()
	for _, p := range m.pinsSnapshot() {
		p.setFollowSpaces(follow)
	}
}

func (p *Pin) setFollowSpaces(follow bool) {
	p.mu.Lock()
	p.followSpaces = follow
	win := p.win
	barWin := p.barWin
	p.mu.Unlock()
	if win != nil {
		bridge.SetPinFollowSpaces(win.NativeHandle(), follow)
	}
	if barWin != nil {
		bridge.SetPinFollowSpaces(barWin.NativeHandle(), follow)
	}
}

// FollowSpaces reports whether this pin follows all Spaces.
func (p *Pin) FollowSpaces() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.followSpaces
}

func (p *Pin) setHidden(v bool) {
	p.mu.Lock()
	p.hidden = v
	win := p.win
	p.mu.Unlock()
	if win == nil {
		return
	}
	if v {
		p.hideToolbarNow()
		win.Hide()
	} else {
		win.Show()
	}
}

// Hidden reports whether this pin is hidden by HideAll.
func (p *Pin) Hidden() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hidden
}

func (p *Pin) startAutoOCR() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed || p.image == nil || p.image.Rect.Empty() {
		p.mu.Unlock()
		return
	}
	if p.ocrCancel != nil {
		p.ocrCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.ocrCancel = cancel
	img := p.image
	recognize := p.cb.Recognize
	if recognize == nil {
		recognize = bridge.RecognizeImage
	}
	p.mu.Unlock()

	go func() {
		defer cancel()
		res, err := recognize(ctx, img)
		if err != nil || ctx.Err() != nil {
			return
		}
		lines := buildOCRLines(res.Blocks)
		p.mu.Lock()
		closed := p.closed || p.image != img
		win := p.win
		p.mu.Unlock()
		if closed || win == nil {
			return
		}
		win.Update(func() {
			p.ocrLines.Set(lines)
			p.bumpOverlay()
		})
		mygo.RunOnMain(p.refreshToolbar)
	}()
}

func (p *Pin) bumpOverlay() {
	if p.overlayRev != nil {
		p.overlayRev.Set(p.overlayRev.Peek() + 1)
	}
	if p.win != nil {
		p.win.Invalidate()
	}
}

func (p *Pin) clearTextSelection() {
	if p.selection != nil {
		p.selection.Set(textSelection{})
	}
	if p.selectionMenuOpen != nil {
		p.selectionMenuOpen.Set(false)
	}
	p.bumpOverlay()
	p.refreshToolbar()
}

func (p *Pin) selectAllText() {
	lines := p.ocrLines.Peek()
	if len(lines) == 0 {
		return
	}
	p.selection.Set(textSelection{
		Anchor: textPos{Line: 0, Char: 0},
		Focus:  textPos{Line: len(lines) - 1, Char: len(lines[len(lines)-1].Runes)},
		Active: true,
	})
	p.selectionMenuOpen.Set(true)
	p.bumpOverlay()
	p.refreshToolbar()
}

func (p *Pin) addTextMark(kind TextMarkKind) {
	rects := selectionNormRects(p.ocrLines.Peek(), p.selection.Peek())
	if len(rects) == 0 {
		return
	}
	prev := p.marks.Peek()
	next := make([]TextMark, len(prev)+1)
	copy(next, prev)
	next[len(prev)] = TextMark{
		Kind:  kind,
		Color: DefaultMarkColor(kind),
		Rects: rects,
	}
	p.marks.Set(next)
	p.clearTextSelection()
}

func (p *Pin) undoTextMark() {
	prev := p.marks.Peek()
	if len(prev) == 0 {
		return
	}
	next := make([]TextMark, len(prev)-1)
	copy(next, prev[:len(prev)-1])
	p.marks.Set(next)
	p.bumpOverlay()
	p.refreshToolbar()
}

func (p *Pin) clearTextMarks() {
	p.marks.Set(nil)
	p.bumpOverlay()
	p.refreshToolbar()
}

// RenderedImage returns the pin image with any persistent document-style text
// marks (highlight, wavy underline, underline, strikethrough) composited onto a copy.
func (p *Pin) RenderedImage() *image.NRGBA {
	img := p.Image()
	if img == nil || p.marks == nil {
		return img
	}
	marks := p.marks.Peek()
	if len(marks) == 0 {
		return img
	}
	return BakeTextMarks(img, marks)
}

func (p *Pin) ensureSignals() {
	if p.imgVersion == nil {
		p.imgVersion = ui.NewSignal(0)
	}
	if p.overlayRev == nil {
		p.overlayRev = ui.NewSignal(0)
	}
	if p.barRev == nil {
		p.barRev = ui.NewSignal(0)
	}
	if p.ocrLines == nil {
		p.ocrLines = ui.NewSignalFunc[[]ocrLine](nil, nil)
	}
	if p.marks == nil {
		p.marks = ui.NewSignalFunc[[]TextMark](nil, nil)
	}
	if p.selection == nil {
		p.selection = ui.NewSignal(textSelection{})
	}
	if p.selectionMenuOpen == nil {
		p.selectionMenuOpen = ui.NewSignal(false)
	}
	if p.textEnabled == nil {
		p.textEnabled = ui.NewSignal(true)
	}
}

func (p *Pin) view() {
	theme.Apply()
	p.ensureSignals()
	var resizing bool
	var resizeStartZoom float64
	var resizeStartDiag float64
	var textDragging bool
	var textOverlay ui.Element
	hovered := ui.NewSignal(false)
	view := ui.Current()
	winSize := view.Size()
	ui.Watch(p.overlayRev.Get, func(_, _ int) {
		textOverlay.Repaint()
	})
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
		s.BorderWidth(1.5),
		s.Dynamic(func() s.Attr {
			hasSel := !p.selection.Get().Empty()
			if hasSel {
				return s.BorderColor(s.RGBA(59, 130, 246, 0.72))
			}
			if hovered.Get() && len(p.ocrLines.Get()) > 0 && p.textEnabled.Get() {
				return s.BorderColor(s.RGBA(59, 130, 246, 0.42))
			}
			if theme.TokensOf().Dark {
				return s.BorderColor(s.RGBA(255, 255, 255, 0.22))
			}
			return s.BorderColor(s.RGBA(59, 130, 246, 0.24))
		}),
		s.Cursor(s.CursorMove),
	).DragWindow().OnHover(func(inside bool) {
		hovered.Set(inside)
		p.setPinHovered(inside)
	}).OnWindowDoubleClick(func() {
		// Suppress macOS title-bar double-click zoom/maximize on pin windows.
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY != 0 {
			p.ZoomBy(scrollZoomFactor(ev.DY))
		}
		return true
	}).ContextMenu(func(m *ui.Menu) {
		tr := p.manager.tr
		selText := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek())
		if selText != "" && p.cb.OnCopyText != nil {
			m.Item(tr(i18n.PinCopyText)).OnClick(func() {
				p.cb.OnCopyText(selText)
				p.clearTextSelection()
			})
			if p.cb.OnTranslateText != nil {
				m.Item(tr(i18n.PinTranslate)).OnClick(func() {
					p.cb.OnTranslateText(selText)
				})
			}
			m.Separator()
		}
		if len(p.ocrLines.Peek()) > 0 {
			if p.cb.OnCopyText != nil {
				m.Item(tr(i18n.PinCopyAllText)).OnClick(func() {
					if all := allOCRText(p.ocrLines.Peek()); all != "" {
						p.cb.OnCopyText(all)
					}
				})
			}
			m.Item(tr(i18n.PinSelectAllText)).OnClick(p.selectAllText)
			if len(p.marks.Peek()) > 0 {
				m.Item(tr(i18n.PinClearMarks)).OnClick(p.clearTextMarks)
			}
			m.Separator()
		}
		if p.cb.OnEdit != nil {
			m.Item(tr(i18n.EditImage)).OnClick(func() { p.cb.OnEdit(p.RenderedImage()) })
		}
		if p.cb.OnCopy != nil {
			m.Item(tr(i18n.ActionCopy)).OnClick(func() { p.cb.OnCopy(p.RenderedImage()) })
		}
		if p.cb.OnShelf != nil {
			m.Item(tr(i18n.AddShelf)).OnClick(func() { p.cb.OnShelf(p.RenderedImage()) })
		}
		m.Separator()
		m.Item(tr(i18n.PinOCR)).OnClick(func() {
			if p.cb.OnOCR != nil {
				p.cb.OnOCR(p.Image())
			}
		})
		m.Item(tr(i18n.PinTranslate)).OnClick(func() {
			if p.cb.OnTranslate != nil {
				p.cb.OnTranslate(p.Image())
			}
		})
		m.Item(tr(i18n.PinAI)).OnClick(func() {
			if p.cb.OnAI != nil {
				p.cb.OnAI(p.Image())
			}
		})
		m.Item(tr(i18n.ActionSave)).OnClick(func() {
			if p.cb.OnSave != nil {
				p.cb.OnSave(p.RenderedImage())
			}
		})
		for _, act := range p.manager.actionList() {
			if !act.SupportsImage {
				continue
			}
			act := act
			m.Item(p.manager.actionLabel(act)).OnClick(func() {
				if p.cb.OnAction != nil {
					p.cb.OnAction(act.ID, p.Image())
				}
			})
		}
		m.Separator()
		m.Item(tr(i18n.PinZoomIn)).OnClick(func() { p.ZoomBy(1.1) })
		m.Item(tr(i18n.PinZoomOut)).OnClick(func() { p.ZoomBy(1 / 1.1) })
		m.Item(tr(i18n.PinZoomReset)).OnClick(func() { p.ZoomBy(1 / p.Zoom()) })
		m.Item(tr(i18n.PinFit)).OnClick(p.fitToScreen)
		m.Separator()
		m.Item(tr(i18n.PinRotateCW)).OnClick(func() { p.RotateCW() })
		m.Item(tr(i18n.PinRotateCCW)).OnClick(func() { p.RotateCCW() })
		m.Item(tr(i18n.PinFlipH)).OnClick(func() { p.FlipH() })
		m.Item(tr(i18n.PinFlipV)).OnClick(func() { p.FlipV() })
		m.Item(tr(i18n.PinThumbnail)).Checked(p.Collapsed()).OnClick(func() { p.ToggleCollapsed() })
		m.Separator()
		m.Item(tr(i18n.PinOpacityUp)).OnClick(func() { p.AdjustOpacity(0.1) })
		m.Item(tr(i18n.PinOpacityDown)).OnClick(func() { p.AdjustOpacity(-0.1) })
		m.Item(tr(i18n.PinCompare)).Checked(p.comparing()).OnClick(p.toggleCompare)
		m.Item(tr(i18n.PinClickThrough)).Checked(p.ClickThrough()).OnClick(func() {
			p.ToggleClickThrough()
		})
		m.Separator()
		m.Item(tr(i18n.PinClose)).OnClick(func() { p.Close() })
		if p.manager.Count() > 1 {
			m.Item(tr(i18n.TrayClosePins)).OnClick(p.manager.CloseAll)
		}
	}).Children(func() {
		// Window shortcuts for text selection, marks, rotation, flips, zoom, and close.
		if p.cb.OnEdit != nil {
			ui.Shortcut(0, ui.KeyE, func() { p.cb.OnEdit(p.RenderedImage()) })
		}
		if p.cb.OnOCR != nil {
			ui.Shortcut(0, ui.KeyT, func() { p.cb.OnOCR(p.Image()) })
		}
		if p.cb.OnTranslate != nil {
			ui.Shortcut(0, ui.KeyY, func() {
				if sel := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); sel != "" && p.cb.OnTranslateText != nil {
					p.cb.OnTranslateText(sel)
					return
				}
				p.cb.OnTranslate(p.Image())
			})
		}
		ui.Shortcut(ui.Cmd, ui.KeyA, p.selectAllText)
		ui.Shortcut(ui.Shift, ui.KeyC, func() {
			if p.cb.OnCopyText == nil {
				return
			}
			if all := allOCRText(p.ocrLines.Peek()); all != "" {
				p.cb.OnCopyText(all)
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyZ, p.undoTextMark)
		ui.Shortcut(0, ui.KeyR, p.RotateCW)
		ui.Shortcut(0, ui.KeyH, p.FlipH)
		ui.Shortcut(0, ui.KeyP, p.ToggleClickThrough)
		ui.Shortcut(0, ui.KeyF, p.fitToScreen)
		ui.Shortcut(0, ui.KeyO, p.toggleCompare)
		if p.cb.OnSave != nil {
			ui.Shortcut(ui.Cmd, ui.KeyS, func() { p.cb.OnSave(p.RenderedImage()) })
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { p.cb.OnSave(p.RenderedImage()) })
		}
		ui.Shortcut(ui.Cmd, ui.KeyC, func() {
			if sel := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); sel != "" && p.cb.OnCopyText != nil {
				p.cb.OnCopyText(sel)
				p.clearTextSelection()
				return
			}
			if p.cb.OnCopy != nil {
				p.cb.OnCopy(p.RenderedImage())
			}
		})
		ui.Shortcut(0, ui.Key1, func() { p.RotateCW() })
		ui.Shortcut(0, ui.Key2, func() { p.RotateCCW() })
		ui.Shortcut(0, ui.Key3, func() { p.FlipH() })
		ui.Shortcut(0, ui.Key4, func() { p.FlipV() })
		ui.Shortcut(0, ui.KeyEqual, func() { p.ZoomBy(1.15) })
		ui.Shortcut(0, ui.KeyMinus, func() { p.ZoomBy(1 / 1.15) })
		ui.Shortcut(0, ui.Key0, func() { p.SetZoom(1.0) })
		ui.Shortcut(ui.Super, ui.KeyEqual, func() { p.ZoomBy(1.15) })
		ui.Shortcut(ui.Super, ui.KeyMinus, func() { p.ZoomBy(1 / 1.15) })
		ui.Shortcut(ui.Super, ui.Key0, func() { p.SetZoom(1.0) })
		ui.Shortcut(0, ui.KeySpace, p.toggleToolbarPinned)
		ui.Shortcut(0, ui.KeyEscape, func() {
			if !p.selection.Peek().Empty() || p.selectionMenuOpen.Peek() {
				p.clearTextSelection()
				return
			}
			p.mu.Lock()
			wasPinned := p.toolbarPinned
			p.toolbarPinned = false
			p.mu.Unlock()
			if wasPinned {
				p.syncToolbar()
				return
			}
			p.Close()
		})
		ui.DynamicOn(p.imgVersion.Get, func(_ int) {
			img := p.Image()
			if img == nil {
				return
			}
			// A 20,000 px scroll or joined image may exceed the GPU texture
			// limit. Downsample only the display copy, keeping export and OCR native.
			if factor := float64(max(img.Rect.Dx(), img.Rect.Dy())) / 8192; factor > 1 {
				preview := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(img.Rect.Dx())/factor)), max(1, int(float64(img.Rect.Dy())/factor))))
				draw.ApproxBiLinear.Scale(preview, preview.Rect, img, img.Rect, draw.Src, nil)
				img = preview
			}
			bmp := ui.NewBitmap(img)
			ui.Image(bmp).Fit(ui.FillBox).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		// Non-interactive overlay rendering persistent text marks and
		// live text selection highlights at any zoom scale.
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Background(s.Transparent),
		).Ref(&textOverlay).Draw(func(pt *ui.Painter, bounds ui.Rect) {
			marks := p.marks.Peek()
			sel := p.selection.Peek()
			lines := p.ocrLines.Peek()
			if len(marks) == 0 && sel.Empty() {
				return
			}
			selRects := selectionNormRects(lines, sel)
			drawPinTextOverlay(pt, bounds, marks, selRects)
		})

		// Interactive per-line text hitboxes so dragging on text selects text
		// directly while dragging outside text (or holding Alt) moves the pin window.
		ui.Dynamic(func() {
			if p.Collapsed() || !p.textEnabled.Get() || view.Modifiers()&ui.Alt != 0 {
				return
			}
			lines := p.ocrLines.Get()
			if len(lines) == 0 {
				return
			}
			sz := winSize.Get()
			if sz.Width < 16 || sz.Height < 12 {
				return
			}
			fw, fh := float64(sz.Width), float64(sz.Height)
			for i, line := range lines {
				lineIdx, lineVal := i, line
				lx := max(0.0, lineVal.Rect.X*fw-2)
				ly := max(0.0, lineVal.Rect.Y*fh-2)
				lw := min(fw-lx, lineVal.Rect.W*fw+4)
				lh := min(fh-ly, lineVal.Rect.H*fh+4)
				if lw < 4 || lh < 4 {
					continue
				}
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(float32(lx)), s.Top(float32(ly)),
					s.Width(float32(lw)), s.Height(float32(lh)),
					s.Background(s.Transparent),
					s.Cursor(s.CursorText),
				).OnPointer(func(ev ui.PointerEvent) {
					curSz := winSize.Peek()
					if curSz.Width <= 0 || curSz.Height <= 0 {
						return
					}
					wx := lx + float64(ev.X)
					wy := ly + float64(ev.Y)
					nx := clamp01(wx / float64(curSz.Width))
					ny := clamp01(wy / float64(curSz.Height))
					curLines := p.ocrLines.Peek()
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button != 0 {
							return
						}
						if ev.Clicks >= 2 && lineIdx < len(curLines) {
							textDragging = false
							p.selection.Set(textSelection{
								Anchor: textPos{Line: lineIdx, Char: 0},
								Focus:  textPos{Line: lineIdx, Char: len(curLines[lineIdx].Runes)},
								Active: true,
							})
							p.selectionMenuOpen.Set(true)
							p.bumpOverlay()
							p.refreshToolbar()
							return
						}
						pos, ok := nearestTextPos(curLines, nx, ny)
						if !ok {
							return
						}
						textDragging = true
						p.selectionMenuOpen.Set(false)
						p.selection.Set(textSelection{Anchor: pos, Focus: pos, Active: true})
						p.bumpOverlay()
					case ui.PointerMove:
						if !textDragging {
							return
						}
						if pos, ok := nearestTextPos(curLines, nx, ny); ok {
							cur := p.selection.Peek()
							cur.Focus = pos
							cur.Active = true
							p.selection.Set(cur)
							p.bumpOverlay()
						}
					case ui.PointerRelease, ui.PointerCancel:
						if !textDragging {
							return
						}
						textDragging = false
						if p.selection.Peek().Empty() {
							p.clearTextSelection()
						} else {
							p.selectionMenuOpen.Set(true)
							p.bumpOverlay()
							p.refreshToolbar()
						}
					}
				})
			}
		})

		if p.cb.OnDrag != nil {
			// Keep normal drags for moving the pin. Option reveals a separate
			// file drag target.
			ui.Show(func() bool { return view.Modifiers()&ui.Alt != 0 }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Background(s.RGBA(0, 0, 0, .75)), s.Radius(6), s.Padding(4, 8)).DragDataFrom(func() transfer.Data { return p.cb.OnDrag(p.RenderedImage()) }).Children(func() { ui.Text("PNG ↗").Style(s.TextColor(s.RGB(255, 255, 255)), s.FontSize(12)) })
			})
		}
		// Bottom-right proportional resize grip (16x16 corner handle).
		ui.Box().Style(
			s.Position(s.Absolute), s.Right(0), s.Bottom(0),
			s.Width(16), s.Height(16),
			s.Cursor(s.CursorResizeNWSE),
			s.Background(s.Transparent),
			s.Hover(s.Background(s.RGBA(10, 132, 255, 0.28))),
			s.Radius(4, 0, 0, 0),
		).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 && ev.Kind == ui.PointerPress {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				resizing = true
				resizeStartZoom = p.Zoom()
				w, h := p.WindowSize()
				resizeStartDiag = math.Hypot(float64(w), float64(h))
				if resizeStartDiag < 10 {
					resizeStartDiag = 10
				}
			case ui.PointerMove:
				if !resizing {
					return
				}
				// ev.X, ev.Y are local to the 16x16 bottom-right corner handle;
				// compute new diagonal from the window's top-left origin.
				w, h := p.WindowSize()
				nx := float64(w-16) + float64(ev.X)
				ny := float64(h-16) + float64(ev.Y)
				if nx < 32 {
					nx = 32
				}
				if ny < 32 {
					ny = 32
				}
				newDiag := math.Hypot(nx, ny)
				p.setZoomAnchored(resizeStartZoom*(newDiag/resizeStartDiag), false)
			case ui.PointerRelease, ui.PointerCancel:
				resizing = false
			}
		})
	})
}

// ID returns the pin identifier.
func (p *Pin) ID() int64 { return p.id }

// Close closes the pin window.
func (p *Pin) Close() {
	if p != nil && p.win != nil {
		p.win.Close()
	}
}

// Image returns the current cropped physical-pixel image (after transforms).
func (p *Pin) Image() *image.NRGBA {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.image
}

// Zoom returns the current zoom multiplier.
func (p *Pin) Zoom() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.zoom
}

// SetZoom sets zoom to an explicit clamped multiplier and resizes the window.
func (p *Pin) SetZoom(z float64) {
	p.setZoomAnchored(z, true)
}

func (p *Pin) setZoomAnchored(z float64, anchorCenter bool) {
	if z <= 0 || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	p.mu.Lock()
	p.zoom = p.clampToFit(z)
	p.mu.Unlock()
	p.resizeWindow(anchorCenter)
}

// ZoomBy multiplies zoom by factor and resizes the window accordingly.
func (p *Pin) ZoomBy(factor float64) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return
	}
	p.mu.Lock()
	p.zoom = p.clampToFit(p.zoom * factor)
	p.mu.Unlock()
	p.resizeWindow(true)
}

// Called with p.mu held. Both wheel and corner resizing can return to fit.
func (p *Pin) clampToFit(z float64) float64 {
	if p.fitZoom > 0 && p.fitZoom < 0.2 {
		return min(4, max(p.fitZoom, z))
	}
	return clampZoom(z)
}

func (p *Pin) fitToScreen() {
	if p.win == nil {
		return
	}
	b := p.win.Bounds()
	d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
	area := d.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = d.Bounds
	}
	p.win.SetBounds(p.fittedBounds(area))
}

// Very tall scroll captures can require less than the usual 20% zoom floor.
func (p *Pin) fittedBounds(area mygo.Rectangle) mygo.Rectangle {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, h := float64(p.image.Rect.Dx())/max(1, p.deviceScale), float64(p.image.Rect.Dy())/max(1, p.deviceScale)
	p.collapsed = false
	p.zoom = min(1, float64(max(1, area.Width-48))/w, float64(max(1, area.Height-48))/h)
	p.fitZoom = p.zoom
	width, height := max(1, int(math.Round(w*p.zoom))), max(1, int(math.Round(h*p.zoom)))
	return mygo.Rectangle{X: area.X + (area.Width-width)/2, Y: area.Y + (area.Height-height)/2, Width: width, Height: height}
}

func (p *Pin) resizeWindow(anchorCenter ...bool) {
	if p == nil {
		return
	}
	center := true
	if len(anchorCenter) > 0 {
		center = anchorCenter[0]
	}
	p.mu.Lock()
	var w, h int
	if p.image != nil {
		scale := p.deviceScale
		if scale <= 0 {
			scale = 1
		}
		baseW := float64(p.image.Rect.Dx()) / scale
		baseH := float64(p.image.Rect.Dy()) / scale
		if p.collapsed {
			tw, th := ThumbnailSize(baseW, baseH, 96)
			w = int(math.Round(tw))
			h = int(math.Round(th))
		} else {
			w = int(math.Round(baseW * p.zoom))
			h = int(math.Round(baseH * p.zoom))
		}
	}
	win := p.win
	p.mu.Unlock()
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if win != nil {
		if center {
			b := win.Bounds()
			if b.Width > 0 && b.Height > 0 {
				cx := b.X + b.Width/2
				cy := b.Y + b.Height/2
				win.SetBounds(mygo.Rectangle{
					X:      cx - w/2,
					Y:      cy - h/2,
					Width:  w,
					Height: h,
				})
				return
			}
		}
		win.SetSize(w, h)
	}
}

// Collapsed reports whether the pin is folded into a compact thumbnail.
func (p *Pin) Collapsed() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.collapsed
}

// ToggleCollapsed folds the pin into a compact thumbnail (short side 96pt) and
// restores the previous size and zoom on the next call. It returns the new state.
func (p *Pin) ToggleCollapsed() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	if !p.collapsed {
		p.zoomBeforeCollapse = p.zoom
		p.collapsed = true
	} else {
		p.collapsed = false
		if p.zoomBeforeCollapse > 0 {
			p.zoom = p.zoomBeforeCollapse
		}
	}
	collapsed := p.collapsed
	p.mu.Unlock()
	p.resizeWindow()
	p.syncToolbar()
	return collapsed
}

// WindowSize returns the current logical window dimensions.
func (p *Pin) WindowSize() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.image == nil {
		return 1, 1
	}
	scale := p.deviceScale
	if scale <= 0 {
		scale = 1
	}
	baseW := float64(p.image.Rect.Dx()) / scale
	baseH := float64(p.image.Rect.Dy()) / scale
	var w, h float64
	if p.collapsed {
		w, h = ThumbnailSize(baseW, baseH, 96)
	} else {
		w, h = baseW*p.zoom, baseH*p.zoom
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return int(math.Round(w)), int(math.Round(h))
}

func (p *Pin) transformImage(fn func(*image.NRGBA) *image.NRGBA) {
	if p == nil || fn == nil {
		return
	}
	p.mu.Lock()
	src := p.image
	p.mu.Unlock()
	if src == nil {
		return
	}
	out := fn(src)
	if out == nil || out.Rect.Empty() {
		return
	}
	p.mu.Lock()
	p.image = out
	win := p.win
	ver := p.imgVersion
	p.mu.Unlock()
	if win != nil {
		win.Update(func() {
			if ver != nil {
				ver.Set(ver.Peek() + 1)
			}
			p.clearTextSelection()
			p.clearTextMarks()
			p.ocrLines.Set(nil)
		})
	}
	p.resizeWindow()
	p.repositionToolbarIfVisible()
	p.startAutoOCR()
}

// RotateCW rotates the pin image 90 degrees clockwise.
func (p *Pin) RotateCW() { p.transformImage(Rotate90CW) }

// RotateCCW rotates the pin image 90 degrees counter-clockwise.
func (p *Pin) RotateCCW() { p.transformImage(Rotate90CCW) }

// FlipH mirrors the pin image horizontally.
func (p *Pin) FlipH() { p.transformImage(FlipHorizontal) }

// FlipV mirrors the pin image vertically.
func (p *Pin) FlipV() { p.transformImage(FlipVertical) }

// Opacity returns the current window opacity.
func (p *Pin) Opacity() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.opacity
}

// SetOpacity sets opacity in [0.1, 1.0] through purego/objc.
func (p *Pin) SetOpacity(v float64) {
	opacity := clampOpacity(v)
	p.mu.Lock()
	p.beforeCompare = 0
	p.opacity = opacity
	win := p.win
	p.mu.Unlock()
	if win != nil {
		bridge.SetWindowAlpha(win.NativeHandle(), opacity)
	}
}

func (p *Pin) comparing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.beforeCompare > 0
}

func (p *Pin) toggleCompare() {
	p.mu.Lock()
	if p.beforeCompare > 0 {
		p.opacity, p.beforeCompare = p.beforeCompare, 0
	} else {
		p.beforeCompare = p.opacity
		p.opacity = 0.55
	}
	win, opacity := p.win, p.opacity
	p.mu.Unlock()
	if win != nil {
		bridge.SetWindowAlpha(win.NativeHandle(), opacity)
	}
}

// AdjustOpacity adds delta to opacity.
func (p *Pin) AdjustOpacity(delta float64) {
	p.SetOpacity(p.Opacity() + delta)
}

// ClickThrough reports whether mouse events pass through the pin.
func (p *Pin) ClickThrough() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.clickThrough
}

// SetClickThrough toggles mouse click-through, disabling background dragging
// and hiding the detached toolbar while click-through is active.
func (p *Pin) SetClickThrough(v bool) {
	p.mu.Lock()
	if p.clickThrough == v {
		p.mu.Unlock()
		return
	}
	p.clickThrough = v
	if v {
		p.pinHovered = false
		p.barHovered = false
		p.toolbarPinned = false
		p.cancelHideToolbarLocked()
	}
	win := p.win
	p.mu.Unlock()
	if win != nil {
		if v {
			p.runOnPinWindow(p.clearTextSelection)
			p.hideToolbarNow()
		}
		mygo.RunOnMain(func() {
			bridge.SetIgnoresMouseEvents(win.NativeHandle(), v)
		})
		win.SetIgnoreMouseEvents(v)
	}
	if p.manager != nil {
		p.manager.notifyChange()
	}
}

// ToggleClickThrough flips mouse click-through.
func (p *Pin) ToggleClickThrough() {
	p.SetClickThrough(!p.ClickThrough())
}

func clampOpacity(v float64) float64 {
	if math.IsNaN(v) || v < 0.1 {
		return 0.1
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

func clampZoom(v float64) float64 {
	if math.IsNaN(v) || v < 0.2 {
		return 0.2
	}
	if v > 4.0 {
		return 4.0
	}
	return v
}

func scrollZoomFactor(dy float32) float64 {
	f := math.Exp(-float64(dy) * 0.0025)
	return clampZoom(f)
}

// SeedForTest registers a windowless pin so app-level tests can exercise
// hidden-state transitions without an AppKit window. Test-only seam.
func (m *Manager) SeedForTest() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	m.pins[m.nextID] = &Pin{id: m.nextID, manager: m}
}
