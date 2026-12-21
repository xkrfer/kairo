package settings

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/spacing"
)

// Unified Settings layout metrics and design tokens.
const (
	tcSidebarWidth    float32 = 228
	tcSidebarRowInset float32 = spacing.Group
	tcHeaderHeight    float32 = 52
	tcPanePadX        float32 = spacing.Section
	tcCardRadius      float32 = 10
	tcCardPadX        float32 = spacing.Panel
	tcCardPadY        float32 = spacing.Group
	tcControlHeight   float32 = 28
	tcRowIconTile     float32 = 22
	tcRowIconGlyph    float32 = 13
	tcFormLabelWidth  float32 = 104
	tcControlWidth    float32 = 220
	tcActionBtnWidth  float32 = 88
)

// macOS icon tile palette + single system accent color for interactive controls.
var (
	macBlue   = s.Hex("#0B6BF5")
	macSky    = s.Hex("#1B9BE0")
	macTeal   = s.Hex("#12B2A0")
	macGreen  = s.Hex("#2DBB49")
	macOrange = s.Hex("#FF8600")
	macPink   = s.Hex("#F52E57")
	macPurple = s.Hex("#A235DB")
	macIndigo = s.Hex("#5451E0")
	macSlate  = s.Hex("#8E8E93")
	macDark   = s.Hex("#3A3A3E")

	accentBlueLight = s.Hex("#007AFF")
	accentBlueDark  = s.Hex("#0A84FF")
)

var tinycastTheme = newTinycastTheme()

func newTinycastTheme() *theme.Config {
	light := *theme.Default().Tokens(false)
	light.Primary = accentBlueLight
	light.PrimaryHover = s.Hex("#0066D6")
	light.PrimaryActive = s.Hex("#0055B3")
	light.PrimaryForeground = s.RGB(255, 255, 255)
	light.Info = accentBlueLight
	light.BgBase = s.Hex("#FFFFFF")
	light.BgContainer = s.Hex("#FFFFFF")
	light.BgLayout = s.Hex("#F6F6F7")
	light.BgElevated = s.Hex("#FFFFFF")
	light.Border = s.RGBA(0, 0, 0, 0.11)
	light.BorderSecondary = s.RGBA(0, 0, 0, 0.06)
	light.Split = s.RGBA(0, 0, 0, 0.07)
	light.BorderRadius = 8
	light.BorderRadiusSM = 6

	dark := *theme.Default().Tokens(true)
	dark.Primary = accentBlueDark
	dark.PrimaryHover = s.Hex("#3399FF")
	dark.PrimaryActive = s.Hex("#0070E0")
	dark.PrimaryForeground = s.RGB(255, 255, 255)
	dark.Info = accentBlueDark
	dark.BgBase = s.Hex("#1E1E1F")
	dark.BgContainer = s.Hex("#1E1E1F")
	dark.BgLayout = s.Hex("#262628")
	dark.BgElevated = s.Hex("#2C2C2E")
	dark.Border = s.RGBA(255, 255, 255, 0.14)
	dark.BorderSecondary = s.RGBA(255, 255, 255, 0.08)
	dark.Split = s.RGBA(255, 255, 255, 0.08)
	dark.BorderRadius = 8
	dark.BorderRadiusSM = 6

	return theme.NewConfig(light, dark)
}

func applyAppearance(mode string) {
	switch mode {
	case app.AppearanceLight:
		ui.Current().SetTheme(tinycastTheme.Theme(false))
	case app.AppearanceDark:
		ui.Current().SetTheme(tinycastTheme.Theme(true))
	default:
		tinycastTheme.Apply()
	}
}

func surfaceCardBg(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.04)
	}
	return s.Hex("#F8F8F9")
}

func surfaceCardBorder(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.07)
	}
	return s.RGBA(0, 0, 0, 0.06)
}

func sidebarTintBg(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(24, 24, 26, 0.82)
	}
	return s.RGBA(245, 245, 247, 0.84)
}

func sidebarActiveBg(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(10, 132, 255, 0.16)
	}
	return s.RGBA(0, 122, 255, 0.10)
}
