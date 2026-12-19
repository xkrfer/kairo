package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/asr"
	"github.com/xkrfer/kairo/internal/subtitle"
)

type captionPhase uint8

const (
	idle captionPhase = iota
	confirming
	listening
	paused
	reviewing
)

type captionRow struct {
	subtitle.Line
	Seconds int `json:"seconds"`
}

type captionView struct {
	Visible bool           `json:"visible"`
	Chinese bool           `json:"chinese"`
	Row     *captionRow    `json:"row,omitempty"`
	Ended   bool           `json:"ended"`
	Offset  int            `json:"offset"`
	Status  string         `json:"status"`
	Locked  bool           `json:"locked"`
	Paused  bool           `json:"paused"`
	Style   subtitle.Style `json:"style"`
}

type captionSession struct {
	started                             time.Time
	rows                                map[int]captionRow
	offset, last                        int
	retry                               chan int
	phase                               captionPhase
	token                               uint64
	cancel                              context.CancelFunc
	changes                             chan subtitle.Processors
	view                                captionView
	approvedTranslation                 string
	polishRevision, translationRevision uint64
}

func (c *Coordinator) CaptionState() (active, suspended, locked bool) {
	s := &c.captions
	return s.phase == listening || s.phase == paused, s.phase == paused, s.view.Locked
}

func (c *Coordinator) ReviewingCaptions() bool { return c.captions.phase == reviewing }

func (c *Coordinator) CloseCaptionHistory() {
	if c.ReviewingCaptions() {
		c.stopCaptions()
	}
}

func (c *Coordinator) captionText(zh, en string) string {
	if c.bundle.Locale() == i18n.LocaleZhCN {
		return zh
	}
	return en
}

func (c *Coordinator) renderCaptions(menu bool) {
	s := &c.captions
	s.view.Visible, s.view.Paused, _ = c.CaptionState()
	s.view.Ended = s.phase == reviewing
	s.view.Offset = s.offset
	s.view.Visible = s.view.Visible || s.view.Ended
	s.view.Chinese = c.bundle.Locale() == i18n.LocaleZhCN
	data, _ := json.Marshal(s.view)
	s.view.Row = nil // History stays in the panel; send only the changed row.
	var fn func(int32)
	if s.view.Visible {
		fn = c.captionAction
	}
	bridge.CaptionPanel(string(data), fn)
	if menu && c.OnCaptionChange != nil {
		c.OnCaptionChange()
	}
}

func (c *Coordinator) ToggleCaptions() {
	if c.captions.phase != idle && c.captions.phase != reviewing {
		c.finishCaptions()
		return
	}
	cfg := c.Config()
	cc := cfg.Captions
	tr := c.captionText
	if cc.ASR.Validate() != nil {
		if c.OpenCaptionSettings != nil {
			c.OpenCaptionSettings()
		}
		message := tr("请检查语音识别地址、模型、语言和密钥", "Check the recognition URL, model, language and API key")
		if cc.ASR.Provider == asr.Apple {
			message = tr("请选择本机支持的语音语言", "Select an on-device speech language")
		}
		bridge.ShowToast(0, message, true)
		return
	}
	services := c.captionServices(cfg)
	scope := tr("全部系统声音（不含 Kairo）", "All system audio except Kairo")
	if cc.Application != "" {
		scope = bridge.CaptionApplicationName(cc.Application)
		if scope == "" {
			if c.OpenCaptionSettings != nil {
				c.OpenCaptionSettings()
			}
			bridge.ShowToast(0, c.bundle.TNow(i18n.CaptionAppUnavailable), true)
			return
		}
	}
	info := []string{tr("声音来源：", "Audio source: ") + scope}
	if cc.ASR.Provider == asr.Apple {
		info = append(info, tr("Apple Speech 在本机识别，音频不会上传。语言：", "Apple Speech processes audio on this Mac. Language: ")+cc.ASR.AppleLocale)
	} else {
		info = append(info, tr("音频发送至：", "Audio sent to: ")+serviceHost(cc.ASR.Endpoint))
	}
	if cc.Polish {
		if services.processors.Polish == nil {
			info = append(info, tr("润色模型不可用，将保留原文。", "No editing model available. Using raw text."))
		} else {
			info = append(info, tr("文字润色：", "Text editing: ")+services.polish.host())
		}
	}
	if cc.Style.Mode != "original" {
		if services.processors.Translate == nil {
			info = append(info, tr("翻译不可用，将仅显示原文。", "No translator available. Showing originals only."))
		} else {
			info = append(info, tr("文字翻译：", "Translation: ")+services.translation.host()+" → "+cc.Target)
		}
	} else {
		withTranslation := cfg
		withTranslation.Captions.Style.Mode = "both"
		optional := c.captionServices(withTranslation).translation
		if optional.endpoint != "" {
			services.translation = optional
			info = append(info, tr("仅切到双语或译文后发送文字至：", "Text only if you switch to bilingual or translated captions: ")+optional.host())
		}
	}
	if cc.ASR.Provider == asr.Apple {
		info = append(info, tr("需要系统录音权限，旧版 macOS 还需语音识别权限。", "System audio access is required. Older macOS versions also require speech recognition access."))
	} else {
		info = append(info, tr("需要系统录音权限。", "System audio capture permission is required."))
	}
	info = append(info, tr("字幕仅在内存中保留，关闭窗口或新开一场时清空。不保存录音。", "Captions stay in memory until you close the window or start another session. No audio is saved."))
	if services.translation.endpoint != "" {
		info = append(info, tr("在线翻译可能发送短语、整句和相邻一句用于修订，增加调用次数。", "Online translation may send drafts, full sentences and adjacent context for revision, increasing request counts."))
	}
	if cc.ASR.Provider != asr.Apple || services.polish.endpoint != "" || services.translation.endpoint != "" {
		info = append(info, tr("在线服务可能收费。", "Online services may incur charges."))
	}
	s := &c.captions
	previous := s.phase
	s.phase = confirming
	s.token++
	token := s.token
	opts := mygo.MessageOptions{Type: mygo.MessageQuestion, Message: tr("开始实时字幕？", "Start live captions?"), Detail: strings.Join(info, "\n"), Buttons: []string{tr("开始", "Start"), tr("取消", "Cancel")}, CancelButton: 1}
	go func() {
		result, err := mygo.Dialog.Message(opts)
		mygo.RunOnMain(func() {
			if s.token != token || s.phase != confirming {
				return
			}
			s.phase = previous
			if err == nil && result.Button == 0 && c.ctx.Err() == nil {
				if previous == reviewing {
					c.stopCaptions()
				}
				s.approvedTranslation = services.translation.endpoint
				c.startCaptions(cfg, services)
			}
		})
	}()
}

func (c *Coordinator) startCaptions(cfg Config, services captionServices) {
	s := &c.captions
	if s.phase != paused {
		s.started = time.Now()
		s.rows = make(map[int]captionRow)
	}
	s.offset = s.last
	s.token++
	token := s.token
	ctx, cancel := context.WithCancel(c.ctx)
	s.cancel = cancel
	s.phase = listening
	s.polishRevision, s.translationRevision = 0, 0
	changes := make(chan subtitle.Processors, 1)
	s.changes = changes
	s.retry = make(chan int, 16)
	s.view = captionView{Locked: s.view.Locked, Style: cfg.Captions.Style, Status: c.captionText("正在启动字幕…", "Starting captions…")}
	if services.processors.Translate == nil {
		s.view.Style.Mode = "original"
	}
	c.renderCaptions(true)
	events := make(chan subtitle.Event, 32)
	ready := make(chan struct{})
	status := func(code int32) {
		go mygo.RunOnMain(func() {
			if s.token != token || ctx.Err() != nil {
				return
			}
			if code == 0 {
				close(ready)
				if s.last == s.offset {
					s.view.Status = c.captionText("正在听取系统声音…", "Listening for audio…")
					c.renderCaptions(false)
				}
				return
			}
			c.endCapture()
			s.phase = paused
			tr := c.captionText
			switch code {
			case -1:
				s.view.Status = tr("请允许屏幕与系统录音权限", "Allow Screen & System Audio Recording")
				c.showPermissionPrompt(true, 0)
			case -3:
				s.view.Status = tr("找不到指定应用，已暂停", "Selected app unavailable. Paused.")
			case bridge.CaptionAudioOverflow:
				s.view.Status = tr("处理过慢，已暂停。请重试", "Processing too slowly. Paused. Retry to resume.")
			case bridge.SpeechPermissionDenied:
				s.view.Status = tr("请在系统设置 → 隐私与安全性 → 语音识别中允许 Kairo，然后继续。", "Allow Kairo in System Settings → Privacy & Security → Speech Recognition, then resume.")
			case bridge.SpeechLocaleUnavailable:
				s.view.Status = tr("本机无法识别该语言，请检查听写语言或切换识别语言。", "On-device recognition unavailable. Check Dictation languages or choose another language.")
			case bridge.SpeechRecognitionFailed:
				s.view.Status = tr("本机语音识别中断，已暂停。请重试。", "On-device speech recognition stopped. Resume to retry.")
			case -5:
				s.view.Status = tr("识别连接中断，请检查配置或恢复重试", "Recognition disconnected. Check settings or resume to retry.")
			default:
				s.view.Status = tr("音频采集失败，已暂停", "Audio capture failed. Paused.")
			}
			c.renderCaptions(true)
		})
	}
	if err := startRecognition(ctx, token, cfg.Captions, ready, events, status); err != nil {
		status(-2)
		return
	}
	go subtitle.Run(ctx, events, changes, s.retry, services.processors, func(line subtitle.Line) {
		mygo.RunOnMain(func() {
			if s.token != token || ctx.Err() != nil {
				return
			}
			s.apply(line, time.Now())
			c.renderCaptions(false)
		})
	})
}

func startRecognition(ctx context.Context, token uint64, cfg subtitle.Config, ready <-chan struct{}, events chan<- asr.Event, status func(int32)) error {
	switch cfg.ASR.Provider {
	case asr.Apple:
		return bridge.AppleCaptions(token, cfg.Application, cfg.ASR.AppleLocale, events, status)
	case asr.Realtime:
		pcm := make(chan []byte, 256)
		if err := bridge.CaptionAudio(token, cfg.Application, pcm, status); err != nil {
			return err
		}
		go func() {
			select {
			case <-ctx.Done():
				return
			case <-ready:
			}
			_ = cfg.ASR.Stream(ctx, pcm, func(e asr.Event) {
				select {
				case events <- e:
				case <-ctx.Done():
				}
			})
			if ctx.Err() == nil {
				status(-5)
			}
		}()
	default:
		return cfg.ASR.Validate()
	}
	return nil
}

func (s *captionSession) apply(line subtitle.Line, now time.Time) {
	line.Order += s.offset
	s.last = max(s.last, line.Order)
	row, ok := s.rows[line.Order]
	if !ok {
		row.Seconds = int(now.Sub(s.started) / time.Second)
	}
	row.Line = line
	if line.Original == "" {
		delete(s.rows, line.Order)
	} else {
		s.rows[line.Order] = row
	}
	s.view.Row = &row
	s.view.Status = ""
}

func (c *Coordinator) endCapture() {
	s := &c.captions
	s.token++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		bridge.StopCaptionAudio()
	}
	s.changes = nil
	s.retry = nil
}

func (c *Coordinator) finishCaptions() {
	s := &c.captions
	if len(s.rows) == 0 {
		c.stopCaptions()
		return
	}
	c.endCapture()
	s.phase = reviewing
	s.view.Locked = false
	s.view.Status = c.captionText("已停止 · 关闭后清空字幕", "Stopped · Closing clears captions")
	c.renderCaptions(true)
}

func (c *Coordinator) stopCaptions() {
	s := &c.captions
	if s.phase == idle {
		return
	}
	c.endCapture()
	*s = captionSession{token: s.token}
	c.renderCaptions(true)
}

func (c *Coordinator) PauseCaptions() {
	s := &c.captions
	switch s.phase {
	case listening:
		c.endCapture()
		s.phase = paused
		s.view.Status = c.captionText("已暂停", "Paused")
		c.renderCaptions(true)
	case paused:
		cfg := c.Config()
		c.startCaptions(cfg, c.captionServices(cfg))
	}
}

func (c *Coordinator) LockCaptions() {
	if active, _, locked := c.CaptionState(); active {
		c.captions.view.Locked = !locked
		c.renderCaptions(true)
	}
}
func (c *Coordinator) CycleCaptions() { c.captionAction(4) }

func (c *Coordinator) captionAction(action int32) {
	if c.ReviewingCaptions() {
		if action == 2 {
			c.stopCaptions()
		}
		return
	}
	if active, _, _ := c.CaptionState(); !active {
		return
	}
	if action < 0 {
		select {
		case c.captions.retry <- -int(action) - c.captions.offset:
		default:
		}
		return
	}
	cfg := c.Config()
	style := &cfg.Captions.Style
	switch action {
	case 1:
		c.PauseCaptions()
		return
	case 2:
		c.finishCaptions()
		return
	case 3:
		c.LockCaptions()
		return
	case 4:
		switch c.captions.view.Style.Mode {
		case "both":
			style.Mode = "translation"
		case "translation":
			style.Mode = "original"
		default:
			style.Mode = "both"
		}
		if style.Mode == "both" && c.captionServices(cfg).processors.Translate == nil {
			if c.OpenCaptionSettings != nil {
				c.OpenCaptionSettings()
			}
			return
		}
	case 5, 6:
		step := 2
		if action == 5 {
			step = -2
		}
		style.OriginalSize += step
		style.TranslationSize += step
	case 7:
		style.Reverse = !style.Reverse
	case 8:
		if c.OpenCaptionSettings != nil {
			c.OpenCaptionSettings()
		}
		return
	default:
		return
	}
	cfg.Captions = cfg.Captions.Normalize()
	c.cfgMu.Lock()
	prev := c.cfg
	c.cfg.Captions.Style = cfg.Captions.Style
	save := c.persistConfig
	c.cfgMu.Unlock()
	c.UpdateCaptions(prev)
	if c.OnCaptionStyle != nil {
		c.OnCaptionStyle()
	}
	if save != nil {
		go func() { _ = save(cfg) }()
	}
}

// Saving a different audio scope or network destination requires a new start.
func (c *Coordinator) UpdateCaptions(prev Config) {
	s := &c.captions
	if s.phase == idle || s.phase == reviewing {
		return
	}
	cfg := c.Config()
	old, cc := prev.Captions, cfg.Captions
	before, after := c.captionServices(prev), c.captionServices(cfg)
	newTranslator := after.translation.endpoint != "" && s.approvedTranslation != after.translation.endpoint
	newEditor := after.polish.endpoint != "" && before.polish.endpoint != after.polish.endpoint
	if s.phase == confirming || old.ASR != cc.ASR || old.Application != cc.Application || newEditor || newTranslator {
		c.finishCaptions()
		bridge.ShowToast(0, c.captionText("服务或采音范围已更改，请重新开始字幕", "Service or audio source changed. Restart captions."), true)
		return
	}
	s.view.Style = cc.Style
	if after.processors.Translate == nil {
		s.view.Style.Mode = "original"
	}
	if before.polish != after.polish || before.translation != after.translation {
		if before.polish != after.polish {
			s.polishRevision++
		}
		if before.translation != after.translation {
			s.translationRevision++
		}
		after.processors.PolishRevision = s.polishRevision
		after.processors.TranslationRevision = s.translationRevision
		if ch := s.changes; ch != nil {
			select {
			case <-ch:
			default:
			}
			ch <- after.processors
		}
	}
	c.renderCaptions(true)
}
