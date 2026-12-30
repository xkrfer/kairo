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
	DefaultBaseURL          = "https://api.openai.com"
	DefaultAnthropicBaseURL = "https://api.anthropic.com"
	DefaultModel            = "gpt-4o-mini"
	DefaultProviderID       = "openai-default"

	EngineSystem     = "system"
	AppleTranslation = "builtin:apple"
	SystemDictionary = "builtin:dictionary"

	ProviderOpenAI    = "openai"
	ProviderResponses = "responses"
	ProviderAnthropic = "anthropic"

	ModelKindLLM = "llm"
	ModelKindTTS = "tts"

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

// ModelConfig describes one configured LLM or TTS model entry.
type ModelConfig struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`                   // "llm" or "tts"
	Protocol     string `json:"protocol"`               // LLM: "openai"|"responses"|"anthropic"; TTS: "openai"|"gemini"|"volcengine"|"moss"
	BaseURL      string `json:"baseUrl"`
	APIKey       string `json:"-"`
	AppID        string `json:"appID,omitempty"`        // volcengine TTS
	Model        string `json:"model"`                  // model ID or volcengine Resource ID
	Voice        string `json:"voice,omitempty"`        // TTS voice ID
	StreamFormat string `json:"streamFormat,omitempty"` // TTS streaming format ("sse" or "audio")
	Vision       bool   `json:"vision,omitempty"`       // LLM vision capability
}

func (m ModelConfig) IsTTS() bool {
	return strings.EqualFold(strings.TrimSpace(m.Kind), ModelKindTTS)
}

func (m ModelConfig) IsLLM() bool {
	return !m.IsTTS()
}

func (m ModelConfig) DisplayName() string {
	if name := strings.TrimSpace(m.Name); name != "" {
		return name
	}
	if model := strings.TrimSpace(m.Model); model != "" {
		return model
	}
	return strings.TrimSpace(m.ID)
}

func (m ModelConfig) FullLabel() string {
	name := strings.TrimSpace(m.Name)
	model := strings.TrimSpace(m.Model)
	if name != "" && model != "" && name != model && !strings.HasSuffix(name, "/ "+model) {
		return name + " / " + model
	}
	return m.DisplayName()
}

func (m ModelConfig) TTSService() tts.Service {
	return tts.Service{
		APIKey:       m.APIKey,
		Endpoint:     m.BaseURL,
		Model:        m.Model,
		Voice:        m.Voice,
		AppID:        m.AppID,
		StreamFormat: m.StreamFormat,
	}
}

func (m ModelConfig) ValidTTS() bool {
	return m.IsTTS() && m.TTSService().Valid(m.Protocol)
}

// ProviderModel is retained for decoding legacy provider-grouped configs/backups.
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
		if m.ModelRef == "" {
			continue
		}
		if strings.HasPrefix(m.ModelRef, "builtin:") {
			switch m.ModelRef {
			case AppleTranslation, SystemDictionary:
			default:
				continue
			}
		} else if pid, mid, ok := ParseModelRef(m.ModelRef); ok {
			m.ModelRef = ModelRef(pid, mid)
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

// AIProvider is retained for decoding legacy provider-grouped configs/backups.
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

// ResolveModel looks up any model by ID in cfg.Models.
func ResolveModel(cfg Config, id string) (ModelConfig, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ModelConfig{}, false
	}
	for _, m := range cfg.Models {
		if m.ID == id {
			return m, true
		}
	}
	return ModelConfig{}, false
}

// ResolveLLMModel resolves id against LLM entries in cfg.Models.
func ResolveLLMModel(cfg Config, id string) (ModelConfig, bool) {
	m, ok := ResolveModel(cfg, id)
	if !ok || !m.IsLLM() {
		return ModelConfig{}, false
	}
	return m, true
}

// ResolveTTSModel resolves id against TTS entries in cfg.Models.
func ResolveTTSModel(cfg Config, id string) (ModelConfig, bool) {
	m, ok := ResolveModel(cfg, id)
	if !ok || !m.IsTTS() {
		return ModelConfig{}, false
	}
	return m, true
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
	TTS                TTSConfig              `json:"tts"`
	BaseURL            string                 `json:"baseURL"`
	Provider           string                 `json:"provider"`
	Model              string                 `json:"model"`
	VisionModel        string                 `json:"visionModel"`
	Models             []ModelConfig          `json:"models"`
	LegacyProviders    []AIProvider           `json:"providers,omitempty"` // migrated into Models on load
	DefaultTextModel   string                 `json:"defaultTextModel,omitempty"`
	DefaultVisionModel string                 `json:"defaultVisionModel,omitempty"`
	TranslateEngine    string                 `json:"translateEngine,omitempty"`
	TranslationModels  []TranslationModel     `json:"translationModels"`
	OCREngine          string                 `json:"ocrEngine,omitempty"`
	TranslateTarget    string                 `json:"translateTarget"`
	Language           string                 `json:"language"`
	Appearance         string                 `json:"appearance,omitempty"`
	PinOpacity         float64                `json:"pinOpacity"`
	PinFollowSpaces    bool                   `json:"pinFollowSpaces"`
	LaunchAtLogin      bool                   `json:"launchAtLogin"`
	Shortcuts          ShortcutConfig         `json:"shortcuts"`
	ClipboardHistory   ClipboardHistoryConfig `json:"clipboardHistory,omitempty"`
	Capture            CaptureConfig          `json:"capture"`
	Pin                PinConfig              `json:"pin"`
	Output             OutputConfig           `json:"output"`
	LivePin            LivePinConfig          `json:"livePin"`
	Upload             UploadConfig           `json:"upload"`
	TranslationEngines []TranslationEngine    `json:"translationEngines"`
}

// DefaultConfig returns clean defaults with no pre-configured providers or models.
func DefaultConfig() Config {
	return Config{
		TTS:              normalizeTTS(TTSConfig{}, nil),
		TranslateEngine:  "",
		OCREngine:        EngineSystem,
		TranslateTarget:  TranslateTargetAuto,
		Language:         LanguageAuto,
		Appearance:       AppearanceSystem,
		PinOpacity:       1.0,
		PinFollowSpaces:  true,
		LaunchAtLogin:    false,
		Shortcuts:        DefaultShortcuts(),
		ClipboardHistory: DefaultClipboardHistoryConfig(),
		Capture:          DefaultCaptureConfig(),
		Pin:              DefaultPinConfig(),
		Output:           DefaultOutputConfig(),
		LivePin:          DefaultLivePinConfig(),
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
	cfg.TTS = TTSConfig{} // a legacy edgeEnabled/provider value must not inherit the new default
	cfg.Models = nil
	cfg.LegacyProviders = nil
	cfg.TranslationEngines = nil
	file := configFile{Config: cfg}
	if err := json.Unmarshal(data, &file); err != nil {
		return DefaultConfig(), errors.New("config: invalid JSON; using defaults")
	}
	cfg = file.Config
	// Migrate legacy fields if present.
	var legacy struct {
		BaseURL       string `json:"baseURL"`
		OllamaBaseURL string `json:"ollamaBaseURL"`
		Provider      string `json:"provider"`
		Providers     []struct {
			APIKey string `json:"apiKey"`
		} `json:"providers"`
		Upload struct {
			Provider string `json:"provider"`
		} `json:"upload"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return DefaultConfig(), errors.New("config: invalid legacy settings")
	}
	if strings.TrimSpace(legacy.BaseURL) == "" && strings.TrimSpace(legacy.OllamaBaseURL) != "" {
		if strings.EqualFold(strings.TrimSpace(legacy.Provider), "ollama") &&
			strings.TrimRight(strings.TrimSpace(legacy.OllamaBaseURL), "/") == "http://localhost:11434" {
			cfg.BaseURL = DefaultBaseURL
		} else {
			cfg.BaseURL = strings.TrimSpace(legacy.OllamaBaseURL)
		}
	}
	if strings.EqualFold(strings.TrimSpace(legacy.Upload.Provider), "custom") {
		cfg.Upload.Enabled = false
	}

	var credValues map[string]string
	if file.Credentials != nil {
		values, err := openCredentials(path, *file.Credentials)
		if err != nil {
			return sanitizeConfig(cfg), err
		}
		credValues = values
	}

	var plaintextKeys []string
	migrate := false
	for _, p := range legacy.Providers {
		k := strings.TrimSpace(p.APIKey)
		plaintextKeys = append(plaintextKeys, k)
		if k != "" {
			migrate = true
		}
	}

	// Migrate legacy providers & TTS blocks before sanitization so credentials
	// follow their exact endpoints into unified ModelConfig entries.
	if len(cfg.Models) == 0 && len(cfg.LegacyProviders) > 0 {
		cfg.Models = migrateLegacyProviders(cfg.LegacyProviders, credValues, plaintextKeys)
		cfg.LegacyProviders = nil
	}
	cfg.TTS, cfg.Models = migrateLegacyTTS(cfg.TTS, cfg.Models, credValues)
	cfg = sanitizeConfig(cfg)
	if credValues != nil {
		cfg.applyCredentialsPreservingMigrated(credValues)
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
	if rawProvider != "" && rawProvider != ProviderOpenAI && rawProvider != ProviderResponses && rawProvider != ProviderAnthropic {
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
	if len(cfg.Models) == 0 && len(cfg.LegacyProviders) > 0 {
		cfg.Models = migrateLegacyProviders(cfg.LegacyProviders, nil, nil)
	}
	cfg.LegacyProviders = nil
	if cfg.TTS.ModelRef == "" && (cfg.TTS.LegacyProvider != "" || cfg.TTS.LegacyEdgeEnabled || cfg.TTS.LegacyOpenAI != nil || cfg.TTS.LegacyGemini != nil || cfg.TTS.LegacyVolc != nil) {
		cfg.TTS, cfg.Models = migrateLegacyTTS(cfg.TTS, cfg.Models, nil)
	}
	cfg.Models = sanitizeModels(cfg.Models)
	cfg.DefaultTextModel = sanitizeModelSelection(cfg.DefaultTextModel, cfg, false)
	cfg.DefaultVisionModel = sanitizeModelSelection(cfg.DefaultVisionModel, cfg, true)
	cfg.OCREngine = sanitizeEngineSelection(cfg.OCREngine, cfg)
	cfg.TranslationEngines = sanitizeTranslationEngines(cfg.TranslationEngines, cfg)
	cfg.TranslationModels, _ = normalizeTranslationModels(cfg.TranslationModels, cfg.TranslateEngine, cfg)
	cfg.TranslateEngine = ""
	cfg.Capture = sanitizeCaptureConfig(cfg.Capture)
	cfg.TTS = normalizeTTS(cfg.TTS, cfg.Models)
	cfg.Pin = sanitizePinConfig(cfg.Pin)
	cfg.Output = sanitizeOutputConfig(cfg.Output)
	cfg.LivePin = sanitizeLivePinConfig(cfg.LivePin)
	if cfg.Upload.Enabled && strings.TrimSpace(cfg.Upload.S3.Bucket) == "" {
		cfg.Upload.Enabled = false
	}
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

func migrateLegacyProviders(providers []AIProvider, credValues map[string]string, plaintextKeys []string) []ModelConfig {
	if len(providers) == 0 {
		return nil
	}
	out := make([]ModelConfig, 0, len(providers))
	seen := make(map[string]bool)
	for i, p := range providers {
		pType := strings.ToLower(strings.TrimSpace(p.Type))
		if pType != ProviderResponses {
			pType = ProviderOpenAI
		}
		pid := strings.TrimSpace(p.ID)
		if pid == "" {
			pid = fmt.Sprintf("provider-%d", i+1)
		}
		baseURL := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		key := strings.TrimSpace(p.APIKey)
		if key == "" && credValues != nil {
			idJSON, _ := json.Marshal([2]string{pid, baseURL})
			key = strings.TrimSpace(credValues["llm:"+string(idJSON)])
		}
		if key == "" && i < len(plaintextKeys) {
			key = strings.TrimSpace(plaintextKeys[i])
		}
		pName := strings.TrimSpace(p.Name)
		if pName == "" {
			pName = defaultEngineName(pType)
		}
		if len(p.Models) == 0 {
			id := pid
			for suffix := 2; seen[id]; suffix++ {
				id = fmt.Sprintf("%s-%d", pid, suffix)
			}
			seen[id] = true
			out = append(out, ModelConfig{
				ID:       id,
				Name:     pName,
				Kind:     ModelKindLLM,
				Protocol: pType,
				BaseURL:  baseURL,
				APIKey:   key,
			})
			continue
		}
		for _, m := range p.Models {
			mid := strings.TrimSpace(m.ID)
			if mid == "" {
				continue
			}
			id := ModelRef(pid, mid)
			if seen[id] {
				continue
			}
			seen[id] = true
			name := pName
			if dn := strings.TrimSpace(m.DisplayName); dn != "" && dn != mid {
				name = pName + " / " + dn
			}
			out = append(out, ModelConfig{
				ID:       id,
				Name:     name,
				Kind:     ModelKindLLM,
				Protocol: pType,
				BaseURL:  baseURL,
				APIKey:   key,
				Model:    mid,
				Vision:   m.Vision,
			})
		}
	}
	return out
}

func defaultProtocolName(kind, protocol string) string {
	if kind == ModelKindTTS {
		return defaultTTSModelName(protocol)
	}
	return defaultEngineName(protocol)
}

func sanitizeModels(models []ModelConfig) []ModelConfig {
	if len(models) == 0 {
		return nil
	}
	out := make([]ModelConfig, 0, len(models))
	seen := make(map[string]bool)
	for i, m := range models {
		kind := strings.ToLower(strings.TrimSpace(m.Kind))
		if kind != ModelKindTTS {
			kind = ModelKindLLM
		}
		protocol := strings.ToLower(strings.TrimSpace(m.Protocol))
		if kind == ModelKindTTS {
			switch protocol {
			case tts.Gemini, tts.Volc, tts.MOSS:
			default:
				protocol = tts.OpenAI
			}
		} else {
			switch protocol {
			case ProviderResponses, ProviderAnthropic:
			default:
				protocol = ProviderOpenAI
			}
		}
		id := strings.TrimSpace(m.ID)
		if id == "" {
			id = fmt.Sprintf("model-%d", i+1)
		}
		baseID := id
		for suffix := 2; seen[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seen[id] = true
		modelID := strings.TrimSpace(m.Model)
		name := strings.TrimSpace(m.Name)
		if name == "" && modelID == "" {
			name = defaultProtocolName(kind, protocol)
		}
		entry := ModelConfig{
			ID:       id,
			Name:     name,
			Kind:     kind,
			Protocol: protocol,
			BaseURL:  strings.TrimRight(strings.TrimSpace(m.BaseURL), "/"),
			APIKey:   strings.TrimSpace(m.APIKey),
			Model:    modelID,
		}
		if kind == ModelKindLLM {
			entry.Vision = m.Vision
		} else {
			entry.Voice = strings.TrimSpace(m.Voice)
			if protocol == tts.Volc {
				entry.AppID = strings.TrimSpace(m.AppID)
			}
			if protocol == tts.MOSS {
				sf := strings.ToLower(strings.TrimSpace(m.StreamFormat))
				if sf != tts.StreamFormatAudio {
					sf = tts.StreamFormatSSE
				}
				entry.StreamFormat = sf
			}
		}
		out = append(out, entry)
	}
	return out
}

func sanitizeModelSelection(ref string, cfg Config, preferVision bool) string {
	ref = strings.TrimSpace(ref)
	if ref != "" {
		if _, ok := ResolveLLMModel(cfg, ref); ok {
			return ref
		}
	}
	for _, m := range cfg.Models {
		if m.IsLLM() && (!preferVision || m.Vision) {
			return m.ID
		}
	}
	for _, m := range cfg.Models {
		if m.IsLLM() {
			return m.ID
		}
	}
	return ""
}

func legacyTranslationRef(value string, cfg Config) string {
	value = strings.TrimSpace(value)
	// Preserve a missing model as unavailable rather than sending to a different one.
	if pid, mid, ok := ParseModelRef(value); ok {
		return ModelRef(pid, mid)
	}
	if value != "" && !strings.HasPrefix(value, "builtin:") {
		return value
	}
	for _, m := range cfg.Models {
		if m.IsLLM() {
			return m.ID
		}
	}
	return ""
}

func sanitizeEngineSelection(value string, cfg Config) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, EngineSystem) {
		return EngineSystem
	}
	if _, ok := ResolveLLMModel(cfg, value); ok {
		return value
	}
	return EngineSystem
}

func defaultEngineName(engineType string) string {
	switch engineType {
	case EngineTypeResponses:
		return "OpenAI"
	case ProviderAnthropic:
		return "Anthropic"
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
