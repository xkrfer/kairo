package intel

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"github.com/xkrfer/kairo/internal/intel/translate"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/loader"
	"github.com/xkrfer/kairo/internal/spacing"
	"github.com/xkrfer/kairo/internal/speechui"
)

// TextAction identifies one built-in instant AI text action.
type TextAction string

const (
	ActionExplain   TextAction = "explain"
	ActionSummarize TextAction = "summarize"
	ActionPolish    TextAction = "polish"
	ActionCode      TextAction = "code"
)

// OCRSeparator joins consecutive OCR results in continuous OCR mode.
const OCRSeparator = "\n\n---\n\n"

// AppendOCRText appends incoming OCR text to existing with a separator.
func AppendOCRText(existing, incoming string) string {
	return joinExcerpts(strings.TrimSpace(existing), strings.TrimSpace(incoming))
}

func joinExcerpts(existing, incoming string) string {
	switch {
	case existing == "":
		return incoming
	case incoming == "":
		return existing
	default:
		return existing + OCRSeparator + incoming
	}
}

// TranslationModel identifies a menu option without retaining its credentials.
type TranslationModel struct {
	ID       string
	Provider string
	ModelID  string
	Name     string
}

// TranslationRequest keeps the source override local to the current text.
type TranslationRequest struct {
	Text, Target, ModelRef string
	SourceLang             translate.Language
}

// TranslationCard describes the single result shown next to the source.
type TranslationCard struct {
	TranslationModel
	SourceLang  translate.Language
	Options     []TranslationModel
	MissingPack bool
	Replace     func(string) bool
	Status      string
	Done        bool
	Failed      bool
}

// ResultPanelCallbacks are main-thread UI callbacks supplied by the coordinator.
type ResultPanelCallbacks struct {
	OnEditSource          func(string)
	OnDismiss             func()
	OnTranslationSettings func()
	OnContinueOCR         func()
	OCREngines            func() []OCREngine
	OnRetryOCR            func(*image.NRGBA, string)
	OnPinImage            func(*image.NRGBA)
	OnCopy                func(text string)
	OnAction              func(actionID string, source string)
	OnChangeTarget        func(TranslationRequest)
	OnRefreshTranslation  func(TranslationRequest)
	OnSpeak               func(text string, playback func(bridge.PlaybackState))
	OnStopSpeak           func()
	OnOpenURL             func(url string)
}

// NoticeOptions configures a compact status, error, or permission prompt card.
type NoticeOptions struct {
	DisplayID   int64
	Hint        string
	Title       string
	Message     string
	ActionLabel string
	OnAction    func()
	IsWarning   bool
}

// ResultPanel is a reusable transient Lobe MyGo panel for OCR, translation and
// streaming AI output.
type ResultPanel struct {
	win                      *mygo.Window
	configureWindow          func(uintptr, bool)
	title                    *ui.Signal[string]
	body                     *ui.Signal[string]
	output                   *streamOutput
	frames                   *ui.FrameLoop
	frameGen                 uint64
	source                   *ui.Signal[string]
	actionText               *ui.Signal[string]
	status                   *ui.Signal[string]
	pinned                   *ui.Signal[bool]
	showSource               *ui.Signal[bool]
	showTranslation          *ui.Signal[bool]
	showTarget               *ui.Signal[bool]
	target                   *ui.Signal[string]
	barcodes                 *ui.Signal[[]string]
	visionLayout             *ui.Signal[ocr.Layout]
	vision                   *visionPage
	ocrInput                 *ui.Signal[*ocrInput]
	ocrEngine                *ui.Signal[string]
	showOriginal             *ui.Signal[bool]
	codeMode                 *ui.Signal[bool]
	codeModeChoice           *ui.Signal[int]
	keepLines                *ui.Signal[bool]
	mergedText, originalText string
	actions                  *ui.Signal[[]ai.Action]
	speaking                 *ui.Signal[*panelSpeech]
	translation              *ui.Signal[TranslationCard]
	ocrMode                  *ui.Signal[bool]
	proofreading             *ui.Signal[bool]
	proofreadText            *ui.Signal[string]
	qrMode                   *ui.Signal[bool]
	ocrWidth                 int
	ocrHeight                int
	resultScroll             *ui.ScrollState
	noText                   *ui.Signal[bool]
	continuousOCR            *ui.Signal[bool]
	markdownMode             *ui.Signal[bool]
	noticeMode               *ui.Signal[bool]
	noticeHint               *ui.Signal[string]
	noticeWarning            *ui.Signal[bool]
	noticeActionLbl          *ui.Signal[string]
	activeActionID           *ui.Signal[string]
	loaderState              *ui.Signal[loader.State]
	statusIsError            *ui.Signal[bool]
	elapsedText              *ui.Signal[string]
	sourceMenuOpen           *ui.Signal[bool]
	targetMenuOpen           *ui.Signal[bool]
	modelMenuOpen            *ui.Signal[bool]
	actionsMenuOpen          *ui.Signal[bool]

	bundle *i18n.Manager

	cbMu         sync.RWMutex
	callbacks    ResultPanelCallbacks
	noticeAction func()

	mu        sync.Mutex
	gen       uint64
	pending   *strings.Builder
	cancel    context.CancelFunc
	stepStart time.Time
	timerStop chan struct{}
}

// NewResultPanel builds the hidden frameless transparent panel window.
func NewResultPanel(bundle ...*i18n.Manager) *ResultPanel {
	b := (*i18n.Manager)(nil)
	if len(bundle) > 0 {
		b = bundle[0]
	}
	if b == nil {
		b = i18n.NewManager(i18n.ModeAuto, nil)
	}
	return newResultWindow(b, bridge.ConfigureResultWindow)
}

func newResultWindow(b *i18n.Manager, configure func(uintptr, bool)) *ResultPanel {
	p := newPanelState(b)
	p.configureWindow = configure
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Kairo Result",
		Width:           500,
		Height:          400,
		Frameless:       true,
		Transparent:     true,
		Vibrancy:        mygo.VibrancyPopover,
		Panel:           true,
		CornerRadius:    16,
		DisableResize:   true,
		Hidden:          true,
		BackgroundColor: "#00000000",
		Content:         ui.View(p.view),
	})
	p.configureWindow(p.win.NativeHandle(), false)
	p.win.OnBlur(func() {
		if !p.pinned.Peek() {
			p.win.Hide()
			p.stopSpeaking()
			p.Cancel()
		}
	})
	p.win.OnHide(func() {
		p.clearVision()
		p.continuousOCR.Set(false)
		if dismiss := p.callbacksSnapshot().OnDismiss; dismiss != nil {
			dismiss()
		}
	})
	p.win.OnClosed(func() {
		p.stopSpeaking()
		p.Cancel()
	})
	return p
}

func newPanelState(b *i18n.Manager) *ResultPanel {
	p := &ResultPanel{
		title:           ui.NewSignal(""),
		body:            ui.NewSignal(""),
		source:          ui.NewSignal(""),
		actionText:      ui.NewSignal(""),
		status:          ui.NewSignal(""),
		pinned:          ui.NewSignal(false),
		showSource:      ui.NewSignal(false),
		showTranslation: ui.NewSignal(false),
		showTarget:      ui.NewSignal(false),
		target:          ui.NewSignal("auto"),
		barcodes:        ui.NewSignalFunc[[]string](nil, nil),
		visionLayout:    ui.NewSignal(ocr.Layout{}),
		ocrInput:        ui.NewSignal[*ocrInput](nil),
		ocrEngine:       ui.NewSignal(""),
		showOriginal:    ui.NewSignal(false),
		codeMode:        ui.NewSignal(false),
		codeModeChoice:  ui.NewSignal(0),
		keepLines:       ui.NewSignal(false),
		actions:         ui.NewSignalFunc[[]ai.Action](nil, nil),
		speaking:        ui.NewSignal[*panelSpeech](nil),
		translation:     ui.NewSignalFunc(TranslationCard{}, nil),
		ocrMode:         ui.NewSignal(false),
		proofreading:    ui.NewSignal(false),
		proofreadText:   ui.NewSignal(""),
		qrMode:          ui.NewSignal(false),
		ocrWidth:        520,
		ocrHeight:       440,
		resultScroll:    ui.NewScrollState(),
		noText:          ui.NewSignal(false),
		continuousOCR:   ui.NewSignal(false),
		markdownMode:    ui.NewSignal(false),
		noticeMode:      ui.NewSignal(false),
		noticeHint:      ui.NewSignal(""),
		noticeWarning:   ui.NewSignal(false),
		noticeActionLbl: ui.NewSignal(""),
		activeActionID:  ui.NewSignal(""),
		loaderState:     ui.NewSignal(loader.StateIdle),
		statusIsError:   ui.NewSignal(false),
		elapsedText:     ui.NewSignal(""),
		sourceMenuOpen:  ui.NewSignal(false),
		targetMenuOpen:  ui.NewSignal(false),
		modelMenuOpen:   ui.NewSignal(false),
		actionsMenuOpen: ui.NewSignal(false),
		bundle:          b,
	}
	p.output = newStreamOutput(p.body)
	return p
}

// SetCallbacks installs main-thread callbacks used by result panel buttons.
func (p *ResultPanel) SetCallbacks(cb ResultPanelCallbacks) {
	p.cbMu.Lock()
	p.callbacks = cb
	p.cbMu.Unlock()
}

func (p *ResultPanel) callbacksSnapshot() ResultPanelCallbacks {
	p.cbMu.RLock()
	defer p.cbMu.RUnlock()
	return p.callbacks
}

func (p *ResultPanel) text(key i18n.Key) string {
	if p.bundle == nil {
		return i18n.Translate(i18n.LocaleEN, key)
	}
	return p.bundle.T(key)
}

func (p *ResultPanel) textNow(key i18n.Key) string {
	if p.bundle == nil {
		return i18n.Translate(i18n.LocaleEN, key)
	}
	return p.bundle.TNow(key)
}

func (p *ResultPanel) iconTextButton(svg *ui.SVG, label string, variant action.ButtonVariant, onClick func()) ui.Element {
	tk := theme.TokensOf()
	fg := tk.TextSecondary
	hoverFg := tk.Text
	if variant == action.Primary {
		fg = appleAccent(tk)
		hoverFg = appleAccentHover(tk)
	}
	b := ui.ButtonBase().Style(
		s.Height(24), s.Padding(0, 8), s.Radius(6), s.Gap(4),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(fg),
		s.Hover(s.Background(tk.FillTertiary), s.TextColor(hoverFg)),
		s.Pressed(s.Background(tk.FillSecondary)),
	).OnClick(onClick)
	b.Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.FontSize(12), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
	return b
}

func actionIconFor(id string) *ui.SVG {
	switch id {
	case "explain":
		return lucide.Sparkles()
	case "summarize":
		return lucide.FileText()
	case "polish":
		return lucide.WandSparkles()
	case "code":
		return lucide.Code2()
	default:
		return lucide.Bot()
	}
}

func (p *ResultPanel) actionLabel(a ai.Action) string {
	var key i18n.Key
	switch a.ID {
	case "explain":
		key = i18n.PanelExplain
	case "summarize":
		key = i18n.PanelSummarize
	case "polish":
		key = i18n.PanelPolish
	case "code":
		key = i18n.PanelCode
	default:
		return a.Name
	}
	return p.text(key)
}

type panelSpeech struct {
	id    string
	state *ui.Signal[bridge.PlaybackState]
}

func (p *ResultPanel) stopSpeaking() {
	if p == nil || p.speaking == nil {
		return
	}
	stop := func() {
		if p.speaking.Peek() == nil {
			return
		}
		p.speaking.Set(nil)
		if fn := p.callbacksSnapshot().OnStopSpeak; fn != nil {
			fn()
		}
	}
	if p.win != nil {
		mygo.RunOnMain(stop)
	} else {
		stop()
	}
}

func (p *ResultPanel) speechButton(id string, value func() string) {
	tk := theme.TokensOf()
	button := ui.ButtonBase().Style(
		s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(4), s.Cursor(s.CursorPointer),
		s.TextColor(tk.TextSecondary), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)), s.Pressed(s.Background(tk.FillSecondary)),
	)
	state := ui.NewMemo(func() bridge.PlaybackState {
		if play := p.speaking.Get(); play != nil && play.id == id {
			return play.state.Get()
		}
		return bridge.PlaybackIdle
	})
	label := func() string {
		if state.Get() != bridge.PlaybackIdle {
			return p.text(i18n.PanelStop)
		}
		return p.text(i18n.PanelSpeak)
	}
	button.Label(label).Tooltip(label).Children(func() { ui.DynamicOn(state.Get, speechui.Icon) })
	button.OnClick(func() {
		if state.Peek() != bridge.PlaybackIdle {
			p.stopSpeaking()
			return
		}
		text, speak := strings.TrimSpace(value()), p.callbacksSnapshot().OnSpeak
		if text == "" || speak == nil {
			return
		}
		play := &panelSpeech{id, ui.NewSignal(bridge.PlaybackPreparing)}
		p.speaking.Set(play)
		post := ui.Current().Post
		speak(text, func(next bridge.PlaybackState) { post(func() { p.updateSpeech(play, next) }) })
	})
}

func (p *ResultPanel) updateSpeech(play *panelSpeech, next bridge.PlaybackState) {
	if p.speaking.Peek() != play {
		return
	}
	switch next {
	case bridge.PlaybackFailed:
		p.status.Set(p.textNow(i18n.PanelSpeakFailed))
		p.speaking.Set(nil)
	case bridge.PlaybackIdle:
		p.speaking.Set(nil)
	case bridge.PlaybackPreparing, bridge.PlaybackPlaying:
		play.state.Set(next)
	}
}

func (p *ResultPanel) renderStatusStrip(tk *theme.Tokens) {
	ui.Show(func() bool {
		return p.loaderState.Get() != loader.StateIdle || p.status.Get() != ""
	}, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Show(func() bool { return p.loaderState.Get() != loader.StateIdle }, func() {
				loader.View(p.loaderState, loader.Props{
					Size: 18,
					Surface: func(t *theme.Tokens) [3]uint8 {
						if t.Dark {
							return [3]uint8{34, 34, 38}
						}
						return [3]uint8{255, 255, 255}
					},
				})
			})
			ui.Show(func() bool { return p.status.Get() != "" }, func() {
				ui.Dynamic(func() {
					curTk := theme.TokensOf()
					ui.Text(p.status).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(curTk.TextSecondary), s.SingleLine(true))
				})
			})
			ui.Show(func() bool { return p.loaderState.Get() != loader.StateIdle }, func() {
				// Reserve space only while ticking; a finished duration hugs the card edge.
				ui.Text(p.elapsedText).Style(s.Dynamic(func() s.Attr {
					switch p.loaderState.Get() {
					case loader.StateWorking, loader.StateThinking, loader.StateWaiting:
						return s.Width(40)
					}
					return s.Attr{}
				}), s.TextAlign(s.End), s.NoShrink(true), s.Font("monospace"), s.FontSize(11), s.TextColor(tk.TextTertiary), s.SingleLine(true))
			})
		})
	})
}

// Called under mu together with the phase's generation check.
func (p *ResultPanel) startElapsedTimerLocked(gen uint64) {
	stop := make(chan struct{})
	p.stepStart = time.Now()
	p.timerStop = stop
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				p.mu.Lock()
				cur := p.gen == gen
				started := p.stepStart
				p.mu.Unlock()
				if !cur {
					return
				}
				sec := time.Since(started).Seconds()
				txt := fmt.Sprintf("%.1fs", sec)
				p.win.Update(func() {
					p.mu.Lock()
					current := p.gen == gen && p.timerStop == stop
					p.mu.Unlock()
					if current {
						p.elapsedText.Set(txt)
					}
				})
			}
		}
	}()
}

func (p *ResultPanel) stopElapsedTimerLocked() {
	if p.timerStop != nil {
		close(p.timerStop)
		p.timerStop = nil
	}
}

type panelLangOption struct {
	value string
	key   i18n.Key
}

var panelLanguageOptions = []panelLangOption{
	{"auto", i18n.PanelTargetAuto},
	{"zh-CN", i18n.SettingsTargetZhCN},
	{"zh-TW", i18n.SettingsTargetZhTW},
	{"en", i18n.SettingsTargetEnglish},
	{"ja", i18n.SettingsTargetJA},
	{"ko", i18n.SettingsTargetKO},
	{"fr", i18n.SettingsTargetFR},
	{"de", i18n.SettingsTargetDE},
	{"es", i18n.SettingsTargetES},
	{"ru", i18n.SettingsTargetRU},
	{"pt", i18n.SettingsTargetPT},
	{"it", i18n.SettingsTargetIT},
}

func (p *ResultPanel) targetDisplayLabel(code string) string {
	for _, opt := range panelLanguageOptions {
		if opt.value == code {
			return p.text(opt.key)
		}
	}
	return p.text(i18n.PanelTargetAuto)
}

func (p *ResultPanel) locale() i18n.Locale {
	if p.bundle != nil {
		return p.bundle.Current().Get()
	}
	return i18n.LocaleEN
}

func (p *ResultPanel) sourceLanguageName(code string) string {
	locale := p.locale()
	if locale == i18n.LocaleZhCN && (code == "zh-CN" || code == "zh-TW") {
		return p.targetDisplayLabel(code)
	}
	if name := locale.LanguageName(code); name != "" {
		return name
	}
	return code
}

func (p *ResultPanel) sourceDisplayLabel() string {
	lang := p.translation.Get().SourceLang
	if lang.IsAuto() {
		lang = translate.DetectLanguage(p.source.Get())
	}
	return p.sourceLanguageName(string(lang))
}

func (p *ResultPanel) splitTranslationView(tk *theme.Tokens) {
	// Compact draggable top bar: Pin on left, AI actions + Close on right.
	ui.Row().DragWindow().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 0, 0, 0),
	).Children(func() {
		ui.Show(p.pinned, func() {
			action.ActionIcon(lucide.PinOff(), action.ActionIconProps{
				Size:   theme.Small,
				Active: true,
				Title:  p.textNow(i18n.PanelUnpin),
			}).OnClick(func() {
				p.setPinned(false)
			})
		}, func() {
			action.ActionIcon(lucide.Pin(), action.ActionIconProps{
				Size:  theme.Small,
				Title: p.textNow(i18n.PanelPin),
			}).OnClick(func() {
				p.setPinned(true)
			})
		})

		ui.Text(p.title).Style(
			s.FontWeight(600), s.FontSize(13), s.LetterSpacing(-0.01), s.TextColor(tk.TextSecondary), s.Grow(1), s.SingleLine(true),
		)

		// AI quick actions dropdown button.
		ui.Show(func() bool { return p.actionText.Get() != "" }, func() {
			trigger := action.ActionIcon(lucide.Sparkles(), action.ActionIconProps{
				Size:  theme.Small,
				Title: p.textNow(i18n.PanelTitleAI),
			}).OnClick(func() {
				p.sourceMenuOpen.Set(false)
				p.targetMenuOpen.Set(false)
				p.actionsMenuOpen.Set(!p.actionsMenuOpen.Peek())
			})
			overlay.Popover(
				trigger,
				p.actionsMenuOpen,
				overlay.PopoverProps{
					Placement: overlay.Bottom,
					Style:     s.Padding(0),
				},
				func() {
					ui.Column().Style(s.Width(160), s.Padding(4), s.Gap(4)).Children(func() {
						ui.Dynamic(func() {
							actionList := p.actions.Get()
							if len(actionList) == 0 {
								actionList = ai.DefaultActions()
							}
							for _, item := range actionList {
								if !item.SupportsText {
									continue
								}
								item := item
								label := p.actionLabel(item)
								ui.ButtonBase().Style(
									s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(6),
									s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(tk.FillQuaternary)),
								).OnClick(func() {
									p.actionsMenuOpen.Set(false)
									source := p.actionText.Peek()
									if source == "" {
										return
									}
									cb := p.callbacksSnapshot()
									if cb.OnAction != nil {
										cb.OnAction(item.ID, source)
									}
								}).Children(func() {
									ui.Icon(actionIconFor(item.ID)).Style(s.FontSize(13), s.TextColor(tk.TextSecondary), s.NoShrink(true))
									ui.Text(label).Style(s.FontSize(12), s.TextColor(tk.Text), s.Grow(1), s.SingleLine(true))
								})
							}
						})
					})
				},
			)
		})

		action.ActionIcon(lucide.X(), action.ActionIconProps{
			Size:  theme.Small,
			Title: p.textNow(i18n.PanelClose),
		}).OnClick(func() {
			p.stopSpeaking()
			p.Cancel()
			p.win.Hide()
		})
	})

	ui.Show(p.noText, func() { p.emptyOCRCard(tk) }, func() { p.translationCards(tk) })
}

func (p *ResultPanel) emptyResult(tk *theme.Tokens) {
	ui.Show(func() bool {
		switch p.loaderState.Get() {
		case loader.StateThinking, loader.StateWaiting, loader.StateWorking:
			return true
		}
		return false
	}, func() {
		display.SkeletonText(display.SkeletonTextProps{Rows: 3, FontSize: resultFontSize})
	}, func() {
		ui.Text(p.status).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(tk.TextTertiary))
	})
}

func (p *ResultPanel) emptyOCRCard(tk *theme.Tokens) {
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(4), s.Padding(24), s.Radius(11), s.Background(appleCardSurface(tk)),
		s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk),
	).Children(func() {
		ui.Icon(lucide.ScanText()).Style(s.FontSize(22), s.TextColor(tk.TextTertiary), s.Margin(0, 0, 4, 0))
		ui.Text(func() string { return p.text(i18n.PanelNoText) }).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(tk.TextSecondary))
		ui.Text(func() string { return p.text(i18n.PanelNoTextHint) }).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.TextAlign(s.Center), s.LineHeight(1.5))
	})
}

func (p *ResultPanel) continuousOCRControl(tk *theme.Tokens) {
	// Restore the user's pin choice when leaving continuous mode.
	autoPinned := false
	ui.Watch(p.continuousOCR.Get, func(enabled, previous bool) {
		if enabled {
			autoPinned = !p.pinned.Peek()
			if autoPinned {
				p.setPinned(true)
			}
		} else if previous && autoPinned && p.pinned.Peek() {
			p.setPinned(false)
		}
	})
	label := func() string { return p.text(i18n.PanelContinuousOCR) }
	ui.Row().Style(s.Height(26), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		choice.Switch(p.continuousOCR, choice.SwitchProps{Size: theme.Small}).Label(label).Style(s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
		ui.Show(p.continuousOCR, func() {
			ui.ButtonBase().Style(
				s.Height(24), s.Padding(0, 8), s.Radius(6), s.Gap(4),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Cursor(s.CursorPointer), s.Background(appleAccent(tk).Alpha(0.12)), s.TextColor(appleAccent(tk)),
				s.Hover(s.Background(appleAccent(tk).Alpha(0.18)), s.TextColor(appleAccentHover(tk))),
				applePress(),
			).Disabled(p.ocrBusy).OnClick(func() {
				if next := p.callbacksSnapshot().OnContinueOCR; next != nil {
					next()
				}
			}).Children(func() {
				ui.Icon(lucide.ScanText()).Style(s.FontSize(12), s.NoShrink(true))
				ui.Text(p.text(i18n.PanelContinueOCR)).Style(s.FontSize(11.5), s.FontWeight(600), s.SingleLine(true))
			})
		})
	})
}

func (p *ResultPanel) ocrActionsStrip(tk *theme.Tokens) {
	ui.Row().Style(
		s.Padding(2), s.Radius(8), s.Background(appleSegmentTrack(tk)),
		s.Align(s.Center), s.Gap(2), s.Wrap(true),
	).Children(func() {
		ui.Dynamic(func() {
			actionList := p.actions.Get()
			if len(actionList) == 0 {
				actionList = ai.DefaultActions()
			}
			for _, item := range actionList {
				if !item.SupportsText {
					continue
				}
				item := item
				label := p.actionLabel(item)
				ui.ButtonBase().Style(
					s.Height(22), s.Padding(0, 8), s.Radius(6),
					s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
					s.TextColor(tk.TextSecondary),
					s.Hover(s.Background(appleSegmentActive(tk)), s.TextColor(tk.Text)),
					applePress(),
				).OnClick(func() {
					source := p.actionText.Peek()
					if source == "" {
						return
					}
					cb := p.callbacksSnapshot()
					if cb.OnAction != nil {
						cb.OnAction(item.ID, source)
					}
				}).Children(func() {
					ui.Icon(actionIconFor(item.ID)).Style(s.FontSize(11.5), s.NoShrink(true))
					ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
				})
			}
		})
	})
}

func (p *ResultPanel) setPinned(pinned bool) {
	p.pinned.Set(pinned)
	if !pinned {
		p.continuousOCR.Set(false)
	}
	if p.win != nil && p.configureWindow != nil {
		p.configureWindow(p.win.NativeHandle(), pinned)
	}
}

func (p *ResultPanel) noticeView(tk *theme.Tokens) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 0, 4, 0), s.Gap(16), s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Row().DragWindow().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				svg := lucide.Info()
				if p.noticeWarning.Get() {
					if p.noticeActionLbl.Get() != "" {
						svg = lucide.ShieldAlert()
					} else {
						svg = lucide.AlertCircle()
					}
				}
				ui.Box().Style(
					s.Width(32), s.Height(32), s.Radius(8),
					s.Background(appleAccent(tk).Alpha(0.10)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				).Children(func() {
					ui.Icon(svg).Style(s.FontSize(16), s.TextColor(appleAccent(tk)))
				})
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(p.title).Style(
					s.FontSize(14), s.FontWeight(600), s.LetterSpacing(-0.01), s.TextColor(tk.Text), s.SingleLine(true),
				)
				ui.Text(p.status).Style(
					s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(tk.TextSecondary),
				)
			})
			action.ActionIcon(lucide.X(), action.ActionIconProps{
				Size:  theme.Small,
				Title: p.textNow(i18n.PanelClose),
			}).OnClick(func() {
				p.stopSpeaking()
				p.Cancel()
				p.win.Hide()
			})
		})

		ui.Show(func() bool { return p.noticeActionLbl.Get() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.ButtonBase().Style(
					s.Height(28), s.MinWidth(84), s.Padding(0, 12), s.Radius(7),
					s.Background(s.Transparent),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(tk.FillTertiary)),
					applePress(),
				).OnClick(func() {
					p.win.Hide()
				}).Children(func() {
					ui.Text(func() string { return p.text(i18n.PanelClose) }).Style(
						s.FontSize(12.5), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.SingleLine(true),
					)
				})
				ui.ButtonBase().Style(
					s.Height(28), s.MinWidth(84), s.Padding(0, 16), s.Radius(7),
					s.Background(appleAccent(tk)),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(appleAccentHover(tk))),
					applePress(),
				).OnClick(func() {
					p.cbMu.RLock()
					fn := p.noticeAction
					p.cbMu.RUnlock()
					p.win.Hide()
					if fn != nil {
						fn()
					}
				}).Children(func() {
					ui.Text(p.noticeActionLbl).Style(
						s.FontSize(12.5), s.FontWeight(500), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true),
					)
				})
			})
		})
	})
}

func (p *ResultPanel) view() {
	theme.Apply()
	p.frames = ui.OnFrame(p.advanceOutputs)
	tk := theme.TokensOf()
	ui.Shortcut(0, ui.KeyEscape, func() {
		p.stopSpeaking()
		p.Cancel()
		p.win.Hide()
	})
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(0, spacing.Panel, spacing.Group, spacing.Panel),
		s.Gap(spacing.Related),
		s.Background(s.Transparent),
		s.Radius(16),
		s.BorderWidth(1),
		s.BorderColor(appleGlassRim(tk)),
	).Children(func() { p.panelContents(tk) })
}

func (p *ResultPanel) panelContents(tk *theme.Tokens) {
	ui.Show(func() bool { return p.noticeMode.Get() }, func() {
		ui.Show(func() bool { return p.noticeHint.Get() != "" }, func() { p.selectionNoticeView(tk) }, func() { p.noticeView(tk) })
	}, func() {
		ui.Show(p.showTranslation, func() {
			p.splitTranslationView(tk)
		}, func() {
			// Minimal draggable top bar: Pin on left, segmented action switcher (or clean title), Close on right.
			ui.Row().DragWindow().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 0, 0, 0), s.NoShrink(true)).Children(func() {
				ui.Show(p.pinned, func() {
					action.ActionIcon(lucide.PinOff(), action.ActionIconProps{
						Size:   theme.Small,
						Active: true,
						Title:  p.textNow(i18n.PanelUnpin),
					}).OnClick(func() {
						p.setPinned(false)
					})
				}, func() {
					action.ActionIcon(lucide.Pin(), action.ActionIconProps{
						Size:  theme.Small,
						Title: p.textNow(i18n.PanelPin),
					}).OnClick(func() {
						p.setPinned(true)
					})
				})

				ui.Show(func() bool { return p.actionText.Get() != "" && p.showSource.Get() }, func() {
					ui.Row().Style(
						s.Padding(4), s.Radius(9), s.Background(appleSegmentTrack(tk)),
						s.Align(s.Center), s.Gap(4), s.Wrap(true),
					).Children(func() {
						ui.Dynamic(func() {
							actionList := p.actions.Get()
							if len(actionList) == 0 {
								actionList = ai.DefaultActions()
							}
							activeID := p.activeActionID.Get()
							for _, item := range actionList {
								if !item.SupportsText {
									continue
								}
								item := item
								label := p.actionLabel(item)
								selected := item.ID == activeID
								btnAttrs := []s.Attr{
									s.Height(28), s.Padding(0, 8), s.Radius(6.5),
									s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
									applePress(),
								}
								textColor := tk.TextSecondary
								iconColor := tk.TextTertiary
								fontWeight := 500
								if selected {
									btnAttrs = append(btnAttrs,
										s.Background(appleSegmentActive(tk)),
										appleSegmentShadow(tk),
									)
									textColor = tk.Text
									iconColor = appleAccent(tk)
									fontWeight = 600
								} else {
									btnAttrs = append(btnAttrs,
										s.Hover(s.Of(s.Background(tk.FillTertiary))),
									)
								}
								ui.ButtonBase().Style(btnAttrs...).OnClick(func() {
									source := p.actionText.Peek()
									if source == "" {
										return
									}
									cb := p.callbacksSnapshot()
									if cb.OnAction != nil {
										cb.OnAction(item.ID, source)
									}
								}).Children(func() {
									ui.Icon(actionIconFor(item.ID)).Style(s.FontSize(12), s.TextColor(iconColor), s.NoShrink(true))
									ui.Text(label).Style(s.FontSize(12), s.FontWeight(fontWeight), s.LetterSpacing(-0.005), s.TextColor(textColor), s.SingleLine(true))
								})
							}
						})
					})
					ui.Box().Style(s.Grow(1))
				}, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Show(p.ocrMode, func() {
							badgeBg := s.Hex("#FFF0E8")
							badgeFg := s.Hex("#EA580C")
							if tk.Dark {
								badgeBg = s.RGBA(234, 88, 12, 0.22)
								badgeFg = s.Hex("#FB923C")
							}
							ui.Box().Style(
								s.Width(22), s.Height(22), s.Radius(6),
								s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							).Children(func() {
								ui.Icon(lucide.ScanText()).Style(s.FontSize(13), s.TextColor(badgeFg))
							})
						})
						ui.Text(p.title).Style(s.FontWeight(600), s.FontSize(13.5), s.LetterSpacing(-0.01), s.TextColor(tk.Text), s.Grow(1), s.SingleLine(true))
					})
				})
				p.ocrTools(tk)

				action.ActionIcon(lucide.X(), action.ActionIconProps{
					Size:  theme.Small,
					Title: p.textNow(i18n.PanelClose),
				}).OnClick(func() {
					p.stopSpeaking()
					p.Cancel()
					p.win.Hide()
				})
			})

			ui.Show(func() bool { return p.ocrMode.Get() || (p.actionText.Get() != "" && !p.showSource.Get()) }, func() {
				ui.Row().Style(
					s.Width(s.Fill), s.Wrap(true), s.Justify(s.SpaceBetween),
					s.Align(s.Center), s.Gap(6), s.NoShrink(true),
				).Children(func() {
					ui.Show(p.ocrMode, func() { p.continuousOCRControl(tk) })
					ui.Show(func() bool { return p.actionText.Get() != "" && !p.showSource.Get() }, func() {
						p.ocrActionsStrip(tk)
					})
				})
			})

			ui.Show(p.qrMode, func() { p.qrResultView(tk) }, func() {
				// Barcode / QR interactive cards shown as an independent section.
				ui.Show(func() bool { return len(p.barcodes.Get()) > 0 }, func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Gap(4), s.Padding(8, 12),
						s.Radius(8), s.Background(tk.BgLayout),
						s.BorderWidth(1), s.BorderColor(tk.BorderSecondary),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Icon(lucide.QrCode()).Style(s.FontSize(13), s.TextColor(tk.TextSecondary))
							ui.Text(func() string { return p.text(i18n.PanelBarcodes) }).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(tk.TextSecondary))
						})
						ui.Dynamic(func() {
							codes := p.barcodes.Get()
							for _, code := range codes {
								code := code
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
									ui.Text(code).Selectable().Style(s.FontSize(12), s.TextColor(tk.Text), s.Grow(1))
									action.ActionIcon(lucide.Copy(), action.ActionIconProps{
										Size:  theme.Small,
										Title: p.textNow(i18n.PanelCopy),
									}).OnClick(func() {
										cb := p.callbacksSnapshot()
										if cb.OnCopy != nil {
											cb.OnCopy(code)
										}
										p.status.Set(p.textNow(i18n.PanelCopied))
									})
									if bridge.IsAllowedWebURL(code) {
										p.iconTextButton(lucide.ExternalLink(), p.textNow(i18n.PanelOpenInBrowser), action.Default, func() {
											cb := p.callbacksSnapshot()
											if cb.OnOpenURL != nil {
												cb.OnOpenURL(code)
											}
										})
									}
								})
							}
						})
					})
				})

				// Compact quoted source strip when showing AI action output.
				ui.Show(func() bool { return p.showSource.Get() && p.source.Get() != "" }, func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(9),
						s.Background(appleQuoteSurface(tk)), s.Align(s.Center),
					).Children(func() {
						ui.Box().Style(
							s.Width(2.5), s.Height(16), s.Radius(2), s.Background(appleAccent(tk)), s.NoShrink(true),
						)
						ui.Text(p.source).Selectable().Style(
							s.FontSize(12), s.LineHeight(1.45), s.TextColor(tk.TextSecondary), s.Grow(1), s.SingleLine(true),
						)
						p.speechButton("source", p.source.Peek)
					})
				})

				ui.Show(func() bool { return p.noText.Get() && !p.showOriginal.Get() }, func() { p.emptyOCRCard(tk) }, func() { p.resultCard(tk) })
			})
		})
	})
}

func (p *ResultPanel) qrResultView(tk *theme.Tokens) {
	ui.Show(func() bool { return len(p.barcodes.Get()) == 0 && p.noText.Get() }, func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
			s.Gap(8), s.Padding(24), s.Radius(11), s.Background(appleCardSurface(tk)),
			s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)), appleCardShadow(tk),
		).Children(func() {
			ui.Icon(lucide.QrCode()).Style(s.FontSize(22), s.TextColor(tk.TextTertiary))
			ui.Text(func() string { return p.text(i18n.NoQRCode) }).Style(
				s.FontSize(13.5), s.FontWeight(600), s.TextColor(tk.TextSecondary), s.TextAlign(s.Center),
			)
		})
	}, func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), resultCardSpacing(),
			s.Radius(11), s.Background(appleCardSurface(tk)),
			s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)),
			appleCardShadow(tk),
		).Children(func() {
			layout.Configure(ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)), tk).Children(func() {
				ui.Dynamic(func() {
					codes := p.barcodes.Get()
					if len(codes) == 0 {
						p.emptyResult(tk)
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for i, code := range codes {
							i, code := i, code
							if i > 0 {
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
							}
							ui.Text(code).Selectable().Style(
								s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55), s.TextColor(tk.Text),
							)
						}
					})
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Dynamic(func() {
					codes := p.barcodes.Get()
					if len(codes) > 1 {
						p.iconTextButton(lucide.Copy(), p.text(i18n.PanelCopyAll), action.Default, func() {
							if cb := p.callbacksSnapshot(); cb.OnCopy != nil {
								cb.OnCopy(strings.Join(codes, "\n"))
							}
							p.status.Set(p.textNow(i18n.PanelCopied))
						})
						return
					}
					if len(codes) != 1 {
						return
					}
					code := codes[0]
					p.iconTextButton(lucide.Copy(), p.text(i18n.PanelCopy), action.Default, func() {
						if cb := p.callbacksSnapshot(); cb.OnCopy != nil {
							cb.OnCopy(code)
						}
						p.status.Set(p.textNow(i18n.PanelCopied))
					})
					if bridge.IsAllowedWebURL(code) {
						ui.ButtonBase().Style(
							s.Height(28), s.Padding(0, 8), s.Radius(6.5),
							s.Background(appleAccent(tk)), s.TextColor(s.RGB(255, 255, 255)),
							s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(appleAccentHover(tk))), applePress(),
						).OnClick(func() {
							if cb := p.callbacksSnapshot(); cb.OnOpenURL != nil {
								cb.OnOpenURL(code)
							}
						}).Children(func() {
							ui.Icon(lucide.ExternalLink()).Style(s.FontSize(12), s.NoShrink(true))
							ui.Text(p.text(i18n.PanelOpenInBrowser)).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
						})
					}
				})
				ui.Box().Style(s.Grow(1))
				p.renderStatusStrip(tk)
			})
		})
	})
}

// The parent already supplies the gap between related controls. Add only the
// difference at the start of the result group, once for both translation panes.
func resultGroupMargin() s.Attr {
	return s.Margin(spacing.Group-spacing.Related, 0, 0, 0)
}

func resultCardSpacing() s.Attr {
	return s.Of(s.Padding(spacing.Group, spacing.Panel), s.Gap(spacing.Related), resultGroupMargin())
}

func (p *ResultPanel) resultCard(tk *theme.Tokens) {
	var excerpt ui.Element
	preferredText := func() string {
		if p.proofreading.Peek() {
			return p.proofreadText.Peek()
		}
		body := p.output.value()
		if p.ocrMode.Peek() {
			// The OCR document contains one text node; selection offsets are runes.
			for _, part := range excerpt.SelectedTexts() {
				if part.Text == body && part.End > part.Start {
					return string([]rune(body)[part.Start:part.End])
				}
			}
		}
		return body
	}
	copied := ui.NewSignal(false)
	copyBody := func() {
		body := preferredText()
		if body == "" {
			return
		}
		cb := p.callbacksSnapshot()
		if cb.OnCopy != nil {
			cb.OnCopy(body)
		}
		p.status.Set(p.textNow(i18n.PanelCopied))
		copied.Set(true)
		ui.Current().After(1200*time.Millisecond, func() { copied.Set(false) })
	}
	toggleProofread := func() {
		if p.proofreading.Peek() {
			edited := p.proofreadText.Peek()
			p.proofreading.Set(false)
			p.output.reset(edited)
			p.actionText.Set(edited)
			return
		}
		p.proofreadText.Set(p.output.value())
		p.proofreading.Set(true)
	}
	// Grounded main result surface card (PixPin-inspired crisp white/dark card).
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), resultCardSpacing(),
		s.Radius(12), s.Background(appleCardSurface(tk)),
		s.BorderWidth(1), s.BorderColor(appleCardBorder(tk)),
		appleCardShadow(tk),
	).Children(func() {
		// Card header row: "识别结果" + inline stats on left, Proofread & crisp high-contrast Copy pill on right (in OCR mode).
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Height(26), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Show(p.ocrMode, func() {
					ui.Text(p.text(i18n.PanelOCRResult)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
					ui.Show(func() bool { return p.body.Get() != "" }, func() {
						ui.Text(func() string { return ocrStats(p.body.Get(), p.text(i18n.OCRStats)) }).Style(
							s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true),
						)
					})
				}, func() {
					ui.Icon(lucide.FileText()).Style(s.FontSize(15), s.TextColor(tk.TextTertiary), s.NoShrink(true))
					ui.Text(p.text(i18n.PanelOCRResult)).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.TextTertiary), s.SingleLine(true))
				})
			})
			ui.Show(p.ocrMode, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.Dynamic(func() {
						editing := p.proofreading.Get()
						lbl := p.text(i18n.OCRProofread)
						icon := lucide.Pencil()
						if editing {
							lbl = p.text(i18n.OCRProofreadDone)
							icon = lucide.Check()
						}
						btnBg := tk.FillQuaternary
						btnHoverBg := tk.FillTertiary
						btnBorder := appleCardBorder(tk)
						btnFg := tk.TextSecondary
						btnHoverFg := tk.Text
						weight := 500
						if editing {
							btnBg = appleAccent(tk).Alpha(0.12)
							btnHoverBg = appleAccent(tk).Alpha(0.18)
							btnBorder = appleAccent(tk).Alpha(0.28)
							btnFg = appleAccent(tk)
							btnHoverFg = appleAccentHover(tk)
							weight = 600
						}
						ui.ButtonBase().Label(lbl).Style(
							s.Height(26), s.Padding(0, 9), s.Radius(7), s.Gap(4),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							s.Background(btnBg), s.TextColor(btnFg),
							s.BorderWidth(1), s.BorderColor(btnBorder),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(btnHoverBg), s.TextColor(btnHoverFg)),
							applePress(),
						).Disabled(p.ocrBusy).OnClick(toggleProofread).Children(func() {
							ui.Icon(icon).Style(s.FontSize(11.5), s.NoShrink(true))
							ui.Text(lbl).Style(s.FontSize(12), s.FontWeight(weight), s.SingleLine(true))
						})
					})
					pillBg := s.Hex("#18181B")
					pillHover := s.Hex("#27272A")
					pillFg := s.RGB(255, 255, 255)
					if tk.Dark {
						pillBg = s.Hex("#F4F4F5")
						pillHover = s.Hex("#E4E4E7")
						pillFg = s.Hex("#09090B")
					}
					ui.ButtonBase().Label(p.text(i18n.PanelCopy)).Style(
						s.Height(26), s.Padding(0, 11), s.Radius(7), s.Gap(5),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(pillBg), s.TextColor(pillFg), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pillHover)), applePress(),
					).Disabled(func() bool { return p.body.Get() == "" && !p.proofreading.Get() }).OnClick(copyBody).Children(func() {
						ui.Dynamic(func() {
							icon := lucide.Copy()
							if copied.Get() {
								icon = lucide.Check()
							}
							ui.Icon(icon).Style(s.FontSize(12), s.NoShrink(true))
						})
						ui.Text(p.text(i18n.PanelCopy)).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
					})
				})
			})
		})
		p.visionFormatControls(tk)
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12)).Children(func() {
			p.originalPane(tk)
			ui.Show(func() bool { return p.ocrMode.Get() && p.proofreading.Get() }, func() {
				ta := ui.TextArea(p.proofreadText).OnChange(func() {
					v := p.proofreadText.Peek()
					p.body.Set(v)
					p.actionText.Set(v)
				})
				layout.Configure(ta.Element, tk).Style(
					s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill),
					s.FontSize(resultFontSize), s.LineHeight(1.65),
					s.TextColor(tk.Text), s.Background(tk.FillQuaternary),
					s.Radius(8), s.Padding(8, 10),
					s.BorderWidth(1), s.BorderColor(appleAccent(tk).Alpha(0.35)),
				)
			}, func() {
				layout.Configure(ui.ScrollView().TrackScroll(p.resultScroll).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)), tk).Children(func() {
					ui.Show(func() bool { return p.body.Get() != "" }, func() {
						ui.Show(func() bool { return p.markdownMode.Get() }, func() {
							p.output.markdown(tk, func(url string) {
								if !bridge.IsAllowedWebURL(url) {
									return
								}
								cb := p.callbacksSnapshot()
								if cb.OnOpenURL != nil {
									cb.OnOpenURL(url)
								}
							})
						}, func() {
							ui.Show(func() bool { return p.ocrMode.Get() && !p.output.busy.Get() }, func() {
								ui.Dynamic(func() {
									body, code := p.body.Get(), p.codeMode.Get()
									excerpt = ui.Column().Selectable().Style(s.Width(s.Fill))
									excerpt.Children(func() {
										text := ui.Text(body).Style(s.FontSize(resultFontSize), s.LineHeight(1.65), s.TextColor(tk.Text))
										if code {
											text.Style(s.Font("monospace"), s.FontSize(13), s.TabSize(4))
										}
									})
								})
							}, func() { p.output.plain(tk, 1.65) })
						})
					}, func() {
						p.emptyResult(tk)
					})
				})
			})
		})
		// Subtle divider separating scrollable text from grounded card footer.
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split), s.NoShrink(true))
		// Grounded bottom action row inside the result card.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Wrap(true), s.NoShrink(true)).Children(func() {
			p.speechButton("body", preferredText)
			ui.Show(p.ocrMode, func() {
				p.iconTextButton(lucide.Languages(), p.text(i18n.OCREditTranslate), action.Default, func() {
					if edit := p.callbacksSnapshot().OnEditSource; edit != nil {
						if text := preferredText(); strings.TrimSpace(text) != "" {
							edit(text)
						}
					}
				}).Disabled(func() bool { return p.actionText.Get() == "" || p.output.busy.Get() })
			}, func() {
				action.ActionIcon(lucide.Copy(), action.ActionIconProps{Size: theme.Small, Title: p.textNow(i18n.PanelCopy)}).OnClick(copyBody)
			})
			p.visionTableActions()
			ui.Show(func() bool { return p.activeActionID.Get() != "" && p.actionText.Get() != "" }, func() {
				action.ActionIcon(lucide.RotateCw(), action.ActionIconProps{
					Size:  theme.Small,
					Title: p.textNow(i18n.ActionRefresh),
				}).OnClick(func() {
					id := p.activeActionID.Peek()
					source := p.actionText.Peek()
					if id == "" || source == "" {
						return
					}
					cb := p.callbacksSnapshot()
					if cb.OnAction != nil {
						cb.OnAction(id, source)
					}
				})
			})
			ui.Box().Style(s.Grow(1))
			p.renderStatusStrip(tk)
		})
	})
}

func (p *ResultPanel) begin(cancel context.CancelFunc) uint64 {
	p.stopSpeaking()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
	}
	p.stopElapsedTimerLocked()
	p.stepStart = time.Time{}
	p.pending = nil
	p.cancel = cancel
	p.gen++
	return p.gen
}

// Reposition only when ordering a hidden panel in. An OCR handoff, language
// switch or retry must not undo a drag while the window remains visible.
func (p *ResultPanel) present(displayID int64, continuing bool) {
	if continuing {
		return
	}
	if !p.win.IsVisible() {
		display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
		if displayID != 0 {
			display = mygo.Screen.PrimaryDisplay()
			for _, d := range mygo.Screen.Displays() {
				if d.ID == displayID {
					display = d
					break
				}
			}
		}
		area := display.WorkArea
		if area.Width <= 0 || area.Height <= 0 {
			area = display.Bounds
		}
		if area.Width > 0 && area.Height > 0 {
			w, h := p.win.Size()
			// Leave 40% of the spare height above the panel and 60% below.
			x := area.X + max(0, area.Width-w)/2
			y := area.Y + max(0, area.Height-h)*2/5
			p.win.SetPosition(x, y)
		} else {
			p.win.Center()
		}
	}
	p.win.Show()
	p.win.Focus()
}

// Remember the OCR size independently of the other views sharing this window.
func (p *ResultPanel) sizeForResult(split, ocr bool) {
	if p.ocrMode.Peek() {
		p.ocrWidth, p.ocrHeight = p.win.Size()
	}
	if ocr {
		p.win.SetResizable(true)
		p.win.SetMaximumSize(0, 0)
		p.win.SetMinimumSize(420, 320)
		p.win.SetSize(p.ocrWidth, p.ocrHeight)
		return
	}
	if !split {
		p.win.SetMinimumSize(0, 0)
		p.win.SetMaximumSize(0, 0)
		p.win.SetResizable(false)
		return
	}
	w, h := 700, 364
	if !p.ocrMode.Peek() && p.win.IsVisible() && p.win.IsResizable() {
		w, h = p.win.Size()
	}
	p.win.SetResizable(true)
	p.win.SetMinimumSize(600, 300)
	p.win.SetMaximumSize(1040, 720)
	p.win.SetSize(min(1040, max(600, w)), min(720, max(300, h)))
}

type resultView struct {
	ocrImage              *image.NRGBA
	ocrEngine             string
	markdown, translation bool
	qr                    bool
	target                string
	display               int64
	card                  TranslationCard
}

func (p *ResultPanel) start(ctx context.Context, title, source, actionText, initial string, view resultView) (context.Context, uint64) {
	child, cancel := context.WithCancel(ctx)
	gen := p.begin(cancel)
	translation := view.translation

	p.win.Update(func() {
		if !p.resetOutput(gen, initial) {
			return
		}
		p.resultScroll.ScrollTo(0, 0)
		p.title.Set(title)
		p.source.Set(source)
		p.actionText.Set(actionText)
		p.status.Set("")
		continuing := translation && p.showTranslation.Peek() && p.win.IsVisible()
		p.setPinned(continuing && p.pinned.Peek())
		p.showSource.Set(translation || source != "")
		p.showTranslation.Set(translation)
		p.showTarget.Set(translation)
		p.barcodes.Set(nil)
		p.clearVision()
		p.keepLines.Set(false)
		p.mergedText, p.originalText = "", ""
		p.translation.Set(view.card)
		p.sizeForResult(translation, view.ocrImage != nil)
		p.ocrMode.Set(view.ocrImage != nil)
		p.proofreading.Set(false)
		p.proofreadText.Set("")
		p.qrMode.Set(view.qr)
		if view.ocrImage != nil {
			p.ocrInput.Set(&ocrInput{image: view.ocrImage})
			p.ocrEngine.Set(view.ocrEngine)
		}
		p.noText.Set(false)
		p.continuousOCR.Set(false)
		p.markdownMode.Set(view.markdown)
		p.noticeMode.Set(false)
		p.noticeActionLbl.Set("")
		p.activeActionID.Set("")
		p.loaderState.Set(loader.StateIdle)
		p.statusIsError.Set(false)
		p.elapsedText.Set("")
		p.sourceMenuOpen.Set(false)
		p.targetMenuOpen.Set(false)
		p.modelMenuOpen.Set(false)
		p.actionsMenuOpen.Set(false)
		if translation {
			p.target.Set(view.target)
			if source == "" {
				p.loaderState.Set(loader.StateWorking)
				p.status.Set(p.textNow(i18n.PanelRecognizing))
			}
		} else if view.qr {
			p.win.SetSize(460, 260)
		} else if view.markdown {
			p.win.SetSize(560, 440)
		} else if view.ocrImage == nil {
			p.win.SetSize(500, 400)
		}
		p.present(view.display, continuing)
	})
	return child, gen
}

// ShowNotice displays a compact status, error, or permission prompt card.
func (p *ResultPanel) ShowNotice(ctx context.Context, opts NoticeOptions) {
	gen := p.begin(nil)

	p.cbMu.Lock()
	p.noticeAction = opts.OnAction
	p.cbMu.Unlock()

	p.win.Update(func() {
		if !p.resetOutput(gen, "") {
			return
		}
		p.title.Set(opts.Title)
		p.status.Set(opts.Message)
		p.source.Set("")
		p.actionText.Set("")
		p.setPinned(false)
		p.showSource.Set(false)
		p.showTranslation.Set(false)
		p.showTarget.Set(false)
		p.barcodes.Set(nil)
		p.clearVision()
		p.translation.Set(TranslationCard{})
		p.sizeForResult(false, false)
		p.ocrMode.Set(false)
		p.qrMode.Set(false)
		p.continuousOCR.Set(false)
		p.markdownMode.Set(false)
		p.noticeMode.Set(true)
		p.noticeHint.Set(opts.Hint)
		p.noticeWarning.Set(opts.IsWarning)
		p.noticeActionLbl.Set(opts.ActionLabel)
		p.sourceMenuOpen.Set(false)
		p.targetMenuOpen.Set(false)
		p.modelMenuOpen.Set(false)
		p.actionsMenuOpen.Set(false)
		if opts.Hint != "" {
			p.win.SetSize(374, 232)
		} else if opts.ActionLabel != "" {
			p.win.SetSize(390, 168)
		} else {
			p.win.SetSize(340, 118)
		}
		p.present(opts.DisplayID, false)
	})
}

// Start cancels any previous request, resets the panel and shows it.
func (p *ResultPanel) Start(ctx context.Context, title, initial string) (context.Context, uint64) {
	return p.start(ctx, title, "", "", initial, resultView{})
}

// StartMarkdown cancels any previous request and renders streaming Markdown output.
func (p *ResultPanel) StartMarkdown(ctx context.Context, title, initial string, display int64) (context.Context, uint64) {
	return p.start(ctx, title, "", "", initial, resultView{markdown: true, display: display})
}

// StartResult shows a result with copy and AI actions but no separate source block.
func (p *ResultPanel) StartResult(ctx context.Context, title, text string) (context.Context, uint64) {
	return p.start(ctx, title, "", text, text, resultView{})
}

// StartQR shows the panel in dedicated QR / barcode recognition mode.
func (p *ResultPanel) StartQR(ctx context.Context, title string, display int64) (context.Context, uint64) {
	return p.start(ctx, title, "", "", "", resultView{qr: true, display: display})
}

// StartOCR shows the panel in OCR mode with the continuous OCR toggle.
func (p *ResultPanel) StartOCR(ctx context.Context, title string, img *image.NRGBA, engine string, display int64) (context.Context, uint64) {
	return p.start(ctx, title, "", "", "", resultView{ocrImage: img, ocrEngine: engine, display: display})
}

// StartSource shows source text (for AI text actions) and streaming Markdown output.
func (p *ResultPanel) StartSource(ctx context.Context, title, source, initial string) (context.Context, uint64) {
	return p.start(ctx, title, source, source, initial, resultView{markdown: true})
}

// StartTranslation gives each model switch or retry a fresh request generation.
func (p *ResultPanel) StartTranslation(ctx context.Context, title, source, target string, display int64, card TranslationCard) (context.Context, uint64) {
	return p.start(ctx, title, source, source, "", resultView{translation: true, target: target, display: display, card: card})
}

// ContinuousOCREnabled reports whether OCR results should append continuously.
func (p *ResultPanel) ContinuousOCREnabled() bool {
	if p == nil || p.continuousOCR == nil {
		return false
	}
	return p.continuousOCR.Peek()
}

// ContinueOCR starts a new OCR request while keeping the current body, actions,
// pin state and continuous OCR toggle intact.
func (p *ResultPanel) ContinueOCR(ctx context.Context, title string, img *image.NRGBA, engine string) (context.Context, uint64) {
	child, cancel := context.WithCancel(ctx)
	gen := p.begin(cancel)
	p.win.Update(func() {
		if !p.resetOutput(gen, p.output.value()) {
			return
		}
		p.title.Set(title)
		p.status.Set("")
		p.noText.Set(false)
		p.barcodes.Set(nil)
		p.clearVision()
		p.ocrInput.Set(&ocrInput{image: img, beforeMerged: p.mergedText, beforeLines: p.originalText})
		p.ocrEngine.Set(engine)
		p.ocrMode.Set(true)
		p.proofreading.Set(false)
		p.qrMode.Set(false)
		p.markdownMode.Set(false)
		p.noticeMode.Set(false)
		p.showTranslation.Set(false)
		p.showTarget.Set(false)
		p.win.Show()
		p.win.Focus()
	})
	return child, gen
}

func (p *ResultPanel) SetVisionResult(gen uint64, img *image.NRGBA, result bridge.OCRResult, engine string) {
	text := ocr.NewParagraphMerger(ocr.MergeOptions{}).Merge(result.Blocks)
	layout := ocr.Analyze(result.Blocks, img.Rect.Dx(), img.Rect.Dy())
	p.win.Update(func() {
		input := p.ocrInput.Peek()
		if !p.collect(gen) || input == nil || input.image != img {
			return
		}
		p.barcodes.Set(result.Barcodes)
		if strings.TrimSpace(text) == "" && strings.TrimSpace(layout.Lines) == "" {
			// A barcode-only retry can add a QR card, but must not erase
			// usable text from a previous engine.
			return
		}
		if layout.Lines == "" {
			layout.Lines = text
		}
		page := &visionPage{ocrInput: input, normal: result, layout: layout, merged: text}
		if input.beforeMerged != "" {
			p.resultScroll.ScrollTo(0, math.MaxFloat32)
		}
		p.ocrEngine.Set(engine)
		p.vision = page
		p.displayVision(false)
		p.status.Set("")
	})
}

func (p *ResultPanel) showVisionText() {
	text := p.mergedText
	if p.keepLines.Peek() {
		text = p.originalText
	}
	p.proofreading.Set(false)
	p.output.reset(text)
	p.actionText.Set(text)
}

func (p *ResultPanel) visionFormatControls(tk *theme.Tokens) {
	ui.Dynamic(func() {
		layout := p.visionLayout.Get()
		if layout.Lines == "" {
			return
		}
		formatDisabled := func() bool { return p.ocrBusy() || p.proofreading.Get() }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.NoShrink(true)).Children(func() {
			if p.vision != nil {
				selected := p.codeMode.Get()
				track := ui.Row().Style(
					s.Padding(2), s.Gap(2), s.Radius(7), s.Background(appleSegmentTrack(tk)),
					s.Align(s.Center), s.NoShrink(true),
				)
				track.Children(func() {
					formatOption := func(label string, on bool, click func()) {
						attrs := []s.Attr{
							s.Height(22), s.Padding(0, 10), s.Radius(5.5),
							s.Align(s.Center), s.Justify(s.Center),
							s.FontSize(11.5), s.FontWeight(500),
							s.Cursor(s.CursorPointer), s.TextColor(tk.TextSecondary),
							s.Hover(s.TextColor(tk.Text)), applePress(),
						}
						if on {
							attrs = append(attrs,
								s.Background(appleSegmentActive(tk)),
								appleSegmentShadow(tk),
								s.TextColor(tk.Text),
								s.FontWeight(600),
							)
						}
						ui.ButtonBase().Label(label).Style(attrs...).Disabled(formatDisabled).OnClick(click).Children(func() {
							ui.Text(label).Style(s.SingleLine(true))
						})
					}
					formatOption(p.text(i18n.OCRProse), !selected, func() {
						if selected {
							p.toggleCode()
						}
					})
					formatOption(p.text(i18n.OCRCodeMode), selected, p.toggleCode)
				})
			}
			if p.codeMode.Get() && (p.vision == nil || p.vision.beforeMerged == "") {
				return
			}
			selected := p.keepLines.Get()
			attrs := []s.Attr{
				s.Height(26), s.Padding(0, 8), s.Radius(6.5), s.Align(s.Center), s.Gap(4),
				s.BorderWidth(1), s.Cursor(s.CursorPointer), s.NoShrink(true), applePress(),
			}
			textColor := tk.TextSecondary
			fontWeight := 500
			if selected {
				attrs = append(attrs,
					s.Background(appleAccent(tk).Alpha(0.12)),
					s.BorderColor(appleAccent(tk).Alpha(0.26)),
					s.Hover(s.Background(appleAccent(tk).Alpha(0.18))),
				)
				textColor = appleAccent(tk)
				fontWeight = 600
			} else {
				attrs = append(attrs,
					s.Background(s.Transparent),
					s.BorderColor(s.Transparent),
					s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
				)
			}
			ui.ButtonBase().Style(attrs...).Disabled(formatDisabled).OnClick(func() { p.keepLines.Set(!p.keepLines.Peek()); p.showVisionText() }).Children(func() {
				ui.Icon(lucide.WrapText()).Style(s.FontSize(12.5), s.TextColor(textColor), s.NoShrink(true))
				ui.Text(p.text(i18n.OCRKeepLines)).Style(s.FontSize(11.5), s.FontWeight(fontWeight), s.TextColor(textColor), s.SingleLine(true))
			})
		})
	})
}

func (p *ResultPanel) visionTableActions() {
	size := ui.Current().Size()
	ui.Dynamic(func() {
		layout := p.visionLayout.Get()
		if layout.TSV == "" || (p.codeMode.Get() && (p.vision == nil || p.vision.beforeMerged == "")) {
			return
		}
		// At minimum width, leave room for the completion status beside the
		// table actions so it doesn't take a third row away from the text.
		icon := lucide.Copy()
		if size.Get().Width < 460 {
			icon = nil
		}
		copyButton := func(label i18n.Key, data string) {
			p.iconTextButton(icon, p.text(label), action.Default, func() {
				if copyText := p.callbacksSnapshot().OnCopy; copyText != nil {
					copyText(data)
					p.status.Set(p.textNow(i18n.PanelCopied))
				}
			})
		}
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			copyButton(i18n.CopyTable, layout.Markdown)
			copyButton(i18n.CopyTSV, layout.TSV)
		})
	})
}

// FinishTranslation drains only the current model's stream and sets its final status.
func (p *ResultPanel) FinishTranslation(gen uint64, status string, failed, missingPack bool) {
	p.win.Update(func() {
		if !p.collect(gen) {
			return
		}
		p.endOutput(p.output)
		card := p.translation.Peek()
		card.Status, card.Failed, card.MissingPack, card.Done = status, failed, missingPack, true
		p.translation.Set(card)
	})
}

// SetNoText is a completed recognition with no matches, not a service failure.
// Keep earlier excerpts visible when an additional selection contains no text.
func (p *ResultPanel) SetNoText(gen uint64) {
	p.setPhase(gen, loader.StateIdle, "", true)
}

// SetPhase transitions the shared Rose loader state, status text, and elapsed timer.
func (p *ResultPanel) SetPhase(gen uint64, st loader.State, text string) {
	p.setPhase(gen, st, text, false)
}

func (p *ResultPanel) setPhase(gen uint64, st loader.State, text string, noText bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.gen != gen {
		p.mu.Unlock()
		return
	}
	started := p.stepStart
	var finalElapsed string
	switch st {
	case loader.StateThinking, loader.StateWorking, loader.StateWaiting:
		if started.IsZero() {
			p.startElapsedTimerLocked(gen)
			finalElapsed = "0.0s"
		}
	case loader.StateDone, loader.StateError:
		p.stopElapsedTimerLocked()
		if !started.IsZero() {
			finalElapsed = fmt.Sprintf("%.1fs", time.Since(started).Seconds())
		}
	default:
		p.stopElapsedTimerLocked()
	}
	p.mu.Unlock()
	p.win.Update(func() {
		p.mu.Lock()
		ok := p.gen == gen
		p.mu.Unlock()
		if !ok {
			return
		}
		p.loaderState.Set(st)
		p.noText.Set(noText && strings.TrimSpace(p.body.Peek()) == "")
		if noText && !p.noText.Peek() {
			text = p.textNow(i18n.PanelNoText)
		}
		p.status.Set(text)
		p.statusIsError.Set(st == loader.StateError)
		if finalElapsed != "" {
			p.elapsedText.Set(finalElapsed)
		} else if st == loader.StateIdle {
			p.elapsedText.Set("")
		}
	})
}

// SetStatus updates the transient status line if gen is still current.
func (p *ResultPanel) SetStatus(gen uint64, text string) {
	p.win.Update(func() {
		p.mu.Lock()
		current := p.gen == gen
		p.mu.Unlock()
		if !current {
			return
		}
		p.status.Set(text)
	})
}

// Finish clears the current cancellation handle if gen is still current.
func (p *ResultPanel) Finish(gen uint64) {
	p.mu.Lock()
	if p.gen != gen {
		p.mu.Unlock()
		return
	}
	p.cancel = nil
	p.stopElapsedTimerLocked()
	p.mu.Unlock()
	p.win.Update(func() {
		if !p.collect(gen) {
			return
		}
		p.endOutput(p.output)
	})
}

// Cancel aborts the active request.
func (p *ResultPanel) Cancel() {
	p.mu.Lock()
	p.stopElapsedTimerLocked()
	cancel := p.cancel
	p.cancel = nil
	p.pending = nil
	p.gen++
	gen := p.gen
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	p.win.Update(func() {
		p.resetOutput(gen, p.body.Peek())
	})
}

// Hide hides the panel after canceling its active request and stopping TTS.
func (p *ResultPanel) Hide() {
	p.stopSpeaking()
	p.Cancel()
	p.win.Update(func() {
		p.win.Hide()
	})
}

// Close stops active work and destroys the panel window.
func (p *ResultPanel) Close() {
	if p == nil {
		return
	}
	p.stopSpeaking()
	p.Cancel()
	if p.win != nil {
		p.win.Destroy()
	}
}

// SetActiveAction highlights the currently running action in the segmented strip.
func (p *ResultPanel) SetActiveAction(id string) {
	if p == nil {
		return
	}
	p.win.Update(func() {
		p.activeActionID.Set(id)
	})
}

// SetActions updates the dynamic built-in plus custom action list.
func (p *ResultPanel) SetActions(actions []ai.Action) {
	if p == nil {
		return
	}
	copied := append([]ai.Action(nil), actions...)
	p.win.Update(func() {
		p.actions.Set(copied)
	})
}

// SetBarcodes shows detected barcode/QR payloads in the dedicated result section.
func (p *ResultPanel) SetBarcodes(gen uint64, codes []string) {
	if p == nil {
		return
	}
	copied := append([]string(nil), codes...)
	p.win.Update(func() {
		p.mu.Lock()
		current := p.gen == gen
		p.mu.Unlock()
		if current {
			p.barcodes.Set(copied)
		}
	})
}

// Visible reports whether the panel window is visible.
func (p *ResultPanel) Visible() bool {
	return p.win.IsVisible()
}

// SetText replaces body text (used for OCR results).
func (p *ResultPanel) SetText(gen uint64, text string) {
	p.win.Update(func() {
		p.mu.Lock()
		current := p.gen == gen
		p.mu.Unlock()
		if current {
			p.body.Set(text)
		}
	})
}

// SetSource sets the original text if gen is still current.
func (p *ResultPanel) SetSource(gen uint64, text string) {
	p.win.Update(func() {
		p.mu.Lock()
		current := p.gen == gen
		p.mu.Unlock()
		if current {
			p.source.Set(text)
		}
	})
}
