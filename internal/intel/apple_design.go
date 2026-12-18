package intel

import (
	s "github.com/egoist/mygo/style"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Apple Design system surface, elevation, and interaction helpers
// (materials, specular rims, optical tracking, and pointer-down tactile press).

func appleAccent(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.Hex("#0A84FF")
	}
	return s.Hex("#007AFF")
}

func appleAccentHover(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.Hex("#2E96FF")
	}
	return s.Hex("#0066D6")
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
		return s.RGBA(34, 34, 38, 0.82)
	}
	return s.RGBA(255, 255, 255, 0.84)
}

func appleCardBorder(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.08)
	}
	return s.RGBA(0, 0, 0, 0.06)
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
		return s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.28)})
	}
	return s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.04)})
}

// applePress gives instant pointer-down physical feedback (Apple Design §1).
func applePress() s.Attr {
	return s.Pressed(s.Scale(0.97))
}
