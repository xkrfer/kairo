package settings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/assets/brand"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/loader"
)

const (
	sectionGeneral     = 0
	sectionModel       = 1
	sectionShortcuts   = 2
	sectionPermissions = 3
	sectionActions     = 4
	sectionAbout       = 5
	sectionTranslate   = 6
	sectionOCR         = 7
	sectionCapture     = 8
	sectionPin         = 9
	sectionOutput      = 10
	sectionSpeech      = 11
	sectionBackup      = 12
	sectionUpload      = 13
	sectionCount       = sectionUpload + 1
)

// Callbacks wires the preferences window to the application shell.
type Callbacks struct {
	PrepareShortcuts       func(app.ShortcutConfig, []ai.Action) (func(bool), string)
	RetryShortcuts         func() string
	Bundle                 *i18n.Manager
	CurrentConfig          func() app.Config
	SaveConfig             func(app.Config) error
	LoginItemStatus        func(context.Context) (bool, error)
	SetLoginItem           func(context.Context, bool) error
	OpenLoginItems         func() error
	PreviewLanguage        func(mode string)
	DiscoverModels         func(ctx context.Context, baseURL string) ([]ai.Model, error)
	DiscoverProviderModels func(ctx context.Context, baseURL, apiKey string) ([]ai.Model, error)
	TestProvider           func(ctx context.Context, baseURL, provider, model, apiKey string) error
	TestSpeech             func(ctx context.Context, cfg app.TTSConfig, text string) error
	RefreshPermissions     func(ctx context.Context) (bridge.PermissionState, error)
	OpenPermissionSettings func(ctx context.Context, screenRecording bool) error
	Actions                func() []ai.Action
	SaveActions            func([]ai.Action) error
	OpenURL                func(raw string) error
}

type actionDraft struct {
	id            string
	name          *ui.Signal[string]
	prompt        *ui.Signal[string]
	shortcut      *ui.Signal[string]
	supportsText  *ui.Signal[bool]
	supportsImage *ui.Signal[bool]
}

type providerDraft struct {
	id           string
	keyRef       string
	name         *ui.Signal[string]
	providerType *ui.Signal[string]
	baseURL      *ui.Signal[string]
	apiKey       *ui.Signal[string]
	models       []app.ProviderModel // enabled/selected models saved to config
	catalog      []app.ProviderModel // all available models (fetched + selected)
	modelsRev    *ui.Signal[int]
	modelsOpen   *ui.Signal[bool]
	modelSearch  *ui.Signal[string]
	newModelID   *ui.Signal[string]
	fetching     *ui.Signal[bool]
	fetchLoader  *ui.Signal[loader.State]
	fetchStatus  *ui.Signal[string]
}

type navItem struct {
	idx      int
	labelKey i18n.Key
	icon     func() *ui.SVG
	badgeBg  s.Color
	keywords string
}

type navGroup struct {
	titleKey i18n.Key
	items    []navItem
}

var sidebarGroups = []navGroup{
	{
		titleKey: i18n.SettingsGroupBasics,
		items: []navItem{
			{idx: sectionGeneral, labelKey: i18n.SettingsGeneral, icon: lucide.SlidersHorizontal, badgeBg: macSlate, keywords: "general language opacity pin login 通用 语言 贴图 透明度 启动"},
			{idx: sectionShortcuts, labelKey: i18n.SettingsShortcuts, icon: lucide.Command, badgeBg: macDark, keywords: "shortcuts hotkey keybinding capture 快捷键 截图"},
			{idx: sectionPermissions, labelKey: i18n.SettingsPermissions, icon: lucide.ShieldCheck, badgeBg: macBlue, keywords: "permissions screen recording accessibility 权限 屏幕录制 辅助功能"},
		},
	},
	{
		titleKey: i18n.SettingsGroupCapture,
		items: []navItem{
			{idx: sectionCapture, labelKey: i18n.SettingsCapture, icon: lucide.Crop, badgeBg: macSky, keywords: "capture background template border mask anchors crosshair hints 截屏 边框 遮罩 锚点 十字线 美化 背景 模板"},
			{idx: sectionPin, labelKey: i18n.SettingsPin, icon: lucide.Pin, badgeBg: macPink, keywords: "pin shadow opacity thumbnail text image 贴图 阴影 透明度 缩略图 文字转图片"},
			{idx: sectionOutput, labelKey: i18n.SettingsOutput, icon: lucide.FolderOutput, badgeBg: macGreen, keywords: "output save filename quality format folder config 输出 保存 文件名 路径 配置"},
			{idx: sectionUpload, labelKey: i18n.SettingsUpload, icon: lucide.CloudUpload, badgeBg: macBlue, keywords: "image upload custom javascript moejs aws s3 r2 cloudflare b2 minio bucket access key secret 图片上传 图床 复制并上传 自定义 脚本 存储桶"},
		},
	},
	{
		titleKey: i18n.SettingsGroupTools,
		items: []navItem{
			{idx: sectionModel, labelKey: i18n.SettingsProviders, icon: lucide.Sparkles, badgeBg: macPurple, keywords: "provider model ai openai responses api key 模型 提供商 端点"},
			{idx: sectionOCR, labelKey: i18n.SettingsOCR, icon: lucide.ScanText, badgeBg: macOrange, keywords: "ocr vision text recognition 识别 文字提取"},
			{idx: sectionTranslate, labelKey: i18n.SettingsTranslate, icon: lucide.Languages, badgeBg: macTeal, keywords: "translate system target language 翻译 系统翻译 目标语言"},
			{idx: sectionSpeech, labelKey: i18n.SettingsSpeech, icon: lucide.Volume2, badgeBg: macBlue, keywords: "edge tts openai gemini volcengine moejs voice speech audio 语音 朗读 音色 语速 火山引擎"},
			{idx: sectionActions, labelKey: i18n.SettingsActions, icon: lucide.WandSparkles, badgeBg: macIndigo, keywords: "actions prompt custom builtin explain summarize 动作 提示词"},
		},
	},
	{
		titleKey: i18n.SettingsGroupOther,
		items: []navItem{
			{idx: sectionBackup, labelKey: i18n.SettingsBackup, icon: lucide.DatabaseBackup, badgeBg: macBlue, keywords: "backup restore export import config 备份 恢复 导出 导入 配置"},
			{idx: sectionAbout, labelKey: i18n.SettingsAbout, icon: lucide.Info, badgeBg: macSky, keywords: "about version github license kairo 关于 版本"},
		},
	},
}

const (
	maxActionNameLen   = 40
	maxActionPromptLen = 2000
	maxProviderNameLen = 40
	maxBaseURLLen      = 256
	maxModelIDLen      = 120
)

func clampRunes(sig *ui.Signal[string], maxLen int) {
	if sig == nil || maxLen <= 0 {
		return
	}
	ui.Watch(sig.Get, func(cur, _ string) {
		if utf8.RuneCountInString(cur) > maxLen {
			runes := []rune(cur)
			sig.Set(string(runes[:maxLen]))
		}
	})
}

func charCounter(sig *ui.Signal[string], maxLen int) {
	ui.Text(func() string {
		n := utf8.RuneCountInString(sig.Get())
		return fmt.Sprintf("%d / %d", n, maxLen)
	}).Style(s.Dynamic(func() s.Attr {
		tk := theme.TokensOf()
		col := tk.TextTertiary
		if utf8.RuneCountInString(sig.Get()) >= maxLen {
			col = tk.Error
		}
		return s.Of(s.FontSize(11), s.TextColor(col), s.NoShrink(true))
	}))
}

// toHotkeyDisplay converts canonical Kairo shortcuts (e.g. "Super+Shift+S",
// "Alt+D") into display.Hotkey / field.HotkeyInput format ("mod+shift+s", "alt+d").
func toHotkeyDisplay(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "+")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		tok := strings.ToLower(strings.TrimSpace(p))
		if tok == "" {
			continue
		}
		switch tok {
		case "super", "cmd", "command", "meta", "commandorcontrol", "cmdorctrl":
			tok = "mod"
		case "option":
			tok = "alt"
		case "control":
			tok = "ctrl"
		}
		out = append(out, tok)
	}
	return strings.Join(out, "+")
}

func (w *Window) shortcutConflicts(excludeField app.ShortcutField, excludeAction *actionDraft) []string {
	var conflicts []string
	for _, f := range app.ShortcutFieldOrder {
		if f == excludeField {
			continue
		}
		if sig, ok := w.shortcuts[f]; ok {
			if v := toHotkeyDisplay(sig.Get()); v != "" {
				conflicts = append(conflicts, v)
			}
		}
	}
	for _, d := range w.actionDrafts {
		if d == excludeAction {
			continue
		}
		if v := toHotkeyDisplay(d.shortcut.Get()); v != "" {
			conflicts = append(conflicts, v)
		}
	}
	return conflicts
}

// Fn+Esc on compact keyboards can emit the grave key. The display library
// has no name for it, and a dead key may only supply its physical position.
func recordedShortcut(ev ui.KeyEvent) string {
	key, ok := display.FormatHotkey(0, ev.Key, display.HotkeyApple)
	if ev.Key == ui.KeyBackquote || ev.Physical == ui.KeyBackquote || ev.Code == ui.CodeBackquote {
		key = "`"
	} else if !ok {
		return ""
	}
	var parts []string
	if ev.Mods&ui.Super != 0 {
		parts = append(parts, "mod")
	}
	if ev.Mods&ui.Ctrl != 0 {
		parts = append(parts, "ctrl")
	}
	if ev.Mods&ui.Alt != 0 {
		parts = append(parts, "alt")
	}
	if ev.Mods&ui.Shift != 0 {
		parts = append(parts, "shift")
	}
	return strings.Join(append(parts, key), "+")
}

// shortcutRecorder renders a compact 96x26 macOS keycap recorder that listens
// directly to keyboard combinations (2-3 keys) and checks conflicts live.
func (w *Window) shortcutRecorder(
	sig *ui.Signal[string],
	allowClear bool,
	conflicts func() []string,
	errTarget *ui.Signal[string],
	conflictKey i18n.Key,
) {
	focused := ui.NewSignal(false)
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		btn := ui.ButtonBase().Role(ui.RoleTextField).Style(
			s.Width(96), s.Height(26), s.Padding(0, 6), s.Radius(6),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				tk := theme.TokensOf()
				if focused.Get() {
					return s.Of(
						s.Background(tk.BgContainer),
						s.BorderWidth(1.5), s.BorderColor(tk.Primary),
					)
				}
				return s.Of(
					s.Background(tk.FillTertiary),
					s.BorderWidth(1), s.BorderColor(surfaceCardBorder(tk)),
					s.Hover(s.Background(tk.FillSecondary)),
				)
			}),
		).FocusRing(false).OnFocus(focused.Set)

		btn.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyTab && ev.Mods&^ui.Shift == 0 {
				return false
			}
			if ev.Key == ui.KeyEscape && ev.Mods == 0 {
				focused.Set(false)
				return true
			}
			if allowClear && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 {
				sig.Set("")
				if errTarget != nil {
					errTarget.Set("")
				}
				return true
			}
			raw := recordedShortcut(ev)
			if raw == "" {
				return true
			}
			canonical, err := app.NormalizeShortcut(raw)
			if err != nil {
				if errTarget != nil {
					errTarget.Set(w.trNow(i18n.SettingsShortcutInvalid))
				}
				return true
			}
			keys := toHotkeyDisplay(canonical)
			if conflicts != nil && slices.Contains(conflicts(), keys) {
				if errTarget != nil {
					errTarget.Set(w.trNow(conflictKey))
				}
				return true
			}
			sig.Set(keys)
			if errTarget != nil {
				errTarget.Set("")
			}
			return true
		})

		btn.Children(func() {
			ui.Dynamic(func() {
				tk := theme.TokensOf()
				val := strings.TrimSpace(sig.Get())
				if val != "" {
					display.Hotkey(val, display.HotkeyProps{
						Size:     theme.Small,
						Variant:  display.HotkeyBorderless,
						Platform: display.HotkeyApple,
					})
					return
				}
				ph := w.tr(i18n.SettingsActionShortcutPlaceholder)
				ui.Text(ph).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true))
			})
		})

		if allowClear {
			ui.Show(func() bool { return strings.TrimSpace(sig.Get()) != "" }, func() {
				action.ActionIcon(lucide.X(), action.ActionIconProps{
					Size: theme.Small,
				}).OnClick(func() {
					sig.Set("")
					if errTarget != nil {
						errTarget.Set("")
					}
				})
			})
		}
	})
}

type Window struct {
	win    *mygo.Window
	cb     Callbacks
	bundle *i18n.Manager

	ctx    context.Context
	cancel context.CancelFunc

	section *ui.Signal[int]
	search  *ui.Signal[string]
	histRev *ui.Signal[int]
	history []int
	histPos int

	langMode                                     *ui.Signal[string]
	appearance                                   *ui.Signal[string]
	pinOpacity                                   *ui.Signal[float64]
	pinFollowSpaces                              *ui.Signal[bool]
	launchAtLogin                                *ui.Signal[bool]
	loginEnabled                                 bool
	loginNotice                                  *ui.Signal[i18n.Key]
	defaultTextModel                             *ui.Signal[string]
	defaultVisionModel                           *ui.Signal[string]
	translationModels                            *ui.Signal[[]translationDraft]
	deepLKey, anthropicKey, anthropicModel       *ui.Signal[string]
	translateTarget                              *ui.Signal[string]
	translationEngines                           []app.TranslationEngine
	ocrEngine                                    *ui.Signal[string]
	speech                                       speechDraft
	upload                                       uploadDraft
	templates                                    []templateDraft

	// Capture settings signals.
	capBorderWidth    *ui.Signal[int]
	capMaskOpacity    *ui.Signal[int]
	capShowAnchors    *ui.Signal[bool]
	capCrosshairLines *ui.Signal[bool]
	capShowHints      *ui.Signal[bool]
	capHistory        *ui.Signal[bool]
	capHistoryMiB     *ui.Signal[int]

	// Pin settings signals.
	pinShadow        *ui.Signal[bool]
	pinMaxSize       *ui.Signal[int]
	pinThumbnailSize *ui.Signal[int]
	pinUseCapturePos *ui.Signal[bool]
	pinZoomAtCursor  *ui.Signal[bool]
	pinTextToImage   *ui.Signal[bool]
	pinIgnoreHTML    *ui.Signal[bool]
	pinTextPadding   *ui.Signal[int]
	pinTextMaxWidth  *ui.Signal[int]
	pinTextFontSize  *ui.Signal[int]

	// Output settings signals.
	outImageQuality       *ui.Signal[int]
	outFilenameTemplate   *ui.Signal[string]
	outWatermark          *ui.Signal[string]
	outRememberLastFormat *ui.Signal[bool]
	outLastFormat         *ui.Signal[string]
	outQuickSaveDir       *ui.Signal[string]
	outShowNotification   *ui.Signal[bool]
	outShowCard           *ui.Signal[bool]
	outAdaptiveClipboard  *ui.Signal[bool]
	outAutoSaveEnabled    *ui.Signal[bool]
	outAutoSaveDir        *ui.Signal[string]

	providerDrafts []*providerDraft
	providerSeq    int
	providersRev   *ui.Signal[int]
	providersErr   *ui.Signal[string]

	shortcuts       map[app.ShortcutField]*ui.Signal[string]
	shortcutErr     *ui.Signal[string]
	unavailableKeys *ui.Signal[string]
	saveStatus      *ui.Signal[string]
	saveIsError     *ui.Signal[bool]
	backupSelection map[int]*ui.Signal[bool]
	actionDrafts    []*actionDraft
	actionsRev      *ui.Signal[int]
	actionsErr      *ui.Signal[string]

	permKnown      *ui.Signal[bool]
	permRefreshing *ui.Signal[bool]
	permLoader     *ui.Signal[loader.State]
	screenOK       *ui.Signal[bool]
	accessOK       *ui.Signal[bool]
	permError      *ui.Signal[bool]

	opMu      sync.Mutex
	cancelOps []context.CancelFunc
}

// NewWindow builds the hidden preferences window from cfg.
func NewWindow(cfg app.Config, callbacks Callbacks) *Window {
	w := newWindowState(cfg, callbacks)
	w.win = mygo.NewWindow(mygo.WindowOptions{
		Title:                w.trNow(i18n.SettingsTitle),
		Width:                920,
		Height:               680,
		MinWidth:             760,
		MinHeight:            540,
		Hidden:               true,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 18},
		Vibrancy:             mygo.VibrancySidebar,
		Content:              ui.View(w.view),
	})
	w.win.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		w.win.Hide()
	})
	w.win.OnHide(w.cancelRunning)
	w.win.OnFocus(func() { w.win.Update(func() { w.refreshLoginItem(false) }) })
	return w
}

func newWindowState(cfg app.Config, callbacks Callbacks) *Window {
	bundle := callbacks.Bundle
	if bundle == nil {
		bundle = i18n.NewManager(cfg.Language, nil)
	}
	baseCtx, cancel := context.WithCancel(context.Background())
	w := &Window{
		cb:                 callbacks,
		bundle:             bundle,
		ctx:                baseCtx,
		cancel:             cancel,
		section:            ui.NewSignal(sectionGeneral),
		search:             ui.NewSignal(""),
		histRev:            ui.NewSignal(0),
		history:            []int{sectionGeneral},
		histPos:            0,
		langMode:           ui.NewSignal(cfg.Language),
		appearance:         ui.NewSignal(cfg.Appearance),
		pinOpacity:         ui.NewSignal(cfg.PinOpacity),
		pinFollowSpaces:    ui.NewSignal(cfg.PinFollowSpaces),
		launchAtLogin:      ui.NewSignal(cfg.LaunchAtLogin),
		loginEnabled:       cfg.LaunchAtLogin,
		loginNotice:        ui.NewSignal(i18n.Key("")),
		defaultTextModel:   ui.NewSignal(cfg.DefaultTextModel),
		defaultVisionModel: ui.NewSignal(cfg.DefaultVisionModel),
		translationModels:  ui.NewSignalFunc(translationDrafts(app.NormalizeConfig(cfg).TranslationModels), nil),
		deepLKey:           ui.NewSignal(cfg.DeepLKey),
		anthropicKey:       ui.NewSignal(cfg.AnthropicKey),
		anthropicModel:     ui.NewSignal(cfg.AnthropicModel),
		translateTarget:    ui.NewSignal(cfg.TranslateTarget),
		translationEngines: cfg.TranslationEngines,
		ocrEngine:          ui.NewSignal(cfg.OCREngine),
		speech:             newSpeechDraft(cfg.TTS),
		upload:             newUploadDraft(cfg.Upload),
		backupSelection:    make(map[int]*ui.Signal[bool]),
		providersRev:       ui.NewSignal(0),
		providersErr:       ui.NewSignal(""),
		shortcuts:          make(map[app.ShortcutField]*ui.Signal[string]),
		shortcutErr:        ui.NewSignal(""),
		unavailableKeys:    ui.NewSignal(""),
		saveStatus:         ui.NewSignal(""),
		saveIsError:        ui.NewSignal(false),
		actionsRev:         ui.NewSignal(0),
		actionsErr:         ui.NewSignal(""),
		permKnown:          ui.NewSignal(false),
		permRefreshing:     ui.NewSignal(false),
		permLoader:         ui.NewSignal(loader.StateIdle),
		screenOK:           ui.NewSignal(false),
		accessOK:           ui.NewSignal(false),
		permError:          ui.NewSignal(false),
	}
	w.resetCaptureDraft(cfg.Capture)
	w.resetPinDraft(cfg.Pin)
	w.resetOutputDraft(cfg.Output)
	for _, item := range backupItems {
		w.backupSelection[item.idx] = ui.NewSignal(true)
	}
	for _, f := range app.ShortcutFieldOrder {
		w.shortcuts[f] = ui.NewSignal(toHotkeyDisplay(cfg.Shortcuts.Value(f)))
	}
	var initialActions []ai.Action
	if callbacks.Actions != nil {
		initialActions = callbacks.Actions()
	}
	w.resetActionDrafts(initialActions)
	w.resetProviderDrafts(cfg.Providers)
	w.refreshLoginItem(true)
	return w
}

func (w *Window) cancelRunning() {
	w.opMu.Lock()
	ops := append([]context.CancelFunc(nil), w.cancelOps...)
	w.cancelOps = nil
	w.opMu.Unlock()
	for _, cancel := range ops {
		cancel()
	}
}

func (w *Window) trackCancel(cancel context.CancelFunc) {
	w.opMu.Lock()
	w.cancelOps = append(w.cancelOps, cancel)
	w.opMu.Unlock()
}

func (w *Window) tr(key i18n.Key) string {
	return w.bundle.T(key)
}

func (w *Window) trNow(key i18n.Key) string {
	return w.bundle.TNow(key)
}

func (w *Window) navigate(idx int) {
	if idx < sectionGeneral || idx >= sectionCount {
		return
	}
	if w.section.Peek() == idx {
		return
	}
	if w.histPos < len(w.history)-1 {
		w.history = w.history[:w.histPos+1]
	}
	w.history = append(w.history, idx)
	w.histPos = len(w.history) - 1
	w.section.Set(idx)
	w.histRev.Set(w.histRev.Peek() + 1)
	if idx == sectionPermissions {
		w.refreshPermissions()
	}
}

func (w *Window) canBack() bool {
	_ = w.histRev.Get()
	return w.histPos > 0
}

func (w *Window) canForward() bool {
	_ = w.histRev.Get()
	return w.histPos >= 0 && w.histPos < len(w.history)-1
}

func (w *Window) goBack() {
	if w.histPos <= 0 {
		return
	}
	w.histPos--
	idx := w.history[w.histPos]
	w.section.Set(idx)
	w.histRev.Set(w.histRev.Peek() + 1)
	if idx == sectionPermissions {
		w.refreshPermissions()
	}
}

func (w *Window) goForward() {
	if w.histPos >= len(w.history)-1 {
		return
	}
	w.histPos++
	idx := w.history[w.histPos]
	w.section.Set(idx)
	w.histRev.Set(w.histRev.Peek() + 1)
	if idx == sectionPermissions {
		w.refreshPermissions()
	}
}

func (w *Window) sectionTitleKey(idx int) i18n.Key {
	for _, group := range sidebarGroups {
		for _, item := range group.items {
			if item.idx == idx {
				return item.labelKey
			}
		}
	}
	return i18n.SettingsGeneral
}

func (w *Window) button(key i18n.Key, variant action.ButtonVariant, onClick func()) ui.Element {
	b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: variant, Size: theme.Small})
	b.OnClick(onClick)
	b.Children(func() {
		ui.Text(func() string { return w.tr(key) }).Style(s.SingleLine(true))
	})
	return b
}

func (w *Window) iconButton(svg *ui.SVG, key i18n.Key, variant action.ButtonVariant, onClick func()) ui.Element {
	b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: variant, Size: theme.Small})
	b.OnClick(onClick)
	b.Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.FontSize(13))
		}
		ui.Text(func() string { return w.tr(key) }).Style(s.SingleLine(true))
	})
	return b
}

func buttonSurfaceRGB(tk *theme.Tokens) [3]uint8 {
	if tk != nil && tk.Dark {
		return [3]uint8{44, 44, 48}
	}
	return [3]uint8{250, 250, 251}
}

func iconBadge(svg *ui.SVG, bg s.Color, boxSize, iconSize, radius float32) ui.Element {
	return ui.Box().Style(
		s.Width(boxSize), s.Height(boxSize), s.Radius(radius),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.22)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Icon(svg).Style(s.FontSize(iconSize), s.TextColor(s.RGB(255, 255, 255)))
	})
}

func (w *Window) accentButton(svg *ui.SVG, key i18n.Key, onClick func()) ui.Element {
	b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: action.Primary, Size: theme.Small})
	b.OnClick(onClick)
	b.Style(s.Height(28), s.Padding(0, 12), s.Radius(7))
	b.Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.FontSize(13))
		}
		ui.Text(func() string { return w.tr(key) }).Style(s.SingleLine(true))
	})
	return b
}

// Show opens (or focuses) the window at sectionIndex.
func (w *Window) Show(sectionIndex int) {
	mygo.RunOnMain(func() {
		w.win.Update(func() {
			w.navigate(sectionIndex)
			w.win.SetTitle(w.trNow(i18n.SettingsTitle))
			w.win.Show()
			w.win.Focus()
		})
		w.refreshPermissions()
	})
}

// Hide hides the preferences window without destroying it.
func (w *Window) Hide() {
	if w == nil || w.win == nil {
		return
	}
	mygo.RunOnMain(func() {
		w.win.Update(func() { w.win.Hide() })
	})
}

// Close destroys the window and cancels background work.
func (w *Window) Close() {
	if w == nil {
		return
	}
	if w.cancel != nil {
		w.cancel()
	}
	w.cancelRunning()
	if w.win != nil {
		w.win.Destroy()
	}
}

func (w *Window) view() {
	applyAppearance(w.appearance.Peek())
	ui.Watch(w.appearance.Get, func(mode, prev string) {
		if prev == mode {
			return
		}
		applyAppearance(mode)
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { w.save() })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if w.search.Peek() != "" {
			w.search.Set("")
		}
	})

	ui.Watch(w.langMode.Get, func(mode, prev string) {
		if prev == "" || prev == mode {
			return
		}
		if w.cb.PreviewLanguage != nil {
			w.cb.PreviewLanguage(mode)
		}
		w.win.SetTitle(w.trNow(i18n.SettingsTitle))
		if w.section.Peek() != sectionBackup {
			w.saveStatus.Set("")
			w.saveIsError.Set(false)
		}
	})

	ui.DynamicOn(w.appearance.Get, func(_ string) {
		tk := theme.TokensOf()
		ui.Row().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.TextColor(tk.Text),
		).Children(func() {
			w.sidebar()
			w.contentPane()
		})
	})
}

func (w *Window) sidebar() {
	tk := theme.TokensOf()
	ui.Column().Style(
		s.Width(tcSidebarWidth), s.NoShrink(true), s.Height(s.Fill),
		s.Background(sidebarTintBg(tk)),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(surfaceCardBorder(tk)),
	).Children(func() {
		ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(46), s.NoShrink(true))

		ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 12), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				ph := w.tr(i18n.SettingsSearchPlaceholder)
				field.SearchBar(w.search, field.SearchBarProps{
					Placeholder: ph,
					ShortKey:    "mod+f",
					Platform:    display.HotkeyApple,
					Size:        theme.Small,
					Variant:     field.InputFilled,
				})
			})
		})

		layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 12), s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					active := w.section.Get()
					q := strings.ToLower(strings.TrimSpace(w.search.Get()))
					tk := theme.TokensOf()
					for _, group := range sidebarGroups {
						title := w.tr(group.titleKey)
						matchGroup := q == "" || strings.EqualFold(title, q)
						var matched []navItem
						for _, item := range group.items {
							if matchGroup || strings.Contains(strings.ToLower(w.trNow(item.labelKey)), q) || strings.Contains(item.keywords, q) {
								matched = append(matched, item)
							}
						}
						if len(matched) == 0 {
							continue
						}
						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							ui.Text(title).Style(
								s.FontSize(11), s.FontWeight(600),
								s.TextColor(tk.TextSecondary), s.SingleLine(true),
								s.Padding(0, tcSidebarRowInset, 5, tcSidebarRowInset),
							)
							for _, item := range matched {
								w.sidebarRow(item, active == item.idx)
							}
						})
					}
				})
			})
		}).Style(s.Grow(1), s.Basis(0), s.Width(s.Fill), s.MinHeight(0))
	})
}

func (w *Window) sidebarRow(item navItem, active bool) {
	tk := theme.TokensOf()
	bg := s.Transparent
	hoverBg := tk.FillTertiary
	fg := tk.Text
	weight := 500
	if active {
		bg = tk.Primary
		hoverBg = tk.Primary
		fg = s.RGB(255, 255, 255)
		weight = 600
	}
	ui.ButtonBase().Style(
		s.Width(s.Fill), s.Height(32), s.Padding(0, tcSidebarRowInset), s.Gap(10),
		s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
		s.Cursor(s.CursorPointer),
		s.Background(bg), s.TextColor(fg),
		s.Hover(s.Background(hoverBg)),
	).OnClick(func() {
		w.navigate(item.idx)
	}).Children(func() {
		iconBadge(item.icon(), item.badgeBg, tcRowIconTile, tcRowIconGlyph, 6)
		ui.Text(func() string { return w.tr(item.labelKey) }).Style(
			s.FontSize(13), s.FontWeight(weight), s.SingleLine(true), s.Grow(1), s.TextAlign(s.Start),
		)
	})
}

func (w *Window) contentPane() {
	tk := theme.TokensOf()
	ui.Column().Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill),
		s.Background(tk.BgContainer),
	).Children(func() {
		ui.Row().DragWindow().Style(
			s.Width(s.Fill), s.Height(tcHeaderHeight), s.NoShrink(true),
			s.Padding(0, 28, 0, 22), s.Gap(12), s.Align(s.Center),
		).Children(func() {
			capsule := ui.Row().Style(
				s.Height(28), s.Radius(14),
				s.Background(tk.BgContainer),
				s.BorderWidth(1), s.BorderColor(surfaceCardBorder(tk)),
				s.Align(s.Center), s.NoShrink(true),
			)
			tk.Elevate(capsule, theme.BoxShadowTertiary)
			capsule.Children(func() {
				ui.Dynamic(func() {
					tk := theme.TokensOf()
					backEnabled := w.canBack()
					fwdEnabled := w.canForward()
					navBtn := func(svg *ui.SVG, enabled bool, onClick func()) {
						fg := tk.TextQuaternary
						cur := s.CursorDefault
						if enabled {
							fg = tk.Text
							cur = s.CursorPointer
						}
						btn := ui.ButtonBase().Style(
							s.Width(28), s.Height(26), s.Radius(13),
							s.Align(s.Center), s.Justify(s.Center),
							s.TextColor(fg), s.Cursor(cur),
						).Disabled(!enabled).OnClick(onClick)
						if enabled {
							btn.Style(s.Hover(s.Background(tk.FillTertiary)))
						}
						btn.Children(func() {
							ui.Icon(svg).Style(s.FontSize(14))
						})
					}
					navBtn(lucide.ChevronLeft(), backEnabled, w.goBack)
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(tk.Split))
					navBtn(lucide.ChevronRight(), fwdEnabled, w.goForward)
				})
			})

			ui.Text(func() string {
				return w.tr(w.sectionTitleKey(w.section.Get()))
			}).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(tk.Text), s.Grow(1), s.SingleLine(true))
		})

		layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 28, 28, 28), s.Gap(20)).Children(func() {
				ui.DynamicOn(w.section.Get, func(section int) {
					switch section {
					case sectionGeneral:
						w.generalSection()
					case sectionCapture:
						w.captureSection()
					case sectionPin:
						w.pinSection()
					case sectionOutput:
						w.outputSection()
					case sectionUpload:
						w.uploadSection()
					case sectionModel:
						w.providersSection()
					case sectionTranslate:
						w.translateSection()
					case sectionOCR:
						w.ocrSection()
					case sectionSpeech:
						w.speechSection()
					case sectionShortcuts:
						w.shortcutsSection()
					case sectionPermissions:
						w.permissionsSection()
					case sectionActions:
						w.actionsSection()
					case sectionAbout:
						w.aboutSection()
					case sectionBackup:
						w.backupSection()
					}
				})
			})
		}).Style(s.Grow(1), s.Basis(0), s.Width(s.Fill), s.MinHeight(0))

		ui.Show(func() bool {
			sec := w.section.Get()
			return sec != sectionAbout && sec != sectionPermissions
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(12, 28), s.Gap(12), s.Align(s.Center),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(surfaceCardBorder(tk)), s.Background(tk.BgContainer),
			).Children(func() {
				ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Show(func() bool { return w.saveStatus.Get() != "" }, func() {
						ui.Dynamic(func() {
							tk := theme.TokensOf()
							if w.saveIsError.Get() {
								ui.Icon(lucide.CircleAlert()).Style(s.FontSize(14), s.TextColor(tk.Error))
								ui.Text(w.saveStatus).Style(s.FontSize(12), s.TextColor(tk.Error))
							} else {
								ui.Icon(lucide.CircleCheck()).Style(s.FontSize(14), s.TextColor(macGreen))
								ui.Text(w.saveStatus).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
							}
						})
					})
				})
				w.accentButton(lucide.Check(), i18n.SettingsSave, func() { w.save() })
			})
		})
	})
}

func (w *Window) groupHeader(key i18n.Key) {
	tk := theme.TokensOf()
	ui.Text(func() string { return w.tr(key) }).Style(
		s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text),
		s.Padding(0, 4, 6, 4),
	)
}

func (w *Window) settingsCard(children func()) {
	tk := theme.TokensOf()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(tcCardRadius),
		s.Background(surfaceCardBg(tk)),
		s.BorderWidth(1), s.BorderColor(surfaceCardBorder(tk)),
	).Children(children)
}

func (w *Window) cardDivider() {
	tk := theme.TokensOf()
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 16)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
	})
}

func (w *Window) cardFooter(key i18n.Key) {
	tk := theme.TokensOf()
	ui.Text(func() string { return w.tr(key) }).Style(
		s.FontSize(11.5), s.LineHeight(1.45), s.TextColor(tk.TextTertiary),
		s.Padding(6, 6, 0, 6),
	)
}

func (w *Window) settingRow(titleKey, descKey i18n.Key, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(16), s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(2)).Children(func() {
			ui.Text(func() string { return w.tr(titleKey) }).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
			if descKey != "" {
				ui.Text(func() string { return w.tr(descKey) }).Style(s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(tk.TextSecondary))
			}
		})
		if control != nil {
			control()
		}
	})
}

// Keep labels and inputs aligned across the speech and upload cards.
func serviceRow(label string, control func()) {
	serviceRowWithHint(label, "", control)
}

func serviceRowWithHint(label, hint string, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(11, 16), s.Gap(16), s.Align(s.Start), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Width(128), s.NoShrink(true), s.Height(26), s.Justify(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(460), s.Gap(5)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(26), s.Justify(s.Center), s.Align(s.Stretch)).Children(control)
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(tk.TextSecondary))
			}
		})
	})
}

type selectOption struct {
	value    string
	labelKey i18n.Key
}

func (w *Window) compactSelect(sig *ui.Signal[string], options func() []field.SelectOption, placeholder func() string, width s.Length) {
	open := ui.NewSignal(false)
	ui.Box().Style(s.Width(width), s.NoShrink(true)).Children(func() {
		tk := theme.TokensOf()
		trigger := ui.ButtonBase().Style(
			s.Width(s.Fill), s.Height(26), s.Padding(0, 8, 0, 10), s.Radius(tk.BorderRadiusSM),
			s.Background(tk.BgContainer), s.BorderWidth(1), s.BorderColor(tk.Border),
			s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer),
			s.Hover(s.BorderColor(tk.Primary)),
		)
		trigger.Children(func() {
			ui.Dynamic(func() {
				tk := theme.TokensOf()
				cur := sig.Get()
				opts := options()
				label := ""
				for _, opt := range opts {
					if opt.Value == cur {
						label = opt.Label
						break
					}
				}
				if label != "" {
					ui.Text(label).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(tk.Text), s.SingleLine(true))
				} else {
					ph := ""
					if placeholder != nil {
						ph = placeholder()
					}
					ui.Text(ph).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(tk.TextPlaceholder), s.SingleLine(true))
				}
				ui.Icon(lucide.ChevronDown()).Style(s.FontSize(13), s.TextColor(tk.TextTertiary), s.NoShrink(true))
			})
		})

		triggerSize := trigger.Size()
		overlay.Popover(trigger, open, overlay.PopoverProps{
			Placement: overlay.Bottom,
			Style:     s.Of(s.MinWidth(func() float32 { return triggerSize.Get().Width }), s.Padding(4)),
		}, func() {
			layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Dynamic(func() {
						tk := theme.TokensOf()
						cur := sig.Get()
						opts := options()
						if len(opts) == 0 && placeholder != nil {
							ui.Text(placeholder()).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(8, 10))
							return
						}
						for _, opt := range opts {
							opt := opt
							selected := opt.Value == cur
							bg := s.Transparent
							weight := 400
							if selected {
								bg = tk.FillTertiary
								weight = 500
							}
							row := ui.ButtonBase().Style(
								s.Width(s.Fill), s.Height(28), s.Padding(0, 10), s.Radius(6),
								s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
								s.Cursor(s.CursorPointer), s.Background(bg),
								s.Hover(s.Background(tk.FillSecondary)),
							).OnClick(func() {
								sig.Set(opt.Value)
								open.Set(false)
							})
							row.Children(func() {
								ui.Text(opt.Label).Style(s.Grow(1), s.FontSize(12.5), s.FontWeight(weight), s.TextColor(tk.Text), s.SingleLine(true))
								if selected {
									ui.Icon(lucide.Check()).Style(s.FontSize(13), s.TextColor(tk.Primary), s.NoShrink(true))
								}
							})
						}
					})
				})
			}).Style(s.Width(s.Fill), s.MaxHeight(260))
		})
	})
}

func (w *Window) inlineSelect(sig *ui.Signal[string], options []selectOption, width float32) {
	w.compactSelect(sig, func() []field.SelectOption {
		opts := make([]field.SelectOption, 0, len(options))
		for _, opt := range options {
			opts = append(opts, field.SelectOption{Value: opt.value, Label: w.tr(opt.labelKey)})
		}
		return opts
	}, nil, s.Px(width))
}

// allModelSelectOptions builds dropdown options from every provider's model list.
func (w *Window) allModelSelectOptions(includeSystemKey i18n.Key, visionOnly bool) []field.SelectOption {
	_ = w.providersRev.Get()
	var opts []field.SelectOption
	if includeSystemKey != "" {
		opts = append(opts, field.SelectOption{
			Value: app.EngineSystem,
			Label: w.tr(includeSystemKey),
		})
	}
	for _, p := range w.providerDrafts {
		_ = p.modelsRev.Get()
		pName := strings.TrimSpace(p.name.Get())
		if pName == "" {
			pName = p.id
		}
		for _, m := range p.models {
			if visionOnly && !m.Vision {
				continue
			}
			label := fmt.Sprintf("%s / %s", pName, m.ID)
			opts = append(opts, field.SelectOption{
				Value: app.ModelRef(p.id, m.ID),
				Label: label,
			})
		}
	}
	// If visionOnly yielded no models (besides optional system), fall back to listing all models.
	if visionOnly {
		minCount := 0
		if includeSystemKey != "" {
			minCount = 1
		}
		if len(opts) == minCount {
			for _, p := range w.providerDrafts {
				pName := strings.TrimSpace(p.name.Get())
				if pName == "" {
					pName = p.id
				}
				for _, m := range p.models {
					opts = append(opts, field.SelectOption{
						Value: app.ModelRef(p.id, m.ID),
						Label: fmt.Sprintf("%s / %s", pName, m.ID),
					})
				}
			}
		}
	}
	return opts
}

func (w *Window) generalSection() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsGeneral)
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsLanguage, "", func() {
				w.inlineSelect(w.langMode, []selectOption{
					{app.LanguageAuto, i18n.SettingsLanguageAuto},
					{app.LanguageZhCN, i18n.SettingsLanguageZhCN},
					{app.LanguageEN, i18n.SettingsLanguageEnglish},
				}, 180)
			})
			w.cardDivider()
			w.loginItemRow()
		})
	})

	// Appearance group card (matching Tinycast General -> 外观).
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsAppearance)
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsAppearance, "", func() {
				w.inlineSelect(w.appearance, []selectOption{
					{app.AppearanceSystem, i18n.SettingsAppearanceSystem},
					{app.AppearanceLight, i18n.SettingsAppearanceLight},
					{app.AppearanceDark, i18n.SettingsAppearanceDark},
				}, 160)
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsGeneralPin)
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsPinOpacity, i18n.SettingsPinOpacityDesc, func() {
				ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					choice.Slider(w.pinOpacity, choice.SliderProps{Min: 0.1, Max: 1, Step: 0.05}).Style(s.Grow(1))
					pct := ui.NewMemo(func() float64 { return w.pinOpacity.Get() * 100 })
					ui.Textf("%.0f%%", pct).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary), s.Width(34), s.NoShrink(true))
				})
			})
			w.cardDivider()
			w.settingRow(i18n.SettingsPinFollowSpaces, i18n.SettingsPinFollowSpacesDesc, func() {
				choice.Switch(w.pinFollowSpaces, choice.SwitchProps{Size: theme.Small})
			})
		})
	})
}

func (w *Window) providersSection() {
	tk := theme.TokensOf()

	// Unified Providers & Models list (starts empty until the user adds providers).
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 4)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsProviders) }).Style(
				s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.Grow(1),
			)
			w.iconButton(lucide.Plus(), i18n.SettingsProviderAdd, action.Default, func() {
				w.providerDrafts = append(w.providerDrafts, w.newProviderDraft())
				w.providersErr.Set("")
				w.win.Update(func() { w.providersRev.Set(w.providersRev.Peek() + 1) })
			})
		})

		ui.DynamicOn(w.providersRev.Get, func(_ int) {
			if len(w.providerDrafts) == 0 {
				w.settingsCard(func() {
					tk := theme.TokensOf()
					ui.Column().Style(s.Width(s.Fill), s.Padding(32, 24), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Box().Style(
							s.Width(46), s.Height(46), s.Radius(12),
							s.Background(macPurple.Alpha(0.12)),
							s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Icon(lucide.Sparkles()).Style(s.FontSize(22), s.TextColor(macPurple))
						})
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmptyTitle) }).Style(
							s.FontSize(14), s.FontWeight(600), s.TextColor(tk.Text), s.Margin(2, 0, 0, 0),
						)
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmpty) }).Style(
							s.FontSize(12), s.TextColor(tk.TextSecondary),
						)
						ui.Box().Style(s.Margin(6, 0, 0, 0)).Children(func() {
							w.accentButton(lucide.Plus(), i18n.SettingsProviderAdd, func() {
								w.providerDrafts = append(w.providerDrafts, w.newProviderDraft())
								w.providersErr.Set("")
								w.win.Update(func() { w.providersRev.Set(w.providersRev.Peek() + 1) })
							})
						})
					})
				})
				return
			}
			for _, draft := range w.providerDrafts {
				w.providerCard(draft)
			}
		})

		w.cardFooter(i18n.SettingsProviderHint)
		ui.Show(func() bool { return w.providersErr.Get() != "" }, func() {
			ui.Text(w.providersErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(0, 4))
		})
	})
}

func (w *Window) providerCard(draft *providerDraft) {
	w.settingsCard(func() {
		clampRunes(draft.name, maxProviderNameLen)
		clampRunes(draft.baseURL, maxBaseURLLen)
		clearKeyOnEndpointChange(draft.baseURL, draft.apiKey)
		clampRunes(draft.newModelID, maxModelIDLen)

		// Row 1: Provider icon + Name + API Type dropdown + Delete button.
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.Gap(10)).Children(func() {
			iconBadge(lucide.Server(), macPurple, 26, 14, 7)
			ui.Box().Style(s.Grow(1), s.MinWidth(140)).Children(func() {
				ui.Dynamic(func() {
					_ = w.tr(i18n.SettingsProviderName)
					field.Input(draft.name, field.InputProps{
						Placeholder: w.trNow(i18n.SettingsProviderNamePlaceholder),
						Size:        theme.Small,
					}).Style(s.Width(s.Fill))
				})
			})
			w.inlineSelect(draft.providerType, []selectOption{
				{app.ProviderOpenAI, i18n.SettingsProviderOpenAI},
				{app.ProviderResponses, i18n.SettingsProviderResponses},
			}, 156)
			action.ActionIcon(lucide.Trash2(), action.ActionIconProps{
				Size:   theme.Small,
				Danger: true,
				Title:  w.trNow(i18n.SettingsProviderDelete),
			}).OnClick(func() {
				next := make([]*providerDraft, 0, len(w.providerDrafts)-1)
				for _, d := range w.providerDrafts {
					if d != draft {
						next = append(next, d)
					}
				}
				w.providerDrafts = next
				w.providersErr.Set("")
				w.win.Update(func() { w.providersRev.Set(w.providersRev.Peek() + 1) })
			})
		})
		w.cardDivider()

		// Row 2: Base URL (aligned 72px label).
		ui.Row().Style(s.Width(s.Fill), s.Padding(11, 16), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsBaseURL) }).Style(
				s.FontSize(12.5), s.FontWeight(500), s.TextColor(theme.TokensOf().TextSecondary), s.Width(68), s.NoShrink(true), s.SingleLine(true),
			)
			ui.Box().Style(s.Grow(1), s.MinWidth(200)).Children(func() {
				ui.Dynamic(func() {
					_ = w.tr(i18n.SettingsBaseURL)
					field.Input(draft.baseURL, field.InputProps{
						Placeholder: app.DefaultBaseURL,
						Size:        theme.Small,
					}).Style(s.Width(s.Fill))
				})
			})
		})
		w.cardDivider()

		// Credentials are masked in the editor and encrypted when saving config.json.
		ui.Row().Style(s.Width(s.Fill), s.Padding(11, 16), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsEngineKey) }).Style(
				s.FontSize(12.5), s.FontWeight(500), s.TextColor(theme.TokensOf().TextSecondary), s.Width(68), s.NoShrink(true), s.SingleLine(true),
			)
			ui.Box().Style(s.Grow(1), s.MinWidth(180)).Children(func() {
				ui.Dynamic(func() {
					ph := w.tr(i18n.SettingsEngineKeyPlaceholder)
					field.InputPassword(draft.apiKey, field.InputProps{
						Placeholder: ph,
						Prefix:      lucide.KeyRound(),
						Size:        theme.Small,
					}).Style(s.Width(s.Fill))
				})
			})
		})
		w.cardDivider()

		// Row 4: Models — compact single-row dropdown selector + Fetch button.
		ui.Column().Style(s.Width(s.Fill), s.Padding(11, 16), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(func() string { return w.tr(i18n.SettingsProviderModels) }).Style(
					s.FontSize(12.5), s.FontWeight(500), s.TextColor(theme.TokensOf().TextSecondary), s.Width(68), s.NoShrink(true), s.SingleLine(true),
				)
				ui.Box().Style(s.Grow(1), s.MinWidth(180)).Children(func() {
					tk := theme.TokensOf()
					trigger := ui.ButtonBase().Style(
						s.Width(s.Fill), s.Height(26), s.Padding(0, 8, 0, 10), s.Radius(tk.BorderRadiusSM),
						s.Background(tk.BgContainer), s.BorderWidth(1), s.BorderColor(tk.Border),
						s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(tk.Primary)),
					)
					trigger.Children(func() {
						ui.Dynamic(func() {
							_ = draft.modelsRev.Get()
							tk := theme.TokensOf()
							count := len(draft.models)
							switch count {
							case 0:
								ui.Text(func() string { return w.tr(i18n.SettingsModelsSelectPlaceholder) }).Style(
									s.Grow(1), s.FontSize(12), s.TextColor(tk.TextPlaceholder), s.SingleLine(true),
								)
							case 1:
								lbl := draft.models[0].DisplayName
								if lbl == "" {
									lbl = draft.models[0].ID
								}
								ui.Text(lbl).Style(s.Grow(1), s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true))
							default:
								ui.Text(fmt.Sprintf(w.tr(i18n.SettingsModelsSelectedCount), count)).Style(
									s.Grow(1), s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true),
								)
							}
							ui.Icon(lucide.ChevronDown()).Style(s.FontSize(13), s.TextColor(tk.TextTertiary), s.NoShrink(true))
						})
					})

					overlay.Popover(trigger, draft.modelsOpen, overlay.PopoverProps{
						Placement: overlay.Bottom,
						Style:     s.Of(s.Width(340), s.Padding(10)),
					}, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							// Search filter inside popover.
							field.SearchBar(draft.modelSearch, field.SearchBarProps{
								Placeholder: w.trNow(i18n.SettingsModelsSearchPlaceholder),
								Size:        theme.Small,
								Variant:     field.InputFilled,
							})

							// Scrollable model checklist.
							layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.Dynamic(func() {
										_ = draft.modelsRev.Get()
										q := strings.ToLower(strings.TrimSpace(draft.modelSearch.Get()))
										tk := theme.TokensOf()
										selectedSet := make(map[string]bool, len(draft.models))
										for _, sm := range draft.models {
											selectedSet[sm.ID] = true
										}
										if len(draft.catalog) == 0 {
											ui.Text(func() string { return w.tr(i18n.SettingsNoModels) }).Style(
												s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(12, 8),
											)
											return
										}
										for _, m := range draft.catalog {
											m := m
											lbl := m.DisplayName
											if lbl == "" {
												lbl = m.ID
											}
											if q != "" && !strings.Contains(strings.ToLower(m.ID), q) && !strings.Contains(strings.ToLower(lbl), q) {
												continue
											}
											checked := selectedSet[m.ID]
											row := ui.ButtonBase().Style(
												s.Width(s.Fill), s.Padding(6, 8), s.Radius(6),
												s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
												s.Cursor(s.CursorPointer),
												s.Hover(s.Background(tk.FillTertiary)),
											).OnClick(func() {
												w.toggleProviderModel(draft, m)
											})
											row.Children(func() {
												boxBg := s.Transparent
												boxBorder := tk.Border
												if checked {
													boxBg = tk.Primary
													boxBorder = tk.Primary
												}
												ui.Box().Style(
													s.Width(15), s.Height(15), s.Radius(4),
													s.Background(boxBg), s.BorderWidth(1), s.BorderColor(boxBorder),
													s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
												).Children(func() {
													if checked {
														ui.Icon(lucide.Check()).Style(s.FontSize(10), s.TextColor(s.RGB(255, 255, 255)))
													}
												})
												ui.Text(lbl).Style(s.Grow(1), s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true))
												if m.Vision {
													ui.Icon(lucide.Eye()).Style(s.FontSize(12), s.TextColor(macPurple), s.NoShrink(true))
												}
												if m.Reasoning {
													ui.Icon(lucide.Sparkles()).Style(s.FontSize(11), s.TextColor(macOrange), s.NoShrink(true))
												}
											})
										}
									})
								})
							}).Style(s.Width(s.Fill), s.MaxHeight(220))

							// Manual model ID add row at bottom of popover.
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.TokensOf().Split))
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(120)).Children(func() {
									field.Input(draft.newModelID, field.InputProps{
										Placeholder: w.trNow(i18n.SettingsProviderModelPlaceholder),
										Size:        theme.Small,
										OnSubmit:    func(string) { w.addManualModel(draft) },
									}).Style(s.Width(s.Fill))
								})
								w.iconButton(lucide.Plus(), i18n.SettingsProviderModelAdd, action.Default, func() {
									w.addManualModel(draft)
								})
							})
						})
					})
				})

				b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: action.Default, Size: theme.Small})
				b.Disabled(draft.fetching).OnClick(func() { w.fetchProviderModels(draft) })
				b.Children(func() {
					ui.Show(func() bool { return draft.fetchLoader.Get() != loader.StateIdle }, func() {
						loader.View(draft.fetchLoader, loader.Props{
							Size:    16,
							Surface: buttonSurfaceRGB,
						})
					})
					ui.Show(func() bool { return draft.fetchLoader.Get() == loader.StateIdle }, func() {
						ui.Icon(lucide.RefreshCw()).Style(s.FontSize(13))
					})
					ui.Text(func() string {
						if draft.fetching.Get() {
							return w.tr(i18n.SettingsDetecting)
						}
						return w.tr(i18n.SettingsDetectModels)
					}).Style(s.SingleLine(true))
				})
			})
			ui.Show(func() bool { return draft.fetchStatus.Get() != "" }, func() {
				ui.Text(draft.fetchStatus).Style(s.FontSize(11.5), s.TextColor(theme.TokensOf().TextSecondary), s.Padding(0, 0, 0, 80))
			})
		})
		w.cardDivider()
		w.providerTest(draft)
	})
}

func (w *Window) translateSection() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			w.translationList()
			w.cardDivider()
			w.settingRow(i18n.SettingsTranslateTarget, "", func() {
				w.inlineSelect(w.translateTarget, []selectOption{
					{app.TranslateTargetAuto, i18n.SettingsTargetAuto},
					{app.LanguageZhCN, i18n.SettingsTargetZhCN},
					{app.LanguageZhTW, i18n.SettingsTargetZhTW},
					{app.LanguageEN, i18n.SettingsTargetEnglish},
					{app.LanguageJA, i18n.SettingsTargetJA},
					{app.LanguageKO, i18n.SettingsTargetKO},
					{app.LanguageFR, i18n.SettingsTargetFR},
					{app.LanguageDE, i18n.SettingsTargetDE},
					{app.LanguageES, i18n.SettingsTargetES},
					{app.LanguageRU, i18n.SettingsTargetRU},
					{app.LanguagePT, i18n.SettingsTargetPT},
					{app.LanguageIT, i18n.SettingsTargetIT},
				}, 240)
			})
		})
		w.cardFooter(i18n.SettingsTranslateHint)
	})
}

func (w *Window) ocrSection() {
	tk := theme.TokensOf()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
				iconBadge(lucide.ScanText(), macOrange, 32, 17, 8)
				ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(2)).Children(func() {
					ui.Text(func() string { return w.tr(i18n.SettingsOCREngine) }).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
					ui.Text(func() string { return w.tr(i18n.SettingsOCREngineDesc) }).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary))
				})
				w.compactSelect(
					w.ocrEngine,
					func() []field.SelectOption {
						return w.allModelSelectOptions(i18n.SettingsOCRSystem, true)
					},
					nil,
					240,
				)
			})
		})
		w.cardFooter(i18n.SettingsOCRHint)
	})
}

func shortcutVisual(fieldID app.ShortcutField) (*ui.SVG, s.Color) {
	switch fieldID {
	case app.ShortcutCapture:
		return lucide.Crop(), macBlue
	case app.ShortcutScreenshotTranslate:
		return lucide.Languages(), macTeal
	case app.ShortcutSilentOCR:
		return lucide.ScanText(), macIndigo
	case app.ShortcutGrabTranslate:
		return lucide.Globe(), macGreen
	case app.ShortcutScreenshotAI:
		return lucide.Sparkles(), macPurple
	case app.ShortcutPinFromClipboard:
		return lucide.Clipboard(), macPink
	case app.ShortcutTogglePins:
		return lucide.Pin(), macSlate
	default:
		return lucide.Keyboard(), macDark
	}
}

func (w *Window) SetUnavailableKeys(keys string) {
	w.win.Update(func() { w.unavailableKeys.Set(keys) })
}

func (w *Window) shortcutsSection() {
	tk := theme.TokensOf()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 4, 6, 4)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsShortcuts) }).Style(
				s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.Grow(1),
			)
			if w.cb.RetryShortcuts != nil {
				action.Button(w.trNow(i18n.PanelRetry), action.ButtonProps{Size: theme.Small}).OnClick(func() { w.unavailableKeys.Set(w.cb.RetryShortcuts()) })
			}
			w.iconButton(lucide.RotateCcw(), i18n.SettingsShortcutsReset, action.Text, func() {
				def := app.DefaultShortcuts()
				w.win.Update(func() {
					for _, fieldID := range app.ShortcutFieldOrder {
						w.shortcuts[fieldID].Set(toHotkeyDisplay(def.Value(fieldID)))
					}
					w.shortcutErr.Set("")
				})
			})
		})
		ui.Show(func() bool { return w.unavailableKeys.Get() != "" }, func() {
			ui.Text(func() string { return fmt.Sprintf(w.tr(i18n.UnavailableKeys), w.unavailableKeys.Get()) }).Style(s.TextColor(tk.Error), s.FontSize(12))
		})
		w.settingsCard(func() {
			for i, fieldID := range app.ShortcutFieldOrder {
				if i > 0 {
					w.cardDivider()
				}
				fieldID := fieldID
				labelKey := shortcutLabelKey(fieldID)
				svg, badgeBg := shortcutVisual(fieldID)
				sig := w.shortcuts[fieldID]
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconBadge(svg, badgeBg, 24, 13, 6)
					ui.Text(func() string { return w.tr(labelKey) }).Style(
						s.Grow(1), s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.SingleLine(true),
					)
					w.shortcutRecorder(sig, fieldID.Optional(), func() []string {
						return w.shortcutConflicts(fieldID, nil)
					}, w.shortcutErr, i18n.SettingsShortcutConflict)
				})
			}
		})
		w.cardFooter(i18n.SettingsShortcutHint)
		ui.Show(func() bool { return w.shortcutErr.Get() != "" }, func() {
			ui.Text(w.shortcutErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(4, 4, 0, 4))
		})
	})
}

func shortcutLabelKey(fieldID app.ShortcutField) i18n.Key {
	switch fieldID {
	case app.ShortcutRepeat:
		return i18n.RepeatArea
	case app.ShortcutLongShot:
		return i18n.ToolScroll
	case app.ShortcutRecordArea:
		return i18n.RecordArea
	case app.ShortcutShelf:
		return i18n.Shelf
	case app.ShortcutManualTranslation:
		return i18n.ManualTranslation
	case app.ShortcutDelay:
		return i18n.DelayFive
	case app.ShortcutFullScreen:
		return i18n.QuickCapture
	case app.ShortcutCapture:
		return i18n.SettingsShortcutCapture
	case app.ShortcutScreenshotTranslate:
		return i18n.SettingsShortcutScreenshotTranslate
	case app.ShortcutSilentOCR:
		return i18n.SettingsShortcutSilentOCR
	case app.ShortcutGrabTranslate:
		return i18n.SettingsShortcutGrabTranslate
	case app.ShortcutScreenshotAI:
		return i18n.SettingsShortcutScreenshotAI
	case app.ShortcutPinFromClipboard:
		return i18n.SettingsShortcutPinFromClipboard
	case app.ShortcutTogglePins:
		return i18n.SettingsShortcutTogglePins
	default:
		return i18n.SettingsShortcuts
	}
}

func (w *Window) resetProviderDrafts(providers []app.AIProvider) {
	drafts := make([]*providerDraft, 0, len(providers))
	for _, p := range providers {
		modelsCopy := append([]app.ProviderModel(nil), p.Models...)
		drafts = append(drafts, &providerDraft{
			id:           p.ID,
			keyRef:       p.KeyRef,
			name:         ui.NewSignal(p.Name),
			providerType: ui.NewSignal(p.Type),
			baseURL:      ui.NewSignal(p.BaseURL),
			apiKey:       ui.NewSignal(p.APIKey),
			models:       modelsCopy,
			catalog:      append([]app.ProviderModel(nil), modelsCopy...),
			modelsRev:    ui.NewSignal(0),
			modelsOpen:   ui.NewSignal(false),
			modelSearch:  ui.NewSignal(""),
			newModelID:   ui.NewSignal(""),
			fetching:     ui.NewSignal(false),
			fetchLoader:  ui.NewSignal(loader.StateIdle),
			fetchStatus:  ui.NewSignal(""),
		})
	}
	w.providerDrafts = drafts
	if w.providersRev != nil {
		w.providersRev.Set(w.providersRev.Peek() + 1)
	}
}

func (w *Window) nextProviderID() string {
	used := make(map[string]bool)
	// A removed provider can still be referenced by an unavailable translation row.
	if w.translationModels != nil {
		for _, row := range w.translationModels.Peek() {
			id, _, _ := app.ParseModelRef(row.ref)
			used[id] = true
		}
	}
	for _, draft := range w.providerDrafts {
		used[draft.id] = true
	}
	for {
		w.providerSeq++
		id := fmt.Sprintf("provider-%d", w.providerSeq)
		if !used[id] {
			return id
		}
	}
}

func (w *Window) newProviderDraft() *providerDraft {
	id := w.nextProviderID()
	return &providerDraft{
		id:           id,
		name:         ui.NewSignal(""),
		providerType: ui.NewSignal(app.ProviderOpenAI),
		baseURL:      ui.NewSignal(app.DefaultBaseURL),
		apiKey:       ui.NewSignal(""),
		models:       nil,
		catalog:      nil,
		modelsRev:    ui.NewSignal(0),
		modelsOpen:   ui.NewSignal(false),
		modelSearch:  ui.NewSignal(""),
		newModelID:   ui.NewSignal(""),
		fetching:     ui.NewSignal(false),
		fetchLoader:  ui.NewSignal(loader.StateIdle),
		fetchStatus:  ui.NewSignal(""),
	}
}

func (w *Window) toggleProviderModel(draft *providerDraft, m app.ProviderModel) {
	if draft == nil {
		return
	}
	found := -1
	for i, existing := range draft.models {
		if existing.ID == m.ID {
			found = i
			break
		}
	}
	if found >= 0 {
		draft.models = append(draft.models[:found], draft.models[found+1:]...)
	} else {
		draft.models = append(draft.models, m)
	}
	w.win.Update(func() {
		draft.modelsRev.Set(draft.modelsRev.Peek() + 1)
	})
}

func (w *Window) addManualModel(draft *providerDraft) {
	if draft == nil {
		return
	}
	id := strings.TrimSpace(draft.newModelID.Peek())
	if id == "" {
		return
	}
	pm := app.ProviderModel{ID: id}
	inCatalog := false
	for _, c := range draft.catalog {
		if c.ID == id {
			inCatalog = true
			pm = c
			break
		}
	}
	if !inCatalog {
		draft.catalog = append(draft.catalog, pm)
	}
	inSelected := false
	for _, existing := range draft.models {
		if existing.ID == id {
			inSelected = true
			break
		}
	}
	if !inSelected {
		draft.models = append(draft.models, pm)
	}
	w.win.Update(func() {
		draft.newModelID.Set("")
		draft.modelsRev.Set(draft.modelsRev.Peek() + 1)
	})
}

func (w *Window) fetchProviderModels(draft *providerDraft) {
	if draft == nil {
		return
	}
	discover := w.cb.DiscoverProviderModels
	if discover == nil && w.cb.DiscoverModels != nil {
		discover = func(ctx context.Context, baseURL, _ string) ([]ai.Model, error) {
			return w.cb.DiscoverModels(ctx, baseURL)
		}
	}
	if discover == nil {
		return
	}
	w.cancelRunning()
	ctx, cancel := context.WithTimeout(w.ctx, 6*time.Second)
	w.trackCancel(cancel)
	baseURL := strings.TrimSpace(draft.baseURL.Peek())
	apiKey := strings.TrimSpace(draft.apiKey.Peek())
	w.win.Update(func() {
		draft.fetching.Set(true)
		draft.fetchLoader.Set(loader.StateWorking)
		draft.fetchStatus.Set("")
		w.saveStatus.Set("")
		w.saveIsError.Set(false)
	})
	go func() {
		defer cancel()
		started := time.Now()
		models, err := discover(ctx, baseURL, apiKey)
		if ctx.Err() != nil {
			w.win.Update(func() {
				draft.fetching.Set(false)
				draft.fetchLoader.Set(loader.StateIdle)
			})
			return
		}
		if elapsed := time.Since(started); elapsed < 250*time.Millisecond {
			time.Sleep(250*time.Millisecond - elapsed)
		}
		w.win.Update(func() {
			draft.fetching.Set(false)
			if err != nil {
				draft.fetchLoader.Set(loader.StateError)
				draft.fetchStatus.Set(w.trNow(i18n.SettingsDetectFailed))
				return
			}
			if len(models) == 0 {
				draft.fetchLoader.Set(loader.StateDone)
				draft.fetchStatus.Set(w.trNow(i18n.SettingsNoModels))
				return
			}
			catByID := make(map[string]int, len(draft.catalog))
			for idx, m := range draft.catalog {
				catByID[m.ID] = idx
			}
			selByID := make(map[string]int, len(draft.models))
			for idx, m := range draft.models {
				selByID[m.ID] = idx
			}
			for _, m := range models {
				pm := app.ProviderModel{
					ID:          m.Name,
					DisplayName: m.DisplayName,
					Vision:      m.Vision,
					Reasoning:   m.Reasoning,
					ToolCall:    m.ToolCall,
				}
				if idx, ok := catByID[m.Name]; ok {
					draft.catalog[idx] = pm
				} else {
					catByID[m.Name] = len(draft.catalog)
					draft.catalog = append(draft.catalog, pm)
				}
				if idx, ok := selByID[m.Name]; ok {
					draft.models[idx] = pm
				}
			}
			draft.fetchLoader.Set(loader.StateDone)
			draft.fetchStatus.Set(fmt.Sprintf(w.trNow(i18n.SettingsDetectedCount), len(models)))
			draft.modelsRev.Set(draft.modelsRev.Peek() + 1)
			draft.modelsOpen.Set(true)
		})
	}()
}

func (w *Window) resetActionDrafts(custom []ai.Action) {
	drafts := make([]*actionDraft, 0, len(custom))
	for _, a := range custom {
		drafts = append(drafts, &actionDraft{
			id:            a.ID,
			name:          ui.NewSignal(a.Name),
			prompt:        ui.NewSignal(a.Prompt),
			shortcut:      ui.NewSignal(toHotkeyDisplay(a.Shortcut)),
			supportsText:  ui.NewSignal(a.SupportsText),
			supportsImage: ui.NewSignal(a.SupportsImage),
		})
	}
	w.actionDrafts = drafts
	if w.actionsRev != nil {
		w.actionsRev.Set(w.actionsRev.Peek() + 1)
	}
}

func (w *Window) builtinActionLabel(a ai.Action) string {
	switch a.ID {
	case "explain":
		return w.tr(i18n.PanelExplain)
	case "summarize":
		return w.tr(i18n.PanelSummarize)
	case "polish":
		return w.tr(i18n.PanelPolish)
	case "code":
		return w.tr(i18n.PanelCode)
	default:
		return a.Name
	}
}

func builtinActionVisual(id string) (*ui.SVG, s.Color) {
	switch id {
	case "explain":
		return lucide.Sparkles(), macPurple
	case "summarize":
		return lucide.FileText(), macBlue
	case "polish":
		return lucide.WandSparkles(), macIndigo
	case "code":
		return lucide.Code2(), macDark
	default:
		return lucide.Bot(), macSlate
	}
}

func (w *Window) actionsSection() {
	tk := theme.TokensOf()

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsActionsBuiltin)
		w.settingsCard(func() {
			defaults := ai.DefaultActions()
			for i, act := range defaults {
				if i > 0 {
					w.cardDivider()
				}
				act := act
				svg, badgeBg := builtinActionVisual(act.ID)
				ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconBadge(svg, badgeBg, 24, 13, 6)
					ui.Text(func() string { return w.builtinActionLabel(act) }).Style(
						s.Grow(1), s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text),
					)
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						if act.SupportsText {
							display.Tag(w.trNow(i18n.SettingsModelText), display.TagProps{Color: display.TagBlue, Size: theme.Small, Round: true})
						}
						if act.SupportsImage {
							display.Tag(w.trNow(i18n.SettingsModelVision), display.TagProps{Color: display.TagPurple, Size: theme.Small, Round: true})
						}
					})
				})
			}
		})
		w.cardFooter(i18n.SettingsActionsBuiltinHint)
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 4)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsActionsCustom) }).Style(
				s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.Grow(1),
			)
			w.iconButton(lucide.Plus(), i18n.SettingsActionAdd, action.Default, func() {
				w.actionDrafts = append(w.actionDrafts, &actionDraft{
					name:          ui.NewSignal(""),
					prompt:        ui.NewSignal(""),
					shortcut:      ui.NewSignal(""),
					supportsText:  ui.NewSignal(true),
					supportsImage: ui.NewSignal(false),
				})
				w.actionsErr.Set("")
				w.win.Update(func() { w.actionsRev.Set(w.actionsRev.Peek() + 1) })
			})
		})

		ui.DynamicOn(w.actionsRev.Get, func(_ int) {
			if len(w.actionDrafts) == 0 {
				w.settingsCard(func() {
					tk := theme.TokensOf()
					ui.Column().Style(s.Width(s.Fill), s.Padding(24, 20), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(
							s.Width(40), s.Height(40), s.Radius(10),
							s.Background(macIndigo.Alpha(0.12)),
							s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Icon(lucide.WandSparkles()).Style(s.FontSize(19), s.TextColor(macIndigo))
						})
						ui.Text(func() string { return w.tr(i18n.SettingsActionsEmpty) }).Style(
							s.FontSize(12), s.TextColor(tk.TextSecondary),
						)
					})
				})
				return
			}
			for _, draft := range w.actionDrafts {
				draft := draft
				w.settingsCard(func() {
					clampRunes(draft.name, maxActionNameLen)
					clampRunes(draft.prompt, maxActionPromptLen)
					ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.Gap(10)).Children(func() {
						iconBadge(lucide.WandSparkles(), macPurple, 26, 14, 7)
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Dynamic(func() {
								_ = w.tr(i18n.SettingsActionName)
								field.Input(draft.name, field.InputProps{
									Placeholder: w.trNow(i18n.SettingsActionNamePlaceholder),
									Size:        theme.Small,
								}).Style(s.Width(s.Fill))
							})
						})
						charCounter(draft.name, maxActionNameLen)
						action.ActionIcon(lucide.Trash2(), action.ActionIconProps{
							Size:   theme.Small,
							Danger: true,
							Title:  w.trNow(i18n.SettingsActionDelete),
						}).OnClick(func() {
							next := make([]*actionDraft, 0, len(w.actionDrafts)-1)
							for _, d := range w.actionDrafts {
								if d != draft {
									next = append(next, d)
								}
							}
							w.actionDrafts = next
							w.actionsErr.Set("")
							w.win.Update(func() { w.actionsRev.Set(w.actionsRev.Peek() + 1) })
						})
					})
					w.cardDivider()
					ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(func() string { return w.tr(i18n.SettingsActionPrompt) }).Style(
								s.FontSize(12), s.FontWeight(500), s.TextColor(theme.TokensOf().TextSecondary), s.Grow(1),
							)
							charCounter(draft.prompt, maxActionPromptLen)
						})
						ui.Dynamic(func() {
							_ = w.tr(i18n.SettingsActionPrompt)
							field.TextArea(draft.prompt, field.TextAreaProps{
								Placeholder: w.trNow(i18n.SettingsActionPromptPlaceholder),
								MinRows:     4,
								MaxRows:     8,
							})
						})
					})
					w.cardDivider()
					ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer)).OnClick(func() {
							draft.supportsText.Set(!draft.supportsText.Peek())
						}).Children(func() {
							choice.Checkbox(draft.supportsText, "", choice.CheckboxProps{})
							ui.Text(func() string { return w.tr(i18n.SettingsActionSupportsText) }).Style(
								s.FontSize(12.5), s.TextColor(tk.Text), s.SingleLine(true),
							)
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer)).OnClick(func() {
							draft.supportsImage.Set(!draft.supportsImage.Peek())
						}).Children(func() {
							choice.Checkbox(draft.supportsImage, "", choice.CheckboxProps{})
							ui.Text(func() string { return w.tr(i18n.SettingsActionSupportsImage) }).Style(
								s.FontSize(12.5), s.TextColor(tk.Text), s.SingleLine(true),
							)
						})
						ui.Box().Style(s.Grow(1))
						w.shortcutRecorder(draft.shortcut, true, func() []string {
							return w.shortcutConflicts("", draft)
						}, w.actionsErr, i18n.SettingsActionErrorShortcutConflict)
					})
				})
			}
		})

		ui.Show(func() bool { return w.actionsErr.Get() != "" }, func() {
			ui.Text(w.actionsErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(0, 4))
		})
	})
}

func (w *Window) permissionsSection() {
	permCard := func(titleKey, descKey i18n.Key, svg *ui.SVG, badgeBg s.Color, ok *ui.Signal[bool], screenRecording bool) {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			w.groupHeader(titleKey)
			w.settingsCard(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconBadge(svg, badgeBg, 34, 18, 8)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { return w.tr(titleKey) }).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(theme.TokensOf().Text))
						ui.Text(func() string { return w.tr(descKey) }).Style(s.FontSize(11.5), s.TextColor(theme.TokensOf().TextSecondary))
					})
					ui.Dynamic(func() {
						tk := theme.TokensOf()
						known := w.permKnown.Get()
						granted := ok.Get()
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
							if !known {
								ui.Text("…").Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
							} else if granted {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.CircleCheck()).Style(s.FontSize(14), s.TextColor(macGreen))
									ui.Text(func() string { return w.tr(i18n.SettingsPermissionGranted) }).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(macGreen))
								})
							} else {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Icon(lucide.CircleHelp()).Style(s.FontSize(14), s.TextColor(tk.TextTertiary))
									ui.Text(func() string { return w.tr(i18n.SettingsPermissionNotGranted) }).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
								})
							}
							btnKey := i18n.SettingsPermissionGrant
							if granted {
								btnKey = i18n.SettingsPermissionOpen
							}
							w.button(btnKey, action.Filled, func() { w.openPermission(screenRecording) })
						})
					})
				})
			})
		})
	}

	permCard(
		i18n.SettingsPermissionScreenRecording,
		i18n.SettingsPermissionScreenDesc,
		lucide.Monitor(),
		macBlue,
		w.screenOK,
		true,
	)
	permCard(
		i18n.SettingsPermissionAccessibility,
		i18n.SettingsPermissionAccessibilityDesc,
		lucide.Accessibility(),
		macIndigo,
		w.accessOK,
		false,
	)

	ui.Show(func() bool { return w.permError.Get() }, func() {
		ui.Text(func() string { return w.tr(i18n.SettingsPermissionFailed) }).Style(s.FontSize(12), s.TextColor(theme.TokensOf().Error), s.Padding(0, 4))
	})

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: action.Default, Size: theme.Small})
		b.Disabled(w.permRefreshing).OnClick(func() { w.refreshPermissions() })
		b.Children(func() {
			ui.Show(func() bool { return w.permLoader.Get() != loader.StateIdle }, func() {
				loader.View(w.permLoader, loader.Props{
					Size:    16,
					Surface: buttonSurfaceRGB,
				})
			})
			ui.Show(func() bool { return w.permLoader.Get() == loader.StateIdle }, func() {
				ui.Icon(lucide.RefreshCw()).Style(s.FontSize(13))
			})
			ui.Text(func() string {
				if w.permRefreshing.Get() {
					return w.tr(i18n.SettingsPermissionRefreshing)
				}
				return w.tr(i18n.SettingsPermissionRefresh)
			}).Style(s.SingleLine(true))
		})
	})
}

func (w *Window) aboutSection() {
	tk := theme.TokensOf()

	w.settingsCard(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(32, 24), s.Gap(10), s.Align(s.Center)).Children(func() {
			if logo, err := ui.DecodeBitmapScaled(brand.LogoPNG, 136); err == nil {
				ui.Image(logo).Style(s.Width(68), s.Height(68))
			}
			ui.Text("Kairo").Style(s.FontSize(23), s.FontWeight(700), s.TextColor(tk.Text), s.Margin(6, 0, 0, 0))
			ui.Box().Style(
				s.Padding(3, 12), s.Radius(999),
				s.Background(tk.FillTertiary),
			).Children(func() {
				version := mygo.App.Version()
				if version == "" {
					version = "dev"
				}
				ui.Text(func() string { return fmt.Sprintf(w.tr(i18n.SettingsAboutVersion), version) }).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
			})
			ui.Text(func() string { return w.tr(i18n.SettingsAboutTagline) }).Style(
				s.FontSize(13), s.TextColor(tk.TextSecondary), s.Margin(4, 0, 0, 0),
			)
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsAboutLinks)
		w.settingsCard(func() {
			linkRow := func(svg *ui.SVG, labelKey i18n.Key, detail string, url string) {
				row := ui.ButtonBase().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Gap(10),
					s.Align(s.Center), s.Justify(s.Start),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(tk.FillTertiary)),
				).OnClick(func() {
					if url != "" && w.cb.OpenURL != nil {
						go func() { _ = w.cb.OpenURL(url) }()
					}
				})
				row.Children(func() {
					ui.Icon(svg).Style(s.FontSize(15), s.TextColor(tk.Text), s.NoShrink(true))
					ui.Text(func() string { return w.tr(labelKey) }).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.Grow(1))
					ui.Text(detail).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
					if url != "" {
						ui.Icon(lucide.ArrowUpRight()).Style(s.FontSize(13), s.TextColor(tk.TextTertiary))
					}
				})
			}
			linkRow(lucide.Code2(), i18n.SettingsAboutGitHub, "github.com/xkrfer/kairo", "https://github.com/xkrfer/kairo")
			w.cardDivider()
			linkRow(lucide.FileText(), i18n.SettingsAboutLicense, "GPL-3.0", "")
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
		ui.Text("Kairo · GPL-3.0").Style(s.FontSize(11.5), s.TextColor(tk.TextQuaternary))
	})
}

func (w *Window) refreshPermissions() {
	if w.cb.RefreshPermissions == nil {
		return
	}
	w.win.Update(func() {
		w.permRefreshing.Set(true)
		w.permLoader.Set(loader.StateWorking)
	})
	ctx, cancel := context.WithTimeout(w.ctx, 4*time.Second)
	w.trackCancel(cancel)
	go func() {
		defer cancel()
		started := time.Now()
		status, err := w.cb.RefreshPermissions(ctx)
		if ctx.Err() != nil {
			w.win.Update(func() {
				w.permRefreshing.Set(false)
				w.permLoader.Set(loader.StateIdle)
			})
			return
		}
		if elapsed := time.Since(started); elapsed < 320*time.Millisecond {
			time.Sleep(320*time.Millisecond - elapsed)
		}
		w.win.Update(func() {
			w.permRefreshing.Set(false)
			if err != nil {
				w.permLoader.Set(loader.StateError)
				w.permError.Set(true)
				w.permKnown.Set(false)
				return
			}
			w.permLoader.Set(loader.StateDone)
			w.permError.Set(false)
			w.screenOK.Set(status.ScreenRecording)
			w.accessOK.Set(status.Accessibility)
			w.permKnown.Set(true)
		})
	}()
}

func (w *Window) openPermission(screenRecording bool) {
	if w.cb.OpenPermissionSettings == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, 3*time.Second)
		defer cancel()
		if err := w.cb.OpenPermissionSettings(ctx, screenRecording); err != nil {
			w.win.Update(func() { w.permError.Set(true) })
		}
	}()
}

func (w *Window) save() {
	templates, valid := w.readTemplates()
	if !valid {
		w.saveIsError.Set(true)
		w.saveStatus.Set(w.trNow(i18n.SettingsTemplateInvalid))
		return
	}
	sc := app.ShortcutConfig{}
	for _, fieldID := range app.ShortcutFieldOrder {
		sc.Set(fieldID, strings.TrimSpace(w.shortcuts[fieldID].Peek()))
	}
	normalized, err := app.NormalizeShortcuts(sc)
	if err != nil {
		key := i18n.SettingsShortcutInvalid
		if errors.Is(err, app.ErrShortcutConflict) {
			key = i18n.SettingsShortcutConflict
		}
		w.win.Update(func() {
			w.shortcutErr.Set(w.trNow(key))
			w.saveStatus.Set(w.trNow(key))
			w.saveIsError.Set(true)
		})
		return
	}
	custom := make([]ai.Action, 0, len(w.actionDrafts))
	for _, draft := range w.actionDrafts {
		custom = append(custom, ai.Action{
			ID:            draft.id,
			Name:          strings.TrimSpace(draft.name.Peek()),
			Prompt:        strings.TrimSpace(draft.prompt.Peek()),
			SupportsText:  draft.supportsText.Peek(),
			SupportsImage: draft.supportsImage.Peek(),
			Shortcut:      strings.TrimSpace(draft.shortcut.Peek()),
		})
	}
	var reserved []string
	for _, fieldID := range app.ShortcutFieldOrder {
		if v := normalized.Value(fieldID); v != "" {
			reserved = append(reserved, v)
		}
	}
	if err := ai.ValidateCustomActions(custom, reserved); err != nil {
		key := i18n.SettingsActionErrorName
		switch {
		case errors.Is(err, ai.ErrActionNameRequired):
			key = i18n.SettingsActionErrorName
		case errors.Is(err, ai.ErrActionPromptRequired):
			key = i18n.SettingsActionErrorPrompt
		case errors.Is(err, ai.ErrActionShortcutFormat):
			key = i18n.SettingsActionErrorShortcutFormat
		case errors.Is(err, ai.ErrActionShortcutConflict):
			key = i18n.SettingsActionErrorShortcutConflict
		}
		w.win.Update(func() {
			w.actionsErr.Set(w.trNow(key))
			w.saveStatus.Set(w.trNow(key))
			w.saveIsError.Set(true)
		})
		return
	}

	providers := make([]app.AIProvider, 0, len(w.providerDrafts))
	for _, draft := range w.providerDrafts {
		name := strings.TrimSpace(draft.name.Peek())
		if name == "" {
			w.win.Update(func() {
				w.providersErr.Set(w.trNow(i18n.SettingsProviderErrorName))
				w.saveStatus.Set(w.trNow(i18n.SettingsProviderErrorName))
				w.saveIsError.Set(true)
			})
			return
		}
		pType := strings.TrimSpace(draft.providerType.Peek())
		if pType != app.ProviderResponses {
			pType = app.ProviderOpenAI
		}
		providers = append(providers, app.AIProvider{
			ID:      draft.id,
			KeyRef:  draft.keyRef,
			Name:    name,
			Type:    pType,
			BaseURL: strings.TrimSpace(draft.baseURL.Peek()),
			APIKey:  strings.TrimSpace(draft.apiKey.Peek()),
			Models:  append([]app.ProviderModel(nil), draft.models...),
		})
	}

	var baseURL, providerType, primaryModel string
	if len(providers) > 0 {
		baseURL = providers[0].BaseURL
		providerType = providers[0].Type
		if len(providers[0].Models) > 0 {
			primaryModel = providers[0].Models[0].ID
		}
	}
	cfg := app.Config{
		BaseURL:            baseURL,
		Provider:           providerType,
		Model:              primaryModel,
		Providers:          providers,
		DefaultTextModel:   strings.TrimSpace(w.defaultTextModel.Peek()),
		DefaultVisionModel: strings.TrimSpace(w.defaultVisionModel.Peek()),
		TranslationModels:  w.selectedTranslationModels(),
		DeepLKey:           strings.TrimSpace(w.deepLKey.Peek()),
		AnthropicKey:       strings.TrimSpace(w.anthropicKey.Peek()),
		AnthropicModel:     strings.TrimSpace(w.anthropicModel.Peek()),
		TranslateTarget:    w.translateTarget.Peek(),
		TranslationEngines: w.translationEngines,
		OCREngine:          strings.TrimSpace(w.ocrEngine.Peek()),
		TTS:                w.speech.config(),
		Language:           w.langMode.Peek(),
		Appearance:         w.appearance.Peek(),
		PinOpacity:         w.pinOpacity.Peek(),
		PinFollowSpaces:    w.pinFollowSpaces.Peek(),
		LaunchAtLogin:      w.launchAtLogin.Peek(),
		Shortcuts:          normalized,
		Capture: app.CaptureConfig{
			Templates:      templates,
			BorderWidth:    w.capBorderWidth.Peek(),
			MaskOpacity:    w.capMaskOpacity.Peek(),
			ShowAnchors:    w.capShowAnchors.Peek(),
			CrosshairLines: w.capCrosshairLines.Peek(),
			ShowHints:      w.capShowHints.Peek(),
			DisableHistory: !w.capHistory.Peek(),
			HistoryMiB:     w.capHistoryMiB.Peek(),
		},
		Pin: app.PinConfig{
			Shadow:        w.pinShadow.Peek(),
			MaxSize:       w.pinMaxSize.Peek(),
			ThumbnailSize: w.pinThumbnailSize.Peek(),
			UseCapturePos: w.pinUseCapturePos.Peek(),
			ZoomAtCursor:  w.pinZoomAtCursor.Peek(),
			TextToImage:   w.pinTextToImage.Peek(),
			IgnoreHTML:    w.pinIgnoreHTML.Peek(),
			TextPadding:   w.pinTextPadding.Peek(),
			TextMaxWidth:  w.pinTextMaxWidth.Peek(),
			TextFontSize:  w.pinTextFontSize.Peek(),
		},
		Upload: w.upload.config(),
		Output: app.OutputConfig{
			ImageQuality:       w.outImageQuality.Peek(),
			FilenameTemplate:   w.outFilenameTemplate.Peek(),
			Watermark:          w.outWatermark.Peek(),
			RememberLastFormat: w.outRememberLastFormat.Peek(),
			LastFormat:         w.outLastFormat.Peek(),
			QuickSaveDir:       w.outQuickSaveDir.Peek(),
			ShowNotification:   w.outShowNotification.Peek(),
			ShowCard:           w.outShowCard.Peek(),
			AdaptiveClipboard:  w.outAdaptiveClipboard.Peek(),
			AutoSaveEnabled:    w.outAutoSaveEnabled.Peek(),
			AutoSaveDir:        w.outAutoSaveDir.Peek(),
		},
	}
	if w.cb.SaveConfig == nil || !w.validateSpeech() || !w.validateUpload() {
		return
	}
	committed := false
	if w.cb.PrepareShortcuts != nil {
		finish, failed := w.cb.PrepareShortcuts(normalized, custom)
		if failed != "" {
			msg := fmt.Sprintf(w.trNow(i18n.UnavailableKeys), failed)
			w.shortcutErr.Set(msg)
			w.saveStatus.Set(msg)
			w.saveIsError.Set(true)
			return
		}
		defer func() { finish(committed) }()
	}
	var previous app.Config
	if w.cb.CurrentConfig != nil {
		previous = w.cb.CurrentConfig()
	}
	if err := w.saveWithLoginItem(cfg); err != nil {
		w.win.Update(func() {
			switch {
			case errors.Is(err, bridge.ErrLoginApproval):
				w.saveStatus.Set(w.trNow(i18n.SettingsLoginApproval))
			case errors.Is(err, bridge.ErrLoginItem):
				w.saveStatus.Set(w.trNow(i18n.SettingsLoginFailed))
			case errors.Is(err, app.ErrCredentials):
				w.saveStatus.Set(w.trNow(i18n.SettingsCredentialsLocked))
			default:
				w.saveStatus.Set(w.trNow(i18n.SettingsSaveFailed))
			}
			w.saveIsError.Set(true)
		})
		return
	}
	if w.cb.SaveActions != nil {
		if err := w.cb.SaveActions(custom); err != nil {
			// The actions file and preferences are separate atomic writes. Restore
			// the saved shortcuts before the provisional registrations are released.
			if w.cb.CurrentConfig != nil && previous.Shortcuts != cfg.Shortcuts {
				current := w.cb.CurrentConfig()
				current.Shortcuts = previous.Shortcuts
				if restoreErr := w.cb.SaveConfig(current); restoreErr != nil && w.cb.RetryShortcuts != nil {
					w.win.Update(func() { w.unavailableKeys.Set(w.cb.RetryShortcuts()) })
				}
			}
			w.win.Update(func() {
				w.actionsErr.Set(w.trNow(i18n.SettingsActionErrorSave))
				w.saveStatus.Set(w.trNow(i18n.SettingsActionErrorSave))
				w.saveIsError.Set(true)
			})
			return
		}
		if w.cb.Actions != nil {
			w.resetActionDrafts(w.cb.Actions())
		}
	}
	committed = true
	w.win.Update(func() {
		if w.cb.RetryShortcuts != nil {
			w.unavailableKeys.Set(w.cb.RetryShortcuts())
		}
		w.shortcutErr.Set("")
		w.actionsErr.Set("")
		w.providersErr.Set("")
		w.saveStatus.Set(w.trNow(i18n.SettingsSaved))
		w.saveIsError.Set(false)
		w.win.SetTitle(w.trNow(i18n.SettingsTitle))
	})
}
