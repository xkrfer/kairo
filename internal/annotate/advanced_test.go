package annotate

import (
	"image"
	"image/color"
	"os"
	"testing"
)

func TestCommandStackUpdateDeleteAndCopyUndoRedo(t *testing.T) {
	stack := NewCommandStack()
	rect := Annotation{Kind: KindRect, Start: Point{10, 10}, End: Point{60, 50}, Style: sampleStyle(color.NRGBA{R: 255, A: 255})}
	id1 := stack.Add(rect)
	if id1 == "" {
		t.Fatal("Add must return assigned ID")
	}
	// Update (move) as a single undoable command.
	moved := Translate(rect, 20, 15)
	if !stack.Update(id1, moved) {
		t.Fatal("Update failed")
	}
	got, _ := stack.Get(id1)
	if got.Start.X != 30 || got.Start.Y != 25 {
		t.Fatalf("moved start = %+v", got.Start)
	}
	if !stack.Undo() || stack.Items()[0].Start.X != 10 {
		t.Fatal("undo move failed")
	}
	if !stack.Redo() || stack.Items()[0].Start.X != 30 {
		t.Fatal("redo move failed")
	}
	// Property update.
	recolored := moved
	recolored.Style.Color = color.NRGBA{G: 255, A: 255}
	recolored.Style.LineWidth = 12
	if !stack.Update(id1, recolored) {
		t.Fatal("property update failed")
	}
	if got, _ := stack.Get(id1); got.Style.LineWidth != 12 || got.Style.Color.G != 255 {
		t.Fatalf("property update not applied: %+v", got.Style)
	}
	if !stack.Undo() || stack.Items()[0].Style.LineWidth != 4 {
		t.Fatal("undo property update failed")
	}
	// Option-drag copy: translated duplicate with fresh ID is undoable.
	id2 := stack.Add(Translate(rect, 100, 0))
	if id2 == "" || id2 == id1 {
		t.Fatalf("duplicate id = %q, original = %q", id2, id1)
	}
	if stack.Len() != 2 {
		t.Fatalf("len after duplicate = %d", stack.Len())
	}
	if !stack.Undo() || stack.Len() != 1 {
		t.Fatal("undo duplicate failed")
	}
	// Delete middle annotation and undo restores original index.
	stack = NewCommandStack()
	a := stack.Add(Annotation{Kind: KindRect, Start: Point{1, 1}, End: Point{5, 5}})
	b := stack.Add(Annotation{Kind: KindLine, Start: Point{2, 2}, End: Point{8, 8}})
	stack.Add(Annotation{Kind: KindStep, Start: Point{20, 20}, StepNumber: 1})
	if !stack.Delete(b) {
		t.Fatal("Delete failed")
	}
	if stack.Len() != 2 || stack.Items()[0].ID != a {
		t.Fatalf("after delete len=%d items=%+v", stack.Len(), stack.Items())
	}
	if !stack.Undo() || stack.Len() != 3 || stack.Items()[1].ID != b {
		t.Fatal("undo delete did not restore original index")
	}
	if !stack.Redo() || stack.Len() != 2 {
		t.Fatal("redo delete failed")
	}
}

func TestHitTestTopmostAndShapes(t *testing.T) {
	rect := Annotation{ID: "r", Kind: KindRect, Start: Point{10, 10}, End: Point{60, 60}, Style: sampleStyle(color.NRGBA{A: 255})}
	step := Annotation{ID: "s", Kind: KindStep, Start: Point{35, 35}, StepNumber: 1, Style: Style{Color: color.NRGBA{R: 255, A: 255}, FontSize: 20}}
	hit, ok := HitTest([]Annotation{rect, step}, Point{35, 35}, 2)
	if !ok || hit.ID != "s" {
		t.Fatalf("topmost hit = %+v ok=%v, want step", hit, ok)
	}
	if hit, ok := HitTest([]Annotation{rect, step}, Point{12, 12}, 2); !ok || hit.ID != "r" {
		t.Fatalf("rect hit = %+v ok=%v", hit, ok)
	}
	if _, ok := HitTest([]Annotation{rect, step}, Point{200, 200}, 2); ok {
		t.Fatal("blank area must not hit")
	}
	rotated := rect
	rotated.Rotation = 45
	if _, ok := HitTest([]Annotation{rotated}, Point{50, 35}, 1); !ok {
		t.Fatal("rotated rect hit test failed")
	}
}

func TestHighlighterAlphaCompositeAndStepBubble(t *testing.T) {
	base := testBase(200, 120)
	// Make a stripe of varying base colors under the highlighter path.
	for x := 20; x < 120; x++ {
		c := color.NRGBA{R: uint8(x * 2), G: uint8(255 - x), B: 40, A: 255}
		base.SetNRGBA(x, 40, c)
	}
	high := Annotation{
		ID: "h", Kind: KindHighlighter,
		Points: []Point{{20, 40}, {120, 40}},
		Style:  Style{Color: color.NRGBA{R: 255, G: 230, B: 0, A: 96}, LineWidth: 20},
	}
	out := Composite(base, []Annotation{high})
	p1 := out.NRGBAAt(30, 40)
	p2 := out.NRGBAAt(110, 40)
	base1 := base.NRGBAAt(30, 40)
	if p1 == base1 {
		t.Fatal("highlighter did not change pixels")
	}
	if p1 == p2 {
		t.Fatal("highlighter appears opaque; base variation was lost")
	}
	// Alpha blend must still let the base blue channel show through.
	if p1.B >= base1.B || p1.B == 0 {
		t.Fatalf("highlighter blend looks wrong: base=%+v out=%+v", base1, p1)
	}

	step := Annotation{
		ID: "step", Kind: KindStep, StepNumber: 2, Start: Point{160, 60},
		Style: Style{Color: color.NRGBA{R: 220, G: 40, B: 40, A: 255}, FontSize: 24},
	}
	out2 := Composite(base, []Annotation{step})
	if countChanged(base, out2, image.Rect(140, 40, 180, 80)) == 0 {
		t.Fatal("step bubble produced no pixels")
	}
	if stack := NewCommandStack(); stack.NextStepNumber() != 1 {
		t.Fatal("empty stack next step must be 1")
	} else {
		stack.Add(step)
		if stack.NextStepNumber() != 3 {
			t.Fatalf("next step = %d, want 3", stack.NextStepNumber())
		}
	}
}

func TestRotatedRectAndEllipseCompositeDiffer(t *testing.T) {
	base := testBase(180, 140)
	for _, kind := range []Kind{KindRect, KindEllipse} {
		plain := Annotation{ID: "p", Kind: kind, Start: Point{50, 40}, End: Point{130, 90}, Style: sampleStyle(color.NRGBA{R: 255, A: 255})}
		rotated := plain
		rotated.ID = "r"
		rotated.Rotation = 35
		outPlain := Composite(base, []Annotation{plain})
		outRot := Composite(base, []Annotation{rotated})
		if countChanged(outPlain, outRot, image.Rect(0, 0, 180, 140)) == 0 {
			t.Fatalf("%s rotation produced identical image", kind)
		}
		b := rotated.Bounds()
		if b.W <= 0 || b.H <= 0 || b.W > 120 || b.H > 120 {
			t.Fatalf("%s rotated bounds unexpected: %+v", kind, b)
		}
	}
}

func TestCJKTextRenderDoesNotCrashAndDrawsGlyphs(t *testing.T) {
	base := testBase(360, 120)
	ann := Annotation{
		ID: "cjk", Kind: KindText, Start: Point{12, 16}, Text: "中文标注测试 Hello 世界",
		Style: Style{Color: color.NRGBA{R: 0, G: 0, B: 0, A: 255}, FontSize: 28},
	}
	out := Composite(base, []Annotation{ann})
	if out == nil || out.Rect.Dx() != 360 || out.Rect.Dy() != 120 {
		t.Fatalf("unexpected CJK composite output: %v", out)
	}
	b := ann.Bounds()
	rect := image.Rect(int(b.X), int(b.Y), int(b.X+b.W)+4, int(b.Y+b.H)+4)
	if countChanged(base, out, rect) == 0 {
		t.Fatal("CJK text produced no pixel changes")
	}
	if TextFont() == nil {
		t.Fatal("text font loader returned nil")
	}
	hasSystemCandidate := false
	for _, path := range SystemFontCandidates {
		if _, err := os.Stat(path); err == nil {
			hasSystemCandidate = true
			break
		}
	}
	if hasSystemCandidate && !UsingSystemFont() {
		t.Fatal("system font candidates exist but loader fell back to Go Regular")
	}
	if _, ok := parseFontFile("/definitely/missing/font.ttc"); ok {
		t.Fatal("missing font must not parse")
	}
}

func TestResizeRectAndArrowAndText(t *testing.T) {
	rect := Annotation{
		Kind:  KindRect,
		Start: Point{X: 10, Y: 20},
		End:   Point{X: 110, Y: 120},
	}
	resized := Resize(rect, HandleBR, Point{X: 210, Y: 180})
	if resized.Start.X != 10 || resized.Start.Y != 20 || resized.End.X != 210 || resized.End.Y != 180 {
		t.Fatalf("rect resize = %+v -> %+v", resized.Start, resized.End)
	}

	arrow := Annotation{
		Kind:  KindArrow,
		Start: Point{X: 10, Y: 10},
		End:   Point{X: 50, Y: 50},
	}
	movedEnd := Resize(arrow, HandleEnd, Point{X: 90, Y: 120})
	if movedEnd.End.X != 90 || movedEnd.End.Y != 120 || movedEnd.Start.X != 10 {
		t.Fatalf("arrow resize = %+v -> %+v", movedEnd.Start, movedEnd.End)
	}

	txt := Annotation{
		Kind:  KindText,
		Start: Point{X: 10, Y: 10},
		Text:  "Hello",
		Style: Style{FontSize: 20},
	}
	bigger := Resize(txt, HandleBR, Point{X: 200, Y: 100})
	if bigger.Style.FontSize <= txt.Style.FontSize {
		t.Fatalf("text resize did not grow font size: %v", bigger.Style.FontSize)
	}
}

func TestEraseInpaintingRemovesDarkTextOnLightBackground(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 60, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 60; x++ {
			c := color.NRGBA{R: 240, G: 242, B: 245, A: 255}
			if x >= 20 && x < 40 && y >= 15 && y < 25 {
				c = color.NRGBA{R: 10, G: 10, B: 10, A: 255}
			}
			base.SetNRGBA(x, y, c)
		}
	}
	out := Composite(base, []Annotation{{
		Kind:  KindErase,
		Start: Point{X: 18, Y: 13},
		End:   Point{X: 42, Y: 27},
	}})
	got := out.NRGBAAt(30, 20)
	if got.R < 235 || got.G < 237 || got.B < 240 {
		t.Fatalf("erased center = %+v, want near (240,242,245)", got)
	}
}
