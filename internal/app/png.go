package app

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func temporaryPNGDir() string { return filepath.Join(os.TempDir(), "Kairo-Clipboard") }

func cleanTemporaryCopies(dir string, now time.Time) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		name, ext := entry.Name(), filepath.Ext(entry.Name())
		imageCopy := strings.HasPrefix(name, "shot-") && ext == ".png"
		clipCopy := strings.HasPrefix(name, "clip-") && (ext == ".mp4" || ext == ".gif")
		if !imageCopy && !clipCopy {
			continue
		}
		if stat, err := entry.Info(); err == nil && stat.Mode().IsRegular() && now.Sub(stat.ModTime()) >= 24*time.Hour {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func temporaryPNG(img *image.NRGBA) (string, error) {
	dir := temporaryPNGDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("png: unsafe temporary directory")
	}
	cleanTemporaryCopies(dir, time.Now())
	f, err := os.CreateTemp(dir, "shot-*.png")
	if err != nil {
		return "", err
	}
	err = png.Encode(f, img)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// SavePNG atomically writes img as PNG with 0600 permissions into the user's
// Desktop directory (or home directory when Desktop is unavailable).
func SavePNG(img *image.NRGBA) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("png: home directory unavailable")
	}
	dir := filepath.Join(home, "Desktop")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		dir = home
	}
	return savePNGTo(img, dir)
}

func savePNGTo(img *image.NRGBA, dir string) (path string, err error) {
	if img == nil || img.Rect.Empty() {
		return "", errors.New("png: empty image")
	}
	if dir == "" {
		return "", errors.New("png: empty directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("png: create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".kairo-*.tmp")
	if err != nil {
		return "", fmt.Errorf("png: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if err = tmp.Chmod(0o600); err != nil {
		return "", fmt.Errorf("png: chmod: %w", err)
	}
	if err = png.Encode(tmp, img); err != nil {
		return "", errors.New("png: encode failed")
	}
	if err = tmp.Sync(); err != nil {
		return "", fmt.Errorf("png: sync: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return "", fmt.Errorf("png: close: %w", err)
	}
	base := "Kairo-" + time.Now().Format("20060102-150405")
	final := filepath.Join(dir, base+".png")
	for i := 1; i < 1000; i++ {
		if _, statErr := os.Stat(final); os.IsNotExist(statErr) {
			break
		}
		final = filepath.Join(dir, fmt.Sprintf("%s-%d.png", base, i))
	}
	if err = os.Rename(tmpName, final); err != nil {
		return "", fmt.Errorf("png: replace: %w", err)
	}
	if err = os.Chmod(final, 0o600); err != nil {
		return "", fmt.Errorf("png: chmod final: %w", err)
	}
	return final, nil
}
