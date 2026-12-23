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
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/assets/brand"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/layout"
	"github.com/xkrfer/kairo/internal/loader"
	"github.com/xkrfer/kairo/internal/notification"
	"github.com/xkrfer/kairo/internal/spacing"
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
	sectionClipboard   = 14
	sectionLivePin     = 15
	sectionTemplates   = 16
	sectionCount       = sectionTemplates + 1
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
	TestSpeech             func(ctx context.Context, cfg app.TTSConfig, text string, playback func(bridge.PlaybackState)) error
	RefreshPermissions     func(ctx context.Context) (bridge.PermissionState, error)
	OpenPermissionSettings func(ctx context.Context, screenRecording bool) error
	Actions                func() []ai.Action
	SaveActions            func([]ai.Action) error
	OpenURL                func(raw string) error
	Notifications          *notification.Store
	ClearClipboardHistory  func(keepPinned bool)
	CheckUpdate            func(ctx context.Context, currentVersion string) (UpdateInfo, error)
	AppVersion             func() string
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
	pages    []navPage
}

// Each tab keeps its original section ID so history, search and external
// shortcuts can still open a specific settings screen directly.
type navPage struct {
	titleKey i18n.Key
	tabs     []navItem
}

func (p navPage) index(section int) int {
	return slices.IndexFunc(p.tabs, func(tab navItem) bool { return tab.idx == section })
}

func pageFor(section int) navPage {
	for _, group := range sidebarGroups {
		for _, page := range group.pages {
			if page.index(section) >= 0 {
				return page
			}
		}
	}
	return sidebarGroups[0].pages[0]
}

var sidebarGroups = []navGroup{
	{
		titleKey: i18n.SettingsGroupBasics,
		pages: []navPage{
			{i18n.SettingsGeneral, []navItem{
				{idx: sectionGeneral, labelKey: i18n.SettingsBasicsTab, icon: lucide.SlidersHorizontal, badgeBg: macSlate, keywords: "general language login appearance 通用 语言 启动 外观"},
				{idx: sectionPermissions, labelKey: i18n.SettingsPermissions, icon: lucide.ShieldCheck, badgeBg: macBlue, keywords: "permissions screen recording accessibility 权限 屏幕录制 辅助功能"},
				{idx: sectionBackup, labelKey: i18n.SettingsBackup, icon: lucide.DatabaseBackup, badgeBg: macBlue, keywords: "backup restore export import config 备份 恢复 导出 导入 配置"},
			}},
			{i18n.SettingsShortcuts, []navItem{
				{idx: sectionShortcuts, labelKey: i18n.SettingsShortcuts, icon: lucide.Command, badgeBg: macDark, keywords: "shortcuts hotkey keybinding capture 快捷键 截图"},
			}},
		},
	},
	{
		titleKey: i18n.SettingsGroupCapture,
		pages: []navPage{
			{i18n.SettingsCapture, []navItem{
				{idx: sectionCapture, labelKey: i18n.SettingsCaptureDisplay, icon: lucide.Crop, badgeBg: macSky, keywords: "capture display border mask anchors crosshair hints magnifier history 截屏 显示 边框 遮罩 锚点 十字线 放大镜 原图历史"},
				{idx: sectionTemplates, labelKey: i18n.SettingsTemplates, icon: lucide.Image, badgeBg: macSky, keywords: "background template backdrop gradient padding radius shadow 美化 背景 模板 渐变 边距 圆角 阴影"},
			}},
			{i18n.SettingsPinsPage, []navItem{
				{idx: sectionPin, labelKey: i18n.SettingsPin, icon: lucide.Pin, badgeBg: macPink, keywords: "pin shadow opacity thumbnail text image 贴图 阴影 透明度 缩略图 文字转图片"},
				{idx: sectionLivePin, labelKey: i18n.SettingsLivePin, icon: lucide.PictureInPicture2, badgeBg: macBlue, keywords: "live pin picture in picture fps opacity corner adaptive concurrent auto-arrange badge 实时悬浮 画中画 帧率 不透明度 圆角 并发 自动排版位置 LIVE 标签"},
			}},
			{i18n.SettingsOutputPage, []navItem{
				{idx: sectionOutput, labelKey: i18n.SettingsOutput, icon: lucide.FolderOutput, badgeBg: macGreen, keywords: "output save filename quality format folder config 输出 保存 文件名 路径 配置"},
				{idx: sectionUpload, labelKey: i18n.SettingsUpload, icon: lucide.CloudUpload, badgeBg: macBlue, keywords: "image upload custom javascript moejs aws s3 r2 cloudflare b2 minio bucket access key secret 图片上传 图床 复制并上传 自定义 脚本 存储桶"},
			}},
			{i18n.SettingsClipboard, []navItem{
				{idx: sectionClipboard, labelKey: i18n.SettingsClipboard, icon: lucide.Clipboard, badgeBg: macPink, keywords: "clipboard history retention ignore apps clear 剪贴板 历史 保留 忽略 清空"},
			}},
		},
	},
	{
		titleKey: i18n.SettingsGroupTools,
		pages: []navPage{
			{i18n.SettingsAIPage, []navItem{
				{idx: sectionModel, labelKey: i18n.SettingsProviders, icon: lucide.Sparkles, badgeBg: macPurple, keywords: "provider model ai openai responses api key 模型 提供商 端点"},
				{idx: sectionActions, labelKey: i18n.SettingsActions, icon: lucide.WandSparkles, badgeBg: macIndigo, keywords: "actions prompt custom builtin explain summarize 动作 提示词"},
			}},
			{i18n.SettingsLanguagePage, []navItem{
				{idx: sectionOCR, labelKey: i18n.SettingsOCR, icon: lucide.ScanText, badgeBg: macOrange, keywords: "ocr vision text recognition 识别 文字提取"},
				{idx: sectionTranslate, labelKey: i18n.SettingsTranslate, icon: lucide.Languages, badgeBg: macTeal, keywords: "translate system target language 翻译 系统翻译 目标语言"},
				{idx: sectionSpeech, labelKey: i18n.SettingsSpeech, icon: lucide.Volume2, badgeBg: macBlue, keywords: "edge tts openai gemini volcengine moejs voice speech audio 语音 朗读 音色 语速 火山引擎"},
			}},
		},
	},
	{
		titleKey: i18n.SettingsGroupOther,
		pages: []navPage{
			{i18n.SettingsAbout, []navItem{
				{idx: sectionAbout, labelKey: i18n.SettingsAbout, icon: lucide.Info, badgeBg: macSky, keywords: "about version update check github license kairo 关于 版本 更新 检查更新"},
			}},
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
	threshold := maxLen * 7 / 10
	ui.Show(func() bool { return utf8.RuneCountInString(sig.Get()) >= threshold }, func() {
		ui.Text(func() string {
			n := utf8.RuneCountInString(sig.Get())
			return fmt.Sprintf("%d / %d", n, maxLen)
		}).Style(s.Dynamic(func() s.Attr {
			tk := theme.TokensOf()
			col := tk.TextTertiary
			if utf8.RuneCountInString(sig.Get()) >= maxLen {
				col = tk.TextSecondary
			}
			return s.Of(s.FontSize(11), s.TextColor(col), s.NoShrink(true))
		}))
	})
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
			s.Width(96), s.Height(tcControlHeight), s.Padding(0, 8), s.Radius(6),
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

	langMode           *ui.Signal[string]
	appearance         *ui.Signal[string]
	pinOpacity         *ui.Signal[float64]
	pinFollowSpaces    *ui.Signal[bool]
	launchAtLogin      *ui.Signal[bool]
	loginEnabled       bool
	loginNotice        *ui.Signal[i18n.Key]
	defaultTextModel   *ui.Signal[string]
	defaultVisionModel *ui.Signal[string]
	translationModels  *ui.Signal[[]translationDraft]
	translateTarget    *ui.Signal[string]
	translationEngines []app.TranslationEngine
	ocrEngine          *ui.Signal[string]
	speech             speechDraft
	upload             uploadDraft
	templates          []templateDraft
	selectedTemplate   *ui.Signal[string]

	// Capture settings signals.
	capBorderWidth    *ui.Signal[int]
	capMaskOpacity    *ui.Signal[int]
	capShowAnchors    *ui.Signal[bool]
	capCrosshairLines *ui.Signal[bool]
	capShowHints      *ui.Signal[bool]
	capHistory        *ui.Signal[bool]
	capHistoryMiB     *ui.Signal[int]

	// Live Pin settings signals.
	lpFPS            *ui.Signal[string]
	lpOpacity        *ui.Signal[float64]
	lpCornerRadius   *ui.Signal[float64]
	lpAlwaysOnTopSig *ui.Signal[bool]
	lpAutoHide       *ui.Signal[bool]
	lpShowPill       *ui.Signal[bool]
	lpArrangeCorner  *ui.Signal[string]
	lpAdaptiveScale  *ui.Signal[bool]
	lpMaxConcurrent  *ui.Signal[int]
	lpL2Space        *ui.Signal[bool]
	lpL2Occlusion    *ui.Signal[bool]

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

	// Clipboard history signals.
	clipEnabled    *ui.Signal[bool]
	clipMaxAgeDays int
	clipMaxEntries *ui.Signal[float64]
	clipIgnoreApps *ui.Signal[[]string]
	clipNewIgnore  *ui.Signal[string]
	clipKeepPinned *ui.Signal[bool]
	clipRev        *ui.Signal[int]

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

	permKnown                *ui.Signal[bool]
	permRefreshing           *ui.Signal[bool]
	permLoader               *ui.Signal[loader.State]
	screenOK                 *ui.Signal[bool]
	accessOK                 *ui.Signal[bool]
	permError                *ui.Signal[bool]
	updateInfo               *ui.Signal[UpdateInfo]
	updateGen                uint64
	notifications            *notification.Store
	notificationRev          *ui.Signal[int]
	notificationOpen         *ui.Signal[bool]
	unsubscribeNotifications func()

	opMu          sync.Mutex
	cancelOps     []context.CancelFunc
	statusGen     uint64
	permRetryGen  uint64
	autoSaveMu    sync.Mutex
	autoSaveTimer *time.Timer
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
	w.win.OnHide(func() {
		w.flushAutoSave()
		w.cancelRunning()
	})
	w.win.OnFocus(func() { w.win.Update(func() { w.refreshLoginItem(false) }) })
	if w.notifications != nil {
		w.unsubscribeNotifications = w.notifications.Subscribe(func() {
			mygo.RunOnMain(func() {
				if w.win != nil {
					w.notificationRev.Set(w.notificationRev.Peek() + 1)
					w.refreshNotificationTitle()
				}
			})
		})
	}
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
		updateInfo:         ui.NewSignal(UpdateInfo{State: UpdateIdle}),
		notifications:      callbacks.Notifications,
		notificationRev:    ui.NewSignal(0),
		notificationOpen:   ui.NewSignal(false),
	}
	w.clipEnabled = ui.NewSignal(cfg.ClipboardHistory.Enabled)
	w.clipMaxAgeDays = cfg.ClipboardHistory.MaxAgeDays
	w.clipMaxEntries = ui.NewSignal(float64(cfg.ClipboardHistory.MaxEntries))
	w.clipIgnoreApps = ui.NewSignalFunc(append([]string(nil), cfg.ClipboardHistory.IgnoreApps...), nil)
	w.clipNewIgnore = ui.NewSignal("")
	w.clipKeepPinned = ui.NewSignal(false)
	w.clipRev = ui.NewSignal(0)
	w.resetCaptureDraft(cfg.Capture)
	w.resetPinDraft(cfg.Pin)
	w.resetLivePinDraft(cfg.LivePin)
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

func buttonSurfaceRGB(tk *theme.Tokens) [3]uint8 {
	if tk != nil && tk.Dark {
		return [3]uint8{44, 44, 48}
	}
	return [3]uint8{250, 250, 251}
}

func iconBadge(svg *ui.SVG, bg s.Color, boxSize, iconSize, radius float32) ui.Element {
	return ui.Box().Style(
		s.Width(boxSize), s.Height(boxSize), s.Radius(radius),
		s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Icon(svg).Style(s.FontSize(iconSize), s.TextColor(s.RGB(255, 255, 255)))
	})
}

func (w *Window) setStatus(msg string, isNotice bool) {
	w.saveStatus.Set(msg)
	w.saveIsError.Set(isNotice)
	if isNotice && msg != "" && w.notifications != nil {
		w.notifications.Add(w.trNow(i18n.NotificationTitle), msg, notification.Action{
			Label: w.trNow(i18n.NotificationOpenSettings),
			Run:   func() { w.Show(0) },
		})
	}
	if msg == "" || w.win == nil {
		return
	}
	w.opMu.Lock()
	w.statusGen++
	gen := w.statusGen
	w.opMu.Unlock()
	go func() {
		timer := time.NewTimer(4500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-w.ctx.Done():
			return
		case <-timer.C:
		}
		w.opMu.Lock()
		match := w.statusGen == gen
		w.opMu.Unlock()
		if !match {
			return
		}
		w.win.Update(func() {
			if w.saveStatus.Peek() == msg {
				w.saveStatus.Set("")
				w.saveIsError.Set(false)
			}
		})
	}()
}

// ghostAction renders a lightweight borderless text/icon action for list rows
// and section headers, avoiding heavy bordered button clusters.
func (w *Window) ghostAction(svg *ui.SVG, key i18n.Key, accent bool, minWidth float32, onClick func()) ui.Element {
	return w.ghostTextAction(svg, func() string { return w.tr(key) }, accent, minWidth, onClick)
}

func (w *Window) ghostTextAction(svg *ui.SVG, label func() string, accent bool, minWidth float32, onClick func()) ui.Element {
	tk := theme.TokensOf()
	fg := tk.TextSecondary
	hoverFg := tk.Text
	if accent {
		fg = tk.Primary
		hoverFg = tk.PrimaryHover
	}
	attrs := []s.Attr{
		s.Height(tcControlHeight), s.Padding(0, 8), s.Radius(6), s.Gap(4),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(fg),
		s.Hover(s.Background(tk.FillTertiary), s.TextColor(hoverFg)),
		s.Pressed(s.Background(tk.FillSecondary)),
	}
	if minWidth > 0 {
		attrs = append(attrs, s.MinWidth(minWidth))
	}
	b := ui.ButtonBase().Style(attrs...).OnClick(onClick)
	b.Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.FontSize(13), s.NoShrink(true))
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
	})
	return b
}

func (w *Window) accentButton(svg *ui.SVG, key i18n.Key, onClick func()) ui.Element {
	b := action.StyleButton(ui.ButtonBase(), "", action.ButtonProps{Variant: action.Primary, Size: theme.Small})
	b.OnClick(onClick)
	b.Style(s.Height(tcControlHeight), s.MinWidth(tcActionBtnWidth), s.Padding(0, 12), s.Radius(7))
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
			w.notificationOpen.Set(false)
			w.navigate(sectionIndex)
			w.refreshNotificationTitle()
			w.win.Show()
			w.win.Focus()
		})
		w.refreshPermissions()
	})
}

func (w *Window) refreshNotificationTitle() {
	title := w.trNow(i18n.SettingsTitle)
	if w.notifications != nil && w.notifications.Count() > 0 {
		title = fmt.Sprintf("%s · %d", title, w.notifications.Count())
	}
	w.win.SetTitle(title)
}

// ShowNotifications opens preferences and leaves the notification panel open.
func (w *Window) ShowNotifications() {
	if w == nil || w.win == nil {
		return
	}
	mygo.RunOnMain(func() {
		w.notificationOpen.Set(true)
		w.refreshNotificationTitle()
		w.win.Show()
		w.win.Focus()
	})
}

// ShowShortcuts opens the shortcuts section for a missing-key notification.
func (w *Window) ShowShortcuts() { w.Show(sectionShortcuts) }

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
	w.stopAutoSave()
	if w.cancel != nil {
		w.cancel()
	}
	w.cancelRunning()
	if w.unsubscribeNotifications != nil {
		w.unsubscribeNotifications()
		w.unsubscribeNotifications = nil
	}
	if w.win != nil {
		w.win.Destroy()
	}
}

func (w *Window) stopAutoSave() {
	w.autoSaveMu.Lock()
	if w.autoSaveTimer != nil {
		w.autoSaveTimer.Stop()
		w.autoSaveTimer = nil
	}
	w.autoSaveMu.Unlock()
}

func (w *Window) flushAutoSave() {
	w.autoSaveMu.Lock()
	pending := false
	if w.autoSaveTimer != nil {
		pending = w.autoSaveTimer.Stop()
		w.autoSaveTimer = nil
	}
	w.autoSaveMu.Unlock()
	if pending {
		w.save(true)
	}
}

func (w *Window) scheduleAutoSave() {
	if w.cb.SaveConfig == nil {
		return
	}
	w.autoSaveMu.Lock()
	if w.autoSaveTimer != nil {
		w.autoSaveTimer.Stop()
	}
	w.autoSaveTimer = time.AfterFunc(350*time.Millisecond, func() {
		if w.ctx != nil && w.ctx.Err() != nil {
			return
		}
		if w.win != nil {
			mygo.RunOnMain(func() {
				w.win.Update(func() { w.save(true) })
			})
		}
	})
	w.autoSaveMu.Unlock()
}

func (w *Window) trackDraftSignals() {
	w.langMode.Get()
	w.appearance.Get()
	w.pinOpacity.Get()
	w.pinFollowSpaces.Get()
	w.launchAtLogin.Get()
	w.defaultTextModel.Get()
	w.defaultVisionModel.Get()
	w.translateTarget.Get()
	w.ocrEngine.Get()
	for _, r := range w.translationModels.Get() {
		r.enabled.Get()
	}
	w.speech.provider.Get()
	w.speech.zh.Get()
	w.speech.en.Get()
	w.speech.rate.Get()
	w.speech.pitch.Get()
	w.speech.volume.Get()
	for _, svc := range w.speech.services {
		svc.endpoint.Get()
		svc.model.Get()
		svc.voice.Get()
		svc.appID.Get()
		svc.script.Get()
		svc.secret.Get()
	}
	w.upload.enabled.Get()
	w.upload.provider.Get()
	w.upload.script.Get()
	w.upload.endpoint.Get()
	w.upload.bucket.Get()
	w.upload.prefix.Get()
	w.upload.region.Get()
	w.upload.access.Get()
	w.upload.secret.Get()
	w.capBorderWidth.Get()
	w.capMaskOpacity.Get()
	w.capShowAnchors.Get()
	w.capCrosshairLines.Get()
	w.capShowHints.Get()
	w.capHistory.Get()
	w.capHistoryMiB.Get()
	for _, t := range w.templates {
		t.name.Get()
		t.start.Get()
		t.end.Get()
		t.shadow.Get()
		t.gradient.Get()
		t.padding.Get()
		t.radius.Get()
		t.blur.Get()
		t.offset.Get()
	}
	w.pinShadow.Get()
	w.pinMaxSize.Get()
	w.pinThumbnailSize.Get()
	w.pinUseCapturePos.Get()
	w.pinZoomAtCursor.Get()
	w.pinTextToImage.Get()
	w.pinIgnoreHTML.Get()
	w.pinTextPadding.Get()
	w.pinTextMaxWidth.Get()
	w.pinTextFontSize.Get()
	if w.lpFPS != nil {
		w.lpFPS.Get()
		w.lpOpacity.Get()
		w.lpCornerRadius.Get()
		w.lpAlwaysOnTopSig.Get()
		w.lpAutoHide.Get()
		w.lpShowPill.Get()
		w.lpArrangeCorner.Get()
		w.lpAdaptiveScale.Get()
		w.lpMaxConcurrent.Get()
		w.lpL2Space.Get()
		w.lpL2Occlusion.Get()
	}
	w.outImageQuality.Get()
	w.outFilenameTemplate.Get()
	w.outWatermark.Get()
	w.outRememberLastFormat.Get()
	w.outLastFormat.Get()
	w.outQuickSaveDir.Get()
	w.outShowNotification.Get()
	w.outShowCard.Get()
	w.outAdaptiveClipboard.Get()
	w.outAutoSaveEnabled.Get()
	w.outAutoSaveDir.Get()
	if w.clipEnabled != nil {
		w.clipEnabled.Get()
		w.clipMaxEntries.Get()
		w.clipIgnoreApps.Get()
		w.clipNewIgnore.Get()
		w.clipKeepPinned.Get()
	}
	for _, f := range app.ShortcutFieldOrder {
		if sig := w.shortcuts[f]; sig != nil {
			sig.Get()
		}
	}
	w.providersRev.Get()
	for _, d := range w.providerDrafts {
		d.name.Get()
		d.providerType.Get()
		d.baseURL.Get()
		d.apiKey.Get()
		d.modelsRev.Get()
	}
	w.actionsRev.Get()
	for _, d := range w.actionDrafts {
		d.name.Get()
		d.prompt.Get()
		d.shortcut.Get()
		d.supportsText.Get()
		d.supportsImage.Get()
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
	ui.WatchFunc(func() struct{} {
		w.trackDraftSignals()
		return struct{}{}
	}, func(_, _ struct{}) {
		w.scheduleAutoSave()
	}, nil)
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { w.save(false) })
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

func (w *Window) navigationRows(group navGroup, query string, active int) []navItem {
	var rows []navItem
	for _, page := range group.pages {
		if query != "" {
			// A search result goes directly to the matching tab.
			matchPage := strings.EqualFold(w.tr(group.titleKey), query) || strings.EqualFold(w.tr(page.titleKey), query)
			for _, tab := range page.tabs {
				if matchPage || strings.Contains(strings.ToLower(w.tr(tab.labelKey)), query) || strings.Contains(tab.keywords, query) {
					rows = append(rows, tab)
				}
			}
			continue
		}
		row := page.tabs[0]
		row.labelKey = page.titleKey
		if page.titleKey == i18n.SettingsLanguagePage {
			row.icon, row.badgeBg = lucide.Languages, macTeal
		}
		if page.index(active) >= 0 {
			row.idx = active
		}
		rows = append(rows, row)
	}
	return rows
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
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 12), s.Gap(spacing.Panel)).Children(func() {
				ui.Dynamic(func() {
					active := w.section.Get()
					q := strings.ToLower(strings.TrimSpace(w.search.Get()))
					tk := theme.TokensOf()
					for _, group := range sidebarGroups {
						title := w.tr(group.titleKey)
						matched := w.navigationRows(group, q, active)
						if len(matched) == 0 {
							continue
						}
						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							ui.Text(title).Style(
								s.FontSize(11), s.FontWeight(500),
								s.TextColor(tk.TextTertiary), s.SingleLine(true),
								s.Padding(0, tcSidebarRowInset, 8, tcSidebarRowInset),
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
	weight := 450
	if active {
		bg = sidebarActiveBg(tk)
		hoverBg = sidebarActiveBg(tk)
		fg = tk.Primary
		weight = 600
	}
	ui.ButtonBase().Style(
		s.Width(s.Fill), s.Height(32), s.Padding(0, tcSidebarRowInset), s.Gap(8),
		s.Radius(7), s.Align(s.Center), s.Justify(s.Start),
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

func (w *Window) settingsTabs(tk *theme.Tokens) {
	// Keep the control mounted across tab changes so arrow-key focus survives.
	ui.DynamicOn(func() i18n.Key { return pageFor(w.section.Get()).titleKey }, func(title i18n.Key) {
		page := pageFor(w.section.Peek())
		if len(page.tabs) < 2 {
			return
		}
		selected := ui.NewSignal(page.index(w.section.Peek()))
		ui.Watch(w.section.Get, func(section, _ int) {
			if i := page.index(section); i >= 0 {
				selected.Set(i)
			}
		})
		ui.Watch(selected.Get, func(i, _ int) {
			if i >= 0 && i < len(page.tabs) {
				w.navigate(page.tabs[i].idx)
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, tcPanePadX, 4), s.NoShrink(true)).Children(func() {
			tabs := ui.SegmentedBase(selected)
			tabs.Group.Label(w.tr(title)).Style(s.Width(s.Fill), s.Padding(3), s.Gap(3), s.Radius(9), s.Background(tk.BgLayout)).Children(func() {
				for _, tab := range page.tabs {
					tabs.Segment().Style(
						s.Height(tcControlHeight), s.Grow(1), s.Basis(0), s.Radius(7), s.Justify(s.Center), s.Align(s.Center),
						s.FontSize(13), s.FontWeight(500), s.TextColor(tk.TextSecondary), s.Cursor(s.CursorPointer),
						s.Hover(s.TextColor(tk.Text)), s.Checked(s.Background(tk.BgElevated), s.TextColor(tk.Text)),
					).Children(func() {
						ui.Text(func() string { return w.tr(tab.labelKey) }).Style(s.SingleLine(true))
					})
				}
			})
		})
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
			s.Padding(0, tcPanePadX, 0, tcPanePadX), s.Gap(12), s.Align(s.Center),
		).Children(func() {
			ui.Text(func() string {
				return w.tr(pageFor(w.section.Get()).titleKey)
			}).Style(s.FontSize(16), s.FontWeight(600), s.TextColor(tk.Text), s.Grow(1), s.SingleLine(true))

			ui.Show(func() bool { return w.saveStatus.Get() != "" }, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
					ui.Dynamic(func() {
						tk := theme.TokensOf()
						if w.saveIsError.Get() {
							ui.Icon(lucide.Info()).Style(s.FontSize(13), s.TextColor(tk.TextTertiary))
						} else {
							ui.Icon(lucide.Check()).Style(s.FontSize(13), s.TextColor(tk.Primary))
						}
						ui.Text(w.saveStatus).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.SingleLine(true))
					})
				})
			})

			w.notificationControl()

			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					tk := theme.TokensOf()
					navBtn := func(svg *ui.SVG, enabled bool, onClick func()) {
						fg := tk.TextQuaternary
						cur := s.CursorDefault
						if enabled {
							fg = tk.TextSecondary
							cur = s.CursorPointer
						}
						btn := ui.ButtonBase().Style(
							s.Width(26), s.Height(tcControlHeight), s.Radius(6),
							s.Align(s.Center), s.Justify(s.Center),
							s.TextColor(fg), s.Cursor(cur),
						).Disabled(!enabled).OnClick(onClick)
						if enabled {
							btn.Style(s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)))
						}
						btn.Children(func() {
							ui.Icon(svg).Style(s.FontSize(14))
						})
					}
					navBtn(lucide.ChevronLeft(), w.canBack(), w.goBack)
					navBtn(lucide.ChevronRight(), w.canForward(), w.goForward)
				})
			})
		})

		w.settingsTabs(tk)
		scroll := ui.NewScrollState()
		ui.Watch(w.section.Get, func(_, _ int) { scroll.ScrollTo(0, 0) })
		layout.ScrollArea(layout.ScrollAreaProps{Fade: true, State: scroll}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(spacing.Panel, tcPanePadX, spacing.PageEnd, tcPanePadX), s.Gap(spacing.Section)).Children(func() {
				ui.DynamicOn(w.section.Get, func(section int) {
					switch section {
					case sectionGeneral:
						w.generalSection()
					case sectionCapture:
						w.captureSection()
					case sectionTemplates:
						w.templateSection()
					case sectionPin:
						w.pinSection()
					case sectionOutput:
						w.outputSection()
					case sectionLivePin:
						w.livePinSection()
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
					case sectionClipboard:
						w.clipboardSection()
					case sectionBackup:
						w.backupSection()
					}
				})
			})
		}).Style(s.Grow(1), s.Basis(0), s.Width(s.Fill), s.MinHeight(0))
	})
}

func (w *Window) notificationControl() {
	if w.notifications == nil {
		return
	}
	tk := theme.TokensOf()
	trigger := ui.ButtonBase().Style(
		s.Width(30), s.Height(tcControlHeight), s.Radius(7),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.TextColor(tk.TextSecondary), s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
	).Children(func() {
		ui.Icon(lucide.Bell()).Style(s.FontSize(14))
		ui.Show(func() bool {
			w.notificationRev.Get()
			return w.notifications.Count() > 0
		}, func() {
			ui.Box().Style(
				s.MinWidth(15), s.Height(15), s.Padding(0, 4), s.Radius(8),
				s.Background(tk.Primary), s.Align(s.Center), s.Justify(s.Center),
				s.Position(s.Absolute), s.Top(-3), s.Right(-4),
			).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d", w.notifications.Count()) }).Style(
					s.FontSize(9), s.FontWeight(600), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true),
				)
			})
		})
	})
	overlay.Popover(trigger, w.notificationOpen, overlay.PopoverProps{
		Placement: overlay.Bottom,
		Style:     s.Of(s.Width(344), s.Padding(12), s.Radius(16)),
	}, func() { w.notificationPanel() })
}

func (w *Window) notificationPanel() {
	tk := theme.TokensOf()
	ui.Column().Style(s.Width(s.Fill), s.MaxHeight(520), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(w.tr(i18n.Notifications)).Style(s.Grow(1), s.FontSize(14), s.FontWeight(600), s.TextColor(tk.Text))
			ui.Show(func() bool {
				w.notificationRev.Get()
				return w.notifications.Count() > 0
			}, func() {
				ui.ButtonBase().Style(
					s.Height(26), s.Padding(0, 8), s.Radius(6), s.Cursor(s.CursorPointer),
					s.TextColor(tk.TextSecondary), s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
				).OnClick(w.notifications.Clear).Children(func() {
					ui.Text(w.tr(i18n.NotificationClearAll)).Style(s.FontSize(11.5), s.SingleLine(true))
				})
			})
		})
		layout.ScrollArea(layout.ScrollAreaProps{Fade: true}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.DynamicOn(w.notificationRev.Get, func(_ int) {
					items := w.notifications.List()
					if len(items) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Height(120), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(lucide.BellOff()).Style(s.FontSize(20), s.TextColor(tk.TextTertiary))
							ui.Text(w.tr(i18n.NotificationsEmpty)).Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
						})
						return
					}
					for _, item := range items {
						w.notificationCard(item)
					}
				})
			})
		}).Style(s.Width(s.Fill), s.Height(440), s.MinHeight(0))
	})
}

func (w *Window) notificationCard(item notification.Item) {
	tk := theme.TokensOf()
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(16),
		s.Background(tk.BgContainer), s.BorderWidth(1), s.BorderColor(tk.Split),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(item.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.SingleLine(true))
				ui.Text(item.CreatedAt.Format("15:04")).Style(s.FontSize(10.5), s.TextColor(tk.TextTertiary), s.SingleLine(true))
			})
			action.ActionIcon(lucide.X(), action.ActionIconProps{Size: theme.Small, Title: w.tr(i18n.NotificationClose)}).OnClick(func() {
				w.notifications.Remove(item.ID)
			})
		})
		ui.Text(item.Message).Style(s.Width(s.Fill), s.FontSize(12), s.LineHeight(1.45), s.TextColor(tk.TextSecondary))
		if len(item.Actions) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(6)).Children(func() {
				for _, act := range item.Actions {
					act := act
					ui.ButtonBase().Style(
						s.Height(28), s.Padding(0, 10), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Background(tk.Primary), s.TextColor(s.RGB(255, 255, 255)),
						s.Hover(s.Background(tk.PrimaryHover)),
					).OnClick(func() {
						w.notifications.Remove(item.ID)
						if act.Run != nil {
							act.Run()
						}
					}).Children(func() {
						ui.Text(act.Label).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true))
					})
				}
			})
		}
	})
}

func (w *Window) groupHeader(key i18n.Key) {
	tk := theme.TokensOf()
	ui.Text(func() string { return w.tr(key) }).Style(
		s.FontSize(12.5), s.FontWeight(600), s.TextColor(tk.TextSecondary),
		s.Padding(0, 0, spacing.Related, 0),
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
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, tcCardPadX)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
	})
}

func (w *Window) cardFooter(key i18n.Key) {
	tk := theme.TokensOf()
	ui.Text(func() string { return w.tr(key) }).Style(
		s.FontSize(11.5), s.LineHeight(1.45), s.TextColor(tk.TextTertiary),
		s.Padding(8, 0, 0, 0),
	)
}

func (w *Window) settingRow(titleKey, descKey i18n.Key, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(16), s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(spacing.Inline)).Children(func() {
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

// Keep labels and inputs aligned across the speech, provider, and upload cards.
func serviceRow(label string, control func()) {
	serviceRowWithHint(label, "", control)
}

func serviceRowWithHint(label, hint string, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(16), s.Align(s.Start), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Width(tcFormLabelWidth), s.NoShrink(true), s.Height(tcControlHeight), s.Justify(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(460), s.Gap(spacing.Inline)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(tcControlHeight), s.Justify(s.Center), s.Align(s.Stretch)).Children(control)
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
			s.Width(s.Fill), s.Height(tcControlHeight), s.Padding(0, 8, 0, 12), s.Radius(tk.BorderRadiusSM),
			s.Background(tk.BgContainer), s.BorderWidth(1), s.BorderColor(tk.Border),
			s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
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
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Dynamic(func() {
						tk := theme.TokensOf()
						cur := sig.Get()
						opts := options()
						if len(opts) == 0 && placeholder != nil {
							ui.Text(placeholder()).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(8, 12))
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
								s.Width(s.Fill), s.Height(tcControlHeight), s.Padding(0, 12), s.Radius(6),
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

func (w *Window) segmentedSelect(sig *ui.Signal[string], options []selectOption, width s.Length) {
	values := make([]string, len(options))
	labels := make([]string, len(options))
	for i, opt := range options {
		values[i] = opt.value
		labels[i] = w.tr(opt.labelKey)
	}
	w.segmentedTextSelect(sig, values, labels, width)
}

func (w *Window) segmentedTextSelect(sig *ui.Signal[string], values, labels []string, width s.Length) {
	selected := ui.NewSignal(0)
	for i, value := range values {
		if value == sig.Peek() {
			selected.Set(i)
		}
	}
	ui.Watch(selected.Get, func(index, _ int) {
		if index >= 0 && index < len(values) && sig.Peek() != values[index] {
			sig.Set(values[index])
		}
	})
	ui.Watch(sig.Get, func(value, _ string) {
		for i, option := range values {
			if option == value && selected.Peek() != i {
				selected.Set(i)
				return
			}
		}
	})
	action.Segmented(selected, labels, action.SegmentedProps{
		Size:  theme.Small,
		Block: width == s.Fill,
	}).Style(s.Width(width), s.NoShrink(true))
}

func searchableOptionLabel(options []field.SelectOption, value string) string {
	for _, opt := range options {
		if opt.Value == value {
			if opt.Label != "" {
				return opt.Label
			}
			return opt.Value
		}
	}
	return value
}

// searchableSelect keeps the configured value separate from the text used to
// filter options. This lets model references show a friendly provider/model
// label without changing the value saved to the config.
func (w *Window) searchableSelect(sig *ui.Signal[string], options func() []field.SelectOption, placeholder func() string, emptyText func() string, width s.Length) {
	opts := options()
	query := ui.NewSignal(searchableOptionLabel(opts, sig.Peek()))
	cb := ui.ComboboxBase(query)
	ui.Watch(sig.Get, func(value, _ string) {
		display := searchableOptionLabel(options(), value)
		if query.Peek() != display {
			query.Set(display)
		}
	})
	tk := theme.TokensOf()
	label := ""
	if placeholder != nil {
		label = placeholder()
	}
	cb.Input.Placeholder(label).Label(func() string { return query.Get() }).FocusRing(false).Style(
		s.Width(width), s.Height(tcControlHeight), s.Padding(0, 32, 0, 8), s.Radius(tk.BorderRadiusSM),
		s.BorderWidth(1), s.BorderColor(tk.Border), s.Background(tk.BgContainer), s.FontSize(12.5),
		s.TextColor(tk.Text), s.PlaceholderColor(tk.TextPlaceholder), s.Focused(s.BorderColor(tk.Primary)),
	)
	ui.Icon(lucide.ChevronDown()).Style(s.Position(s.Absolute), s.Right(8), s.Top(6), s.FontSize(14), s.TextColor(tk.TextSecondary)).
		HitTest(func(float32, float32, ui.Rect) bool { return false })
	cb.Popup(func(panel ui.Element) {
		panel = layout.Configure(panel.Style(s.Padding(4), s.Radius(tk.BorderRadius), s.Overflow(s.Scroll), s.MaxHeight(260), s.Background(tk.BgElevated)), tk)
		tk.Elevate(panel, theme.BoxShadowSecondary)
		matches := func() []field.SelectOption {
			q := strings.ToLower(strings.TrimSpace(cb.Filter()))
			var shown []field.SelectOption
			for _, opt := range options() {
				text := strings.ToLower(opt.Label + " " + opt.Value)
				if q == "" || strings.Contains(text, q) {
					shown = append(shown, opt)
				}
			}
			return shown
		}
		panel.Children(func() {
			ui.For(matches, func(opt field.SelectOption) string { return opt.Value }, func(opt field.SelectOption) {
				display := opt.Label
				if display == "" {
					display = opt.Value
				}
				item := cb.Item(display).Label(display).Style(
					s.Padding(8), s.Radius(tk.BorderRadiusSM), s.Cursor(s.CursorPointer), s.FontSize(12.5), s.TextColor(tk.Text),
					s.Checked(s.Background(tk.FillSecondary)), s.Hover(s.Background(tk.FillTertiary)),
				)
				item.OnClick(func() {
					sig.Set(opt.Value)
					query.Set(display)
				})
			})
			if emptyText != nil {
				ui.Show(func() bool { return len(matches()) == 0 }, func() {
					cb.Empty(func() {
						ui.Text(emptyText()).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Padding(8, 12))
					})
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4, MatchWidth: true})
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
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsLanguage, "", func() {
				w.segmentedSelect(w.langMode, []selectOption{
					{app.LanguageAuto, i18n.SettingsLanguageAuto},
					{app.LanguageZhCN, i18n.SettingsLanguageZhCN},
					{app.LanguageEN, i18n.SettingsLanguageEnglish},
				}, 0)
			})
			w.cardDivider()
			w.settingRow(i18n.SettingsAppearance, "", func() {
				w.segmentedSelect(w.appearance, []selectOption{
					{app.AppearanceSystem, i18n.SettingsAppearanceSystem},
					{app.AppearanceLight, i18n.SettingsAppearanceLight},
					{app.AppearanceDark, i18n.SettingsAppearanceDark},
				}, 0)
			})
			w.cardDivider()
			w.loginItemRow()
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsGeneralPin)
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsPinOpacity, i18n.SettingsPinOpacityDesc, func() {
				ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					choice.Slider(w.pinOpacity, choice.SliderProps{Min: 0.1, Max: 1, Step: 0.05}).Style(s.Grow(1))
					pct := ui.NewMemo(func() float64 { return w.pinOpacity.Get() * 100 })
					ui.Textf("%.0f%%", pct).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary), s.Width(34), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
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
	// Unified Providers & Models list (starts empty until the user adds providers).
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			w.ghostAction(lucide.Plus(), i18n.SettingsProviderAdd, true, 0, func() {
				w.providerDrafts = append(w.providerDrafts, w.newProviderDraft())
				w.providersErr.Set("")
				w.win.Update(func() { w.providersRev.Set(w.providersRev.Peek() + 1) })
			})
		})

		ui.DynamicOn(w.providersRev.Get, func(_ int) {
			if len(w.providerDrafts) == 0 {
				w.settingsCard(func() {
					tk := theme.TokensOf()
					ui.Column().Style(s.Width(s.Fill), s.Padding(32, 24), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(lucide.Sparkles()).Style(s.FontSize(22), s.TextColor(tk.TextTertiary))
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmptyTitle) }).Style(
							s.FontSize(14), s.FontWeight(600), s.TextColor(tk.Text), s.Margin(4, 0, 0, 0),
						)
						ui.Text(func() string { return w.tr(i18n.SettingsProvidersEmpty) }).Style(
							s.FontSize(12), s.TextColor(tk.TextSecondary),
						)
						ui.Box().Style(s.Margin(8, 0, 0, 0)).Children(func() {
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
			ui.Text(w.providersErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary))
		})
	})
}

func (w *Window) providerCard(draft *providerDraft) {
	w.settingsCard(func() {
		clampRunes(draft.name, maxProviderNameLen)
		clampRunes(draft.baseURL, maxBaseURLLen)
		clearKeyOnEndpointChange(draft.baseURL, draft.apiKey)
		clampRunes(draft.newModelID, maxModelIDLen)

		// Row 1: Provider Name + API Type dropdown + quiet delete icon.
		ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Box().Style(s.Grow(1), s.MinWidth(140)).Children(func() {
				ui.Dynamic(func() {
					_ = w.tr(i18n.SettingsProviderName)
					field.Input(draft.name, field.InputProps{
						Placeholder: w.trNow(i18n.SettingsProviderNamePlaceholder),
						Size:        theme.Small,
					}).Style(s.Width(s.Fill))
				})
			})
			w.segmentedSelect(draft.providerType, []selectOption{
				{app.ProviderOpenAI, i18n.SettingsProviderOpenAI},
				{app.ProviderResponses, i18n.SettingsProviderResponses},
			}, 0)
			action.ActionIcon(lucide.Trash2(), action.ActionIconProps{
				Size:  theme.Small,
				Title: w.trNow(i18n.SettingsProviderDelete),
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

		// Row 2: Base URL (aligned tcFormLabelWidth label).
		ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsBaseURL) }).Style(
				s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.Width(tcFormLabelWidth), s.NoShrink(true), s.SingleLine(true),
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
		ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsEngineKey) }).Style(
				s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.Width(tcFormLabelWidth), s.NoShrink(true), s.SingleLine(true),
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

		// Row 4: Models — compact single-row dropdown selector + borderless Fetch action.
		ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.Text(func() string { return w.tr(i18n.SettingsProviderModels) }).Style(
					s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.Width(tcFormLabelWidth), s.NoShrink(true), s.SingleLine(true),
				)
				ui.Box().Style(s.Grow(1), s.MinWidth(160)).Children(func() {
					tk := theme.TokensOf()
					trigger := ui.ButtonBase().Style(
						s.Width(s.Fill), s.Height(tcControlHeight), s.Padding(0, 8, 0, 12), s.Radius(tk.BorderRadiusSM),
						s.Background(tk.BgContainer), s.BorderWidth(1), s.BorderColor(tk.Border),
						s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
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
						Style:     s.Of(s.Width(340), s.Padding(12)),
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
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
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
												s.Width(s.Fill), s.Padding(8), s.Radius(6),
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
													ui.Icon(lucide.Eye()).Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.NoShrink(true))
												}
												if m.Reasoning {
													ui.Icon(lucide.Sparkles()).Style(s.FontSize(11), s.TextColor(tk.TextTertiary), s.NoShrink(true))
												}
											})
										}
									})
								})
							}).Style(s.Width(s.Fill), s.MaxHeight(220))

							// Manual model ID add row at bottom of popover.
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.TokensOf().Split))
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(120)).Children(func() {
									field.Input(draft.newModelID, field.InputProps{
										Placeholder: w.trNow(i18n.SettingsProviderModelPlaceholder),
										Size:        theme.Small,
										OnSubmit:    func(string) { w.addManualModel(draft) },
									}).Style(s.Width(s.Fill))
								})
								w.ghostAction(lucide.Plus(), i18n.SettingsProviderModelAdd, true, 0, func() {
									w.addManualModel(draft)
								})
							})
						})
					})
				})

				tk := theme.TokensOf()
				b := ui.ButtonBase().Style(
					s.Height(tcControlHeight), s.Padding(0, 8), s.Radius(6), s.Gap(4),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(tk.TextSecondary),
					s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
					s.Pressed(s.Background(tk.FillSecondary)),
				)
				b.Disabled(draft.fetching).OnClick(func() { w.fetchProviderModels(draft) })
				b.Children(func() {
					ui.Show(func() bool { return draft.fetchLoader.Get() != loader.StateIdle }, func() {
						loader.View(draft.fetchLoader, loader.Props{
							Size:    15,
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
					}).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
				})
			})
			ui.Show(func() bool { return draft.fetchStatus.Get() != "" }, func() {
				ui.Text(draft.fetchStatus).Style(s.FontSize(11.5), s.TextColor(theme.TokensOf().TextSecondary), s.Padding(0, 0, 0, tcFormLabelWidth+16))
			})
		})
		w.cardDivider()
		w.providerTest(draft)
	})
}

var translationLanguages = []selectOption{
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
}

func (w *Window) translateSection() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			w.translationList()
			w.cardDivider()
			w.settingRow(i18n.SettingsTranslateTarget, "", func() {
				targets := append([]selectOption{{app.TranslateTargetAuto, i18n.SettingsTargetAuto}}, translationLanguages...)
				w.inlineSelect(w.translateTarget, targets, 240)
			})
		})
		w.cardFooter(i18n.SettingsTranslateHint)
	})
}

func (w *Window) ocrSection() {
	tk := theme.TokensOf()
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
				iconBadge(lucide.ScanText(), macOrange, 28, 15, 7)
				ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(spacing.Inline)).Children(func() {
					ui.Text(func() string { return w.tr(i18n.SettingsOCREngine) }).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
					ui.Text(func() string { return w.tr(i18n.SettingsOCREngineDesc) }).Style(s.FontSize(11.5), s.TextColor(tk.TextSecondary))
				})
				w.searchableSelect(
					w.ocrEngine,
					func() []field.SelectOption {
						return w.allModelSelectOptions(i18n.SettingsOCRSystem, true)
					},
					func() string { return w.tr(i18n.SettingsOCREngine) },
					func() string { return w.tr(i18n.SettingsNoModels) },
					s.Px(240),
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
	case app.ShortcutOCR:
		return lucide.ScanText(), macOrange
	case app.ShortcutRecordArea:
		return lucide.Video(), macPink
	case app.ShortcutShelf:
		return lucide.Images(), macSky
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
	case app.ShortcutLivePin, app.ShortcutLivePinWindow, app.ShortcutLivePinDisplay:
		return lucide.PictureInPicture2(), macBlue
	case app.ShortcutClipboardHistory:
		return lucide.Clipboard(), macPink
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
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Padding(0, 0, 8, 0), s.Gap(4)).Children(func() {
			if w.cb.RetryShortcuts != nil {
				w.ghostAction(lucide.RefreshCw(), i18n.PanelRetry, false, tcActionBtnWidth, func() {
					w.unavailableKeys.Set(w.cb.RetryShortcuts())
				})
			}
			w.ghostAction(lucide.RotateCcw(), i18n.SettingsShortcutsReset, false, tcActionBtnWidth, func() {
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
			ui.Text(func() string { return fmt.Sprintf(w.tr(i18n.UnavailableKeys), w.unavailableKeys.Get()) }).Style(
				s.TextColor(tk.TextSecondary), s.FontSize(12), s.Padding(0, 0, 8, 0),
			)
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
				ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconBadge(svg, badgeBg, tcRowIconTile, tcRowIconGlyph, 6)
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
			ui.Text(w.shortcutErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary), s.Padding(4, 0, 0, 0))
		})
	})
}

func shortcutLabelKey(fieldID app.ShortcutField) i18n.Key {
	switch fieldID {
	case app.ShortcutLongShot:
		return i18n.ToolScroll
	case app.ShortcutRecordArea:
		return i18n.RecordArea
	case app.ShortcutShelf:
		return i18n.Shelf
	case app.ShortcutManualTranslation:
		return i18n.ManualTranslation
	case app.ShortcutCapture:
		return i18n.SettingsShortcutCapture
	case app.ShortcutOCR:
		return i18n.SettingsShortcutOCR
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
	case app.ShortcutLivePin:
		return i18n.SettingsShortcutLivePin
	case app.ShortcutLivePinWindow:
		return i18n.SettingsShortcutLivePinWindow
	case app.ShortcutLivePinDisplay:
		return i18n.SettingsShortcutLivePinDisplay
	case app.ShortcutClipboardHistory:
		return i18n.SettingsShortcutClipboardHistory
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
				draft.fetchLoader.Set(loader.StateIdle)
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
				ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
					iconBadge(svg, badgeBg, tcRowIconTile, tcRowIconGlyph, 6)
					ui.Text(func() string { return w.builtinActionLabel(act) }).Style(
						s.Grow(1), s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text),
					)
					ui.Text(func() string {
						var caps []string
						if act.SupportsText {
							caps = append(caps, w.tr(i18n.SettingsModelText))
						}
						if act.SupportsImage {
							caps = append(caps, w.tr(i18n.SettingsModelVision))
						}
						return strings.Join(caps, " · ")
					}).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true), s.NoShrink(true))
				})
			}
		})
		w.cardFooter(i18n.SettingsActionsBuiltinHint)
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return w.tr(i18n.SettingsActionsCustom) }).Style(
				s.FontSize(12.5), s.FontWeight(600), s.TextColor(tk.TextSecondary), s.Grow(1),
			)
			w.ghostAction(lucide.Plus(), i18n.SettingsActionAdd, true, 0, func() {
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
					ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(lucide.WandSparkles()).Style(s.FontSize(18), s.TextColor(tk.TextTertiary))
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
					ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(12)).Children(func() {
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
							Size:  theme.Small,
							Title: w.trNow(i18n.SettingsActionDelete),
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
					ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(8)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(func() string { return w.tr(i18n.SettingsActionPrompt) }).Style(
								s.FontSize(12), s.FontWeight(500), s.TextColor(theme.TokensOf().TextSecondary), s.Grow(1),
							)
							charCounter(draft.prompt, maxActionPromptLen)
						})
						ui.Dynamic(func() {
							_ = w.tr(i18n.SettingsActionPrompt)
							layout.Configure(field.TextArea(draft.prompt, field.TextAreaProps{
								Placeholder: w.trNow(i18n.SettingsActionPromptPlaceholder),
								MinRows:     4,
								MaxRows:     8,
							}), nil)
						})
					})
					w.cardDivider()
					ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
						choice.Checkbox(draft.supportsText, w.tr(i18n.SettingsActionSupportsText), choice.CheckboxProps{})
						choice.Checkbox(draft.supportsImage, w.tr(i18n.SettingsActionSupportsImage), choice.CheckboxProps{})
						ui.Box().Style(s.Grow(1))
						w.shortcutRecorder(draft.shortcut, true, func() []string {
							return w.shortcutConflicts("", draft)
						}, w.actionsErr, i18n.SettingsActionErrorShortcutConflict)
					})
				})
			}
		})

		ui.Show(func() bool { return w.actionsErr.Get() != "" }, func() {
			ui.Text(w.actionsErr).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary))
		})
	})
}

func (w *Window) permissionsSection() {
	permRow := func(titleKey, descKey i18n.Key, svg *ui.SVG, badgeBg s.Color, ok *ui.Signal[bool], screenRecording bool) {
		ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12), s.Align(s.Center)).Children(func() {
			iconBadge(svg, badgeBg, 30, 16, 7)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string { return w.tr(titleKey) }).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(theme.TokensOf().Text))
				ui.Text(func() string { return w.tr(descKey) }).Style(s.FontSize(11.5), s.TextColor(theme.TokensOf().TextSecondary))
			})
			ui.Dynamic(func() {
				tk := theme.TokensOf()
				known := w.permKnown.Get()
				granted := ok.Get()
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					if !known {
						ui.Text("…").Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
					} else if granted {
						ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Icon(lucide.Check()).Style(s.FontSize(13), s.TextColor(tk.Primary))
							ui.Text(func() string { return w.tr(i18n.SettingsPermissionGranted) }).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
						})
					} else {
						ui.Text(func() string { return w.tr(i18n.SettingsPermissionNotGranted) }).Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
					}
					btnKey := i18n.SettingsPermissionGrant
					accent := true
					if granted {
						btnKey = i18n.SettingsPermissionOpen
						accent = false
					}
					w.ghostAction(nil, btnKey, accent, 108, func() { w.openPermission(screenRecording) })
				})
			})
		})
	}

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			permRow(
				i18n.SettingsPermissionScreenRecording,
				i18n.SettingsPermissionScreenDesc,
				lucide.Monitor(),
				macBlue,
				w.screenOK,
				true,
			)
			w.cardDivider()
			permRow(
				i18n.SettingsPermissionAccessibility,
				i18n.SettingsPermissionAccessibilityDesc,
				lucide.Accessibility(),
				macIndigo,
				w.accessOK,
				false,
			)
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return w.permError.Get() }, func() {
				tk := theme.TokensOf()
				ui.Icon(lucide.Info()).Style(s.FontSize(13), s.TextColor(tk.TextTertiary))
				ui.Text(func() string { return w.tr(i18n.SettingsPermissionFailed) }).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
			})
		})
		tk := theme.TokensOf()
		b := ui.ButtonBase().Style(
			s.Height(tcControlHeight), s.Padding(0, 8), s.Radius(6), s.Gap(4),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.TextColor(tk.TextSecondary),
			s.Hover(s.Background(tk.FillTertiary), s.TextColor(tk.Text)),
			s.Pressed(s.Background(tk.FillSecondary)),
		)
		b.Disabled(w.permRefreshing).OnClick(func() { w.refreshPermissions() })
		b.Children(func() {
			ui.Show(func() bool { return w.permLoader.Get() != loader.StateIdle }, func() {
				loader.View(w.permLoader, loader.Props{
					Size:    15,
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
			}).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
		})
	})
}

func (w *Window) currentVersion() string {
	var version string
	if w.cb.AppVersion != nil {
		version = strings.TrimSpace(w.cb.AppVersion())
	} else {
		version = strings.TrimSpace(mygo.App.Version())
	}
	if version == "" {
		return "dev"
	}
	return version
}

func (w *Window) runUI(fn func()) {
	if w.win != nil {
		w.win.Update(fn)
		return
	}
	fn()
}

func (w *Window) checkForUpdates() {
	w.opMu.Lock()
	w.updateGen++
	gen := w.updateGen
	w.opMu.Unlock()

	cur := w.currentVersion()
	w.runUI(func() {
		w.updateInfo.Set(UpdateInfo{State: UpdateChecking, CurrentVersion: cur})
	})

	checker := w.cb.CheckUpdate
	if checker == nil {
		checker = CheckGitHubUpdate
	}
	ctx, cancel := context.WithTimeout(w.ctx, 12*time.Second)
	w.trackCancel(cancel)
	run := func() {
		defer cancel()
		info, err := checker(ctx, cur)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			info = UpdateInfo{State: UpdateError, CurrentVersion: cur}
		}
		w.opMu.Lock()
		stale := gen != w.updateGen
		w.opMu.Unlock()
		if stale {
			return
		}
		w.runUI(func() {
			w.updateInfo.Set(info)
		})
	}
	if w.win == nil {
		run()
		return
	}
	go run()
}

func (w *Window) aboutSection() {
	tk := theme.TokensOf()
	accent := s.Hex("#007AFF")
	accentHover := s.Hex("#0066D6")
	okColor := s.Hex("#16A34A")
	errColor := s.Hex("#D92D36")
	if tk.Dark {
		accent = s.Hex("#0A84FF")
		accentHover = s.Hex("#2E96FF")
		okColor = s.Hex("#30D158")
		errColor = s.Hex("#FF6961")
	}

	w.settingsCard(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(32, 24), s.Gap(8), s.Align(s.Center)).Children(func() {
			if logo, err := ui.DecodeBitmapScaled(brand.LogoPNG, 128); err == nil {
				ui.Image(logo).Style(s.Width(64), s.Height(64))
			}
			ui.Text("Kairo").Style(s.FontSize(22), s.FontWeight(700), s.TextColor(tk.Text), s.Margin(8, 0, 0, 0))
			version := w.currentVersion()
			ui.Text(func() string { return fmt.Sprintf(w.tr(i18n.SettingsAboutVersion), version) }).Style(s.FontSize(12), s.TextColor(tk.TextTertiary))
			ui.Text(func() string { return w.tr(i18n.SettingsAboutTagline) }).Style(
				s.FontSize(13), s.TextColor(tk.TextSecondary), s.Margin(4, 0, 0, 0),
			)
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsAboutUpdate)
		w.settingsCard(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12),
				s.Align(s.Center),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(func() string { return w.tr(i18n.SettingsAboutUpdate) }).Style(
						s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true),
					)
					ui.DynamicOn(w.updateInfo.Get, func(info UpdateInfo) {
						msg := w.tr(i18n.SettingsAboutUpdateDesc)
						col := tk.TextSecondary
						switch info.State {
						case UpdateChecking:
							msg = w.tr(i18n.SettingsAboutChecking)
						case UpdateUpToDate:
							msg = fmt.Sprintf(w.tr(i18n.SettingsAboutUpToDate), info.CurrentVersion)
							col = okColor
						case UpdateAvailable:
							msg = fmt.Sprintf(w.tr(i18n.SettingsAboutUpdateAvailable), info.LatestVersion)
							col = accent
						case UpdateDevBuild:
							msg = fmt.Sprintf(w.tr(i18n.SettingsAboutUpdateDev), info.LatestVersion)
							col = accent
						case UpdateError:
							msg = w.tr(i18n.SettingsAboutUpdateFailed)
							col = errColor
						}
						ui.Text(msg).Style(s.FontSize(11.5), s.TextColor(col))
					})
				})

				ui.DynamicOn(w.updateInfo.Get, func(info UpdateInfo) {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
						if (info.State == UpdateAvailable || info.State == UpdateDevBuild) && info.ReleaseURL != "" {
							dlURL := info.ReleaseURL
							ui.ButtonBase().Label(w.trNow(i18n.SettingsAboutDownload)).Style(
								s.Height(tcControlHeight), s.Padding(0, 12), s.Radius(7),
								s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
								s.Background(accent), s.TextColor(s.RGB(255, 255, 255)),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(accentHover)),
								s.Pressed(s.Scale(0.97)),
							).OnClick(func() {
								if w.cb.OpenURL != nil {
									go func() { _ = w.cb.OpenURL(dlURL) }()
								}
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Text(func() string { return w.tr(i18n.SettingsAboutDownload) }).Style(
										s.FontSize(12), s.FontWeight(600), s.SingleLine(true),
									)
									ui.Icon(lucide.ArrowUpRight()).Style(s.FontSize(12.5), s.NoShrink(true))
								})
							})
						}
						btn := w.ghostAction(lucide.RefreshCw(), i18n.SettingsAboutCheckUpdate, info.State != UpdateAvailable && info.State != UpdateDevBuild, 0, w.checkForUpdates)
						btn.Disabled(func() bool { return w.updateInfo.Get().State == UpdateChecking })
					})
				})
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.groupHeader(i18n.SettingsAboutLinks)
		w.settingsCard(func() {
			linkRow := func(svg *ui.SVG, labelKey i18n.Key, detail string, url string) {
				cur := s.CursorDefault
				if url != "" {
					cur = s.CursorPointer
				}
				row := ui.ButtonBase().Style(
					s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(12),
					s.Align(s.Center), s.Justify(s.Start),
					s.Cursor(cur),
				).OnClick(func() {
					if url != "" && w.cb.OpenURL != nil {
						go func() { _ = w.cb.OpenURL(url) }()
					}
				})
				if url != "" {
					row.Style(s.Hover(s.Background(tk.FillTertiary)))
				}
				row.Children(func() {
					ui.Icon(svg).Style(s.FontSize(15), s.TextColor(tk.TextSecondary), s.NoShrink(true))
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
}

func (w *Window) refreshPermissions() {
	w.refreshPermissionsWithRetry(0)
}

func (w *Window) refreshPermissionsWithRetry(attempt int) {
	if w.cb.RefreshPermissions == nil {
		return
	}
	w.opMu.Lock()
	w.permRetryGen++
	gen := w.permRetryGen
	w.opMu.Unlock()

	if attempt == 0 {
		w.win.Update(func() {
			w.permRefreshing.Set(true)
			w.permLoader.Set(loader.StateWorking)
		})
	}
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
		if elapsed := time.Since(started); elapsed < 260*time.Millisecond {
			time.Sleep(260*time.Millisecond - elapsed)
		}
		w.win.Update(func() {
			w.permRefreshing.Set(false)
			if err != nil {
				w.permLoader.Set(loader.StateIdle)
				w.permError.Set(true)
				w.permKnown.Set(false)
				if attempt < 2 {
					go func() {
						timer := time.NewTimer(time.Duration(attempt+2) * time.Second)
						defer timer.Stop()
						select {
						case <-w.ctx.Done():
							return
						case <-timer.C:
						}
						w.opMu.Lock()
						match := w.permRetryGen == gen
						w.opMu.Unlock()
						if match {
							w.refreshPermissionsWithRetry(attempt + 1)
						}
					}()
				}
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

func (w *Window) save(silent bool) {
	templates, valid := w.readTemplates()
	if !valid {
		if !silent {
			w.setStatus(w.trNow(i18n.SettingsTemplateInvalid), true)
		}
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
			if !silent {
				w.setStatus(w.trNow(key), true)
			}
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
		if silent {
			return
		}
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
			w.setStatus(w.trNow(key), true)
		})
		return
	}

	providers := make([]app.AIProvider, 0, len(w.providerDrafts))
	for _, draft := range w.providerDrafts {
		name := strings.TrimSpace(draft.name.Peek())
		if name == "" {
			if silent {
				return
			}
			w.win.Update(func() {
				w.providersErr.Set(w.trNow(i18n.SettingsProviderErrorName))
				w.setStatus(w.trNow(i18n.SettingsProviderErrorName), true)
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
		ClipboardHistory:   w.clipboardConfig(),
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
		LivePin: w.livePinConfig(),
		Upload:  w.upload.config(),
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
	if w.cb.SaveConfig == nil {
		return
	}
	if !w.validateSpeech() || !w.validateUpload() {
		if silent {
			w.saveStatus.Set("")
			w.saveIsError.Set(false)
		}
		return
	}
	committed := false
	if w.cb.PrepareShortcuts != nil {
		finish, failed := w.cb.PrepareShortcuts(normalized, custom)
		if failed != "" {
			msg := fmt.Sprintf(w.trNow(i18n.UnavailableKeys), failed)
			w.shortcutErr.Set(msg)
			w.setStatus(msg, true)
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
				w.setStatus(w.trNow(i18n.SettingsLoginApproval), true)
			case errors.Is(err, bridge.ErrLoginItem):
				w.setStatus(w.trNow(i18n.SettingsLoginFailed), true)
			case errors.Is(err, app.ErrCredentials):
				w.setStatus(w.trNow(i18n.SettingsCredentialsLocked), true)
			default:
				w.setStatus(w.trNow(i18n.SettingsSaveFailed), true)
			}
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
				w.setStatus(w.trNow(i18n.SettingsActionErrorSave), true)
			})
			return
		}
		if !silent && w.cb.Actions != nil {
			w.resetActionDrafts(w.cb.Actions())
		}
	}
	committed = true
	if w.win == nil {
		return
	}
	w.win.Update(func() {
		if w.cb.RetryShortcuts != nil {
			w.unavailableKeys.Set(w.cb.RetryShortcuts())
		}
		w.shortcutErr.Set("")
		w.actionsErr.Set("")
		w.providersErr.Set("")
		w.setStatus(w.trNow(i18n.SettingsSaved), false)
		w.win.SetTitle(w.trNow(i18n.SettingsTitle))
	})
}

func (w *Window) clipboardConfig() app.ClipboardHistoryConfig {
	if w.clipEnabled == nil {
		return app.DefaultClipboardHistoryConfig()
	}
	return app.NormalizeConfig(app.Config{
		ClipboardHistory: app.ClipboardHistoryConfig{
			Enabled:    w.clipEnabled.Peek(),
			MaxEntries: int(w.clipMaxEntries.Peek()),
			MaxAgeDays: w.clipMaxAgeDays,
			IgnoreApps: append([]string(nil), w.clipIgnoreApps.Peek()...),
			KeepPinned: w.clipKeepPinned.Peek(),
		},
	}).ClipboardHistory
}

func (w *Window) clipboardSection() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(spacing.Section)).Children(func() {
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsClipboardEnabled, i18n.SettingsClipboardEnabledDesc, func() {
				choice.Switch(w.clipEnabled, choice.SwitchProps{Size: theme.Small})
			})
			w.cardDivider()
			w.settingRow(i18n.SettingsClipboardMaxEntries, i18n.SettingsClipboardMaxEntriesDesc, func() {
				ui.Row().Style(s.Width(260), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					choice.Slider(w.clipMaxEntries, choice.SliderProps{Min: 100, Max: 2000, Step: 50}).Style(s.Grow(1))
					ui.Text(func() string { return fmt.Sprintf("%d", int(w.clipMaxEntries.Get())) }).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary), s.Width(44), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			w.groupHeader(i18n.SettingsClipboardIgnoreApps)
			w.settingsCard(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(8)).Children(func() {
					ui.Text(func() string { return w.tr(i18n.SettingsClipboardIgnoreAppsDesc) }).Style(s.FontSize(11.5), s.TextColor(theme.TokensOf().TextSecondary))
					ui.DynamicOn(w.clipRev.Get, func(_ int) {
						for _, appID := range w.clipIgnoreApps.Peek() {
							appID := appID
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(appID).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(theme.TokensOf().Text), s.SingleLine(true))
								w.ghostAction(lucide.X(), i18n.ActionCancel, false, 0, func() {
									next := make([]string, 0)
									for _, a := range w.clipIgnoreApps.Peek() {
										if a != appID {
											next = append(next, a)
										}
									}
									w.clipIgnoreApps.Set(next)
									w.clipRev.Set(w.clipRev.Peek() + 1)
								})
							})
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						field.Input(w.clipNewIgnore, field.InputProps{
							Placeholder: w.trNow(i18n.SettingsClipboardIgnorePlaceholder),
							Size:        theme.Small,
						}).Style(s.Grow(1))
						w.ghostAction(lucide.Plus(), i18n.SettingsClipboardIgnoreAdd, true, 0, func() {
							v := strings.TrimSpace(w.clipNewIgnore.Peek())
							if v == "" {
								return
							}
							next := append(append([]string(nil), w.clipIgnoreApps.Peek()...), v)
							w.clipIgnoreApps.Set(next)
							w.clipNewIgnore.Set("")
							w.clipRev.Set(w.clipRev.Peek() + 1)
						})
					})
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			w.settingsCard(func() {
				w.settingRow(i18n.SettingsClipboardClear, i18n.SettingsClipboardClearDesc, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						choice.Checkbox(w.clipKeepPinned, w.trNow(i18n.SettingsClipboardKeepPinned), choice.CheckboxProps{})
						w.ghostAction(lucide.Trash2(), i18n.SettingsClipboardClear, false, 0, func() {
							if w.cb.ClearClipboardHistory != nil {
								w.cb.ClearClipboardHistory(w.clipKeepPinned.Peek())
							}
							w.setStatus(w.trNow(i18n.SettingsClipboardCleared), false)
						})
					})
				})
			})
		})
	})
}
