package intel

import (
	s "github.com/egoist/mygo/style"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Apple Design system surface, elevation, and interaction helpers
// (materials, specular rims, optical tracking, and pointer-down tactile press).

func appleAccent(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.Hex("#3B8BFF")
	}
	return s.Hex("#2B7CFF")
}

func appleAccentHover(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.Hex("#5EA2FF")
	}
	return s.Hex("#1A66E8")
}

// appleGlassRim returns the subtle specular border that catches light on
// translucent macOS VibrancyPopover surfaces.
func appleGlassRim(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.14)
	}
	return s.RGBA(255, 255, 255, 0.52)
}

// appleCardSurface returns a high-contrast content card surface placed on top
// of a translucent VibrancyPopover window (never stacking light glass on glass).
func appleCardSurface(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(30, 34, 43, 0.90)
	}
	return s.RGBA(255, 255, 255, 0.92)
}

func appleCardBorder(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.10)
	}
	return s.RGBA(15, 23, 42, 0.08)
}

func appleQuoteSurface(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.06)
	}
	return s.RGBA(0, 0, 0, 0.04)
}

func appleSegmentTrack(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.08)
	}
	return s.RGBA(0, 0, 0, 0.055)
}

func appleSegmentActive(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.17)
	}
	return s.RGB(255, 255, 255)
}

func appleSegmentShadow(tk *theme.Tokens) s.Attr {
	if tk.Dark {
		return s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.35)})
	}
	return s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.09)},
		s.BoxShadow{Y: 0, Blur: 1, Color: s.RGBA(0, 0, 0, 0.05)},
	)
}

func appleCardShadow(tk *theme.Tokens) s.Attr {
	if tk.Dark {
		return s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.34)})
	}
	return s.Shadow(
		s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(15, 23, 42, 0.07)},
		s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(15, 23, 42, 0.04)},
	)
}

// applePress gives instant pointer-down physical feedback (Apple Design §1).
func applePress() s.Attr {
	return s.Pressed(s.Scale(0.97))
}
