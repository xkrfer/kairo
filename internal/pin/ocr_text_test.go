package pin

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestBuildOCRLinesAndMultiLineSelection(t *testing.T) {
	// Vision coordinates: origin at bottom-left, so higher Y is higher on screen.
	blocks := []bridge.OCRBlock{
		{Text: "第二行：复制就能粘贴。", X: 0.10, Y: 0.50, W: 0.60, H: 0.10},
		{Text: "第一行：拖动鼠标即可选中；", X: 0.10, Y: 0.72, W: 0.65, H: 0.10},
		{Text: "   ", X: 0.10, Y: 0.30, W: 0.20, H: 0.05},
	}
	lines := buildOCRLines(blocks)
	if len(lines) != 2 {
		t.Fatalf("expected 2 non-empty lines, got %d", len(lines))
	}
	if lines[0].Text != "第一行：拖动鼠标即可选中；" {
		t.Fatalf("expected top line first, got %q", lines[0].Text)
	}
	if lines[0].Rect.Y >= lines[1].Rect.Y {
		t.Fatalf("expected top-left Y order: %v vs %v", lines[0].Rect.Y, lines[1].Rect.Y)
	}

	// Select across line 0 and line 1 (reverse anchor/focus to verify ordering).
	sel := textSelection{
		Anchor: textPos{Line: 1, Char: 4},
		Focus:  textPos{Line: 0, Char: 4},
		Active: true,
	}
	got := selectedOCRText(lines, sel)
	want := "拖动鼠标即可选中；\n第二行："
	if got != want {
		t.Fatalf("selectedOCRText = %q, want %q", got, want)
	}
	rects := selectionNormRects(lines, sel)
	if len(rects) != 2 {
		t.Fatalf("expected 2 selection rects, got %d", len(rects))
	}
	if rects[0].W <= 0 || rects[1].W <= 0 {
		t.Fatalf("expected non-empty selection rects: %+v", rects)
	}
	if all := allOCRText(lines); all != "第一行：拖动鼠标即可选中；\n第二行：复制就能粘贴。" {
		t.Fatalf("allOCRText = %q", all)
	}
}

func TestBakeTextMarksPreservesSourceAndDrawsAllKinds(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 120))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for y := 0; y < 120; y++ {
		for x := 0; x < 200; x++ {
			src.SetNRGBA(x, y, white)
		}
	}
	marks := []TextMark{
		{Kind: MarkHighlight, Color: DefaultMarkColor(MarkHighlight), Rects: []normRect{{X: 0.1, Y: 0.1, W: 0.6, H: 0.12}}},
		{Kind: MarkWavy, Color: DefaultMarkColor(MarkWavy), Rects: []normRect{{X: 0.1, Y: 0.35, W: 0.6, H: 0.12}}},
		{Kind: MarkUnderline, Color: DefaultMarkColor(MarkUnderline), Rects: []normRect{{X: 0.1, Y: 0.6, W: 0.6, H: 0.12}}},
		{Kind: MarkStrike, Color: DefaultMarkColor(MarkStrike), Rects: []normRect{{X: 0.1, Y: 0.8, W: 0.6, H: 0.12}}},
	}
	out := BakeTextMarks(src, marks)
	if out == src {
		t.Fatal("expected BakeTextMarks to return a cloned image")
	}
	if src.NRGBAAt(50, 18) != white {
		t.Fatal("BakeTextMarks mutated source image")
	}
	// Highlight tint inside row 1.
	if c := out.NRGBAAt(50, 18); c == white {
		t.Fatalf("expected highlight pixel tinted, got %+v", c)
	}
	// Wavy underline near y = (0.35+0.12)*120 = 56..60.
	wavyFound := false
	for y := 54; y <= 63; y++ {
		if out.NRGBAAt(50, y) != white {
			wavyFound = true
			break
		}
	}
	if !wavyFound {
		t.Fatal("expected wavy underline pixels to be rendered")
	}
	// Straight underline near y = (0.6+0.12)*120 = 86..90.
	if c := out.NRGBAAt(50, 87); c == white {
		t.Fatalf("expected underline pixel tinted, got %+v", c)
	}
	// Strikethrough near y = (0.8+0.06)*120 = 103.
	if c := out.NRGBAAt(50, 103); c == white {
		t.Fatalf("expected strikethrough pixel tinted, got %+v", c)
	}
}

func TestPinViewSelectAllCopyTextAndApplyWavyMark(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 320, 180))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			src.SetNRGBA(x, y, white)
		}
	}
	var copiedText string
	var copiedImg *image.NRGBA
	p := &Pin{
		image:       src,
		manager:     NewManager(),
		deviceScale: 1,
		zoom:        1,
		opacity:     1,
		cb: Callbacks{
			OnCopyText: func(text string) { copiedText = text },
			OnCopy:     func(img *image.NRGBA) { copiedImg = img },
		},
	}
	p.ensureSignals()
	p.ocrLines.Set(buildOCRLines([]bridge.OCRBlock{
		{Text: "还能高亮、划线", X: 0.1, Y: 0.45, W: 0.6, H: 0.14},
	}))

	// Select all and mark wavy underline.
	p.selectAllText()
	if got := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); got != "还能高亮、划线" {
		t.Fatalf("selectAllText selected %q", got)
	}
	p.addTextMark(MarkWavy)
	if len(p.marks.Peek()) != 1 || p.marks.Peek()[0].Kind != MarkWavy {
		t.Fatalf("expected 1 wavy mark, got %+v", p.marks.Peek())
	}
	rendered := p.RenderedImage()
	if rendered == src {
		t.Fatal("expected RenderedImage to composite marks onto a copy")
	}

	// Copy selected text vs copy image when nothing is selected.
	p.selectAllText()
	if sel := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()); sel != "" {
		p.cb.OnCopyText(sel)
	}
	if copiedText != "还能高亮、划线" {
		t.Fatalf("copiedText = %q", copiedText)
	}
	p.clearTextSelection()
	if selectedOCRText(p.ocrLines.Peek(), p.selection.Peek()) != "" {
		t.Fatal("expected selection cleared")
	}
	p.cb.OnCopy(p.RenderedImage())
	if copiedImg == nil || copiedImg == src {
		t.Fatal("expected rendered image copied")
	}
}

func TestPinDetachedToolbarWorksForTinyAndRotatedPinsAndWavyMark(t *testing.T) {
	// Tiny thin pin (like a 180x36 banner) must still render all toolbar controls.
	src := image.NewNRGBA(image.Rect(0, 0, 180, 36))
	m := NewManager(i18n.NewManager("zh-CN", nil))
	p := &Pin{
		image:       src,
		manager:     m,
		deviceScale: 1,
		zoom:        1,
		opacity:     1,
		cb: Callbacks{
			OnEdit:          func(*image.NRGBA) {},
			OnOCR:           func(*image.NRGBA) {},
			OnTranslate:     func(*image.NRGBA) {},
			OnSave:          func(*image.NRGBA) {},
			OnCopy:          func(*image.NRGBA) {},
			OnCopyText:      func(string) {},
			OnTranslateText: func(string) {},
		},
	}
	p.ensureSignals()
	p.ocrLines.Set(buildOCRLines([]bridge.OCRBlock{
		{Text: "还能高亮、划线", X: 0.1, Y: 0.2, W: 0.8, H: 0.6},
	}))

	// 1. Full detached toolbar shows all tools even on a tiny pin and after 90° rotation.
	w := p.toolbarWidth(false)
	bar := ui.NewTester(p.toolbarView, float32(w), float32(pinBarWinH))
	defer bar.Close()
	for _, key := range []i18n.Key{
		i18n.EditImage, i18n.PinOCR, i18n.PinTranslate,
		i18n.PinRotateCW, i18n.PinFlipH, i18n.PinCompare,
		i18n.ActionSave, i18n.ActionCopy, i18n.PinClose,
	} {
		if _, ok := bar.Find(m.tr(key)); !ok {
			t.Errorf("tiny pin toolbar missing %q", m.tr(key))
		}
	}

	// Rotate CW (180x36 -> 36x180) and verify all toolbar tools remain present.
	p.RotateCW()
	p.barRev.Set(p.barRev.Peek() + 1)
	bar.Frame()
	for _, key := range []i18n.Key{i18n.PinRotateCW, i18n.PinFlipH, i18n.PinCompare, i18n.ActionSave} {
		if _, ok := bar.Find(m.tr(key)); !ok {
			t.Errorf("rotated narrow pin toolbar missing %q", m.tr(key))
		}
	}

	// 2. Selecting text switches detached bar to selection markup bar; clicking Wavy marks text & bumps overlayRev.
	p.ocrLines.Set(buildOCRLines([]bridge.OCRBlock{
		{Text: "还能高亮、划线", X: 0.1, Y: 0.2, W: 0.8, H: 0.6},
	}))
	p.selectAllText()
	revBefore := p.overlayRev.Peek()
	p.barRev.Set(p.barRev.Peek() + 1)
	bar.Frame()
	if err := bar.Click(m.tr(i18n.PinMarkWavy)); err != nil {
		t.Fatalf("click wavy mark on detached bar failed: %v", err)
	}
	if len(p.marks.Peek()) != 1 || p.marks.Peek()[0].Kind != MarkWavy {
		t.Fatalf("expected wavy mark applied, got %+v", p.marks.Peek())
	}
	if p.overlayRev.Peek() <= revBefore {
		t.Fatalf("expected overlayRev incremented to repaint pin overlay")
	}

	// 3. Hovering toolbar must NOT rebuild barRev (which would destroy buttons & cancel clicks/tooltips).
	p.clearTextSelection()
	bar.Frame()
	revStable := p.barRev.Peek()
	p.setBarHovered(true)
	p.setBarHovered(false)
	p.setBarHovered(true)
	if p.barRev.Peek() != revStable {
		t.Fatalf("barRev changed on hover (%d -> %d); hover must never rebuild toolbar", revStable, p.barRev.Peek())
	}
}

func TestPinDirectPointerDragSelectsTextWithoutWindowDrag(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 320, 180))
	m := NewManager(i18n.NewManager("zh-CN", nil))
	p := &Pin{
		image:       src,
		manager:     m,
		deviceScale: 1,
		zoom:        1,
		opacity:     1,
		cb:          Callbacks{OnCopyText: func(string) {}},
	}
	p.ensureSignals()
	p.ocrLines.Set(buildOCRLines([]bridge.OCRBlock{
		{Text: "拖动鼠标即可选中", X: 0.1, Y: 0.4, W: 0.8, H: 0.2},
	}))

	v := ui.NewTester(p.view, 320, 180)
	defer v.Close()
	v.Frame()

	// Vision Y=0.4..0.6 -> top-left Y=0.4..0.6 -> pixels y=72..108, x=32..288.
	v.Drag(ui.Point{X: 50, Y: 90}, ui.Point{X: 240, Y: 90})
	v.Frame()

	if drags := v.WindowDrags(); drags != 0 {
		t.Fatalf("expected 0 window drags when dragging over text, got %d", drags)
	}
	got := selectedOCRText(p.ocrLines.Peek(), p.selection.Peek())
	if got == "" {
		t.Fatalf("expected non-empty text selected by pointer drag, sel=%+v", p.selection.Peek())
	}
	if !p.selectionMenuOpen.Peek() {
		t.Fatal("expected selectionMenuOpen true after pointer drag release")
	}
}
