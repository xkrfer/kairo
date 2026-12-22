package annotate

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/xkrfer/kairo/internal/bridge"
)

func TestPixPinNewAnnotationToolsComposite(t *testing.T) {
	base := testBase(320, 240)
	ctrl := Point{X: 140, Y: 40}
	items := []Annotation{
		{
			ID: "poly-solid", Kind: KindPolyline,
			Points: []Point{{20, 20}, {60, 45}, {95, 25}},
			Style:  sampleStyle(color.NRGBA{R: 255, G: 60, B: 60, A: 255}),
		},
		{
			ID: "poly-wavy", Kind: KindPolyline, LineStyle: LineWavy,
			Points: []Point{{20, 70}, {100, 70}},
			Style:  sampleStyle(color.NRGBA{R: 30, G: 130, B: 255, A: 255}),
		},
		{
			ID: "arrow-curved", Kind: KindArrow, ArrowStyle: ArrowDouble,
			Start: Point{110, 90}, End: Point{190, 90}, CurvePoint: &ctrl,
			Style: sampleStyle(color.NRGBA{R: 240, G: 50, B: 50, A: 255}),
		},
		{
			ID: "rect-filled-round", Kind: KindRect, ShapeMode: ShapeFilled, CornerRadius: 10,
			Start: Point{20, 110}, End: Point{90, 155},
			Style: sampleStyle(color.NRGBA{R: 16, G: 185, B: 129, A: 220}),
		},
		{
			ID: "ellipse-dashed", Kind: KindEllipse, ShapeMode: ShapeDashed,
			Start: Point{110, 110}, End: Point{180, 155},
			Style: sampleStyle(color.NRGBA{R: 245, G: 158, B: 11, A: 255}),
		},
		{
			ID: "magnifier", Kind: KindMagnifier, MagnifierShape: MagnifierCircle, MagnifierZoom: 2.0,
			Start: Point{220, 140}, End: Point{270, 175},
			LoupeCenter: Point{X: 250, Y: 70}, LoupeRadius: 42,
			ShowConnector: true, ShowShadow: true,
			Style: Style{Color: color.NRGBA{R: 239, G: 68, B: 68, A: 255}, LineWidth: 3},
		},
		{
			ID: "watermark", Kind: KindWatermark, WatermarkLayout: WatermarkCorner, WatermarkOpacity: 140,
			Start: Point{0, 0}, End: Point{320, 240},
			Text:  "Kairo {date}",
			Style: Style{Color: color.NRGBA{R: 30, G: 41, B: 59, A: 255}, FontSize: 18},
		},
		{
			ID: "text-bg", Kind: KindText, TextBg: true, TextBold: true,
			Start: Point{20, 175}, Text: "Confirm",
			Style: Style{Color: color.NRGBA{R: 239, G: 68, B: 68, A: 255}, FontSize: 18},
		},
		{
			ID: "step-arrow", Kind: KindStep, StepStyle: StepArrow, StepNumber: 3,
			Start: Point{150, 195}, End: Point{185, 210},
			Style: Style{Color: color.NRGBA{R: 43, G: 124, B: 255, A: 255}, FontSize: 22},
		},
		{
			ID: "mosaic-lowpoly", Kind: KindMosaic, MosaicStyle: MosaicLowPoly, BlockSize: 10,
			Start: Point{210, 190}, End: Point{290, 225},
		},
		{
			ID: "mosaic-brush", Kind: KindMosaic, MosaicStyle: MosaicPixel, BlockSize: 8,
			Points: []Point{{20, 215}, {80, 215}},
			Style:  Style{LineWidth: 16},
		},
	}

	for _, ann := range items {
		out := Composite(base, []Annotation{ann})
		if countChanged(base, out, image.Rect(0, 0, 320, 240)) == 0 {
			t.Errorf("annotation %s (%s) produced no visible pixel changes", ann.ID, ann.Kind)
		}
	}
}

func TestMagnifierHitTestAndLoupeMove(t *testing.T) {
	mag := Annotation{
		ID: "mag1", Kind: KindMagnifier,
		Start: Point{200, 160}, End: Point{250, 190},
		LoupeCenter: Point{100, 80}, LoupeRadius: 40,
		MagnifierZoom: 2.0, ShowConnector: true,
	}
	if _, ok := HitTest([]Annotation{mag}, Point{100, 80}, 2); !ok {
		t.Fatal("expected hit on magnifier loupe center")
	}
	if _, ok := HitTest([]Annotation{mag}, Point{225, 175}, 2); !ok {
		t.Fatal("expected hit on magnifier source box")
	}
	moved := Resize(mag, HandleLoupe, Point{140, 110})
	if moved.LoupeCenter.X != 140 || moved.LoupeCenter.Y != 110 {
		t.Fatalf("unexpected loupe center after resize: %+v", moved.LoupeCenter)
	}
	if moved.Start != mag.Start || moved.End != mag.End {
		t.Fatal("moving loupe must not alter source box")
	}
}

func TestEllipticalSpotlightAndDim(t *testing.T) {
	base := testBase(160, 120)
	spot := Annotation{
		ID: "spot", Kind: KindSpotlight,
		SpotlightShape: SpotlightEllipse, SpotlightDim: 180,
		Start: Point{40, 30}, End: Point{120, 90},
	}
	out := Composite(base, []Annotation{spot})
	// Center of ellipse remains un-dimmed.
	if out.NRGBAAt(80, 60) != base.NRGBAAt(80, 60) {
		t.Fatal("center of elliptical spotlight should remain unchanged")
	}
	// Corner outside ellipse must be dimmed.
	if out.NRGBAAt(5, 5) == base.NRGBAAt(5, 5) {
		t.Fatal("area outside elliptical spotlight should be dimmed")
	}
}

func TestAutoMosaicDetectsSensitiveEntities(t *testing.T) {
	res := bridge.OCRResult{
		Blocks: []bridge.OCRBlock{
			{Text: "Phone +86 13812345678 ok", X: 0.1, Y: 0.7, W: 0.5, H: 0.08},
			{Text: "Mail linxia@example.com", X: 0.1, Y: 0.5, W: 0.5, H: 0.08},
			{Text: "IP 192.168.1.24 · 10:32", X: 0.1, Y: 0.3, W: 0.5, H: 0.08},
			{Text: "Visit https://pixpin.com/zh-hans/", X: 0.1, Y: 0.1, W: 0.6, H: 0.08},
			{Text: "Normal harmless text", X: 0.1, Y: 0.85, W: 0.4, H: 0.06},
		},
		CodeBounds: []bridge.OCRBlock{
			{X: 0.75, Y: 0.2, W: 0.15, H: 0.2},
		},
	}
	masks := DetectSensitiveRegions(res, 1000, 500, DefaultAutoMosaicOptions())
	if len(masks) != 5 {
		t.Fatalf("detected %d masks, want 5: %+v", len(masks), masks)
	}
	cats := map[string]bool{}
	for _, m := range masks {
		cats[m.AutoCategory] = true
		b := m.Bounds()
		if b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 {
			t.Fatalf("invalid mask bounds %+v for %s", b, m.AutoCategory)
		}
	}
	for _, want := range []string{"phone", "email", "ip", "url", "qr"} {
		if !cats[want] {
			t.Errorf("missing auto-mosaic category %q", want)
		}
	}
}

func TestExpandWatermarkText(t *testing.T) {
	now := time.Date(2026, 12, 22, 11, 30, 0, 0, time.UTC)
	if got := ExpandWatermarkText("Draft {date} {time}", now); got != "Draft 2026-12-22 11:30" {
		t.Fatalf("got %q", got)
	}
}
