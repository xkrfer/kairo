package settings

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
)

// Tinycast-aligned Settings metrics (from Tinycast DesignSystem/Theme.swift).
const (
	tcSidebarWidth    float32 = 232
	tcSidebarRowInset float32 = 8
	tcHeaderHeight    float32 = 52
	tcCardRadius      float32 = 10
	tcRowIconTile     float32 = 22
	tcRowIconGlyph    float32 = 13
	tcFeatureIconTile float32 = 34
	tcFeatureGlyph    float32 = 18
)

// Tinycast IconTile palette (from Theme.swift IconTile.fill).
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

	// System accent blue for active sidebar selection, switches, and primary actions.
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
		return s.RGBA(255, 255, 255, 0.045)
	}
	return s.Hex("#F7F7F8")
}

func surfaceCardBorder(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(255, 255, 255, 0.08)
	}
	return s.RGBA(0, 0, 0, 0.06)
}

func sidebarTintBg(tk *theme.Tokens) s.Color {
	if tk.Dark {
		return s.RGBA(24, 24, 26, 0.78)
	}
	return s.RGBA(244, 244, 246, 0.80)
}
