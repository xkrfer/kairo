package subtitle

import (
	"encoding/hex"
	"strings"

	"github.com/xkrfer/kairo/internal/intel/asr"
)

type Config struct {
	ASR         asr.Config `json:"asr"`
	Application string     `json:"application,omitempty"`
	Polish      bool       `json:"polish"`
	PolishModel string     `json:"polishModel,omitempty"`
	Prompt      string     `json:"prompt,omitempty"`
	Translator  string     `json:"translator,omitempty"`
	Target      string     `json:"target"`
	Style       Style      `json:"style"`
}

// Style is also the complete set of preferences safe to send to the native view.
type Style struct {
	Mode             string `json:"mode"`
	OriginalSize     int    `json:"originalSize"`
	TranslationSize  int    `json:"translationSize"`
	OriginalColor    string `json:"originalColor"`
	TranslationColor string `json:"translationColor"`
	BackgroundColor  string `json:"backgroundColor"`
	Opacity          int    `json:"opacity"`
	Reverse          bool   `json:"reverse"`
	Outline          bool   `json:"outline"`
	Bold             bool   `json:"bold"`
}

func DefaultConfig() Config {
	return Config{ASR: asr.Config{Provider: asr.Apple, AppleLocale: asr.DefaultAppleLocale, Endpoint: asr.DefaultEndpoint, Model: asr.DefaultModel}, Target: "zh-CN",
		Style: Style{Mode: "both", OriginalSize: 20, TranslationSize: 26, OriginalColor: "#FFFFFF", TranslationColor: "#FFEBAD", BackgroundColor: "#060C14", Opacity: 64, Outline: true}}
}

func (c Config) Normalize() Config {
	def := DefaultConfig()
	if c.ASR.Provider == "" {
		c.ASR.Provider = asr.Apple
	}
	c.ASR.AppleLocale = strings.TrimSpace(c.ASR.AppleLocale)
	if c.ASR.AppleLocale == "" {
		c.ASR.AppleLocale = asr.DefaultAppleLocale
	}
	c.ASR.Endpoint = strings.TrimSpace(c.ASR.Endpoint)
	c.ASR.Model = strings.TrimSpace(c.ASR.Model)
	c.ASR.APIKey = strings.TrimSpace(c.ASR.APIKey)
	c.ASR.Language = strings.ToLower(strings.TrimSpace(c.ASR.Language))
	if c.ASR.Language == "auto" {
		c.ASR.Language = ""
	}
	c.Application = strings.TrimSpace(c.Application)
	if c.ASR.Endpoint == "" {
		c.ASR.Endpoint = def.ASR.Endpoint
		c.ASR.APIKey = ""
	}
	if c.ASR.Model == "" {
		c.ASR.Model = def.ASR.Model
	}
	if c.Style == (Style{}) {
		c.Style = def.Style
	}
	s := &c.Style
	if s.Mode != "original" && s.Mode != "translation" {
		s.Mode = "both"
	}
	s.Opacity = min(100, max(0, s.Opacity))
	s.OriginalSize = min(72, max(12, s.OriginalSize))
	s.TranslationSize = min(72, max(12, s.TranslationSize))
	for p, fallback := range map[*string]string{&s.OriginalColor: def.Style.OriginalColor, &s.TranslationColor: def.Style.TranslationColor, &s.BackgroundColor: def.Style.BackgroundColor} {
		*p = strings.TrimSpace(*p)
		if len(*p) == 7 && (*p)[0] == '#' {
			if _, err := hex.DecodeString((*p)[1:]); err == nil {
				continue
			}
		}
		*p = fallback
	}
	return c
}
