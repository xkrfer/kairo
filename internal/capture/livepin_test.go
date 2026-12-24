package capture

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func livePinTestSelection() Selection {
	return Selection{
		Image:         image.NewNRGBA(image.Rect(0, 0, 800, 600)),
		Rect:          PixelRect{X: 200, Y: 150, Width: 400, Height: 300},
		ScaleFactor:   1,
		DisplayID:     1,
		DisplayBounds: LogicalRect{X: 0, Y: 0, Width: 1440, Height: 900},
		Windows: []bridge.WindowInfo{
			{WindowID: 42, X: 100, Y: 100, W: 800, H: 600, Layer: 0},
		},
	}
}

func optionKinds(opts []LivePinOption) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Kind
	}
	return out
}

func TestLivePinWindowAttributionAndKeyboardSplit(t *testing.T) {
	sel := livePinTestSelection()
	win, ok := LivePinWindowForSelection(sel, false)
	if !ok || win.WindowID != 42 {
		t.Fatalf("window attribution = %+v ok=%v", win, ok)
	}
	if kind := LivePinKindForSelection(sel, false); kind != "window_region" {
		t.Fatalf("kind Return = %q, want window_region", kind)
	}
	if kind := LivePinKindForSelection(sel, true); kind != "display_region" {
		t.Fatalf("kind Shift+Return = %q, want display_region", kind)
	}
	// Selection escaping the window falls back to display region.
	esc := sel
	esc.Rect = PixelRect{X: 800, Y: 150, Width: 400, Height: 300}
	if _, ok := LivePinWindowForSelection(esc, false); ok {
		t.Fatal("escaping selection attributed to window")
	}
	// Fully offscreen / empty selections never attribute.
	empty := sel
	empty.Rect = PixelRect{}
	if _, ok := LivePinWindowForSelection(empty, false); ok {
		t.Fatal("empty selection attributed to window")
	}
}

func TestLivePinAdaptiveOptionsFiltersIncompatibleModes(t *testing.T) {
	base := livePinTestSelection()

	// 1. Sub-region strictly inside a single window -> window_region (primary), window, display_region (NO display).
	opts := LivePinAdaptiveOptions(base)
	got := optionKinds(opts)
	if len(got) != 3 || got[0] != "window_region" || got[1] != "window" || got[2] != "display_region" || !opts[0].Primary {
		t.Fatalf("sub-window opts = %+v", opts)
	}

	// 2. Selection matching the whole single window -> window (primary), display_region (NO redundant window_region or display).
	wholeWin := base
	wholeWin.Rect = PixelRect{X: 100, Y: 100, Width: 800, Height: 600}
	opts = LivePinAdaptiveOptions(wholeWin)
	got = optionKinds(opts)
	if len(got) != 2 || got[0] != "window" || got[1] != "display_region" || !opts[0].Primary {
		t.Fatalf("whole-window opts = %+v", opts)
	}

	// 3. Selection crossing window boundary onto desktop -> display_region (primary), display (NO window / window_region).
	cross := base
	cross.Rect = PixelRect{X: 700, Y: 150, Width: 400, Height: 300}
	opts = LivePinAdaptiveOptions(cross)
	got = optionKinds(opts)
	if len(got) != 2 || got[0] != "display_region" || got[1] != "display" || !opts[0].Primary {
		t.Fatalf("cross-window opts = %+v", opts)
	}

	// 4. Selection covering >= 90% of display -> display (primary), omits local region.
	fullDisp := base
	fullDisp.Rect = PixelRect{X: 0, Y: 0, Width: 1400, Height: 860}
	opts = LivePinAdaptiveOptions(fullDisp)
	got = optionKinds(opts)
	if len(got) != 1 || got[0] != "display" || !opts[0].Primary {
		t.Fatalf("full-display opts = %+v", opts)
	}

	// 5. Tiny selection (< 16pt) -> nil (triggers explicit too-small message).
	tiny := base
	tiny.Rect = PixelRect{X: 200, Y: 200, Width: 8, Height: 8}
	if opts := LivePinAdaptiveOptions(tiny); len(opts) != 0 {
		t.Fatalf("tiny selection opts = %+v, want nil", opts)
	}
}

func TestLivePinPostSelectionAdaptiveBarClickAndFilter(t *testing.T) {
	// Sub-region inside window: bar shows 窗口区域, 整个窗口, 桌面区域, and MUST NOT show 整个显示器.
	var gotWin bridge.WindowInfo
	winCalled := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubRegion, Windows: livePinTestSelection().Windows},
		callbacks: OverlayCallbacks{
			OnLivePinWindow: func(w bridge.WindowInfo) { winCalled = true; gotWin = w },
		},
	}
	o.snapper = NewWindowSnapper(o.opts.Windows)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	if !v.HasText("拖动框选区域或点击窗口，松开后选择适配的悬浮方式 · Esc 取消") {
		t.Fatalf("missing pre-selection guide; texts=%v", v.Texts())
	}
	v.Drag(ui.Point{X: 300, Y: 250}, ui.Point{X: 500, Y: 400})
	if !v.HasText("窗口区域（跟随窗口）") || !v.HasText("整个窗口") || !v.HasText("桌面区域（固定位置）") {
		t.Fatalf("expected compatible options in adaptive bar; texts=%v", v.Texts())
	}
	if v.HasText("整个显示器") {
		t.Fatalf("incompatible option '整个显示器' must be hidden for sub-window selection; texts=%v", v.Texts())
	}
	if err := v.Click("整个窗口"); err != nil {
		t.Fatalf("click whole window option: %v", err)
	}
	if !winCalled || gotWin.WindowID != 42 {
		t.Fatalf("expected OnLivePinWindow(42), got called=%v win=%+v", winCalled, gotWin)
	}
}

func TestLivePinPostSelectionBarHidesWindowModesOnDesktopArea(t *testing.T) {
	var gotDisplayID uint32
	dispCalled := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{DisplayID: 7, Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubRegion, Windows: livePinTestSelection().Windows},
		callbacks: OverlayCallbacks{
			OnLivePinDisplay: func(id uint32, b LogicalRect) { dispCalled = true; gotDisplayID = id },
		},
	}
	o.snapper = NewWindowSnapper(o.opts.Windows)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	// Drag outside the window (desktop area x=1000..1300).
	v.Drag(ui.Point{X: 1000, Y: 200}, ui.Point{X: 1300, Y: 450})
	if !v.HasText("桌面区域（固定位置）") || !v.HasText("整个显示器") {
		t.Fatalf("expected desktop/display options; texts=%v", v.Texts())
	}
	if v.HasText("窗口区域（跟随窗口）") || v.HasText("整个窗口") {
		t.Fatalf("window options must be hidden on desktop selection; texts=%v", v.Texts())
	}
	if err := v.Click("整个显示器"); err != nil {
		t.Fatalf("click whole display option: %v", err)
	}
	if !dispCalled || gotDisplayID != 7 {
		t.Fatalf("expected OnLivePinDisplay(7), got called=%v id=%d", dispCalled, gotDisplayID)
	}
}

func TestLivePinShiftReturnForcesDisplayRegion(t *testing.T) {
	var gotForce bool
	called := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubRegion, Windows: livePinTestSelection().Windows},
		callbacks: OverlayCallbacks{
			OnLivePin: func(s Selection, force bool) { called = true; gotForce = force },
		},
	}
	o.snapper = NewWindowSnapper(o.opts.Windows)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	v.Drag(ui.Point{X: 300, Y: 250}, ui.Point{X: 500, Y: 400})
	v.Key(ui.Shift, ui.KeyEnter)
	if !called || !gotForce {
		t.Fatalf("Shift+Return dispatch called=%v force=%v", called, gotForce)
	}
}

func TestAnnotateToolbarKeepsCopyRightmostWithoutLivePin(t *testing.T) {
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeAnnotate,
		callbacks: OverlayCallbacks{
			OnLivePin: func(s Selection, force bool) {},
		},
	}
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	v.Drag(ui.Point{X: 200, Y: 200}, ui.Point{X: 600, Y: 460})
	if v.HasText("实时悬浮") {
		t.Fatalf("annotate toolbar must not include live pin button; texts=%v", v.Texts())
	}
	texts := v.Texts()
	if len(texts) == 0 || texts[len(texts)-1] != "复制图片" {
		t.Fatalf("rightmost annotate toolbar action = %v, want 复制图片", texts)
	}
}

func TestLivePinWindowModeUsesGlobalCoordinatesOnSecondaryDisplay(t *testing.T) {
	win := bridge.WindowInfo{WindowID: 99, X: 2000, Y: 100, W: 800, H: 600, Layer: 0}
	var gotWin bridge.WindowInfo
	called := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{X: 1920, Y: 0, Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubWindow, Windows: []bridge.WindowInfo{win}},
		callbacks: OverlayCallbacks{
			OnLivePinWindow: func(w bridge.WindowInfo) { called = true; gotWin = w },
		},
	}
	o.snapper = NewWindowSnapper(o.opts.Windows)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	v.Drag(ui.Point{X: 200, Y: 200}, ui.Point{X: 420, Y: 380})
	if !called {
		t.Fatal("window-mode release did not dispatch (global coord hit failed)")
	}
	if gotWin.WindowID != 99 {
		t.Fatalf("hit window = %d, want 99", gotWin.WindowID)
	}
}

func TestLivePinDisplayModeReturnWithoutSelection(t *testing.T) {
	called := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubDisplay},
		callbacks: OverlayCallbacks{
			OnLivePinDisplay: func(id uint32, b LogicalRect) { called = true },
			OnCancel:         func() { t.Error("display Return fell through to cancel") },
		},
	}
	o.snapper = NewWindowSnapper(nil)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	v.Key(0, ui.KeyEnter)
	if !called {
		t.Fatal("display-mode Return without selection did not dispatch")
	}
}

func TestLivePinRegionArrowNudgeAndOptionResize(t *testing.T) {
	var got Selection
	called := false
	o := &Overlay{
		bundle: i18n.NewManager("zh-CN", nil),
		frame:  bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 1440, 900)), ScaleFactor: 1},
		mapper: NewSelectionMapper(1440, 900, LogicalRect{Width: 1440, Height: 900}, 1),
		mode:   ModeLivePin,
		opts:   OverlayOptions{LivePinMode: LivePinSubRegion, Windows: livePinTestSelection().Windows},
		callbacks: OverlayCallbacks{
			OnLivePin: func(s Selection, _ bool) { called = true; got = s },
		},
	}
	o.snapper = NewWindowSnapper(o.opts.Windows)
	v := ui.NewTester(func() { o.view(Point{}) }, 1440, 900)
	defer v.Close()
	v.Drag(ui.Point{X: 300, Y: 250}, ui.Point{X: 500, Y: 400})
	// Move: +1px right, -1px up, +10px down, -10px left -> X=291, Y=259
	v.Key(0, ui.KeyRight)
	v.Key(0, ui.KeyUp)
	v.Key(ui.Shift, ui.KeyDown)
	v.Key(ui.Shift, ui.KeyLeft)
	// Resize: +1px width, -1px height, +10px width, +10px height -> W=211, H=159
	v.Key(ui.Alt, ui.KeyRight)
	v.Key(ui.Alt, ui.KeyUp)
	v.Key(ui.Alt|ui.Shift, ui.KeyRight)
	v.Key(ui.Alt|ui.Shift, ui.KeyDown)
	v.Key(0, ui.KeyEnter)
	if !called {
		t.Fatal("Return did not confirm nudged Live Pin region")
	}
	want := PixelRect{X: 291, Y: 259, Width: 211, Height: 159}
	if got.Rect != want {
		t.Fatalf("adjusted Live Pin rect = %+v, want %+v", got.Rect, want)
	}
}
