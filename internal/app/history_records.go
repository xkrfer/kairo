package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/bridge"
	clip "github.com/xkrfer/kairo/internal/clipboard"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
)

func (c *Coordinator) historyStoreForWrite() *clip.Store {
	if c == nil || c.clipSvc == nil || c.clipSvc.store == nil {
		return nil
	}
	if !c.Config().ClipboardHistory.Enabled {
		return nil
	}
	return c.clipSvc.store
}

func (c *Coordinator) notifyHistoryUpdated() {
	if c == nil || c.clipWindow == nil || c.clipState == nil {
		return
	}
	mygo.RunOnMain(func() {
		if c.clipWindow != nil && c.clipState != nil {
			c.refreshClipboardPanel()
		}
	})
}

func encodePNGBytes(img *image.NRGBA) []byte {
	if img == nil || img.Rect.Empty() {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// copyTextInternal writes text to the clipboard tagged as a Kairo-internal write
// so the clipboard watcher never duplicates OCR/translation/AI results into the Text tab.
func (c *Coordinator) copyTextInternal(text string) error {
	if c == nil {
		return nil
	}
	if err := bridge.ClipboardHistoryWrite(c.ctx, bridge.HistoryWriteRequest{Kind: "text", Text: text}); err == nil {
		return nil
	}
	return bridge.ClipboardWriteText(c.ctx, text)
}

func (c *Coordinator) recordScreenshotHistory(img *image.NRGBA, origin string) (clip.Entry, bool) {
	store := c.historyStoreForWrite()
	if store == nil || img == nil || img.Rect.Empty() {
		return clip.Entry{}, false
	}
	data := encodePNGBytes(img)
	if len(data) == 0 {
		return clip.Entry{}, false
	}
	entry, ok := store.AddRecord(clip.Record{
		Kind:       clip.KindImage,
		ImagePNG:   data,
		Width:      img.Rect.Dx(),
		Height:     img.Rect.Dy(),
		Origin:     origin,
		SourceName: "Kairo",
	})
	if ok {
		if c.clipSvc != nil && c.clipSvc.indexer != nil && !entry.TextIndexed {
			c.clipSvc.indexer.Enqueue(entry.ID)
		}
		c.notifyHistoryUpdated()
	}
	return entry, ok
}

func (c *Coordinator) recordOCRHistory(img *image.NRGBA, text string, barcodes []string, engine string, isQR bool) {
	store := c.historyStoreForWrite()
	if store == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" && len(barcodes) == 0 {
		return
	}
	title := ""
	if isQR && c.bundle != nil {
		title = c.bundle.TNow(i18n.ActionQR)
	}
	engineLabel := c.ocrEngineLabel(engine)
	rec := clip.Record{
		Kind:       clip.KindOCR,
		Title:      title,
		Text:       text,
		Barcodes:   barcodes,
		IsQR:       isQR,
		Engine:     engineLabel,
		ImagePNG:   encodePNGBytes(img),
		SourceName: "Kairo",
	}
	if img != nil && !img.Rect.Empty() {
		rec.Width, rec.Height = img.Rect.Dx(), img.Rect.Dy()
	}
	if _, ok := store.AddRecord(rec); ok {
		c.notifyHistoryUpdated()
	}
}

func (c *Coordinator) ocrEngineLabel(engine string) string {
	if engine == "" || engine == EngineSystem {
		if c.bundle != nil {
			return c.bundle.TNow(i18n.SettingsOCRSystem)
		}
		return "Apple Vision"
	}
	cfg := c.Config()
	if m, ok := ResolveLLMModel(cfg, engine); ok {
		return m.DisplayName()
	}
	return engine
}

func (c *Coordinator) recordTranslationHistory(sourceText, translatedText, sourceLang, targetLang, engineLabel string) {
	store := c.historyStoreForWrite()
	if store == nil {
		return
	}
	sourceText = strings.TrimSpace(sourceText)
	translatedText = strings.TrimSpace(translatedText)
	if sourceText == "" || translatedText == "" {
		return
	}
	if _, ok := store.AddRecord(clip.Record{
		Kind:       clip.KindTranslate,
		SourceText: sourceText,
		Text:       translatedText,
		SourceLang: sourceLang,
		TargetLang: targetLang,
		Engine:     engineLabel,
		SourceName: "Kairo",
	}); ok {
		c.notifyHistoryUpdated()
	}
}

func (c *Coordinator) recordAIHistory(act ai.Action, sourceText string, img *image.NRGBA, output, modelLabel string) {
	store := c.historyStoreForWrite()
	if store == nil {
		return
	}
	output = strings.TrimSpace(output)
	if output == "" {
		return
	}
	title := c.actionDisplayName(act)
	if title == "" && c.bundle != nil {
		title = c.bundle.TNow(i18n.PanelTitleAI)
	}
	rec := clip.Record{
		Kind:       clip.KindAI,
		Title:      title,
		ActionID:   act.ID,
		SourceText: strings.TrimSpace(sourceText),
		Text:       output,
		Engine:     modelLabel,
		ImagePNG:   encodePNGBytes(img),
		SourceName: "Kairo",
	}
	if img != nil && !img.Rect.Empty() {
		rec.Width, rec.Height = img.Rect.Dx(), img.Rect.Dy()
	}
	if _, ok := store.AddRecord(rec); ok {
		c.notifyHistoryUpdated()
	}
}

func (c *Coordinator) recordSpeechHistory(text, lang string, cfg TTSConfig, model ModelConfig, hasModel bool) {
	store := c.historyStoreForWrite()
	if store == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	engine := cfg.ModelRef
	voice := ""
	switch cfg.ModelRef {
	case "edge":
		if strings.HasPrefix(lang, "zh") {
			voice = cfg.VoiceZH
		} else {
			voice = cfg.VoiceEN
		}
	case "system", "":
		engine = "system"
	default:
		if hasModel {
			engine = model.DisplayName()
			voice = model.Voice
		}
	}
	if _, ok := store.AddRecord(clip.Record{
		Kind:       clip.KindSpeech,
		Text:       text,
		TargetLang: lang,
		Engine:     engine,
		Voice:      voice,
		SourceName: "Kairo",
	}); ok {
		c.notifyHistoryUpdated()
	}
}

func (c *Coordinator) recordRecordingHistory(p bridge.RecordingExportPayload) {
	store := c.historyStoreForWrite()
	if store == nil || strings.TrimSpace(p.FilePath) == "" {
		return
	}
	var coverPNG []byte
	if p.CoverBase64 != "" {
		if decoded, err := base64.StdEncoding.DecodeString(p.CoverBase64); err == nil {
			coverPNG = decoded
		}
	}
	title := filepath.Base(p.FilePath)
	if p.CopyMedia && p.Format != "" {
		title = "Clip." + strings.ToLower(p.Format)
	}
	if _, ok := store.AddRecord(clip.Record{
		Kind:        clip.KindRecording,
		Title:       title,
		FilePath:    p.FilePath,
		CopyMedia:   p.CopyMedia,
		Format:      p.Format,
		DurationSec: p.DurationSec,
		Width:       p.Width,
		Height:      p.Height,
		FileSize:    p.FileSize,
		ImagePNG:    coverPNG,
		SourceName:  "Kairo",
	}); ok {
		c.notifyHistoryUpdated()
	}
}

func (c *Coordinator) modelDisplayLabel(cfg Config, ref string, preferVision bool) string {
	targetRef := strings.TrimSpace(ref)
	if targetRef == "" {
		if preferVision {
			targetRef = cfg.DefaultVisionModel
			if targetRef == "" {
				targetRef = cfg.DefaultTextModel
			}
		} else {
			targetRef = cfg.DefaultTextModel
		}
	}
	if m, ok := ResolveLLMModel(cfg, targetRef); ok {
		return m.DisplayName()
	}
	if preferVision && strings.TrimSpace(cfg.VisionModel) != "" {
		return cfg.VisionModel
	}
	return cfg.Model
}
