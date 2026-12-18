package capture

import (
	"math"
	"strings"
)

// BackdropTemplate is stored in logical points and converted only on export.
type BackdropTemplate struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Gradient     bool   `json:"gradient"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Padding      int    `json:"padding"`
	Radius       int    `json:"radius"`
	ShadowBlur   int    `json:"shadowBlur"`
	ShadowOffset int    `json:"shadowOffset"`
	ShadowColor  string `json:"shadowColor"`
}

// NormalizeTemplates keeps a stable slot for each preset, including after upgrades.
func NormalizeTemplates(saved []BackdropTemplate) []BackdropTemplate {
	out := make([]BackdropTemplate, 0, len(BackdropPresets)-1)
	for _, p := range BackdropPresets[1:] {
		t := BackdropTemplate{ID: p.ID, Name: p.Name, Gradient: p.Gradient, Start: FormatHex(p.Start), End: FormatHex(p.End), Padding: 48, Radius: 16, ShadowBlur: 28, ShadowOffset: 10, ShadowColor: "#000000"}
		for _, v := range saved {
			if v.ID != p.ID {
				continue
			}
			if name := strings.TrimSpace(v.Name); name != "" {
				t.Name = name
			}
			for dst, src := range map[*string]string{&t.Start: v.Start, &t.End: v.End, &t.ShadowColor: v.ShadowColor} {
				if col, ok := ParseHexColor(src); ok {
					*dst = FormatHex(col)
				}
			}
			t.Gradient = v.Gradient
			t.Padding = min(140, max(0, v.Padding))
			t.Radius = min(40, max(0, v.Radius))
			t.ShadowBlur = min(64, max(0, v.ShadowBlur))
			t.ShadowOffset = min(32, max(0, v.ShadowOffset))
			break
		}
		out = append(out, t)
	}
	return out
}

func templateOptions(templates []BackdropTemplate, id string, scale float64) BackdropOptions {
	for _, t := range templates {
		if t.ID != id {
			continue
		}
		if scale <= 0 {
			scale = 1
		}
		px := func(v int) int { return int(math.Round(float64(v) * scale)) }
		start, _ := ParseHexColor(t.Start)
		end, _ := ParseHexColor(t.End)
		shadow, _ := ParseHexColor(t.ShadowColor)
		shadow.A = 92
		return BackdropOptions{Enabled: true, HasExplicit: true, PresetID: id, Gradient: t.Gradient, StartColor: start, EndColor: end,
			Padding: px(t.Padding), CornerRadius: px(t.Radius), ShadowRadius: px(t.ShadowBlur), ShadowOffsetY: px(t.ShadowOffset), ShadowColor: shadow}
	}
	return BackdropOptions{}
}
