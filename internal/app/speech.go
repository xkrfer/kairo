package app

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	edge "github.com/wujunwei928/edge-tts-go/edge_tts"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/translate"
	"github.com/xkrfer/kairo/internal/intel/tts"
)

type legacyTTSCustom struct {
	Endpoint string `json:"endpoint,omitempty"`
	Model    string `json:"model,omitempty"`
	Voice    string `json:"voice,omitempty"`
}

// TTSConfig stores speech playback preferences and the selected service or
// configured TTS model reference. Legacy provider fields are accepted only when
// loading or importing older configurations and are never re-exported.
type TTSConfig struct {
	ModelRef string `json:"modelRef,omitempty"`
	VoiceZH  string `json:"voiceZH"`
	VoiceEN  string `json:"voiceEN"`
	Rate     int    `json:"rate"`
	Pitch    int    `json:"pitch"`
	Volume   int    `json:"volume"`

	// Legacy fields for backward-compatible config/backup import only.
	LegacyDefaultsVersion int              `json:"defaultsVersion,omitempty"`
	LegacyProvider        string           `json:"provider,omitempty"`
	LegacyEdgeEnabled     bool             `json:"edgeEnabled,omitempty"`
	LegacyOpenAI          *tts.Service     `json:"openai,omitempty"`
	LegacyGemini          *tts.Service     `json:"gemini,omitempty"`
	LegacyVolc            *tts.Service     `json:"volcengine,omitempty"`
	LegacyCustom          *legacyTTSCustom `json:"custom,omitempty"`
}

var ChineseVoices = []string{"zh-CN-XiaoxiaoNeural", "zh-CN-YunxiNeural", "zh-CN-XiaoyiNeural", "zh-CN-YunyangNeural", "zh-TW-HsiaoChenNeural"}
var EnglishVoices = []string{"en-US-JennyNeural", "en-US-GuyNeural", "en-US-AriaNeural", "en-GB-SoniaNeural", "en-GB-RyanNeural"}

func defaultTTSModelName(protocol string) string {
	switch protocol {
	case tts.Gemini:
		return "Gemini TTS"
	case tts.Volc:
		return "Volcengine TTS"
	case tts.MOSS:
		return "MOSS TTS"
	default:
		return "OpenAI TTS"
	}
}

func isLegacyDefaultTTS(protocol string, svc tts.Service) bool {
	def := tts.DefaultService(protocol)
	if svc == def {
		return true
	}
	// Earlier builds persisted the full /v1/audio/speech OpenAI endpoint and
	// gemini-2.5-flash-preview-tts model by default.
	if protocol == tts.OpenAI && svc.Endpoint == "https://api.openai.com/v1/audio/speech" && svc.Model == def.Model && svc.Voice == def.Voice && svc.AppID == "" {
		return true
	}
	if protocol == tts.Gemini && svc.Endpoint == def.Endpoint && svc.Model == "gemini-2.5-flash-preview-tts" && svc.Voice == def.Voice && svc.AppID == "" {
		return true
	}
	return false
}

// migrateLegacyTTS converts pre-unified TTSConfig provider blocks into unified
// TTS ModelConfig entries and sets ModelRef accordingly.
func migrateLegacyTTS(t TTSConfig, existing []ModelConfig, credValues map[string]string) (TTSConfig, []ModelConfig) {
	models := append([]ModelConfig(nil), existing...)
	if strings.TrimSpace(t.ModelRef) != "" {
		t.clearLegacy()
		return t, models
	}

	legacyProvider := strings.ToLower(strings.TrimSpace(t.LegacyProvider))
	if legacyProvider == "" && t.LegacyEdgeEnabled {
		legacyProvider = tts.Edge
	}

	geminiDef := tts.DefaultService(tts.Gemini)
	if t.LegacyGemini != nil && t.LegacyDefaultsVersion == 0 &&
		strings.TrimSpace(t.LegacyGemini.Endpoint) == geminiDef.Endpoint &&
		strings.TrimSpace(t.LegacyGemini.Model) == "gemini-2.5-flash-preview-tts" {
		cp := *t.LegacyGemini
		cp.Model = geminiDef.Model
		t.LegacyGemini = &cp
	}

	type legacyEntry struct {
		protocol string
		svc      *tts.Service
	}
	entries := []legacyEntry{
		{tts.OpenAI, t.LegacyOpenAI},
		{tts.Gemini, t.LegacyGemini},
		{tts.Volc, t.LegacyVolc},
	}

	usedIDs := make(map[string]bool, len(models))
	for _, m := range models {
		usedIDs[m.ID] = true
	}

	migratedID := make(map[string]string)
	for _, entry := range entries {
		if entry.svc == nil && legacyProvider != entry.protocol {
			continue
		}
		var svc tts.Service
		if entry.svc != nil {
			svc = *entry.svc
		}
		if svc == (tts.Service{}) {
			svc = tts.DefaultService(entry.protocol)
		}
		key := strings.TrimSpace(svc.APIKey)
		if key == "" && credValues != nil {
			key = strings.TrimSpace(credValues[svc.KeyRef(entry.protocol)])
			if key == "" && entry.protocol == tts.OpenAI {
				// Earlier builds stored the OpenAI default with /v1/audio/speech.
				alt := svc
				alt.Endpoint = "https://api.openai.com/v1/audio/speech"
				key = strings.TrimSpace(credValues[alt.KeyRef(entry.protocol)])
			}
		}
		selected := legacyProvider == entry.protocol
		customized := !isLegacyDefaultTTS(entry.protocol, svc)
		if !selected && key == "" && !customized {
			continue
		}
		id := "tts-" + entry.protocol
		for suffix := 2; usedIDs[id]; suffix++ {
			id = fmt.Sprintf("tts-%s-%d", entry.protocol, suffix)
		}
		usedIDs[id] = true
		migratedID[entry.protocol] = id
		models = append(models, ModelConfig{
			ID:       id,
			Name:     defaultTTSModelName(entry.protocol),
			Kind:     ModelKindTTS,
			Protocol: entry.protocol,
			BaseURL:  strings.TrimRight(strings.TrimSpace(svc.Endpoint), "/"),
			APIKey:   key,
			AppID:    strings.TrimSpace(svc.AppID),
			Model:    strings.TrimSpace(svc.Model),
			Voice:    strings.TrimSpace(svc.Voice),
		})
	}

	switch legacyProvider {
	case tts.Edge:
		t.ModelRef = tts.Edge
	case tts.OpenAI, tts.Gemini, tts.Volc:
		if id := migratedID[legacyProvider]; id != "" {
			t.ModelRef = id
		} else {
			t.ModelRef = tts.System
		}
	default:
		t.ModelRef = tts.System
	}
	t.clearLegacy()
	return t, models
}

func (t *TTSConfig) clearLegacy() {
	t.LegacyDefaultsVersion = 0
	t.LegacyProvider = ""
	t.LegacyEdgeEnabled = false
	t.LegacyOpenAI = nil
	t.LegacyGemini = nil
	t.LegacyVolc = nil
	t.LegacyCustom = nil
}

func normalizeTTS(t TTSConfig, models []ModelConfig) TTSConfig {
	t.clearLegacy()
	ref := strings.TrimSpace(t.ModelRef)
	switch ref {
	case "", tts.System:
		t.ModelRef = tts.System
	case tts.Edge:
		t.ModelRef = tts.Edge
	default:
		if _, ok := findTTSModel(models, ref); ok {
			t.ModelRef = ref
		} else {
			t.ModelRef = tts.System
		}
	}
	if !slices.Contains(ChineseVoices, t.VoiceZH) {
		t.VoiceZH = ChineseVoices[0]
	}
	if !slices.Contains(EnglishVoices, t.VoiceEN) {
		t.VoiceEN = EnglishVoices[0]
	}
	t.Rate = min(100, max(-50, t.Rate))
	t.Pitch = min(50, max(-50, t.Pitch))
	t.Volume = min(100, max(-90, t.Volume))
	return t
}

func findTTSModel(models []ModelConfig, id string) (ModelConfig, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ModelConfig{}, false
	}
	for _, m := range models {
		if m.ID == id && m.IsTTS() {
			return m, true
		}
	}
	return ModelConfig{}, false
}

func (c *Coordinator) speakText(text string, playback func(bridge.PlaybackState)) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	c.StopSpeaking()
	full := c.Config()
	cfg := full.TTS
	model, hasModel := ResolveTTSModel(full, cfg.ModelRef)
	lang := speechLanguage(text)
	c.recordSpeechHistory(text, lang, cfg, model, hasModel)
	ctx, cancel := context.WithCancel(c.ctx)
	gen := c.speechGen
	c.speechCancel = func() {
		cancel()
		playback(bridge.PlaybackIdle)
	}
	go func() {
		defer cancel()
		remaining := text
		var err error
		online := cfg.ModelRef != tts.System
		if online {
			remaining, err = playOnlineSpeech(ctx, cfg, model, hasModel, text, lang, playback)
		}
		if (!online || err != nil) && ctx.Err() == nil {
			speed := 1.0 + float64(cfg.Rate)/100.0
			mygo.RunOnMain(func() {
				err = bridge.TTSSpeakWithRate(ctx, remaining, lang, speed)
				if err == nil && online {
					c.reportStatusKey(i18n.PanelSpeechFallback)
				}
			})
			if err == nil {
				err = waitForSpeech(ctx, bridge.TTSSpeaking, playback)
			}
		}
		mygo.RunOnMain(func() {
			if gen != c.speechGen || ctx.Err() != nil {
				return
			}
			c.speechCancel = nil
			if err != nil {
				c.reportStatusKey(i18n.PanelSpeakFailed)
				playback(bridge.PlaybackFailed)
			} else {
				playback(bridge.PlaybackIdle)
			}
		})
	}()
}

func speechLanguage(text string) string {
	if lang := translate.DetectLanguage(text); lang == translate.LanguageZhCN || lang == translate.LanguageZhTW {
		return "zh-CN"
	}
	return "en-US"
}

func playOnlineSpeech(ctx context.Context, cfg TTSConfig, model ModelConfig, hasModel bool, text, lang string, playback func(bridge.PlaybackState)) (string, error) {
	player := &bridge.SpeechPlayer{}
	// Gemini and MOSS TTS have no server-side speed parameter; apply
	// pitch-preserved client-side time-stretching in AVAudioEngine.
	if cfg.ModelRef != tts.Edge && hasModel && (model.Protocol == tts.Gemini || model.Protocol == tts.MOSS) {
		player.SetSpeed(1.0 + float64(cfg.Rate)/100.0)
	}
	return playSpeech(ctx, text, playback, player, func(ctx context.Context, chunk string, emit func(tts.Audio) error) error {
		if cfg.ModelRef == tts.Edge {
			voice := cfg.VoiceEN
			if lang == "zh-CN" {
				voice = cfg.VoiceZH
			}
			data, err := synthesizeEdge(ctx, chunk, voice, cfg)
			if err != nil {
				return err
			}
			return emit(tts.Audio{Data: data})
		}
		if !hasModel || !model.ValidTTS() {
			return errors.New("speech model unavailable")
		}
		svc := model.TTSService()
		return tts.Stream(ctx, model.Protocol, svc, model.APIKey, tts.Task{Text: chunk, Language: lang, Rate: cfg.Rate, Pitch: cfg.Pitch, Volume: cfg.Volume}, emit)
	})
}

// TestSpeech uses the current draft. Never fall back: a preview must play
// the selected provider or report its failure.
func (c *Coordinator) TestSpeech(ctx context.Context, cfg TTSConfig, model *ModelConfig, text string, playback func(bridge.PlaybackState)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lang := speechLanguage(text)
	var gen uint64
	var startErr error
	isSystem := cfg.ModelRef == "" || cfg.ModelRef == tts.System
	mygo.RunOnMain(func() {
		if ctx.Err() != nil || c.ctx.Err() != nil {
			cancel()
			return
		}
		c.StopSpeaking()
		gen = c.speechGen
		c.speechCancel = cancel
		if isSystem {
			startErr = bridge.TTSSpeakWithRate(ctx, text, lang, 1.0+float64(cfg.Rate)/100.0)
		}
	})
	if gen == 0 {
		return context.Canceled
	}
	defer mygo.RunOnMain(func() {
		if gen != c.speechGen {
			return
		}
		c.speechCancel = nil
		if isSystem && ctx.Err() != nil {
			_ = bridge.TTSStop(context.Background())
		}
	})
	if startErr != nil {
		return startErr
	}
	if !isSystem {
		var resolved ModelConfig
		hasModel := false
		if model != nil {
			resolved = *model
			hasModel = true
		}
		_, err := playOnlineSpeech(ctx, cfg, resolved, hasModel, text, lang, playback)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return waitForSpeech(ctx, bridge.TTSSpeaking, playback)
}

func waitForSpeech(ctx context.Context, speaking func() bool, playback func(bridge.PlaybackState)) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	started := false
	startupDeadline := time.Now().Add(time.Second)
	for ctx.Err() == nil {
		if speaking() {
			if !started && playback != nil {
				playback(bridge.PlaybackPlaying)
			}
			started = true
		} else if started {
			return nil
		} else if time.Now().After(startupDeadline) {
			return errors.New("speech playback did not start")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

// StopSpeaking runs on the main thread, like all changes to the active speaker.
func (c *Coordinator) StopSpeaking() {
	c.speechGen++
	cancel := c.speechCancel
	c.speechCancel = nil
	if cancel != nil {
		cancel()
	}
	_ = bridge.TTSStop(context.Background())
}

func synthesizeEdge(ctx context.Context, text, voice string, cfg TTSConfig) ([]byte, error) {
	client, err := edge.NewCommunicate(html.EscapeString(text), edge.SetVoice(voice),
		edge.SetRate(fmt.Sprintf("%+d%%", cfg.Rate)), edge.SetVolume(fmt.Sprintf("%+d%%", cfg.Volume)),
		edge.SetPitch(fmt.Sprintf("%+dHz", cfg.Pitch)))
	if err != nil {
		return nil, err
	}
	// Stream has no context parameter. Discard late responses after Stop without
	// starting a player for a superseded utterance.
	request, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	result := make(chan []byte, 1)
	go func() {
		if request.Err() != nil {
			return
		}
		audio, err := client.Stream()
		if err != nil {
			audio = nil
		}
		result <- audio
	}()
	select {
	case <-request.Done():
		return nil, request.Err()
	case audio := <-result:
		if len(audio) == 0 {
			return nil, errors.New("speech synthesis failed")
		}
		return audio, nil
	}
}
