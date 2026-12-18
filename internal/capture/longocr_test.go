package capture

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestVisionCodeAcrossStrips(t *testing.T) {
	if os.Getenv("KAIRO_VISION_REPLAY") != "1" {
		t.Skip("requires local Vision")
	}
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 32, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = face.Close() }()
	im := image.NewNRGBA(image.Rect(0, 0, 860, 2880))
	draw.Draw(im, im.Rect, image.White, image.Point{}, draw.Src)
	for i, y := range []int{120, 970, 1930, 2750} {
		d := font.Drawer{Dst: im, Src: image.Black, Face: face, Dot: fixed.P(36+77*(i%2), y)}
		d.DrawString(fmt.Sprintf("cacheKey%d = fetchData()", 100+i))
	}
	res, err := bridge.RecognizeCode(t.Context(), im)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(ocr.CodeLines(res.Blocks, 860, 2880), "\n")
	t.Logf("code: %q", lines)
	if len(lines) != 4 {
		t.Fatal(lines)
	}
	for i, line := range lines {
		if !strings.Contains(line, fmt.Sprintf("cacheKey%d", 100+i)) || (i%2 == 1) != strings.HasPrefix(line, "    ") {
			t.Fatal(line)
		}
	}
}

func TestVisionMixedSeams(t *testing.T) {
	if os.Getenv("KAIRO_VISION_REPLAY") != "1" {
		t.Skip("requires local Vision and Swift")
	}
	path := filepath.Join(t.TempDir(), "table.png")
	if out, err := exec.Command("swift", "testdata/mixed.swift", path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	im, err := bridge.ReadImageFile(t.Context(), path, 32<<20)
	if err != nil {
		t.Fatal(err)
	}
	result, err := bridge.RecognizeImage(t.Context(), im)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Barcodes) != 1 || result.Barcodes[0] != "Kairo seam 3840" {
		t.Fatal(result.CodeBounds)
	}
	layout := ocr.Analyze(result.Blocks, 880, 4800)
	rows := strings.Split(layout.TSV, "\n")
	if len(rows) != 13 || !strings.Contains(rows[6], "\t\t1006") || !strings.Contains(layout.Lines, "项目") || !strings.Contains(layout.Lines, "Kairo") {
		t.Fatalf("incorrect table: %q\n%q", layout.TSV, layout.Lines)
	}
}

// Opt in because recognition models and their exact output vary by OS release.
func TestVisionLongCapture(t *testing.T) {
	if os.Getenv("KAIRO_VISION_REPLAY") != "1" {
		t.Skip("set KAIRO_VISION_REPLAY=1 to replay against local Vision")
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{24, 16} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = face.Close() }()
			im := image.NewNRGBA(image.Rect(0, 0, 960, 19200))
			for _, seams := range []bool{false, true} {
				draw.Draw(im, im.Rect, image.White, image.Point{}, draw.Src)
				var want []string
				for i := 0; i < 200; i++ {
					y := i*96 + 56
					text := fmt.Sprintf("Project report number %d", 1000+i)
					if seams {
						if i == 0 || i >= 20 {
							continue
						}
						text = "owner@example.org"
						y = 960*i + size/3 + i%7 - 3
					}
					want = append(want, text)
					d := font.Drawer{Dst: im, Src: image.Black, Face: face, Dot: fixed.P(30, y)}
					d.DrawString(text)
				}
				result, err := bridge.RecognizeImage(context.Background(), im)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Blocks) != len(want) {
					t.Fatalf("got %d lines, want %d", len(result.Blocks), len(want))
				}
				for i, b := range result.Blocks {
					if strings.TrimSpace(b.Text) != want[i] {
						t.Fatalf("line %d: %q", i, b.Text)
					}
				}
			}
		})
	}
	t.Run("horizontal", func(t *testing.T) {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 28, DPI: 72})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = face.Close() }()
		im := image.NewNRGBA(image.Rect(0, 0, 9600, 480))
		draw.Draw(im, im.Rect, image.White, image.Point{}, draw.Src)
		for i := 1; i < 10; i++ {
			d := font.Drawer{Dst: im, Src: image.Black, Face: face, Dot: fixed.P(i*960-165, 210)}
			d.DrawString("owner@example.org")
		}
		result, err := bridge.RecognizeImage(context.Background(), im)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Blocks) != 9 {
			t.Fatal(result.Blocks)
		}
	})
}
