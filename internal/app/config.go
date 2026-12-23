package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/intel/tts"
	"github.com/xkrfer/kairo/internal/upload"
)

const (
	DefaultBaseURL    = "https://api.openai.com"
	DefaultModel      = "gpt-4o-mini"
	DefaultProviderID = "openai-default"

	EngineSystem     = "system"
	AppleTranslation = "builtin:apple"
	SystemDictionary = "builtin:dictionary"

	ProviderOpenAI    = "openai"
	ProviderResponses = "responses"

	EngineTypeOpenAI    = "openai"
	EngineTypeResponses = "responses"

	DefaultEngineID = "default-openai"

	LanguageAuto        = "auto"
	LanguageZhCN        = "zh-CN"
	LanguageZhTW        = "zh-TW"
	LanguageEN          = "en"
	LanguageJA          = "ja"
	LanguageKO          = "ko"
	LanguageFR          = "fr"
	LanguageDE          = "de"
	LanguageES          = "es"
	LanguageRU          = "ru"
	LanguagePT          = "pt"
	LanguageIT          = "it"
	AppearanceSystem    = "system"
	AppearanceLight     = "light"
	AppearanceDark      = "dark"
	TranslateTargetAuto = "auto"
)

// TranslationEngine references a local provider at the same endpoint.
type TranslationEngine struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl,omitempty"`
	Model   string `json:"model,omitempty"`
	Enabled bool   `json:"enabled"`
	KeyRef  string `json:"keyRef,omitempty"`
}

// ValidEngineType reports whether t is a supported translation engine type.
func ValidEngineType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case EngineTypeOpenAI, EngineTypeResponses:
		return true
	default:
		return false
	}
}

// ShortcutConfig holds the core configurable global accelerators.
type ShortcutConfig struct {
	Capture             string `json:"capture"`
	OCR                 string `json:"ocr,omitempty"`
	ScreenshotTranslate string `json:"screenshotTranslate"`
	SilentOCR           string `json:"silentOCR"`
	GrabTranslate       string `json:"grabTranslate"`
	ScreenshotAI        string `json:"screenshotAI"`
	PinFromClipboard    string `json:"pinFromClipboard"`
	TogglePins          string `json:"togglePins"`
	ClipboardHistory    string `json:"clipboardHistory,omitempty"`
	LongShot            string `json:"longShot,omitempty"`
	RecordArea          string `json:"recordArea,omitempty"`
	Shelf               string `json:"shelf,omitempty"`
	ManualTranslation   string `json:"manualTranslation,omitempty"`
	LivePin             string `json:"livePin,omitempty"`
	LivePinWindow       string `json:"livePinWindow,omitempty"`
	LivePinDisplay      string `json:"livePinDisplay,omitempty"`
}

// ClipboardHistoryConfig holds history retention and privacy preferences.
// It is local-only and never enters .kairo backups.
type ClipboardHistoryConfig struct {
	Enabled      bool     `json:"enabled"`
	MaxEntries   int      `json:"maxEntries"`
	MaxAgeDays   int      `json:"maxAgeDays"`
	IgnoreApps   []string `json:"ignoreApps,omitempty"`
	KeepPinned   bool     `json:"keepPinned,omitempty"`
}

// DefaultShortcuts returns the PRD default global shortcuts.
func DefaultShortcuts() ShortcutConfig {
	return ShortcutConfig{
		Capture:             "Alt+1",
		OCR:                 "Alt+O",
		RecordArea:          "Alt+R",
		ScreenshotTranslate: "Alt+S",
		SilentOCR:           "Alt+C",
		GrabTranslate:       "Alt+D",
		ScreenshotAI:        "Alt+Q",
		PinFromClipboard:    "Alt+3",
		TogglePins:          "Alt+H",
		ClipboardHistory:    "Alt+V",
		Shelf:               "Alt+E",
		LivePin:             "Alt+L",
	}
}

// DefaultClipboardHistoryConfig returns history defaults.
func DefaultClipboardHistoryConfig() ClipboardHistoryConfig {
	return ClipboardHistoryConfig{
		Enabled:    true,
		MaxEntries: 1000,
		MaxAgeDays: 90,
	}
}

// ProviderModel describes one model belonging to an AIProvider, with
// capabilities populated from the provider's /models API response.
type ProviderModel struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
	Vision      bool   `json:"vision,omitempty"`
	Reasoning   bool   `json:"reasoning,omitempty"`
	ToolCall    bool   `json:"toolCall,omitempty"`
}

func (m ProviderModel) Label() string {
	if name := strings.TrimSpace(m.DisplayName); name != "" {
		return name
	}
	return m.ID
}

// TranslationModel is an ordered reference, never a second copy of a credential.
type TranslationModel struct {
	ModelRef string `json:"modelRef"`
	Enabled  bool   `json:"enabled"`
}

func (e TranslationEngine) LegacyRef() string { return "legacy:" + e.ID }

// A missing list is an old installation. An explicitly empty list is a user
// choice and must survive saving, backup and a second normalization pass.
func normalizeTranslationModels(models []TranslationModel, previous string, cfg Config) ([]TranslationModel, bool) {
	if models == nil {
		if ref := legacyTranslationRef(previous, cfg); ref != "" {
			models = []TranslationModel{{ModelRef: ref, Enabled: true}}
		} else {
			for _, e := range cfg.TranslationEngines {
				models = append(models, TranslationModel{ModelRef: e.LegacyRef(), Enabled: e.Enabled})
			}
			// An explicitly empty list means the user removed every service.
			if len(models) == 0 && previous == "" {
				models = []TranslationModel{{ModelRef: AppleTranslation, Enabled: true}}
			}
		}
	}
	out := make([]TranslationModel, 0, len(models))
	seen := make(map[string]bool)
	duplicates := false
	for _, m := range models {
		m.ModelRef = strings.TrimSpace(m.ModelRef)
		if pid, mid, ok := ParseModelRef(m.ModelRef); ok {
			m.ModelRef = ModelRef(pid, mid)
		} else if !strings.HasPrefix(m.ModelRef, "legacy:") {
			switch m.ModelRef {
			case AppleTranslation, SystemDictionary:
			default:
				continue
			}
		}
		if seen[m.ModelRef] {
			duplicates = true
			continue
		}
		seen[m.ModelRef] = true
		out = append(out, m)
	}
	return out, duplicates
}

// AIProvider describes one endpoint provider (Chat Completions or Responses
// API) and the models configured under it.
type AIProvider struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	BaseURL string          `json:"baseUrl"`
	APIKey  string          `json:"-"`
	KeyRef  string          `json:"keyRef,omitempty"`
	Models  []ProviderModel `json:"models"`
}

// ModelRef formats a stable "providerID/modelID" reference.
func ModelRef(providerID, modelID string) string {
	providerID = strings.TrimSpace(providerID)
	modelID = strings.TrimSpace(modelID)
	if providerID == "" || modelID == "" {
		return ""
	}
	return providerID + "/" + modelID
}

// ParseModelRef splits a "providerID/modelID" reference.
func ParseModelRef(ref string) (providerID, modelID string, ok bool) {
	ref = strings.TrimSpace(ref)
	idx := strings.Index(ref, "/")
	if idx <= 0 || idx >= len(ref)-1 {
		return "", "", false
	}
	return strings.TrimSpace(ref[:idx]), strings.TrimSpace(ref[idx+1:]), true
}

// ResolveModelRef resolves ref ("providerID/modelID") against cfg.Providers.
func ResolveModelRef(cfg Config, ref string) (AIProvider, ProviderModel, bool) {
	pid, mid, ok := ParseModelRef(ref)
	if !ok {
		return AIProvider{}, ProviderModel{}, false
	}
	for _, p := range cfg.Providers {
		if p.ID != pid {
			continue
		}
		for _, m := range p.Models {
			if m.ID == mid {
				return p, m, true
			}
		}
		// Allow using a model ID even if it was typed directly under that provider.
		return p, ProviderModel{ID: mid}, true
	}
	return AIProvider{}, ProviderModel{}, false
}

// CaptureConfig holds screenshot capture overlay appearance preferences.
type CaptureConfig struct {
	DisableHistory bool                       `json:"disableHistory,omitempty"`
	HistoryMiB     int                        `json:"historyMiB"`
	Templates      []capture.BackdropTemplate `json:"templates"`
	BorderWidth    int                        `json:"borderWidth"`    // 1..6 px, default 2
	MaskOpacity    int                        `json:"maskOpacity"`    // 0..80 %, default 45
	ShowAnchors    bool                       `json:"showAnchors"`    // show 8 selection resize anchors
	CrosshairLines bool                       `json:"crosshairLines"` // show full-screen crosshair guides
	ShowHints      bool                       `json:"showHints"`      // show shortcut hints in magnifier
}

// DefaultCaptureConfig returns default screenshot display settings.
func DefaultCaptureConfig() CaptureConfig {
	return CaptureConfig{
		HistoryMiB:     128,
		Templates:      capture.NormalizeTemplates(nil),
		BorderWidth:    2,
		MaskOpacity:    45,
		ShowAnchors:    true,
		CrosshairLines: false,
		ShowHints:      true,
	}
}

// PinConfig holds floating pin window display, behavior, and text-to-image preferences.
type PinConfig struct {
	Shadow        bool `json:"shadow"`        // window shadow
	MaxSize       int  `json:"maxSize"`       // max pin dimension (px)
	ThumbnailSize int  `json:"thumbnailSize"` // quick thumbnail size (px)
	UseCapturePos bool `json:"useCapturePos"` // place pin at original capture coordinates
	ZoomAtCursor  bool `json:"zoomAtCursor"`  // wheel zoom centered at pointer
	TextToImage   bool `json:"textToImage"`   // allow pinning clipboard text as image
	IgnoreHTML    bool `json:"ignoreHTML"`    // strip HTML when converting text to image
	TextPadding   int  `json:"textPadding"`   // text card padding (px)
	TextMaxWidth  int  `json:"textMaxWidth"`  // text card max width (px)
	TextFontSize  int  `json:"textFontSize"`  // text card font size (pt)
}

// DefaultPinConfig returns default pin settings.
func DefaultPinConfig() PinConfig {
	return PinConfig{
		Shadow:        true,
		MaxSize:       12000,
		ThumbnailSize: 50,
		UseCapturePos: true,
		ZoomAtCursor:  true,
		TextToImage:   true,
		IgnoreHTML:    false,
		TextPadding:   10,
		TextMaxWidth:  600,
		TextFontSize:  13,
	}
}

// OutputConfig holds screenshot export, filename template, and auto-save preferences.
type OutputConfig struct {
	ShowCard           bool   `json:"showCard,omitempty"`
	AdaptiveClipboard  bool   `json:"adaptiveClipboard,omitempty"`
	Watermark          string `json:"watermark,omitempty"`
	ImageQuality       int    `json:"imageQuality"`       // -1 (auto) or 1..100
	FilenameTemplate   string `json:"filenameTemplate"`   // e.g. Kairo_$yyyy-MM-dd_HH-mm-ss$.png
	RememberLastFormat bool   `json:"rememberLastFormat"` // remember last Save As extension
	LastFormat         string `json:"lastFormat"`         // png, jpg or heic
	QuickSaveDir       string `json:"quickSaveDir"`       // directory for Save As / quick save
	ShowNotification   bool   `json:"showNotification"`   // show feedback after saving
	AutoSaveEnabled    bool   `json:"autoSaveEnabled"`    // automatically save every screenshot
	AutoSaveDir        string `json:"autoSaveDir"`        // directory for auto-saved screenshots
}

// DefaultOutputConfig returns default output and file naming settings.
func DefaultOutputConfig() OutputConfig {
	home, _ := os.UserHomeDir()
	desktop := "~/Desktop"
	pictures := "~/Pictures"
	if home != "" {
		desktop = filepath.Join(home, "Desktop")
		pictures = filepath.Join(home, "Pictures")
	}
	return OutputConfig{
		ImageQuality:       -1,
		FilenameTemplate:   "Kairo_$yyyy-MM-dd_HH-mm-ss$.png",
		RememberLastFormat: true,
		LastFormat:         "png",
		QuickSaveDir:       desktop,
		ShowNotification:   true,
		AutoSaveEnabled:    false,
		AutoSaveDir:        pictures,
	}
}

// FormatSaveFilename expands Snipaste-style date tokens ($yyyy-MM-dd_HH-mm-ss$)
// in template using now.
func FormatSaveFilename(template string, now time.Time) string {
	tmpl := strings.TrimSpace(template)
	if tmpl == "" {
		tmpl = "Kairo_$yyyy-MM-dd_HH-mm-ss$.png"
	}
	r := strings.NewReplacer(
		"$yyyy$", now.Format("2006"),
		"$MM$", now.Format("01"),
		"$dd$", now.Format("02"),
		"$HH$", now.Format("15"),
		"$mm$", now.Format("04"),
		"$ss$", now.Format("05"),
		"$yyyy-MM-dd_HH-mm-ss$", now.Format("2006-01-02_15-04-05"),
		"$yyyy-MM-dd$", now.Format("2006-01-02"),
		"$HH-mm-ss$", now.Format("15-04-05"),
	)
	out := r.Replace(tmpl)
	// Also support bare tokens inside $...$ blocks.
	if strings.Contains(out, "$") {
		out = strings.ReplaceAll(out, "yyyy", now.Format("2006"))
		out = strings.ReplaceAll(out, "MM", now.Format("01"))
		out = strings.ReplaceAll(out, "dd", now.Format("02"))
		out = strings.ReplaceAll(out, "HH", now.Format("15"))
		out = strings.ReplaceAll(out, "mm", now.Format("04"))
		out = strings.ReplaceAll(out, "ss", now.Format("05"))
		out = strings.ReplaceAll(out, "$", "")
	}
	return out
}

// UploadConfig is local to this installation and excluded from backups.
type UploadConfig = upload.Config

const (
	LivePinTopLeft     = "topLeft"
	LivePinTopRight    = "topRight"
	LivePinBottomLeft  = "bottomLeft"
	LivePinBottomRight = "bottomRight"
)

// LivePinConfig holds Live Pin defaults persisted under the `livePin`
// key. Out-of-range values normalize on load and save.
type LivePinConfig struct {
	DefaultFPS     int     `json:"defaultFPS"`     // 1/5/15/30/60, default 15
	DefaultOpacity float64 `json:"defaultOpacity"` // 0.15..1.0, default 1.0
	CornerRadius   float64 `json:"cornerRadius"`   // 0..24pt, default 10
	AlwaysOnTop    bool    `json:"alwaysOnTop"`    // default true
	FollowSpaces   bool    `json:"followSpaces"`   // default true
	AutoHide       bool    `json:"autoHide"`       // default true
	ShowPill       bool    `json:"showPill"`       // new pins only
	ArrangeCorner  string  `json:"arrangeCorner"`  // next auto-arrange
	AdaptiveScale  bool    `json:"adaptiveScale"`  // default true
	MaxConcurrent  int     `json:"maxConcurrent"`  // 1..12, default 6
	L2Space        bool    `json:"l2Space"`        // fixed-Space SkyLight capture, default true
	L2Occlusion    bool    `json:"l2Occlusion"`    // keep background/occluded windows rendering, default true
}

// DefaultLivePinConfig returns Live Pin defaults.
func DefaultLivePinConfig() LivePinConfig {
	return LivePinConfig{
		DefaultFPS: 15, DefaultOpacity: 1.0, CornerRadius: 10,
		AlwaysOnTop: true, FollowSpaces: true, AutoHide: true,
		ShowPill: true, ArrangeCorner: LivePinTopRight,
		AdaptiveScale: true, MaxConcurrent: 6,
		L2Space: true, L2Occlusion: true,
	}
}

// ValidLivePinFPS reports whether fps is in the supported ladder.
func ValidLivePinFPS(fps int) bool {
	switch fps {
	case 1, 5, 15, 30, 60:
		return true
	}
	return false
}

func sanitizeLivePinConfig(c LivePinConfig) LivePinConfig {
	def := DefaultLivePinConfig()
	switch c.ArrangeCorner {
	case LivePinTopLeft, LivePinTopRight, LivePinBottomLeft, LivePinBottomRight:
	default:
		c.ArrangeCorner = def.ArrangeCorner
	}
	if !ValidLivePinFPS(c.DefaultFPS) {
		c.DefaultFPS = def.DefaultFPS
	}
	if c.DefaultOpacity < 0.15 || c.DefaultOpacity > 1.0 {
		c.DefaultOpacity = def.DefaultOpacity
	}
	if c.CornerRadius < 0 || c.CornerRadius > 24 {
		c.CornerRadius = def.CornerRadius
	}
	if c.MaxConcurrent < 1 || c.MaxConcurrent > 12 {
		// Zero means a legacy config without the section.
		if c.MaxConcurrent == 0 {
			c.MaxConcurrent = def.MaxConcurrent
		} else {
			// Clamp explicit out-of-range values into the band.
			if c.MaxConcurrent < 1 {
				c.MaxConcurrent = 1
			} else {
				c.MaxConcurrent = 12
			}
		}
	}
	return c
}

// Config holds runtime preferences. Secret fields are excluded from JSON.
type Config struct {
	TTS                TTSConfig           `json:"tts"`
	BaseURL            string              `json:"baseURL"`
	Provider           string              `json:"provider"`
	Model              string              `json:"model"`
	VisionModel        string              `json:"visionModel"`
	Providers          []AIProvider        `json:"providers"`
	DefaultTextModel   string              `json:"defaultTextModel,omitempty"`
	DefaultVisionModel string              `json:"defaultVisionModel,omitempty"`
	TranslateEngine    string              `json:"translateEngine,omitempty"`
	TranslationModels  []TranslationModel  `json:"translationModels"`
	OCREngine          string              `json:"ocrEngine,omitempty"`
	TranslateTarget    string              `json:"translateTarget"`
	Language           string              `json:"language"`
	Appearance         string              `json:"appearance,omitempty"`
	PinOpacity         float64             `json:"pinOpacity"`
	PinFollowSpaces    bool                `json:"pinFollowSpaces"`
	LaunchAtLogin      bool                `json:"launchAtLogin"`
	Shortcuts          ShortcutConfig      `json:"shortcuts"`
	ClipboardHistory   ClipboardHistoryConfig `json:"clipboardHistory,omitempty"`
	Capture            CaptureConfig       `json:"capture"`
	Pin                PinConfig           `json:"pin"`
	Output             OutputConfig        `json:"output"`
	LivePin            LivePinConfig       `json:"livePin"`
	Upload             UploadConfig        `json:"upload"`
	TranslationEngines []TranslationEngine `json:"translationEngines"`
}

// DefaultConfig returns clean defaults with no pre-configured providers or models.
func DefaultConfig() Config {
	return Config{
		TTS:             normalizeTTS(TTSConfig{}),
		TranslateEngine: "",
		OCREngine:       EngineSystem,
		TranslateTarget: TranslateTargetAuto,
		Language:        LanguageAuto,
		Appearance:      AppearanceSystem,
		PinOpacity:      1.0,
		PinFollowSpaces: true,
		LaunchAtLogin:   false,
		Shortcuts:       DefaultShortcuts(),
		ClipboardHistory: DefaultClipboardHistoryConfig(),
		Capture:         DefaultCaptureConfig(),
		Pin:             DefaultPinConfig(),
		Output:          DefaultOutputConfig(),
		LivePin:         DefaultLivePinConfig(),
	}
}

// ConfigPath returns ~/Library/Application Support/Kairo/config.json on macOS.
func ConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errors.New("config: user config directory unavailable")
	}
	return filepath.Join(base, "Kairo", "config.json"), nil
}

// LoadConfig loads the config from the default path.
func LoadConfig() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return DefaultConfig(), err
	}
	return loadConfigFrom(path, bridge.NewSystemKeychain())
}

// LoadConfigFrom reads config from path. A missing file yields defaults with
// no error; a corrupt file yields sanitized defaults plus an error.
func LoadConfigFrom(path string) (Config, error) {
	return loadConfigFrom(path, nil)
}

func loadConfigFrom(path string, oldStore legacyCredentialStore) (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return DefaultConfig(), errors.New("config: read failed")
	}
	cfg := DefaultConfig()
	cfg.TTS = TTSConfig{} // a legacy edgeEnabled value must not inherit the new provider
	cfg.Providers = nil
	cfg.TranslationEngines = nil
	file := configFile{Config: cfg}
	if err := json.Unmarshal(data, &file); err != nil {
		return DefaultConfig(), errors.New("config: invalid JSON; using defaults")
	}
	cfg = file.Config
	// Earlier builds persisted all provider defaults, even for unused services.
	gemini := tts.DefaultService(tts.Gemini)
	if cfg.TTS.DefaultsVersion == 0 && cfg.TTS.Gemini.Endpoint == gemini.Endpoint && cfg.TTS.Gemini.Model == "gemini-2.5-flash-preview-tts" {
		cfg.TTS.Gemini.Model = gemini.Model
	}
	// Migrate legacy ollamaBaseURL if baseURL was not present in the file.
	var legacy struct {
		BaseURL       string `json:"baseURL"`
		OllamaBaseURL string `json:"ollamaBaseURL"`
		Provider      string `json:"provider"`
		Providers     []struct {
			APIKey string `json:"apiKey"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return DefaultConfig(), errors.New("config: invalid legacy settings")
	} else {
		if strings.TrimSpace(legacy.BaseURL) == "" && strings.TrimSpace(legacy.OllamaBaseURL) != "" {
			if strings.EqualFold(strings.TrimSpace(legacy.Provider), "ollama") &&
				strings.TrimRight(strings.TrimSpace(legacy.OllamaBaseURL), "/") == "http://localhost:11434" {
				cfg.BaseURL = DefaultBaseURL
			} else {
				cfg.BaseURL = strings.TrimSpace(legacy.OllamaBaseURL)
			}
		}
	}
	cfg = sanitizeConfig(cfg)
	if file.Credentials != nil {
		values, err := openCredentials(path, *file.Credentials)
		if err != nil {
			return cfg, err
		}
		cfg.applyCredentials(values)
	}
	migrate := false
	for i, p := range legacy.Providers {
		if p.APIKey != "" {
			if cfg.Providers[i].APIKey == "" {
				cfg.Providers[i].APIKey = strings.TrimSpace(p.APIKey)
			}
			migrate = true
		}
	}
	if migrate {
		if err := saveConfigLocked(path, cfg); err != nil {
			return cfg, ErrCredentials
		}
	} else if file.Credentials == nil && oldStore != nil {
		err := cfg.migrateKeychain(path, oldStore)
		return cfg, err
	}
	return cfg, nil
}

// NormalizeConfig sanitizes cfg fields and fills missing defaults.
func NormalizeConfig(cfg Config) Config {
	return sanitizeConfig(cfg)
}

func sanitizeConfig(cfg Config) Config {
	def := DefaultConfig()
	rawProvider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if rawProvider != "" && rawProvider != ProviderOpenAI && rawProvider != ProviderResponses {
		rawProvider = ProviderOpenAI
	}
	cfg.Provider = rawProvider
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.VisionModel = strings.TrimSpace(cfg.VisionModel)
	cfg.TranslateTarget = normalizeTranslateTarget(cfg.TranslateTarget)
	cfg.Language = normalizeLanguage(cfg.Language)
	cfg.Appearance = normalizeAppearance(cfg.Appearance)
	if cfg.PinOpacity < 0.1 || cfg.PinOpacity > 1.0 {
		cfg.PinOpacity = def.PinOpacity
	}
	cfg.Shortcuts = sanitizeShortcuts(cfg.Shortcuts)
	cfg.ClipboardHistory = sanitizeClipboardHistoryConfig(cfg.ClipboardHistory)
	cfg.Providers = sanitizeProviders(cfg.Providers)
	cfg.DefaultTextModel = sanitizeModelSelection(cfg.DefaultTextModel, cfg, false)
	cfg.DefaultVisionModel = sanitizeModelSelection(cfg.DefaultVisionModel, cfg, true)
	cfg.OCREngine = sanitizeEngineSelection(cfg.OCREngine, cfg)
	cfg.TranslationEngines = sanitizeTranslationEngines(cfg.TranslationEngines, cfg)
	cfg.TranslationModels, _ = normalizeTranslationModels(cfg.TranslationModels, cfg.TranslateEngine, cfg)
	cfg.TranslateEngine = ""
	cfg.Capture = sanitizeCaptureConfig(cfg.Capture)
	cfg.TTS = normalizeTTS(cfg.TTS)
	cfg.Pin = sanitizePinConfig(cfg.Pin)
	cfg.Output = sanitizeOutputConfig(cfg.Output)
	cfg.LivePin = sanitizeLivePinConfig(cfg.LivePin)
	return cfg
}

func sanitizeClipboardHistoryConfig(c ClipboardHistoryConfig) ClipboardHistoryConfig {
	def := DefaultClipboardHistoryConfig()
	if c.MaxEntries < 100 || c.MaxEntries > 2000 {
		// Zero means a legacy config without the section: keep the default.
		// Explicit out-of-range values clamp into the supported band.
		if c.MaxEntries == 0 {
			c.MaxEntries = def.MaxEntries
		} else if c.MaxEntries < 100 {
			c.MaxEntries = 100
		} else {
			c.MaxEntries = 2000
		}
	}
	if c.MaxAgeDays < 0 {
		c.MaxAgeDays = 0
	}
	if c.MaxAgeDays > 3650 {
		c.MaxAgeDays = 3650
	}
	out := make([]string, 0, len(c.IgnoreApps))
	seen := make(map[string]bool)
	for _, a := range c.IgnoreApps {
		a = strings.TrimSpace(a)
		if a == "" || len(a) > 256 || strings.ContainsAny(a, "\x00\r\n") {
			continue
		}
		key := strings.ToLower(a)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, a)
		if len(out) >= 64 {
			break
		}
	}
	c.IgnoreApps = out
	return c
}

func sanitizeCaptureConfig(c CaptureConfig) CaptureConfig {
	c.Templates = capture.NormalizeTemplates(c.Templates)
	def := DefaultCaptureConfig()
	if c.HistoryMiB < 32 || c.HistoryMiB > 512 {
		c.HistoryMiB = def.HistoryMiB
	}
	if c.BorderWidth <= 0 || c.BorderWidth > 8 {
		c.BorderWidth = def.BorderWidth
	}
	if c.MaskOpacity < 0 || c.MaskOpacity > 85 {
		c.MaskOpacity = def.MaskOpacity
	}
	return c
}

func sanitizePinConfig(p PinConfig) PinConfig {
	def := DefaultPinConfig()
	if p.MaxSize < 100 || p.MaxSize > 24000 {
		p.MaxSize = def.MaxSize
	}
	if p.ThumbnailSize < 24 || p.ThumbnailSize > 300 {
		p.ThumbnailSize = def.ThumbnailSize
	}
	if p.TextPadding < 0 || p.TextPadding > 80 {
		p.TextPadding = def.TextPadding
	}
	if p.TextMaxWidth < 160 || p.TextMaxWidth > 2400 {
		p.TextMaxWidth = def.TextMaxWidth
	}
	if p.TextFontSize < 8 || p.TextFontSize > 72 {
		p.TextFontSize = def.TextFontSize
	}
	return p
}

func sanitizeOutputConfig(o OutputConfig) OutputConfig {
	def := DefaultOutputConfig()
	if o.ImageQuality < -1 || o.ImageQuality == 0 || o.ImageQuality > 100 {
		o.ImageQuality = def.ImageQuality
	}
	if strings.TrimSpace(o.FilenameTemplate) == "" {
		o.FilenameTemplate = def.FilenameTemplate
	}
	switch strings.ToLower(strings.TrimSpace(o.LastFormat)) {
	case "heic":
		o.LastFormat = "heic"
	case "jpg", "jpeg":
		o.LastFormat = "jpg"
	default:
		o.LastFormat = "png"
	}
	if strings.TrimSpace(o.QuickSaveDir) == "" {
		o.QuickSaveDir = def.QuickSaveDir
	}
	if strings.TrimSpace(o.AutoSaveDir) == "" {
		o.AutoSaveDir = def.AutoSaveDir
	}
	return o
}

func sanitizeProviders(providers []AIProvider) []AIProvider {
	if len(providers) == 0 {
		return nil
	}
	out := make([]AIProvider, 0, len(providers))
	seen := make(map[string]bool)
	for i, p := range providers {
		pType := strings.ToLower(strings.TrimSpace(p.Type))
		if pType != ProviderResponses {
			pType = ProviderOpenAI
		}
		id := strings.TrimSpace(p.ID)
		if id == "" {
			id = fmt.Sprintf("provider-%d", i+1)
		}
		baseID := id
		for suffix := 2; seen[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seen[id] = true
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = defaultEngineName(pType)
		}
		baseURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		keyRef := strings.TrimSpace(p.KeyRef)
		if !safeKeyRef(keyRef) {
			keyRef = "provider." + id
		}
		seenModels := make(map[string]bool)
		models := make([]ProviderModel, 0, len(p.Models))
		for _, m := range p.Models {
			mid := strings.TrimSpace(m.ID)
			if mid == "" || seenModels[mid] {
				continue
			}
			seenModels[mid] = true
			models = append(models, ProviderModel{
				ID:          mid,
				DisplayName: strings.TrimSpace(m.DisplayName),
				Vision:      m.Vision,
				Reasoning:   m.Reasoning,
				ToolCall:    m.ToolCall,
			})
		}
		out = append(out, AIProvider{
			ID:      id,
			Name:    name,
			Type:    pType,
			BaseURL: baseURL,
			APIKey:  strings.TrimSpace(p.APIKey),
			KeyRef:  keyRef,
			Models:  models,
		})
	}
	return out
}

func sanitizeModelSelection(ref string, cfg Config, preferVision bool) string {
	ref = strings.TrimSpace(ref)
	if ref != "" {
		if _, _, ok := ResolveModelRef(cfg, ref); ok {
			return ref
		}
	}
	for _, p := range cfg.Providers {
		for _, m := range p.Models {
			if !preferVision || m.Vision {
				return ModelRef(p.ID, m.ID)
			}
		}
	}
	for _, p := range cfg.Providers {
		if len(p.Models) > 0 {
			return ModelRef(p.ID, p.Models[0].ID)
		}
	}
	return ""
}

func legacyTranslationRef(value string, cfg Config) string {
	// Preserve a missing provider as unavailable rather than sending to a different one.
	if pid, mid, ok := ParseModelRef(value); ok {
		return ModelRef(pid, mid)
	}
	for _, p := range cfg.Providers {
		if len(p.Models) > 0 {
			return ModelRef(p.ID, p.Models[0].ID)
		}
	}
	return ""
}

func sanitizeEngineSelection(value string, cfg Config) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, EngineSystem) {
		return EngineSystem
	}
	if _, _, ok := ResolveModelRef(cfg, value); ok {
		return value
	}
	return EngineSystem
}

func defaultEngineName(engineType string) string {
	switch engineType {
	case EngineTypeResponses:
		return "OpenAI Responses"
	default:
		return "OpenAI"
	}
}

func defaultEngineBaseURL(cfgBaseURL string) string {
	if strings.TrimSpace(cfgBaseURL) != "" {
		return strings.TrimRight(cfgBaseURL, "/")
	}
	return DefaultBaseURL
}

func defaultEngineModel(cfg Config) string {
	if strings.TrimSpace(cfg.Model) != "" {
		return strings.TrimSpace(cfg.Model)
	}
	return DefaultModel
}

func safeKeyRef(raw string) bool {
	if raw == "" || len(raw) > 128 {
		return false
	}
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func sanitizeTranslationEngines(engines []TranslationEngine, cfg Config) []TranslationEngine {
	if len(engines) == 0 {
		return nil
	}
	out := make([]TranslationEngine, 0, len(engines))
	seen := make(map[string]bool)
	for i, e := range engines {
		rawType := strings.ToLower(strings.TrimSpace(e.Type))
		if rawType == "anthropic" || rawType == "deepl" {
			continue // Never reinterpret retired services as OpenAI endpoints.
		}
		engineType := rawType
		if !ValidEngineType(engineType) {
			engineType = EngineTypeOpenAI
		}
		id := strings.TrimSpace(e.ID)
		if id == "" {
			id = fmt.Sprintf("engine-%d", i+1)
		}
		baseID := id
		for suffix := 2; seen[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seen[id] = true
		name := strings.TrimSpace(e.Name)
		if name == "" || (rawType == "ollama" && strings.Contains(strings.ToLower(name), "ollama")) {
			name = defaultEngineName(engineType)
		}
		baseURL := strings.TrimRight(strings.TrimSpace(e.BaseURL), "/")
		if baseURL == "" || (rawType == "ollama" && baseURL == "http://localhost:11434") {
			baseURL = defaultEngineBaseURL(cfg.BaseURL)
		}
		model := strings.TrimSpace(e.Model)
		if model == "" {
			model = defaultEngineModel(cfg)
		}
		keyRef := strings.TrimSpace(e.KeyRef)
		if !safeKeyRef(keyRef) {
			keyRef = "translation." + id
		}
		out = append(out, TranslationEngine{
			ID:      id,
			Type:    engineType,
			Name:    name,
			BaseURL: baseURL,
			Model:   model,
			Enabled: e.Enabled,
			KeyRef:  keyRef,
		})
	}
	return out
}

// ActiveTranslationEngines returns enabled engines in configuration order.
func ActiveTranslationEngines(cfg Config) []TranslationEngine {
	out := make([]TranslationEngine, 0, len(cfg.TranslationEngines))
	for _, engine := range cfg.TranslationEngines {
		if engine.Enabled {
			out = append(out, engine)
		}
	}
	return out
}

func normalizeLanguage(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "zh-cn", "zh":
		return LanguageZhCN
	case "en", "en-us", "en-gb":
		return LanguageEN
	default:
		return LanguageAuto
	}
}

func normalizeAppearance(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case AppearanceLight:
		return AppearanceLight
	case AppearanceDark:
		return AppearanceDark
	default:
		return AppearanceSystem
	}
}

func normalizeTranslateTarget(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "zh-cn", "zh", "zh-hans":
		return LanguageZhCN
	case "zh-tw", "zh-hk", "zh-hant":
		return LanguageZhTW
	case "en", "english":
		return LanguageEN
	case "ja", "jp", "japanese":
		return LanguageJA
	case "ko", "kr", "korean":
		return LanguageKO
	case "fr", "french":
		return LanguageFR
	case "de", "german":
		return LanguageDE
	case "es", "spanish":
		return LanguageES
	case "ru", "russian":
		return LanguageRU
	case "pt", "portuguese":
		return LanguagePT
	case "it", "italian":
		return LanguageIT
	default:
		return TranslateTargetAuto
	}
}

func sanitizeShortcuts(sc ShortcutConfig) ShortcutConfig {
	def := DefaultShortcuts()
	normalized, err := NormalizeShortcuts(sc)
	if err == nil {
		return normalized
	}
	// Recover field-by-field on load so a corrupt or conflicting file still
	// yields usable defaults instead of an unparseable config.
	fields := []struct {
		dst *string
		def string
	}{
		{&sc.Capture, def.Capture},
		{&sc.OCR, def.OCR},
		{&sc.RecordArea, def.RecordArea},
		{&sc.ScreenshotTranslate, def.ScreenshotTranslate},
		{&sc.SilentOCR, def.SilentOCR},
		{&sc.GrabTranslate, def.GrabTranslate},
		{&sc.ScreenshotAI, def.ScreenshotAI},
		{&sc.PinFromClipboard, def.PinFromClipboard},
		{&sc.TogglePins, def.TogglePins},
		{&sc.ClipboardHistory, def.ClipboardHistory},
		{&sc.Shelf, def.Shelf},
	}
	seen := make(map[string]bool)
	for i, f := range fields {
		value, err := NormalizeShortcut(*f.dst)
		if err != nil || seen[value] {
			value, err = NormalizeShortcut(f.def)
		}
		if err != nil || seen[value] {
			value = ""
			for n := 1; n <= 24; n++ {
				candidate := "Alt+Shift+F" + fmt.Sprint(n)
				if !seen[candidate] {
					value = candidate
					break
				}
			}
			if value == "" {
				value, _ = NormalizeShortcut("Alt+Shift+" + fmt.Sprint(i+1))
			}
		}
		seen[value] = true
		*f.dst = value
	}
	for _, field := range ShortcutFieldOrder {
		if !field.Optional() {
			continue
		}
		key, err := NormalizeShortcut(sc.Value(field))
		if err != nil || seen[key] {
			sc.Set(field, "")
			continue
		}
		seen[key] = true
		sc.Set(field, key)
	}
	return sc
}

// SaveConfig writes config atomically to the default path.
func SaveConfig(cfg Config) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return SaveConfigTo(path, cfg)
}

// SaveConfigTo writes config atomically to path with owner-only permissions.
func SaveConfigTo(path string, cfg Config) error {
	configMu.Lock()
	defer configMu.Unlock()
	return saveConfigLocked(path, cfg)
}

func saveConfigLocked(path string, cfg Config) error {
	cfg = sanitizeConfig(cfg)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("config: create directory failed")
	}
	credentials, err := cfg.sealCredentials(path)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(configFile{Config: cfg, Credentials: &credentials}, "", "  ")
	if err != nil {
		return errors.New("config: encode failed")
	}
	return writePrivateFile(path, data)
}

func writePrivateFile(path string, data []byte) error {
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("config: chmod: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("config: write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("config: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: close: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: replace: %w", err)
	}
	return nil // The renamed file already has mode 0600.
}
