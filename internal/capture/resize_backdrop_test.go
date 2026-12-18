package capture

import (
	"image"
	"image/color"
	"testing"
)

func TestResizeScalePercent(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 120, B: 240, A: 255})
		}
	}
	half := ResizeScalePercent(img, 50)
	if half.Rect.Dx() != 50 || half.Rect.Dy() != 30 {
		t.Fatalf("half size = %dx%d, want 50x30", half.Rect.Dx(), half.Rect.Dy())
	}
	got := half.NRGBAAt(25, 15)
	if got.R != 20 || got.G != 120 || got.B != 240 || got.A != 255 {
		t.Fatalf("pixel = %+v, want solid blue", got)
	}
}

func TestApplyBackdropAddsPaddingAndGradient(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 80; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	out := ApplyBackdrop(img, BackdropOptions{PresetID: "ocean", Padding: 20, CornerRadius: 10, ShadowRadius: 12})
	if out.Rect.Dx() != 120 || out.Rect.Dy() != 90 {
		t.Fatalf("backdrop size = %dx%d, want 120x90", out.Rect.Dx(), out.Rect.Dy())
	}
	// Center pixel must still be white from the screenshot.
	center := out.NRGBAAt(60, 45)
	if center.R < 250 || center.G < 250 || center.B < 250 {
		t.Fatalf("center pixel = %+v, want white", center)
	}
	// Top-left corner must match the ocean gradient start color.
	corner := out.NRGBAAt(0, 0)
	if corner.B < 200 || corner.R > 80 {
		t.Fatalf("corner pixel = %+v, want ocean blue", corner)
	}
}

func TestApplyBackdropCustomSolidAndShadow(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	c, ok := ParseHexColor("#10B981")
	if !ok || c.R != 0x10 || c.G != 0xB9 || c.B != 0x81 {
		t.Fatalf("ParseHexColor = %+v, ok=%v", c, ok)
	}
	out := ApplyBackdrop(img, BackdropOptions{
		Enabled:       true,
		Gradient:      false,
		StartColor:    c,
		Padding:       16,
		CornerRadius:  8,
		ShadowRadius:  12,
		ShadowOffsetY: 6,
		ShadowColor:   color.NRGBA{R: 30, G: 27, B: 75, A: 110},
		HasExplicit:   true,
	})
	if out.Rect.Dx() != 72 || out.Rect.Dy() != 72 {
		t.Fatalf("custom backdrop size = %dx%d, want 72x72", out.Rect.Dx(), out.Rect.Dy())
	}
	if got := out.NRGBAAt(0, 0); got != c {
		t.Fatalf("corner = %+v, want %+v", got, c)
	}
}
func TestTemplateExportUsesPhysicalScaleAndExplicitZero(t *testing.T) {
	templates := NormalizeTemplates(nil)
	templates[0].Padding = 8
	templates[0].ShadowBlur = 0
	templates[0].Start = "#123456"
	templates[0].Gradient = false
	opts := templateOptions(templates, templates[0].ID, 2)
	img := image.NewNRGBA(image.Rect(0, 0, 50, 30))
	got := ApplyBackdrop(img, opts)
	if got.Bounds().Dx() != 82 || got.Bounds().Dy() != 62 || got.NRGBAAt(0, 0).R != 0x12 || opts.ShadowRadius != 0 {
		t.Fatalf("unexpected template export: %v %+v", got.Bounds(), opts)
	}
	if templateOptions(templates, "none", 2).Enabled {
		t.Fatal("none must bypass rendering")
	}
}
