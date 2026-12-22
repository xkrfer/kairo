package pin

import (
	"errors"
	"image"
	"math"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"golang.org/x/image/draw"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

// Callbacks are invoked from the pin window's main-thread handlers.
type Callbacks struct {
	OnDrag      func(*image.NRGBA) transfer.Data
	OnEdit      func(*image.NRGBA)
	OnShelf     func(*image.NRGBA)
	OnCopy      func(*image.NRGBA)
	OnOCR       func(img *image.NRGBA)
	OnTranslate func(img *image.NRGBA)
	OnAI        func(img *image.NRGBA)
	OnSave      func(img *image.NRGBA)
	OnAction    func(actionID string, img *image.NRGBA)
	OnClosed    func(id int64)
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
	image   *image.NRGBA
	manager *Manager
	cb      Callbacks

	imgVersion *ui.Signal[int]

	mu                 sync.Mutex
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
		id:           id,
		image:        opts.Image,
		manager:      m,
		cb:           opts.Callbacks,
		deviceScale:  scale,
		zoom:         1,
		opacity:      opacity,
		followSpaces: followSpaces,
		hidden:       hidden,
		imgVersion:   ui.NewSignal(0),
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
	win.OnClosed(func() {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		p.closed = true
		p.mu.Unlock()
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
	p.mu.Unlock()
	if win != nil {
		bridge.SetPinFollowSpaces(win.NativeHandle(), follow)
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

func (p *Pin) view() {
	theme.Apply()
	var resizing bool
	var resizeStartZoom float64
	var resizeStartDiag float64
	hovered := ui.NewSignal(false)
	toolbarPinned := ui.NewSignal(false)
	showToolbar := ui.NewMemo(func() bool {
		if p.Collapsed() {
			return false
		}
		return hovered.Get() || toolbarPinned.Get()
	})
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if theme.TokensOf().Dark {
				return s.BorderColor(s.RGBA(255, 255, 255, 0.22))
			}
			return s.BorderColor(s.RGBA(15, 23, 42, 0.16))
		}),
		s.Cursor(s.CursorMove),
	).DragWindow().OnHover(func(inside bool) {
		hovered.Set(inside)
	}).OnWindowDoubleClick(func() {
		// Suppress macOS title-bar double-click zoom/maximize on pin windows.
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY != 0 {
			p.ZoomBy(scrollZoomFactor(ev.DY))
		}
		return true
	}).ContextMenu(func(m *ui.Menu) {
		tr := p.manager.tr
		if p.cb.OnEdit != nil {
			m.Item(tr(i18n.EditImage)).OnClick(func() { p.cb.OnEdit(p.Image()) })
		}
		if p.cb.OnCopy != nil {
			m.Item(tr(i18n.ActionCopy)).OnClick(func() { p.cb.OnCopy(p.Image()) })
		}
		if p.cb.OnShelf != nil {
			m.Item(tr(i18n.AddShelf)).OnClick(func() { p.cb.OnShelf(p.Image()) })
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
				p.cb.OnSave(p.Image())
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
		// Window shortcuts for rotation, flips, zoom, and close.
		if p.cb.OnEdit != nil {
			ui.Shortcut(0, ui.KeyE, func() { p.cb.OnEdit(p.Image()) })
		}
		if p.cb.OnOCR != nil {
			ui.Shortcut(0, ui.KeyT, func() { p.cb.OnOCR(p.Image()) })
		}
		if p.cb.OnTranslate != nil {
			ui.Shortcut(0, ui.KeyY, func() { p.cb.OnTranslate(p.Image()) })
		}
		ui.Shortcut(0, ui.KeyR, p.RotateCW)
		ui.Shortcut(0, ui.KeyH, p.FlipH)
		ui.Shortcut(0, ui.KeyP, p.ToggleClickThrough)
		ui.Shortcut(0, ui.KeyF, p.fitToScreen)
		ui.Shortcut(0, ui.KeyO, p.toggleCompare)
		if p.cb.OnSave != nil {
			ui.Shortcut(ui.Cmd, ui.KeyS, func() { p.cb.OnSave(p.Image()) })
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { p.cb.OnSave(p.Image()) })
		}
		if p.cb.OnCopy != nil {
			ui.Shortcut(ui.Cmd, ui.KeyC, func() {
				p.cb.OnCopy(p.Image())
			})
		}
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
		ui.Shortcut(0, ui.KeySpace, func() {
			toolbarPinned.Set(!toolbarPinned.Peek())
		})
		ui.Shortcut(0, ui.KeyEscape, func() {
			if toolbarPinned.Peek() {
				toolbarPinned.Set(false)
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
		if p.cb.OnDrag != nil {
			// Keep normal drags for moving the pin. Option reveals a separate
			// file drag target.
			view := ui.Current()
			ui.Show(func() bool { return view.Modifiers()&ui.Alt != 0 }, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Background(s.RGBA(0, 0, 0, .75)), s.Radius(6), s.Padding(4, 8)).DragDataFrom(func() transfer.Data { return p.cb.OnDrag(p.Image()) }).Children(func() { ui.Text("PNG ↗").Style(s.TextColor(s.RGB(255, 255, 255)), s.FontSize(12)) })
			})
		}
		// PixPin-style floating quick toolbar (shown on hover or Space toggle).
		ui.Show(showToolbar, func() {
			w, h := p.WindowSize()
			if w < 180 || h < 88 {
				return
			}
			tr := p.manager.tr
			tk := theme.TokensOf()
			barBg := s.RGB(255, 255, 255)
			barRim := s.RGBA(15, 23, 42, 0.10)
			fg := s.Hex("#1E293B")
			hoverBg := s.Hex("#F1F5F9")
			divCol := s.Hex("#E2E8F0")
			accentFg := s.Hex("#2B7CFF")
			accentBg := s.Hex("#EEF5FF")
			copyFg := s.Hex("#087D50")
			copyBg := s.Hex("#E8F8EF")
			dangerFg := s.Hex("#E5484D")
			barShadow := s.Shadow(
				s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(15, 23, 42, 0.20)},
				s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(15, 23, 42, 0.08)},
			)
			if tk.Dark {
				barBg = s.Hex("#1E222B")
				barRim = s.RGBA(255, 255, 255, 0.12)
				fg = s.Hex("#F1F5F9")
				hoverBg = s.RGBA(255, 255, 255, 0.09)
				divCol = s.RGBA(255, 255, 255, 0.14)
				accentFg = s.Hex("#7CC0FF")
				accentBg = s.RGBA(43, 124, 255, 0.22)
				copyFg = s.Hex("#6EE7B7")
				copyBg = s.RGBA(16, 185, 129, 0.18)
				dangerFg = s.Hex("#FF777E")
				barShadow = s.Shadow(
					s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.45)},
				)
			}
			pinToolBtn := func(svg *ui.SVG, label string, tintBg, tintFg s.Color, onClick func()) {
				b := ui.ButtonBase().Label(label).Style(
					s.Width(26), s.Height(26), s.Radius(6),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Background(tintBg), s.TextColor(tintFg), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(hoverBg)), s.Pressed(s.Scale(0.94)),
				).OnClick(onClick).Children(func() {
					ui.Icon(svg).Style(s.FontSize(14))
				})
				overlay.Tooltip(b, label, overlay.TooltipProps{})
			}
			vDiv := func() {
				ui.Box().Style(s.Width(1), s.Height(14), s.Background(divCol), s.Margin(0, 2), s.NoShrink(true))
			}

			ui.Row().Style(
				s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8),
				s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorDefault),
			).Children(func() {
				ui.Row().Style(
					s.Height(34), s.Padding(0, 6), s.Gap(2), s.Radius(10),
					s.Align(s.Center), s.Background(barBg),
					s.BorderWidth(1), s.BorderColor(barRim), barShadow,
				).Children(func() {
					if p.cb.OnEdit != nil {
						pinToolBtn(lucide.Pencil(), tr(i18n.EditImage), accentBg, accentFg, func() { p.cb.OnEdit(p.Image()) })
					}
					if p.cb.OnOCR != nil {
						pinToolBtn(lucide.ScanText(), tr(i18n.PinOCR), s.Transparent, fg, func() { p.cb.OnOCR(p.Image()) })
					}
					if p.cb.OnTranslate != nil && w >= 260 {
						pinToolBtn(lucide.Languages(), tr(i18n.PinTranslate), s.Transparent, fg, func() { p.cb.OnTranslate(p.Image()) })
					}
					if w >= 300 {
						vDiv()
						pinToolBtn(lucide.RotateCw(), tr(i18n.PinRotateCW), s.Transparent, fg, p.RotateCW)
						pinToolBtn(lucide.FlipHorizontal2(), tr(i18n.PinFlipH), s.Transparent, fg, p.FlipH)
						pinToolBtn(lucide.Eye(), tr(i18n.PinCompare), s.Transparent, fg, p.toggleCompare)
					}
					vDiv()
					if p.cb.OnSave != nil && w >= 230 {
						pinToolBtn(lucide.Download(), tr(i18n.ActionSave), s.Transparent, fg, func() { p.cb.OnSave(p.Image()) })
					}
					if p.cb.OnCopy != nil {
						pinToolBtn(lucide.Copy(), tr(i18n.ActionCopy), copyBg, copyFg, func() { p.cb.OnCopy(p.Image()) })
					}
					pinToolBtn(lucide.X(), tr(i18n.PinClose), s.Transparent, dangerFg, p.Close)
				})
			})
		})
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
		})
	}
	p.resizeWindow()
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

// SetClickThrough toggles ignoresMouseEvents through purego/objc.
func (p *Pin) SetClickThrough(v bool) {
	p.mu.Lock()
	if p.clickThrough == v {
		p.mu.Unlock()
		return
	}
	p.clickThrough = v
	win := p.win
	p.mu.Unlock()
	if win != nil {
		bridge.SetIgnoresMouseEvents(win.NativeHandle(), v)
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
