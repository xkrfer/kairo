package capture

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestSelectionDragEdges(t *testing.T) {
	m := NewSelectionMapper(800, 600, LogicalRect{Width: 400, Height: 300}, 2)
	r := PixelRect{200, 200, 200, 100}
	for _, tc := range []struct {
		from, to Point
		want     PixelRect
	}{
		{Point{100, 100}, Point{95, 90}, PixelRect{190, 180, 210, 120}},
		{Point{151, 102}, Point{195, 110}, PixelRect{200, 216, 200, 84}},
		{Point{200, 100}, Point{425, -10}, PixelRect{200, 0, 600, 300}},
		{Point{203, 121}, Point{180, 165}, PixelRect{200, 200, 154, 100}},
		{Point{200, 150}, Point{100, 99}, PixelRect{200, 200, 1, 1}},
		{Point{141, 150}, Point{200, 165}, PixelRect{200, 200, 200, 130}},
		{Point{100, 150}, Point{220, 305}, PixelRect{399, 200, 1, 400}},
		{Point{100, 120}, Point{100.5, 150}, PixelRect{201, 200, 199, 100}},
		{Point{150, 125}, Point{-100, 400}, PixelRect{0, 500, 200, 100}},
	} {
		h := hitSelection(m.overlayRect(r), float32(tc.from.X), float32(tc.from.Y))
		if got := m.adjustSelection(r, h, tc.from, tc.to); got != tc.want {
			t.Errorf("%v -> %v: got %v want %v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestOverlaySelectionInteraction(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1800, 1200))
	var copied Selection
	o := &Overlay{
		bundle:    i18n.NewManager("zh-CN", nil),
		frame:     bridge.CaptureFrame{Image: img, ScaleFactor: 2},
		mapper:    NewSelectionMapper(1800, 1200, LogicalRect{Width: 900, Height: 600}, 2),
		opts:      OverlayOptions{BorderWidth: 2, ShowAnchors: true, ShowHints: true, MaskOpacity: 0.45},
		callbacks: OverlayCallbacks{OnCopy: func(sel Selection) { copied = sel }},
	}
	v := ui.NewTester(func() { o.view(Point{X: 130, Y: 120}) }, 900, 600)
	defer v.Close()
	v.Drag(ui.Point{X: 400, Y: 110}, ui.Point{X: 720, Y: 280})
	v.MoveTo(ui.Point{X: 600, Y: 170})
	if !v.HasText("复制图片") || v.HasText("复制并上传") {
		t.Fatal("missing toolbar after initial selection")
	}
	v.PressButton(ui.Point{X: 600, Y: 170}, 0, 1)
	v.MoveTo(ui.Point{X: 630, Y: 210})
	if v.HasText("复制图片") {
		t.Fatal("toolbar remained visible while moving")
	}
	v.ReleaseButton(ui.Point{X: 630, Y: 210}, 0)
	v.MoveTo(ui.Point{X: 430, Y: 150})
	if v.Cursor() != s.CursorResizeNWSE {
		t.Fatalf("expected resize cursor, got %v", v.Cursor())
	}
	if err := v.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	v.Drag(ui.Point{X: 490, Y: 190}, ui.Point{X: 530, Y: 220})
	if err := v.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	v.Drag(ui.Point{X: 430, Y: 150}, ui.Point{X: 420, Y: 130})
	v.ClickAt(ui.Point{X: 40, Y: 40})
	v.Key(ui.Cmd, ui.KeyZ)
	v.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	v.Key(0, ui.KeyRight)
	button, ok := v.Find("复制图片")
	if !ok {
		t.Fatalf("no copy button after adjustment: %v", v.Texts())
	}
	v.MoveTo(button.Center())
	v.ClickAt(button.Center())
	if copied.Rect != (PixelRect{841, 260, 660, 380}) {
		t.Fatalf("copied wrong region: %+v", copied.Rect)
	}
	if len(copied.Annotations) != 1 || copied.Annotations[0].Kind != annotate.KindRect || copied.Annotations[0].Start != (annotate.Point{X: 140, Y: 120}) {
		t.Fatalf("annotation displaced or lost after resize and undo/redo: %+v", copied.Annotations)
	}
}

func TestUploadToolbar(t *testing.T) {
	for _, width := range []int{900, 680, 646, 645, 630, 614} {
		var uploaded Selection
		o := &Overlay{
			bundle:    i18n.NewManager("zh-CN", nil),
			frame:     bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, width, 600)), ScaleFactor: 1, DisplayID: 42},
			mapper:    NewSelectionMapper(width, 600, LogicalRect{Width: float64(width), Height: 600}, 1),
			callbacks: OverlayCallbacks{OnCopy: func(Selection) { t.Error("dispatched plain copy") }, OnUpload: func(sel Selection) { uploaded = sel }},
		}
		v := ui.NewTester(func() { o.view(Point{X: 130, Y: 120}) }, float32(width), 600)
		v.Drag(ui.Point{X: 140, Y: 110}, ui.Point{X: 430, Y: 220})
		copyRect, ok := v.Find(o.textNow(i18n.ActionCopy))
		if !ok || copyRect.X+copyRect.W > float32(width)-4 {
			t.Errorf("%d: copy button outside toolbar: %+v", width, copyRect)
		}
		if width < 646 {
			if err := v.Click("更多工具"); err != nil {
				t.Fatal(err)
			}
		}
		if err := v.Click("复制并上传"); err != nil {
			t.Fatalf("%d: %v %v", width, err, v.Texts())
		}
		v.Close()
		if uploaded.DisplayID != 42 || uploaded.Rect != (PixelRect{140, 110, 290, 110}) {
			t.Fatalf("%d: wrong upload selection %+v", width, uploaded.Rect)
		}
	}
}

func TestToolbarQRButton(t *testing.T) {
	var scanned Selection
	o := &Overlay{
		bundle:    i18n.NewManager("zh-CN", nil),
		frame:     bridge.CaptureFrame{Image: image.NewNRGBA(image.Rect(0, 0, 900, 600)), ScaleFactor: 1, DisplayID: 7},
		mapper:    NewSelectionMapper(900, 600, LogicalRect{Width: 900, Height: 600}, 1),
		callbacks: OverlayCallbacks{OnQR: func(sel Selection) { scanned = sel }},
	}
	v := ui.NewTester(func() { o.view(Point{X: 100, Y: 100}) }, 900, 600)
	defer v.Close()
	v.Drag(ui.Point{X: 120, Y: 80}, ui.Point{X: 460, Y: 260})
	if err := v.Click("更多工具"); err != nil {
		t.Fatalf("More button click failed: %v %v", err, v.Texts())
	}
	if err := v.Click("二维码识别"); err != nil {
		t.Fatalf("QR button click failed: %v %v", err, v.Texts())
	}
	if scanned.DisplayID != 7 || scanned.Rect != (PixelRect{120, 80, 340, 180}) {
		t.Fatalf("wrong QR selection: %+v", scanned.Rect)
	}
}

func TestLoupeAvoidsToolbarAndSizeLabel(t *testing.T) {
	bar := ui.Rect{X: 114, Y: 288, W: overlayToolbarMaxW, H: overlayToolbarMainH}
	label := ui.Rect{X: 400, Y: 81, W: 86, H: 21}
	for _, pt := range []ui.Point{{X: 600, Y: 170}, {X: 720, Y: 280}, {X: 890, Y: 598}, {X: 2, Y: 2}} {
		box, ok := loupeBounds(pt.X, pt.Y, 168, 206, 900, 600, bar, label)
		if !ok || overlaps(box, bar) || overlaps(box, label) || pointInRect(box, pt.X, pt.Y) || box.X < 0 || box.Y < 0 || box.X+box.W > 900 || box.Y+box.H > 600 {
			t.Errorf("bad loupe position at %v: %v", pt, box)
		}
	}
	bar.Y = 150
	box, ok := loupeBounds(420, 100, 168, 206, 900, 600, bar, label)
	if !ok || box.Y < bar.Y+bar.H {
		t.Fatalf("loupe should clear a toolbar near the top of the screen: %v", box)
	}
}
