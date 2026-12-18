package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTemporaryPNGExpiry(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	path, err := temporaryPNG(image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("temporary PNG is not private", err)
	}
	other := filepath.Join(filepath.Dir(path), "other.png")
	if err = os.WriteFile(other, nil, 0600); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(filepath.Dir(path), "clip-test.mp4")
	if err = os.WriteFile(clip, nil, 0600); err != nil {
		t.Fatal(err)
	}
	cleanTemporaryCopies(filepath.Dir(path), info.ModTime().Add(23*time.Hour))
	if _, err = os.Stat(clip); err != nil {
		t.Fatal("fresh video removed", err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("fresh PNG removed", err)
	}
	cleanTemporaryCopies(filepath.Dir(path), info.ModTime().Add(25*time.Hour))
	if _, err = os.Stat(clip); !os.IsNotExist(err) {
		t.Fatal("expired video retained", err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired PNG retained", err)
	}
	if _, err = os.Stat(other); err != nil {
		t.Fatal("unrelated file removed", err)
	}
}

func TestSavePNGAtomicPermissionsAndContent(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	dir := t.TempDir()
	path, err := savePNGTo(img, dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(path) != ".png" {
		t.Fatalf("path = %q", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds().Dx() != 4 || decoded.Bounds().Dy() != 4 {
		t.Fatalf("decoded bounds = %v", decoded.Bounds())
	}
}
