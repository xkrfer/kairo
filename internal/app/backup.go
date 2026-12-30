package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/xkrfer/kairo/internal/intel/ai"
)

const backupVersion = "kairo-backup/v1"
const maxBackupSize = 8 << 20

var errInvalidBackup = errors.New("backup: invalid or unsupported file")

// A missing group leaves the corresponding preferences untouched. An empty
// actions array, in contrast, explicitly restores an empty list.
type Backup struct {
	Version   string          `json:"version"`
	General   *BackupGeneral  `json:"general,omitempty"`
	Shortcuts *ShortcutConfig `json:"shortcuts,omitempty"`
	Capture   *CaptureConfig  `json:"capture,omitempty"`
	Pin       *PinConfig      `json:"pin,omitempty"`
	Output    *OutputConfig   `json:"output,omitempty"`
	Models    *BackupModels   `json:"models,omitempty"`
	Speech    *TTSConfig      `json:"speech,omitempty"`
	Actions   *[]ai.Action    `json:"actions,omitempty"`
}

type BackupGeneral struct {
	Language        string  `json:"language"`
	Appearance      string  `json:"appearance"`
	LaunchAtLogin   bool    `json:"launchAtLogin"`
	PinOpacity      float64 `json:"pinOpacity"`
	PinFollowSpaces bool    `json:"pinFollowSpaces"`
}

type BackupModels struct {
	// Accept older v1 backups under strict decoding, then drop retired fields on import.
	LegacyModel        string              `json:"anthropicTranslationModel,omitempty"`
	LegacyProviders    []AIProvider        `json:"providers,omitempty"`
	Models             []ModelConfig       `json:"models,omitempty"`
	DefaultTextModel   string              `json:"defaultTextModel"`
	DefaultVisionModel string              `json:"defaultVisionModel"`
	TranslateEngine    string              `json:"translateEngine,omitempty"`
	TranslationModels  []TranslationModel  `json:"translationModels"`
	DuplicatesRemoved  bool                `json:"-"`
	TranslateTarget    string              `json:"translateTarget"`
	OCREngine          string              `json:"ocrEngine"`
	TranslationEngines []TranslationEngine `json:"translationEngines"`
}

// NewBackup snapshots saved preferences. Callers omit unselected groups by
// setting them to nil. Local encryption material never enters the file format.
func NewBackup(cfg Config, actions []ai.Action) Backup {
	cfg = NormalizeConfig(cfg)
	for _, key := range cfg.credentialSlots() {
		*key = ""
	}
	cfg.TTS = portableSpeech(cfg.TTS)
	custom := append([]ai.Action{}, actions...)
	return Backup{
		Version:   backupVersion,
		General:   &BackupGeneral{cfg.Language, cfg.Appearance, cfg.LaunchAtLogin, cfg.PinOpacity, cfg.PinFollowSpaces},
		Shortcuts: &cfg.Shortcuts, Capture: &cfg.Capture, Pin: &cfg.Pin, Output: &cfg.Output,
		Models: &BackupModels{
			Models: cfg.Models, DefaultTextModel: cfg.DefaultTextModel, DefaultVisionModel: cfg.DefaultVisionModel,
			TranslationModels: cfg.TranslationModels, TranslateTarget: cfg.TranslateTarget, OCREngine: cfg.OCREngine,
			TranslationEngines: cfg.TranslationEngines,
		},
		Speech: &cfg.TTS, Actions: &custom,
	}
}

func (b Backup) empty() bool {
	return b.General == nil && b.Shortcuts == nil && b.Capture == nil && b.Pin == nil &&
		b.Output == nil && b.Models == nil && b.Speech == nil && b.Actions == nil
}

func portableSpeech(t TTSConfig) TTSConfig {
	t.clearLegacy()
	return t
}

func (b Backup) Save(path string) error {
	if b.Speech != nil {
		speech := portableSpeech(*b.Speech)
		b.Speech = &speech
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil || b.empty() || len(data)+1 > maxBackupSize {
		return errInvalidBackup
	}
	return writePrivateFile(path, data)
}

// LoadBackup reads only the portable format, never the local config migration
// path, which can rewrite legacy files. Nothing is persisted until Save.
func LoadBackup(path string, local Config) (Backup, error) {
	f, err := os.Open(path)
	if err != nil {
		return Backup{}, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBackupSize+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || len(data) > maxBackupSize {
		return Backup{}, errInvalidBackup
	}
	var b Backup
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(new(any)) != io.EOF || b.Version != backupVersion || b.empty() {
		return Backup{}, errInvalidBackup
	}
	if err := b.prepare(local); err != nil {
		return Backup{}, err
	}
	return b, nil
}

func (b *Backup) prepare(local Config) error {
	if g := b.General; g != nil {
		if g.Language == "" || g.Appearance == "" || g.PinOpacity < 0.1 || g.PinOpacity > 1 {
			return errInvalidBackup
		}
		g.Language, g.Appearance = normalizeLanguage(g.Language), normalizeAppearance(g.Appearance)
	}
	if b.Shortcuts != nil {
		// Legacy backups predate clipboardHistory: fill the default before
		// validation so they remain importable.
		if strings.TrimSpace(b.Shortcuts.ClipboardHistory) == "" {
			b.Shortcuts.ClipboardHistory = DefaultShortcuts().ClipboardHistory
		}
		if err := ValidateShortcuts(*b.Shortcuts); err != nil {
			return err
		}
	}
	if b.Capture != nil {
		if b.Capture.BorderWidth == 0 {
			return errInvalidBackup
		}
		*b.Capture = sanitizeCaptureConfig(*b.Capture)
	}
	if b.Pin != nil {
		if b.Pin.MaxSize == 0 {
			return errInvalidBackup
		}
		*b.Pin = sanitizePinConfig(*b.Pin)
	}
	if b.Output != nil {
		if b.Output.FilenameTemplate == "" {
			return errInvalidBackup
		}
		*b.Output = sanitizeOutputConfig(*b.Output)
	}
	if b.Actions != nil {
		seen := make(map[string]bool)
		for _, a := range *b.Actions {
			id := strings.TrimSpace(a.ID)
			if id == "" || seen[id] || ai.IsBuiltinActionID(id) {
				return errInvalidBackup
			}
			seen[id] = true
		}
		var reserved []string
		if b.Shortcuts != nil {
			for _, field := range ShortcutFieldOrder {
				reserved = append(reserved, b.Shortcuts.Value(field))
			}
		}
		if err := ai.ValidateCustomActions(*b.Actions, reserved); err != nil {
			return err
		}
	}
	var imported Config
	if m := b.Models; m != nil {
		m.LegacyModel = ""
		if m.TranslateTarget == "" || m.OCREngine == "" {
			return errInvalidBackup
		}
		models := m.Models
		if len(models) == 0 && len(m.LegacyProviders) > 0 {
			models = migrateLegacyProviders(m.LegacyProviders, nil, nil)
		}
		m.LegacyProviders = nil
		imported.Models = sanitizeModels(models)
		m.Models = imported.Models
		m.DefaultTextModel = sanitizeModelSelection(m.DefaultTextModel, imported, false)
		m.DefaultVisionModel = sanitizeModelSelection(m.DefaultVisionModel, imported, true)
		m.TranslateTarget = normalizeTranslateTarget(m.TranslateTarget)
		m.OCREngine = sanitizeEngineSelection(m.OCREngine, imported)
		m.TranslationEngines = sanitizeTranslationEngines(m.TranslationEngines, imported)
		imported.TranslationEngines = m.TranslationEngines
		m.TranslationModels, m.DuplicatesRemoved = normalizeTranslationModels(m.TranslationModels, m.TranslateEngine, imported)
		m.TranslateEngine = ""
	}
	if b.Speech != nil {
		if b.Speech.ModelRef == "" && b.Speech.LegacyProvider == "" {
			return errInvalidBackup
		}
		if b.Speech.LegacyCustom != nil && *b.Speech.LegacyCustom != (legacyTTSCustom{}) {
			return errInvalidBackup
		}
		pool := local.Models
		if b.Models != nil {
			pool = b.Models.Models
		}
		migratedSpeech, migratedModels := migrateLegacyTTS(*b.Speech, pool, nil)
		if len(migratedModels) > len(pool) && b.Models != nil {
			b.Models.Models = sanitizeModels(migratedModels)
			imported.Models = b.Models.Models
			pool = imported.Models
		}
		imported.TTS = normalizeTTS(migratedSpeech, pool)
		b.Speech = &imported.TTS
	}
	keys := local.credentialSlots()
	for id, dest := range imported.credentialSlots() {
		if key := keys[id]; key != nil {
			*dest = *key
		}
	}
	if b.Models != nil {
		b.Models.Models = imported.Models
	}
	return nil
}
