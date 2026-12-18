package annotate

import (
	"os"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// SystemFontCandidates lists macOS system fonts tried, in order, for text and
// step-bubble rendering. All are resolved at render time; missing files fall
// through safely.
var SystemFontCandidates = []string{
	"/System/Library/Fonts/PingFang.ttc",
	"/System/Library/Fonts/STHeiti Light.ttc",
	"/System/Library/Fonts/STHeiti Medium.ttc",
	"/System/Library/Fonts/Hiragino Sans GB.ttc",
	"/System/Library/Fonts/Supplemental/Songti.ttc",
	"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
}

var (
	textFontOnce  sync.Once
	textFont      *opentype.Font
	systemFontOK  bool
	goRegularFont *opentype.Font
)

// TextFont returns the shared text font: a macOS system CJK-capable font when
// available, otherwise the embedded Go Regular font.
func TextFont() *opentype.Font {
	textFontOnce.Do(func() {
		for _, path := range SystemFontCandidates {
			if parsed, ok := parseFontFile(path); ok {
				textFont = parsed
				systemFontOK = true
				return
			}
		}
		textFont = loadGoFont()
	})
	return textFont
}

// UsingSystemFont reports whether a macOS system font was successfully loaded.
func UsingSystemFont() bool {
	_ = TextFont()
	return systemFontOK
}

func parseFontFile(path string) (*opentype.Font, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".ttc") || strings.HasSuffix(lower, ".otc") {
		collection, err := opentype.ParseCollection(data)
		if err != nil {
			return nil, false
		}
		for i := 0; i < collection.NumFonts(); i++ {
			if f, err := collection.Font(i); err == nil && f != nil {
				return f, true
			}
		}
		return nil, false
	}
	if f, err := opentype.Parse(data); err == nil && f != nil {
		return f, true
	}
	return nil, false
}

func loadGoFont() *opentype.Font {
	if goRegularFont != nil {
		return goRegularFont
	}
	if f, err := opentype.Parse(goregular.TTF); err == nil {
		goRegularFont = f
	}
	return goRegularFont
}

func newTextFace(size float64) (font.Face, error) {
	if size <= 0 {
		size = 16
	}
	if size > 512 {
		size = 512
	}
	parsed := TextFont()
	if parsed == nil {
		return nil, os.ErrNotExist
	}
	return opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
}
