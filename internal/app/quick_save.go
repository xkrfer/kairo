package app

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Publish the completed file atomically without overwriting a concurrent capture.
func saveUnique(dir, name string, img *image.NRGBA, quality int) (string, error) {
	if dir == "" || filepath.Base(name) != name {
		return "", errors.New("invalid output location")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	f, err := os.CreateTemp(dir, ".kairo-*"+ext)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if err = f.Close(); err != nil {
		return "", err
	}
	if err = writeImageFile(f.Name(), img, quality); err != nil {
		return "", err
	}
	for n := 1; n <= 10000; n++ {
		path := filepath.Join(dir, name)
		if n > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, n, ext))
		}
		err = os.Link(f.Name(), path)
		if !os.IsExist(err) {
			return path, err
		}
	}
	return "", errors.New("too many matching images")
}

// Resolve the recording name at selection time, using the same template and
// directory as captures. Swift chooses the extension and publishes exclusively.
func recordingPath(o OutputConfig, now time.Time) string {
	dir := expandHomePath(o.QuickSaveDir)
	name := FormatSaveFilename(o.FilenameTemplate, now)
	if !filepath.IsAbs(dir) || filepath.Base(name) != name || strings.ContainsRune(dir+name, 0) {
		return ""
	}
	ext := filepath.Ext(name)
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".heic", ".mp4", ".gif":
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || strings.HasPrefix(name, ".") {
		return ""
	}
	return filepath.Join(dir, name+".mp4")
}
