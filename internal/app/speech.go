package app

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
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

type TTSConfig struct {
	DefaultsVersion int         `json:"defaultsVersion"`
	Provider        string      `json:"provider,omitempty"`
	EdgeEnabled     bool        `json:"edgeEnabled,omitempty"` // legacy
	OpenAI          tts.Service `json:"openai"`
	Gemini          tts.Service `json:"gemini"`
	Volc            tts.Service `json:"volcengine"`
	Custom          tts.Service `json:"custom"`
	VoiceZH         string      `json:"voiceZH"`
	VoiceEN         string      `json:"voiceEN"`
	Rate            int         `json:"rate"`
	Pitch           int         `json:"pitch"`
	Volume          int         `json:"volume"`
}

var ChineseVoices = []string{"zh-CN-XiaoxiaoNeural", "zh-CN-YunxiNeural", "zh-CN-XiaoyiNeural", "zh-CN-YunyangNeural", "zh-TW-HsiaoChenNeural"}
var EnglishVoices = []string{"en-US-JennyNeural", "en-US-GuyNeural", "en-US-AriaNeural", "en-GB-SoniaNeural", "en-GB-RyanNeural"}

func (t *TTSConfig) services() map[string]*tts.Service {
	return map[string]*tts.Service{tts.OpenAI: &t.OpenAI, tts.Gemini: &t.Gemini, tts.Volc: &t.Volc, tts.Custom: &t.Custom}
}

func normalizeTTS(t TTSConfig) TTSConfig {
	t.DefaultsVersion = max(1, t.DefaultsVersion)
	if t.Provider == "" && t.EdgeEnabled {
		t.Provider = tts.Edge
	}
	t.EdgeEnabled = false
	switch t.Provider {
	case tts.Edge, tts.OpenAI, tts.Gemini, tts.Volc, tts.Custom:
	default:
		t.Provider = tts.System
	}
	for provider, svc := range t.services() {
		if *svc == (tts.Service{}) {
			*svc = tts.DefaultService(provider)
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

func (t TTSConfig) Service() tts.Service {
	switch t.Provider {
	case tts.OpenAI:
		return t.OpenAI
	case tts.Gemini:
		return t.Gemini
	case tts.Volc:
		return t.Volc
	case tts.Custom:
		return t.Custom
	}
	return tts.Service{}
}

func (c *Coordinator) SpeakText(text string) {
	c.speakText(text, false)
}

func (c *Coordinator) speakText(text string, toolbar bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	c.StopSpeaking()
	cfg := c.Config().TTS
	lang := speechLanguage(text)
	ctx, cancel := context.WithCancel(c.ctx)
	c.speechMu.Lock()
	gen := c.speechGen
	c.speechCancel = cancel
	c.speechMu.Unlock()
	var playback func(bridge.PlaybackState)
	if toolbar {
		playback = func(state bridge.PlaybackState) { bridge.SelectionPlayback(gen, state) }
		playback(bridge.PlaybackBegin)
	}
	go func() {
		defer cancel()
		remaining := text
		var err error
		if cfg.Provider != tts.System {
			remaining, err = cfg.playOnline(ctx, text, lang, playback)
		}
		if (cfg.Provider == tts.System || err != nil) && ctx.Err() == nil {
			mygo.RunOnMain(func() {
				err = bridge.TTSSpeak(ctx, remaining, lang)
				if err == nil && cfg.Provider != tts.System {
					c.reportStatusKey(i18n.PanelSpeechFallback)
				}
			})
			if err == nil {
				err = waitForSpeech(ctx, bridge.TTSSpeaking, playback)
			}
		}
		mygo.RunOnMain(func() {
			c.speechMu.Lock()
			current := gen == c.speechGen && ctx.Err() == nil
			if current {
				c.speechCancel = nil
			}
			c.speechMu.Unlock()
			if !current {
				return
			}
			if err != nil {
				c.reportStatusKey(i18n.PanelSpeakFailed)
			}
			if playback != nil {
				playback(bridge.PlaybackIdle)
			} else {
				c.panel.SpeechEnded(err != nil)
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

func (cfg TTSConfig) playOnline(ctx context.Context, text, lang string, playback func(bridge.PlaybackState)) (string, error) {
	svc := cfg.Service()
	return playSpeech(ctx, text, playback, func(chunk string) ([]byte, error) {
		if cfg.Provider == tts.Edge {
			voice := cfg.VoiceEN
			if lang == "zh-CN" {
				voice = cfg.VoiceZH
			}
			return synthesizeEdge(ctx, chunk, voice, cfg)
		}
		return tts.Synthesize(ctx, cfg.Provider, svc, svc.APIKey, tts.Task{Text: chunk, Language: lang, Rate: cfg.Rate, Pitch: cfg.Pitch, Volume: cfg.Volume})
	})
}

// TestSpeech uses the current draft. Never fall back: a preview must play
// the selected provider or report its failure.
func (c *Coordinator) TestSpeech(ctx context.Context, cfg TTSConfig, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.StopSpeaking()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.speechMu.Lock()
	gen := c.speechGen
	c.speechCancel = cancel
	c.speechMu.Unlock()
	defer func() {
		c.speechMu.Lock()
		current := c.speechGen == gen
		if current {
			c.speechCancel = nil
		}
		c.speechMu.Unlock()
		if current && cfg.Provider == tts.System && ctx.Err() != nil {
			_ = bridge.TTSStop(context.Background())
		}
	}()
	lang := speechLanguage(text)
	if cfg.Provider != tts.System {
		_, err := cfg.playOnline(ctx, text, lang, nil)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if err := bridge.TTSSpeak(ctx, text, lang); err != nil {
		return err
	}
	return waitForSpeech(ctx, bridge.TTSSpeaking, nil)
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

func (c *Coordinator) StopSpeaking() {
	c.speechMu.Lock()
	previous := c.speechGen
	c.speechGen++
	cancel := c.speechCancel
	c.speechCancel = nil
	c.speechMu.Unlock()
	if cancel != nil {
		cancel()
		bridge.SelectionPlayback(previous, bridge.PlaybackIdle)
	}
	_ = bridge.TTSStop(context.Background())
}

func playSpeech(ctx context.Context, text string, playback func(bridge.PlaybackState), synthesize func(string) ([]byte, error)) (string, error) {
	// Keep individual requests below the SSML message limit even after escaping.
	runes := []rune(text)
	for len(runes) > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := min(1800, len(runes))
		if n < len(runes) {
			for i := n - 1; i > n/2; i-- {
				if strings.ContainsRune("。！？.!?\n ", runes[i]) {
					n = i + 1
					break
				}
			}
		}
		chunk := strings.TrimSpace(string(runes[:n]))
		if chunk == "" {
			runes = runes[n:]
			continue
		}
		audio, err := synthesize(chunk)
		if err != nil {
			return string(runes), err
		}
		if err := playAudio(ctx, audio, playback); err != nil {
			if playback != nil && ctx.Err() == nil {
				playback(bridge.PlaybackPreparing)
			}
			return string(runes), err
		}
		runes = runes[n:]
		if len(runes) > 0 && playback != nil && ctx.Err() == nil {
			playback(bridge.PlaybackPreparing)
		}
	}
	return "", nil
}

func synthesizeEdge(ctx context.Context, text, voice string, cfg TTSConfig) ([]byte, error) {
	client, err := edge.NewCommunicate(html.EscapeString(text), edge.SetVoice(voice),
		edge.SetRate(fmt.Sprintf("%+d%%", cfg.Rate)), edge.SetVolume(fmt.Sprintf("%+d%%", cfg.Volume)),
		edge.SetPitch(fmt.Sprintf("%+dHz", cfg.Pitch)))
	if err != nil {
		return nil, err
	}
	// Stream has no context parameter. Discard late responses after Stop without
	// creating a file or starting a player for a superseded utterance.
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

func playAudio(ctx context.Context, audio []byte, playback func(bridge.PlaybackState)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	ext := ".mp3"
	if len(audio) >= 12 && string(audio[:4]) == "RIFF" {
		ext = ".wav"
	}
	f, err := os.CreateTemp("", "kairo-speech-*"+ext)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(audio)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	player := exec.CommandContext(ctx, "/usr/bin/afplay", f.Name())
	if err := player.Start(); err != nil {
		return err
	}
	if playback != nil {
		playback(bridge.PlaybackPlaying)
	}
	return player.Wait()
}
