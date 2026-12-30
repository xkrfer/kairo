package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/xkrfer/kairo/internal/annotate"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/capture"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/intel/ocr"
	"github.com/xkrfer/kairo/internal/intel/translate"
	"github.com/xkrfer/kairo/internal/loader"
	"github.com/xkrfer/kairo/internal/notification"
	"github.com/xkrfer/kairo/internal/pin"
	"github.com/xkrfer/kairo/internal/selection"
)

const aiSystemPrompt = "You are Kairo, a local-first macOS assistant. Analyze the provided screen selection concisely. Do not invent content that is not visible."

type captureJob struct {
	frame  bridge.CaptureFrame
	bounds capture.LogicalRect
}

type selectionAction int

const (
	actionPin selectionAction = iota
	actionOCR
	actionQR
	actionTranslate
	actionSilentOCR
	actionAI
	actionCopy
	actionUpload
	actionSave
	actionShelf
)

// Coordinator orchestrates capture, annotation export, OCR, translation,
// pin windows, selection grabbing and local AI.
type Coordinator struct {
	cfgMu                sync.RWMutex
	cfg                  Config
	translationSource    string
	translationSession   *translate.Session
	translationSelection uint64

	speechCancel context.CancelFunc
	speechGen    uint64

	bundle       *i18n.Manager
	panel        *intel.ResultPanel
	pins         *pin.Manager
	history      *capture.History
	shelfWindow  *mygo.Window
	inputWindow  *mygo.Window
	cardWindow   *mygo.Window
	recentWindow *mygo.Window
	clipWindow   *mygo.Window
	clipState    *clipboardPanelState
	clipSvc      *clipboardService
	clipFrontPID int32
	cardGen      atomic.Uint64
	refreshShelf func()
	actions      *ai.ActionStore
	aiHTTP       *http.Client
	ctx          context.Context
	cancel       context.CancelFunc

	persistConfig           func(Config) error
	OpenTranslationSettings func()
	selectionGen            atomic.Uint64
	captureGen              atomic.Uint64
	selectionMu             sync.Mutex

	statusMu      sync.Mutex
	statusFn      func(string, bool)
	notifications *notification.Store

	overlayMu sync.Mutex
	overlays  map[*capture.Overlay]struct{}

	livePinMu                     sync.Mutex
	livePins                      *livePinState
	livePinCbMu                   sync.Mutex
	livePinCallbacksInstalled     bool
	livePinSubMu                  sync.Mutex
	livePinSubMode                capture.LivePinSubMode
	pendingLivePinSubMode         bool
}

// NewCoordinator constructs the coordinator. Call it on the main thread after MyGo is ready.
func NewCoordinator(cfg Config, bundles ...*i18n.Manager) *Coordinator {
	cfg = sanitizeConfig(cfg)
	bundle := (*i18n.Manager)(nil)
	if len(bundles) > 0 {
		bundle = bundles[0]
	}
	if bundle == nil {
		resolver := i18n.FuncResolver(func(ctx context.Context) (string, error) {
			return bridge.SystemLocale(ctx)
		})
		bundle = i18n.NewManager(cfg.Language, resolver)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Coordinator{
		cfg:      cfg,
		bundle:   bundle,
		aiHTTP:   ai.NewDefaultHTTPClient(),
		ctx:      ctx,
		cancel:   cancel,
		overlays: make(map[*capture.Overlay]struct{}),
	}
	c.panel = intel.NewResultPanel(bundle)
	store, _ := openActionsStore()
	c.actions = store
	c.history = capture.NewHistory(10)
	c.history.Configure(!cfg.Capture.DisableHistory, cfg.Capture.HistoryMiB<<20)
	c.initClipboardHistory(cfg)
	bridge.SetRecordingExportedCallback(c.recordRecordingHistory)
	go bridge.WarmupOCR()
	go cleanTemporaryCopies(temporaryPNGDir(), time.Now())
	if cfg.Output.AdaptiveClipboard {
		bridge.SetClipboardProjection(temporaryPNGDir())
	}
	c.panel.SetCallbacks(intel.ResultPanelCallbacks{
		OnDismiss: func() {
			c.cfgMu.Lock()
			c.translationSession = nil
			c.translationSource = ""
			c.translationSelection = 0
			c.cfgMu.Unlock()
		},
		OnContinueOCR: c.StartScreenshotOCR,
		OCREngines:    c.ocrEngines,
		OnRetryOCR:    func(img *image.NRGBA, engine string) { c.runOCR(img, ocrRequest{engine: engine, retry: true}) },
		OnPinImage:    func(img *image.NRGBA) { c.pinVisibleImage(img) },
		OnEditSource:  c.inputTranslation,
		OnTranslationSettings: func() {
			if open := c.OpenTranslationSettings; open != nil {
				open()
			}
		},
		OnCopy: func(text string) {
			if err := c.copyTextInternal(text); err != nil {
				c.reportStatusKey(i18n.TrayStatusActionFailed)
			}
		},
		OnAction: func(actionID string, source string) {
			c.RunActionByID(actionID, source)
		},
		OnChangeTarget: c.changeTranslationTarget,
		OnRefreshTranslation: func(req intel.TranslationRequest) {
			c.translateSession(req, 0, 0, true)
		},
		OnSpeak:     c.speakText,
		OnStopSpeak: c.StopSpeaking,
		OnOpenURL: func(raw string) {
			if err := bridge.OpenURL(c.ctx, raw); err != nil {
				c.reportStatusKey(i18n.TrayStatusActionFailed)
			}
		},
	})
	c.pins = pin.NewManager(bundle)
	c.pins.SetFollowSpaces(cfg.PinFollowSpaces)
	c.pins.SetActionsProvider(func() []ai.Action { return c.Actions() })
	c.panel.SetActions(c.Actions())
	return c
}

// Close cancels all requests and closes windows.
func (c *Coordinator) Close() {
	c.StopSpeaking()
	if c.Config().Output.AdaptiveClipboard {
		bridge.SetClipboardProjection("")
	}
	_ = bridge.RecordArea(0, image.Rectangle{}, 0, false, nil, "")
	c.dismissFeedback()
	if c.inputWindow != nil {
		c.inputWindow.Close()
	}
	if c.shelfWindow != nil {
		c.shelfWindow.Close()
	}
	if c.clipWindow != nil {
		c.clipWindow.Close()
	}
	if c.cancel != nil {
		c.cancel()
	}
	if c.panel != nil {
		c.panel.Close()
	}
	if c.aiHTTP != nil {
		c.aiHTTP.CloseIdleConnections()
	}
	if c.pins != nil {
		c.pins.SetOnChange(nil)
		c.pins.CloseAll()
	}
	_ = bridge.LivePinCloseAll()
	_ = bridge.SetLivePinCallbacks(nil, nil)
	bridge.SetRecordingExportedCallback(nil)
	c.closeOverlays()
}

// Config returns the active configuration.
func (c *Coordinator) Config() Config {
	c.cfgMu.RLock()
	defer c.cfgMu.RUnlock()
	return c.cfg
}

// ApplyConfig replaces the active configuration immediately.
func (c *Coordinator) ApplyConfig(cfg Config) {
	cfg = sanitizeConfig(cfg)
	c.cfgMu.Lock()
	projectionChanged := cfg.Output.AdaptiveClipboard != c.cfg.Output.AdaptiveClipboard
	cornerChanged := cfg.LivePin.ArrangeCorner != c.cfg.LivePin.ArrangeCorner
	c.cfg = cfg
	c.translationSession = nil
	c.cfgMu.Unlock()
	if cornerChanged {
		_ = bridge.LivePinSetArrangeCorner(cfg.LivePin.ArrangeCorner)
	}
	if projectionChanged {
		dir := ""
		if cfg.Output.AdaptiveClipboard {
			dir = temporaryPNGDir()
		}
		bridge.SetClipboardProjection(dir)
	}
	c.history.Configure(!cfg.Capture.DisableHistory, cfg.Capture.HistoryMiB<<20)
	c.applyClipboardConfig(cfg)
	if c.recentWindow != nil {
		c.recentWindow.Close()
	}
	if !cfg.Output.ShowCard && c.cardWindow != nil {
		c.dismissCard()
	}
	if c.refreshShelf != nil {
		c.refreshShelf()
	}
	if c.pins != nil {
		c.pins.SetFollowSpaces(cfg.PinFollowSpaces)
	}
}

// SetConfigPersister installs a best-effort config save hook used when a popup
// changes the translation target.
func (c *Coordinator) SetConfigPersister(fn func(Config) error) {
	c.cfgMu.Lock()
	c.persistConfig = fn
	c.cfgMu.Unlock()
}

// SetStatusReporter installs a lightweight status callback (for example Tray).
func (c *Coordinator) SetStatusReporter(fn func(msg string, ok bool)) {
	c.statusMu.Lock()
	c.statusFn = fn
	c.statusMu.Unlock()
}

// SetNotificationStore connects persistent in-session notifications to the
// application shell.
func (c *Coordinator) SetNotificationStore(store *notification.Store) {
	c.statusMu.Lock()
	c.notifications = store
	c.statusMu.Unlock()
}

// AIHTTP returns the shared streaming HTTP client.
func (c *Coordinator) AIHTTP() *http.Client { return c.aiHTTP }

// Old translation engines can share a model's key only at the same endpoint.
func (cfg Config) endpointKey(baseURL, ref string) string {
	endpoint := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	var found string
	count := 0
	for _, m := range cfg.Models {
		if !m.IsLLM() || endpoint == "" || m.BaseURL != endpoint {
			continue
		}
		if ref != "" && (m.ID == ref || "provider."+m.ID == ref) {
			return m.APIKey
		}
		found = m.APIKey
		count++
	}
	if count == 1 {
		return found
	}
	return ""
}

// DiscoverModels queries the configured OpenAI-compatible /v1/models endpoint.
func (c *Coordinator) DiscoverModels(ctx context.Context, baseURL string) ([]ai.Model, error) {
	return c.DiscoverModelsForProvider(ctx, baseURL, c.Config().endpointKey(baseURL, ""))
}

// DiscoverModelsForProvider queries /v1/models (or /models) using apiKey directly.
func (c *Coordinator) DiscoverModelsForProvider(ctx context.Context, baseURL, apiKey string) ([]ai.Model, error) {
	return ai.DiscoverModelsWithKey(ctx, baseURL, strings.TrimSpace(apiKey), c.aiHTTP)
}

// DiscoverModelsForProtocol queries /v1/models (or /models) for the given protocol.
func (c *Coordinator) DiscoverModelsForProtocol(ctx context.Context, baseURL, protocol, apiKey string) ([]ai.Model, error) {
	return ai.DiscoverModelsForProtocol(ctx, baseURL, protocol, strings.TrimSpace(apiKey), c.aiHTTP)
}

// TestProvider uses a snapshot of unsaved preferences, never an active key.
func (c *Coordinator) TestProvider(ctx context.Context, baseURL, provider, model, apiKey string) error {
	if model == "" {
		models, err := c.DiscoverModelsForProtocol(ctx, baseURL, provider, apiKey)
		if err != nil {
			return err
		}
		if len(models) == 0 {
			return errors.New("models: empty list")
		}
		return nil
	}
	return ai.NewClientWithKey(baseURL, provider, model, apiKey, c.aiHTTP).Check(ctx)
}

func (c *Coordinator) newAIClientForRef(cfg Config, ref string, preferVision bool) *ai.Client {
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
		return ai.NewClientWithKey(m.BaseURL, m.Protocol, m.Model, m.APIKey, c.aiHTTP)
	}
	model := cfg.Model
	if preferVision && strings.TrimSpace(cfg.VisionModel) != "" {
		model = cfg.VisionModel
	}
	return ai.NewClientWithKey(cfg.BaseURL, cfg.Provider, model, "", c.aiHTTP)
}

func (c *Coordinator) reportStatusKey(key i18n.Key) {
	c.statusMu.Lock()
	fn := c.statusFn
	store := c.notifications
	c.statusMu.Unlock()
	ok := key != i18n.TrayStatusActionFailed && key != i18n.TrayStatusNoText
	message := c.bundle.TNow(key)
	if !ok && store != nil {
		store.Add(c.bundle.TNow(i18n.NotificationTitle), message)
	}
	if fn != nil {
		fn(message, ok)
	}
}

func (c *Coordinator) addNotification(message string, actions ...notification.Action) {
	if message == "" {
		return
	}
	c.statusMu.Lock()
	store := c.notifications
	c.statusMu.Unlock()
	if store != nil {
		store.Add(c.bundle.TNow(i18n.NotificationTitle), message, actions...)
	}
}

// StartCapture captures every connected display and opens an overlay per display.
func (c *Coordinator) StartCapture() {
	c.startCapture(capture.ModeAnnotate)
}

// StartScreenshotTranslate starts capture and streams OCR + translation on release.
func (c *Coordinator) StartScreenshotTranslate() {
	c.startCapture(capture.ModeTranslate)
}

// StartScreenshotOCR starts capture and shows offline OCR results.
func (c *Coordinator) StartScreenshotOCR() {
	c.startCapture(capture.ModeOCR)
}

// StartSilentOCR starts capture and copies OCR text to the clipboard without a window.
func (c *Coordinator) StartSilentOCR() {
	c.startCapture(capture.ModeSilentOCR)
}

// StartScreenshotAI starts capture and streams a vision model analysis on release.
func (c *Coordinator) StartScreenshotAI() {
	c.startCapture(capture.ModeAI)
}

func (c *Coordinator) startCapture(mode capture.OverlayMode) {
	gen := c.captureGen.Add(1)
	c.selectionGen.Add(1)
	// Screen queries and window creation are main-thread APIs; only capture I/O runs off-main.
	mygo.RunOnMain(func() {
		c.closeOverlays()
		c.dismissFeedback()
		displays := mygo.Screen.Displays()
		captureFrame := bridge.CaptureDisplay
		if mode == capture.ModeOCR && c.panel.ContinuousOCREnabled() {
			// The pinned result panel may cover the next selection.
			captureFrame = bridge.CaptureDisplayWithoutKairo
		}
		go func() {
			if len(displays) == 0 {
				c.showStatusKey(i18n.TrayCapture, i18n.PanelNoDisplay)
				return
			}
			var jobs []captureJob
			for _, d := range displays {
				frame, err := captureFrame(c.ctx, uint32(d.ID))
				if err != nil {
					continue
				}
				jobs = append(jobs, captureJob{
					frame: frame,
					bounds: capture.LogicalRect{
						X:      float64(d.Bounds.X),
						Y:      float64(d.Bounds.Y),
						Width:  float64(d.Bounds.Width),
						Height: float64(d.Bounds.Height),
					},
				})
			}
			if len(jobs) == 0 {
				if c.ctx.Err() == nil {
					if perm, permErr := bridge.PermissionStatus(c.ctx); permErr == nil && !perm.ScreenRecording {
						c.showPermissionPrompt(true, 0)
					} else {
						c.showStatusKey(i18n.TrayCapture, i18n.PanelCaptureFailed)
					}
				}
				return
			}
			windows, _ := bridge.ListWindows(c.ctx)
			mygo.RunOnMain(func() {
				if c.ctx.Err() == nil && c.captureGen.Load() == gen {
					c.openOverlays(jobs, windows, mode)
				}
			})
		}()
	})
}

func (c *Coordinator) openOverlays(jobs []captureJob, windows []bridge.WindowInfo, mode capture.OverlayMode) {
	c.closeOverlays()
	c.history.ResetCursor()
	callbacks := capture.OverlayCallbacks{
		OnPinColor: func(swatch color.NRGBA) { c.closeOverlays(); c.pinCentered(colorCard(swatch)) },
		OnRecord: func(display uint32, area image.Rectangle, scale float64) {
			c.closeOverlays()
			path := recordingPath(c.Config().Output, time.Now())
			if err := bridge.RecordArea(display, area, scale, c.bundle.Locale() == i18n.LocaleZhCN, c.pinVisibleImage, path); err != nil {
				c.reportStatusKey(i18n.PanelCaptureFailed)
			}
		},
		OnScrollStart: func(active *capture.Overlay) {
			c.overlayMu.Lock()
			var others []*capture.Overlay
			for o := range c.overlays {
				if o != active {
					others = append(others, o)
					delete(c.overlays, o)
				}
			}
			c.overlayMu.Unlock()
			for _, o := range others {
				o.Close()
			}
		},
		OnPin: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionPin)
		},
		OnOCR: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionOCR)
		},
		OnQR: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionQR)
		},
		OnTranslate: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionTranslate)
		},
		OnSilentOCR: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionSilentOCR)
		},
		OnAI: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionAI)
		},
		OnCopy: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionCopy)
		},
		OnSave: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionSave)
		},
		OnLongCapture: func(sel capture.Selection) {
			c.closeOverlays()
			c.handleLongCapture(sel)
		},
		OnEdit: func(sel capture.Selection) {
			c.closeOverlays()
			c.editSelection(sel)
		},
		OnShelf: func(sel capture.Selection) { c.closeOverlays(); c.handleSelection(sel, actionShelf) },
		OnLivePin: func(sel capture.Selection, forceDisplay bool) {
			c.closeOverlays()
			if err := c.LivePinFromSelection(sel, forceDisplay); err != nil {
				log.Printf("kairo: live pin failed")
				_ = err
			}
		},
		OnLivePinWindow: func(win bridge.WindowInfo) {
			c.closeOverlays()
			if err := c.LivePinCreateWindow(win); err != nil {
				log.Printf("kairo: live pin window failed")
				_ = err
			}
		},
		OnLivePinDisplay: func(displayID uint32, bounds capture.LogicalRect) {
			c.closeOverlays()
			if err := c.LivePinCreateDisplay(displayID, bounds); err != nil {
				log.Printf("kairo: live pin display failed")
				_ = err
			}
		},
		OnCancel: func() {
			c.closeOverlays()
		},
	}
	cfg := c.Config()
	if cfg.Upload.Ready() {
		callbacks.OnUpload = func(sel capture.Selection) {
			c.closeOverlays()
			c.handleSelection(sel, actionUpload)
		}
	}
	for _, job := range jobs {
		job := job
		opts := capture.OverlayOptions{
			Watermark:      annotate.Watermark(cfg.Output.Watermark, time.Now()),
			Templates:      cfg.Capture.Templates,
			Mode:           mode,
			Bundle:         c.bundle,
			Windows:        windows,
			History:        c.history,
			BorderWidth:    float32(cfg.Capture.BorderWidth),
			MaskOpacity:    float32(cfg.Capture.MaskOpacity) / 100.0,
			ShowAnchors:    cfg.Capture.ShowAnchors,
			CrosshairLines: cfg.Capture.CrosshairLines,
			ShowHints:      cfg.Capture.ShowHints,
			HasDisplayOpts: true,
		}
		if mode == capture.ModeLivePin {
			c.livePinSubMu.Lock()
			opts.LivePinMode = c.livePinSubMode
			c.livePinSubMu.Unlock()
		}
		overlay, err := capture.ShowOverlay(job.frame, job.bounds, callbacks, opts)
		if err != nil {
			log.Printf("kairo: overlay failed: %v", err)
			continue
		}
		c.overlayMu.Lock()
		c.overlays[overlay] = struct{}{}
		c.overlayMu.Unlock()
	}
	c.overlayMu.Lock()
	active := len(c.overlays) > 0
	c.overlayMu.Unlock()
	if active {
		bridge.SetCaptureSession(c.closeOverlays)
	}
}

func (c *Coordinator) closeOverlays() {
	c.overlayMu.Lock()
	overlays := make([]*capture.Overlay, 0, len(c.overlays))
	for overlay := range c.overlays {
		overlays = append(overlays, overlay)
	}
	c.overlays = make(map[*capture.Overlay]struct{})
	c.overlayMu.Unlock()
	if len(overlays) > 0 {
		bridge.SetCaptureSession(nil)
	}
	for _, overlay := range overlays {
		overlay.Close()
	}
}

func (c *Coordinator) handleSelection(sel capture.Selection, action selectionAction) {
	var feedback func(string)
	if (action == actionCopy || action == actionSave || action == actionUpload) && c.Config().Output.ShowCard {
		feedback = c.feedback(sel)
	}
	var destination UploadConfig
	if action == actionUpload {
		destination = c.Config().Upload
	}
	go func() {
		// Preserve native text resolution; export effects are for image output only.
		switch action {
		case actionCopy, actionUpload, actionSave:
			if sel.Watermark == nil && !sel.SkipWatermark {
				sel.Watermark = annotate.Watermark(c.Config().Output.Watermark, time.Now())
			}
		default:
			sel.Watermark = nil
		}
		if action == actionOCR || action == actionQR || action == actionSilentOCR || action == actionTranslate {
			sel.Backdrop, sel.BackdropID, sel.ExportScale = capture.BackdropOptions{}, "", 100
		}
		img := sel.Render()
		if img == nil {
			c.reportStatusKey(i18n.TrayStatusActionFailed)
			return
		}
		if c.ctx.Err() != nil {
			return
		}
		switch action {
		case actionShelf:
			mygo.RunOnMain(func() { c.addShelf(img) })
		case actionPin:
			c.recordScreenshotHistory(img, "pin")
			mygo.RunOnMain(func() {
				if c.ctx.Err() == nil {
					c.createPin(sel, img)
				}
			})
		case actionOCR:
			mygo.RunOnMain(func() { c.recognizeImage(img, int64(sel.DisplayID)) })
		case actionQR:
			mygo.RunOnMain(func() { c.scanQR(img, int64(sel.DisplayID)) })
		case actionTranslate:
			c.translateImage(img, int64(sel.DisplayID))
		case actionSilentOCR:
			c.silentOCR(img, sel.DisplayID)
		case actionAI:
			c.analyzeImage(img, int64(sel.DisplayID))
		case actionCopy, actionUpload:
			copied := bridge.ClipboardWritePNG(c.ctx, img) == nil
			if !copied {
				c.reportStatusKey(i18n.TrayStatusActionFailed)
			} else {
				c.recordScreenshotHistory(img, "capture")
				c.reportStatusKey(i18n.TrayStatusImageCopied)
				if feedback != nil {
					feedback("")
				}
				c.maybeAutoSave(img)
			}
			if action == actionUpload && destination.Enabled {
				err := destination.Send(c.ctx, img)
				if c.ctx.Err() == nil {
					key := uploadMessage(copied, err)
					message := c.bundle.TNow(key)
					bridge.ShowToast(sel.DisplayID, message, key != i18n.ToastImageUploaded)
					if key != i18n.ToastImageUploaded {
						imageCopy := img
						displayID := sel.DisplayID
						c.addNotification(message, notification.Action{
							Label: c.bundle.TNow(i18n.NotificationRetry),
							Run: func() {
								go c.retryUpload(imageCopy, displayID, destination)
							},
						})
					}
				}
			}
		case actionSave:
			c.saveWithDialog(img, feedback)
		}
	}()
}

func (c *Coordinator) retryUpload(img *image.NRGBA, displayID uint32, destination UploadConfig) {
	if img == nil || c.ctx.Err() != nil {
		return
	}
	copied := bridge.ClipboardWritePNG(c.ctx, img) == nil
	if copied {
		c.reportStatusKey(i18n.TrayStatusImageCopied)
	}
	err := destination.Send(c.ctx, img)
	if c.ctx.Err() != nil {
		return
	}
	key := uploadMessage(copied, err)
	message := c.bundle.TNow(key)
	bridge.ShowToast(displayID, message, key != i18n.ToastImageUploaded)
	if key != i18n.ToastImageUploaded {
		c.addNotification(message, notification.Action{
			Label: c.bundle.TNow(i18n.NotificationRetry),
			Run:   func() { go c.retryUpload(img, displayID, destination) },
		})
	}
}

func uploadMessage(copied bool, err error) i18n.Key {
	switch {
	case err == nil && copied:
		return i18n.ToastImageUploaded
	case err == nil:
		return i18n.ToastUploadOnly
	case errors.Is(err, context.DeadlineExceeded):
		if copied {
			return i18n.ToastUploadTimeout
		}
		return i18n.ToastCopyUploadTimeout
	case copied:
		return i18n.ToastUploadFailed
	default:
		return i18n.ToastCopyUploadFailed
	}
}

func (c *Coordinator) maybeAutoSave(img *image.NRGBA) {
	cfg := c.Config()
	if !cfg.Output.AutoSaveEnabled || img == nil {
		return
	}
	dir := expandHomePath(cfg.Output.AutoSaveDir)
	if dir == "" {
		return
	}
	name := FormatSaveFilename(cfg.Output.FilenameTemplate, time.Now())
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".heic":
	default:
		name += ".png"
	}
	if _, err := saveUnique(dir, name, img, cfg.Output.ImageQuality); err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
	}
}

func (c *Coordinator) saveWithDialog(img *image.NRGBA, feedback func(string)) {
	cfg := c.Config()
	defaultName := FormatSaveFilename(cfg.Output.FilenameTemplate, time.Now())
	if cfg.Output.RememberLastFormat && cfg.Output.LastFormat != "" {
		ext := filepath.Ext(defaultName)
		defaultName = strings.TrimSuffix(defaultName, ext) + "." + cfg.Output.LastFormat
	}
	defaultDir := expandHomePath(cfg.Output.QuickSaveDir)
	path, err := bridge.SaveImagePanel(c.ctx, defaultName, defaultDir)
	if err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
		return
	}
	if strings.TrimSpace(path) == "" {
		// User canceled Save As dialog.
		return
	}
	if err := writeImageFile(path, img, cfg.Output.ImageQuality); err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
		return
	}
	c.recordScreenshotHistory(img, "save")
	if cfg.Output.ShowNotification {
		c.reportStatusKey(i18n.TrayStatusImageSaved)
	}
	if feedback != nil {
		feedback(path)
	}
	// Remember last directory & extension if enabled.
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	nextDir := filepath.Dir(path)
	c.cfgMu.Lock()
	changed := false
	if nextDir != "" && nextDir != c.cfg.Output.QuickSaveDir {
		c.cfg.Output.QuickSaveDir = nextDir
		changed = true
	}
	if c.cfg.Output.RememberLastFormat {
		if ext == "jpeg" {
			ext = "jpg"
		}
		if (ext == "jpg" || ext == "png" || ext == "heic") && c.cfg.Output.LastFormat != ext {
			c.cfg.Output.LastFormat = ext
			changed = true
		}
	}
	updatedCfg := c.cfg
	persist := c.persistConfig
	c.cfgMu.Unlock()
	if changed && persist != nil {
		go func() { _ = persist(updatedCfg) }()
	}
}

func expandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func writeImageFile(path string, img *image.NRGBA, quality int) error {
	if img == nil || img.Rect.Empty() {
		return errors.New("empty image")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	ext := strings.ToLower(filepath.Ext(path))
	if quality <= 0 || quality > 100 {
		quality = 90
	}
	switch ext {
	case ".heic":
		data, err := bridge.EncodeHEIC(img, quality)
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)
	case ".jpg", ".jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return err
		}
	case ".png":
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
	default:
		return errors.New("unsupported image format")
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func (c *Coordinator) handleLongCapture(sel capture.Selection) {
	go func() {
		img := sel.Render()
		if img == nil {
			c.reportStatusKey(i18n.TrayStatusActionFailed)
			return
		}
		if c.ctx.Err() != nil {
			return
		}
		if err := bridge.ClipboardWritePNG(c.ctx, img); err != nil {
			c.reportStatusKey(i18n.TrayStatusActionFailed)
			return
		}
		c.recordScreenshotHistory(img, "longshot")
		if sel.Watermark != nil {
			sel.Watermark = nil
			img = sel.Render()
		}
		mygo.RunOnMain(func() { c.pinCentered(img) })
		c.reportStatusKey(i18n.ToolScrollDone)
	}()
}

func (c *Coordinator) pinVisibleImage(img *image.NRGBA) bool {
	if c.pins.Hidden() {
		c.pins.ShowAll()
	}
	return c.centeredPin(img) != nil
}

func (c *Coordinator) pinCallbacks() pin.Callbacks {
	return pin.Callbacks{
		OnDrag:  c.dragImage,
		OnEdit:  c.editImage,
		OnShelf: c.addShelf,
		OnCopy:  func(img *image.NRGBA) { c.handleSelection(capture.Selection{Image: img}, actionCopy) },
		OnCopyText: func(text string) {
			if strings.TrimSpace(text) == "" {
				return
			}
			go func() {
				if err := c.copyTextInternal(text); err != nil {
					return
				}
				bridge.ShowToast(0, c.bundle.TNow(i18n.ToastOCRCopied), false)
			}()
		},
		OnTranslateText: func(text string) {
			if strings.TrimSpace(text) == "" {
				return
			}
			c.TranslateText(text, "")
		},
		OnOCR: func(img *image.NRGBA) {
			c.RecognizeSelection(img)
		},
		OnTranslate: func(img *image.NRGBA) {
			c.TranslateImage(img)
		},
		OnAI: func(img *image.NRGBA) {
			c.AnalyzeImage(img)
		},
		OnSave: func(img *image.NRGBA) { c.handleSelection(capture.Selection{Image: img}, actionSave) },
		OnAction: func(actionID string, img *image.NRGBA) {
			c.RunImageAction(actionID, img)
		},
		OnClosed: func(id int64) {
			if c.panel.Visible() {
				c.panel.Cancel()
			}
		},
	}
}

func (c *Coordinator) createPin(sel capture.Selection, img *image.NRGBA) *pin.Pin {
	scale := sel.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	x := int(math.Round(sel.DisplayBounds.X + float64(sel.Rect.X)/scale))
	y := int(math.Round(sel.DisplayBounds.Y + float64(sel.Rect.Y)/scale))
	cfg := c.Config()
	p, err := c.pins.Create(pin.Options{
		Image:       img,
		ScaleFactor: scale,
		X:           x,
		Y:           y,
		Opacity:     cfg.PinOpacity,
		Callbacks:   c.pinCallbacks(),
	})
	if err != nil {
		log.Printf("kairo: pin failed: %v", err)
	}
	return p
}

// PinFromClipboard creates a floating pin from clipboard image (preferred) or
// plain text rendered as a clean card bitmap. It never logs clipboard contents.
func (c *Coordinator) PinFromClipboard() {
	go func() {
		img, err := bridge.ClipboardReadImage(c.ctx)
		if err != nil {
			img = nil
		}
		if img == nil || img.Rect.Empty() {
			text, err := bridge.ClipboardReadText(c.ctx)
			if err != nil || strings.TrimSpace(text) == "" {
				c.reportStatusKey(i18n.TrayStatusClipboardEmpty)
				return
			}
			var card *image.NRGBA
			if swatch, ok := capture.ParseHexColor(text); ok && strings.HasPrefix(strings.TrimSpace(text), "#") {
				card = colorCard(swatch)
			} else {
				card = pin.RenderTextCard(text, 720)
			}
			if card == nil {
				c.reportStatusKey(i18n.TrayStatusClipboardEmpty)
				return
			}
			img = card
		}
		mygo.RunOnMain(func() {
			if c.ctx.Err() != nil {
				return
			}
			displays := mygo.Screen.Displays()
			scale := 1.0
			x, y := 100, 100
			if len(displays) > 0 {
				d := displays[0]
				if d.ScaleFactor > 0 {
					scale = d.ScaleFactor
				}
				centerX := float64(d.WorkArea.X) + float64(d.WorkArea.Width)/2
				centerY := float64(d.WorkArea.Y) + float64(d.WorkArea.Height)/2
				pinW := float64(img.Rect.Dx()) / scale
				pinH := float64(img.Rect.Dy()) / scale
				x = int(math.Round(centerX - pinW/2))
				y = int(math.Round(centerY - pinH/2))
			}
			cfg := c.Config()
			if _, err := c.pins.Create(pin.Options{
				Image:       img,
				ScaleFactor: scale,
				X:           x,
				Y:           y,
				Opacity:     cfg.PinOpacity,
				Callbacks:   c.pinCallbacks(),
			}); err != nil {
				c.reportStatusKey(i18n.TrayStatusActionFailed)
			}
		})
	}()
}

// RecognizeSelection uses the configured engine for an explicit OCR action.
func (c *Coordinator) RecognizeSelection(img *image.NRGBA) {
	c.recognizeImage(img, 0)
}

func (c *Coordinator) ocrEngines() []intel.OCREngine {
	cfg := c.Config()
	tr := c.bundle.TNow
	choices := []intel.OCREngine{{ID: EngineSystem, Label: tr(i18n.SettingsOCRSystem), Local: true}}
	for _, m := range cfg.Models {
		if !m.IsLLM() || (!m.Vision && m.ID != cfg.OCREngine) {
			continue
		}
		choices = append(choices, intel.OCREngine{ID: m.ID, Label: m.FullLabel(), Endpoint: m.BaseURL})
	}
	return choices
}

func (c *Coordinator) ocrPlan(override string) Config {
	c.cfgMu.RLock()
	cfg := c.cfg
	c.cfgMu.RUnlock()
	if override != "" {
		cfg.OCREngine = override
	}
	return cfg
}

func (c *Coordinator) recognizeImage(img *image.NRGBA, display int64) {
	c.runOCR(img, ocrRequest{display: display})
}

func (c *Coordinator) scanQR(img *image.NRGBA, display int64) {
	if img == nil || img.Rect.Empty() {
		return
	}
	c.selectionGen.Add(1)
	tr := c.bundle.TNow
	ctx, gen := c.panel.StartQR(c.ctx, tr(i18n.ActionQR), display)
	c.panel.SetPhase(gen, loader.StateWorking, tr(i18n.PanelRecognizing))
	go func() {
		defer c.panel.Finish(gen)
		res, err := bridge.RecognizeBarcodes(ctx, img)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.panel.SetPhase(gen, loader.StateError, tr(i18n.PanelOCRFailed))
			return
		}
		if len(res.Barcodes) == 0 {
			c.panel.SetNoText(gen)
			return
		}
		c.panel.SetBarcodes(gen, res.Barcodes)
		c.panel.SetPhase(gen, loader.StateDone, tr(i18n.PanelDone))
		c.recordOCRHistory(img, strings.Join(res.Barcodes, "\n"), res.Barcodes, EngineSystem, true)
	}()
}

type ocrRequest struct {
	display int64
	engine  string
	retry   bool
}

func (c *Coordinator) runOCR(img *image.NRGBA, request ocrRequest) {
	if img == nil || img.Rect.Empty() {
		return
	}
	c.selectionGen.Add(1)
	cfg := c.ocrPlan(request.engine)
	title := c.bundle.TNow(i18n.PanelTitleOCR)
	continuous := c.panel.ContinuousOCREnabled()
	var ctx context.Context
	var gen uint64
	if request.retry {
		ctx, gen = c.panel.RetryOCR(c.ctx, img)
		if ctx == nil {
			return
		}
	} else if continuous {
		ctx, gen = c.panel.ContinueOCR(c.ctx, title, img, cfg.OCREngine)
	} else {
		ctx, gen = c.panel.StartOCR(c.ctx, title, img, cfg.OCREngine, request.display)
	}
	go func() {
		defer c.panel.Finish(gen)
		finishText := func(text string) {
			if strings.TrimSpace(text) == "" {
				c.panel.SetNoText(gen)
				return
			}
			c.panel.SetOCRText(gen, cfg.OCREngine, text)
			c.panel.SetPhase(gen, loader.StateDone, c.bundle.TNow(i18n.PanelDone))
			c.recordOCRHistory(img, text, nil, cfg.OCREngine, false)
		}
		if cfg.OCREngine != "" && cfg.OCREngine != EngineSystem {
			c.panel.SetPhase(gen, loader.StateThinking, c.bundle.TNow(i18n.PanelThinking))
			firstDelta := true
			text, failure := c.modelOCR(ctx, cfg, img, func(delta string) {
				if firstDelta && delta != "" {
					firstDelta = false
					c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelRecognizing))
				}
				if !continuous && !request.retry {
					c.panel.Append(gen, delta)
				}
			})
			if ctx.Err() != nil {
				return
			}
			if failure != "" {
				c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(failure))
				return
			}
			finishText(text)
			return
		}
		c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelRecognizing))
		res, err := bridge.RecognizeImage(ctx, img)
		if err != nil {
			if ctx.Err() == nil {
				c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(i18n.PanelOCRFailed))
			}
			return
		}
		if len(res.Blocks) == 0 && len(res.Barcodes) == 0 {
			c.panel.SetNoText(gen)
			return
		}
		c.panel.SetVisionResult(gen, img, res, cfg.OCREngine)
		c.panel.SetPhase(gen, loader.StateDone, c.bundle.TNow(i18n.PanelDone))
		c.recordOCRHistory(img, formatOCRText(res), res.Barcodes, cfg.OCREngine, false)
	}()
}

// Serialize clipboard snapshots and restorations across all selection shortcuts.
func (c *Coordinator) grabSelection(done func(selection.Result, error)) {
	request := c.selectionGen.Add(1)
	go func() {
		c.selectionMu.Lock()
		if request != c.selectionGen.Load() {
			c.selectionMu.Unlock()
			return
		}
		grabber := selection.NewSystemGrabber()
		res, err := grabber.Grab(c.ctx)
		c.selectionMu.Unlock()
		mygo.RunOnMain(func() {
			if request != c.selectionGen.Load() || c.ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return
			}
			done(res, err)
		})
	}()
}

// TranslateSelection grabs the selected text via AX/clipboard and streams a translation.
func (c *Coordinator) TranslateSelection() {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).ID
	c.grabSelection(func(res selection.Result, err error) {
		switch {
		case errors.Is(err, selection.ErrPermissionDenied):
			c.showPermissionPrompt(false, display)
		case errors.Is(err, selection.ErrCopyTimeout):
			c.ManualTranslation()
		case errors.Is(err, context.DeadlineExceeded):
			c.selectionNotice(i18n.ErrorSelectionTimedOut, display)
		case err != nil:
			c.panel.ShowNotice(c.ctx, intel.NoticeOptions{Title: c.bundle.TNow(i18n.PanelTitleSelection), Message: c.bundle.TNow(i18n.ErrorSelectionFailed), DisplayID: display, IsWarning: true})
		case strings.TrimSpace(res.Text) == "":
			c.ManualTranslation()
		default:
			c.translateSession(intel.TranslationRequest{Text: res.Text}, display, res.SelectionID, false)
		}
	})
}

func (c *Coordinator) selectionNotice(message i18n.Key, display int64) {
	keys := strings.NewReplacer("Super+", "⌘", "Ctrl+", "⌃", "Alt+", "⌥", "Shift+", "⇧").Replace(c.Config().Shortcuts.GrabTranslate)
	c.panel.ShowNotice(c.ctx, intel.NoticeOptions{Title: c.bundle.TNow(i18n.TrayGrabTranslate), Message: c.bundle.TNow(message),
		Hint: fmt.Sprintf(c.bundle.TNow(i18n.PanelSelectionHint), keys), DisplayID: display,
		ActionLabel: c.bundle.TNow(i18n.PanelUseScreenshot), OnAction: c.StartScreenshotTranslate})
}

// GrabSelection is kept as an alias for selection grabbing entry points.
func (c *Coordinator) GrabSelection() {
	c.TranslateSelection()
}

// TranslateImage runs offline OCR on an image and streams the translation.
func (c *Coordinator) TranslateImage(img *image.NRGBA) {
	c.translateImage(img, 0)
}

func (c *Coordinator) translateImage(img *image.NRGBA, display int64) {
	request := c.selectionGen.Add(1)
	title := c.bundle.TNow(i18n.PanelTitleTranslate)
	ctx, gen := c.panel.StartTranslation(c.ctx, title, "", c.Config().TranslateTarget, display, intel.TranslationCard{})
	c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelRecognizing))
	go func() {
		defer c.panel.Finish(gen)
		res, err := bridge.RecognizeImage(ctx, img)
		if err != nil {
			if ctx.Err() == nil {
				c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(i18n.PanelOCRFailed))
			}
			return
		}
		text := formatOCRTextOnly(res)
		if strings.TrimSpace(text) == "" {
			c.panel.SetNoText(gen)
			return
		}
		// Serialize the handoff with blur so a dismissed OCR panel can't reopen.
		mygo.RunOnMain(func() {
			if ctx.Err() == nil && request == c.selectionGen.Load() {
				c.startTranslation(text, "", display)
			}
		})
	}()
}

// TranslateText streams a translation of text into the result panel.
func (c *Coordinator) TranslateText(text, target string) {
	c.startTranslation(text, target, 0)
}

func (c *Coordinator) startTranslation(text, target string, display int64) {
	c.translateSession(intel.TranslationRequest{Text: text, Target: target}, display, 0, false)
}

func (c *Coordinator) translateSession(req intel.TranslationRequest, display int64, selectionID uint64, refresh bool) {
	c.selectionGen.Add(1)
	original := req.Text
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		c.showStatusKey(i18n.PanelTitleTranslate, i18n.ErrorTranslateEmpty)
		return
	}
	c.cfgMu.Lock()
	if req.ModelRef != "" && strings.TrimSpace(c.translationSource) == req.Text {
		selectionID, original = c.translationSelection, c.translationSource
	} else {
		c.translationSession = nil
	}
	if c.translationSession == nil || c.translationSession.Source != req.SourceLang {
		c.translationSession = &translate.Session{Source: req.SourceLang}
	}
	c.translationSource, c.translationSelection = original, selectionID
	session, cfg := c.translationSession, c.cfg
	c.cfgMu.Unlock()
	if strings.TrimSpace(req.Target) == "" {
		req.Target = cfg.TranslateTarget
	}
	requested := translate.NormalizeTarget(req.Target)
	title := c.bundle.TNow(i18n.PanelTitleTranslate)
	provider, card := c.translationPlan(cfg, req)
	if provider == nil {
		message := i18n.PanelNoModels
		if req.ModelRef != "" {
			message = i18n.TranslateMissing
		}
		c.panel.ShowNotice(c.ctx, intel.NoticeOptions{Title: title, Message: c.bundle.TNow(message), ActionLabel: c.bundle.TNow(i18n.PanelOpenTranslation), OnAction: c.OpenTranslationSettings, DisplayID: display})
		return
	}
	// A full dictionary entry is not replacement text.
	dictionaryEntry := card.ID == SystemDictionary || (card.ModelID != "" && useEnglishDictionary(req))
	if selectionID != 0 && !dictionaryEntry {
		card.Replace = func(value string) bool { return bridge.ReplaceSelection(selectionID, original, value) }
	}
	ctx, gen := c.panel.StartTranslation(c.ctx, title, req.Text, string(requested), display, card)
	if refresh {
		session.Forget(req.Text, card.ID, requested)
	}
	engineLabel := card.Provider
	if card.Name != "" {
		engineLabel = card.Provider + " / " + card.Name
	}
	go c.runTranslation(ctx, gen, req.Text, req.SourceLang, requested, card.ID, engineLabel, session.Wrap(card.ID, provider))
}

func useEnglishDictionary(req intel.TranslationRequest) bool {
	return (req.SourceLang.IsAuto() || req.SourceLang == translate.LanguageEN) && translate.IsSingleEnglishWord(req.Text)
}

// List eligible models in preference order, but create only the selected provider.
// A stale explicit choice must not silently send text to a different service.
func (c *Coordinator) translationPlan(cfg Config, req intel.TranslationRequest) (translate.TranslateProvider, intel.TranslationCard) {
	var provider translate.TranslateProvider
	card := intel.TranslationCard{SourceLang: req.SourceLang}
	dictionary := useEnglishDictionary(req)
	// A corrected non-English word can use an enabled offline translator.
	// Never send a dictionary query to an online model without a user choice.
	if req.ModelRef == SystemDictionary && !dictionary {
		for _, row := range cfg.TranslationModels {
			if row.Enabled && row.ModelRef == AppleTranslation {
				req.ModelRef = AppleTranslation
				break
			}
		}
	}
	for _, row := range cfg.TranslationModels {
		if !row.Enabled || (row.ModelRef == SystemDictionary && !dictionary && req.ModelRef != SystemDictionary) {
			continue
		}
		option := intel.TranslationModel{ID: row.ModelRef}
		selected := provider == nil && (req.ModelRef == "" || req.ModelRef == row.ModelRef)
		switch row.ModelRef {
		case AppleTranslation, SystemDictionary:
			option.Provider, option.Name = "Apple", c.bundle.TNow(i18n.SettingsTranslateSystem)
			if row.ModelRef == SystemDictionary {
				option.Name = c.bundle.TNow(i18n.SystemDictionary)
			}
			if selected {
				provider = translate.AppleProvider{Dictionary: row.ModelRef == SystemDictionary, Source: req.SourceLang}
			}
		default:
			m, ok := cfg.translationModel(row.ModelRef)
			if !ok {
				continue
			}
			option.Provider, option.Name, option.ModelID = m.DisplayName(), m.Model, m.Model
			if option.Provider == option.Name {
				option.Provider = defaultEngineName(m.Protocol)
			}
			if selected {
				llm := translate.NewLLMProviderWithKey(m.BaseURL, m.Protocol, m.Model, m.APIKey, c.aiHTTP)
				llm.Source = req.SourceLang
				provider = llm
				if dictionary {
					provider = translate.DictionaryProvider{Client: llm.Client}
				}
			}
		}
		card.Options = append(card.Options, option)
		if selected {
			card.TranslationModel = option
			card.Status = c.bundle.TNow(i18n.PanelStreaming)
		}
	}
	return provider, card
}

func (cfg Config) translationModel(ref string) (ModelConfig, bool) {
	if m, ok := ResolveLLMModel(cfg, ref); ok {
		return m, true
	}
	for _, e := range cfg.TranslationEngines {
		if e.LegacyRef() == ref {
			return ModelConfig{
				ID:       e.LegacyRef(),
				Name:     e.Name,
				Kind:     ModelKindLLM,
				Protocol: e.Type,
				BaseURL:  e.BaseURL,
				APIKey:   cfg.endpointKey(e.BaseURL, e.KeyRef),
				Model:    e.Model,
			}, true
		}
	}
	return ModelConfig{}, false
}

func (c *Coordinator) runTranslation(ctx context.Context, gen uint64, text string, sourceLang, requested translate.Language, modelRef, engineLabel string, provider translate.TranslateProvider) {
	started := time.Now()
	result, err := provider.Translate(ctx, text, requested, func(delta string) error {
		c.panel.Append(gen, delta)
		return ctx.Err()
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil || strings.TrimSpace(result.Text) == "" {
		status := c.bundle.TNow(translationError(err))
		missingPack := errors.Is(err, bridge.ErrLanguagePack)
		c.panel.FinishTranslation(gen, status, true, missingPack)
		return
	}
	status := fmt.Sprintf("%.1fs", time.Since(started).Seconds())
	if modelRef == SystemDictionary {
		status = c.bundle.TNow(i18n.SystemDictionary)
	}
	c.panel.FinishTranslation(gen, status, false, false)
	detected := string(sourceLang)
	if sourceLang.IsAuto() || detected == "" {
		detected = string(translate.DetectLanguage(text))
	}
	c.recordTranslationHistory(text, result.Text, detected, string(requested), engineLabel)
}

func translationError(err error) i18n.Key {
	switch {
	case errors.Is(err, bridge.ErrLanguagePack):
		return i18n.MissingPack
	case errors.Is(err, bridge.ErrTranslationOS):
		return i18n.TranslationOS
	case errors.Is(err, bridge.ErrLanguagePair):
		return i18n.UnsupportedPair
	case errors.Is(err, translate.ErrNoDefinition):
		return i18n.NoDefinition
	case errors.Is(err, translate.ErrDictionaryLanguage):
		return i18n.DictionaryEnglish
	default:
		return i18n.PanelEngineFailed
	}
}

func (c *Coordinator) changeTranslationTarget(req intel.TranslationRequest) {
	normalized := normalizeTranslateTarget(req.Target)
	c.cfgMu.Lock()
	c.cfg.TranslateTarget = normalized
	cfg := c.cfg
	persist := c.persistConfig
	c.cfgMu.Unlock()
	if persist != nil {
		go func() { _ = persist(cfg) }()
	}
	c.translateSession(req, 0, 0, false)
}

func (c *Coordinator) silentOCR(img *image.NRGBA, displayID uint32) {
	res, err := bridge.RecognizeImage(c.ctx, img)
	if err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
		return
	}
	text := formatOCRText(res)
	if strings.TrimSpace(text) == "" {
		c.reportStatusKey(i18n.TrayStatusNoText)
		return
	}
	if err := c.copyTextInternal(text); err != nil {
		c.reportStatusKey(i18n.TrayStatusActionFailed)
		return
	}
	c.recordOCRHistory(img, text, res.Barcodes, EngineSystem, false)
	if c.ctx.Err() == nil {
		bridge.ShowToast(displayID, c.bundle.TNow(i18n.ToastOCRCopied), false)
	}
}

func (c *Coordinator) actionTitleKey(id string) (i18n.Key, bool) {
	switch id {
	case "explain":
		return i18n.PanelExplain, true
	case "summarize":
		return i18n.PanelSummarize, true
	case "polish":
		return i18n.PanelPolish, true
	case "code":
		return i18n.PanelCode, true
	default:
		return "", false
	}
}

func (c *Coordinator) actionDisplayName(a ai.Action) string {
	if key, ok := c.actionTitleKey(a.ID); ok {
		return c.bundle.TNow(key)
	}
	return a.Name
}

// Actions returns the effective built-in plus custom action list.
func (c *Coordinator) Actions() []ai.Action {
	if c.actions == nil {
		return ai.DefaultActions()
	}
	return c.actions.Actions()
}

// CustomActions returns only the user-defined actions.
func (c *Coordinator) CustomActions() []ai.Action {
	if c.actions == nil {
		return nil
	}
	return c.actions.Custom()
}

func (c *Coordinator) reservedShortcuts() []string {
	sc := c.Config().Shortcuts
	var keys []string
	for _, field := range ShortcutFieldOrder {
		if key := sc.Value(field); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// SaveCustomActions validates and atomically persists custom actions, then
// refreshes the result panel action buttons.
func (c *Coordinator) SaveCustomActions(custom []ai.Action) error {
	if c.actions == nil {
		store, _ := openActionsStore()
		c.actions = store
	}
	if err := c.actions.SaveCustom(custom, c.reservedShortcuts()); err != nil {
		return err
	}
	if c.panel != nil {
		c.panel.SetActions(c.Actions())
	}
	return nil
}

// ValidateCustomActions reports validation errors without persisting.
func (c *Coordinator) ValidateCustomActions(custom []ai.Action) error {
	return ai.ValidateCustomActions(custom, c.reservedShortcuts())
}

// RunTextAction is kept for compatibility and runs a built-in action by ID.
func (c *Coordinator) RunTextAction(action intel.TextAction, source string) {
	c.RunActionByID(string(action), source)
}

// RunActionByID streams the selected built-in or custom text action.
func (c *Coordinator) RunActionByID(actionID string, source string) {
	source = strings.TrimSpace(source)
	if source == "" || c.actions == nil {
		return
	}
	act, ok := c.actions.ActionByID(actionID)
	if !ok {
		return
	}
	c.runActionMessages(act, source, nil)
}

// RunCustomActionOnSelection grabs selected text and runs a custom text action
// (used by optional custom global shortcuts).
func (c *Coordinator) RunCustomActionOnSelection(actionID string) {
	act, ok := c.actions.ActionByID(actionID)
	if !ok || !act.SupportsText {
		return
	}
	c.grabSelection(func(res selection.Result, err error) {
		if err != nil || strings.TrimSpace(res.Text) == "" {
			c.showStatusKey(i18n.PanelTitleSelection, i18n.PanelNoSelection)
			return
		}
		c.RunActionByID(actionID, res.Text)
	})
}

func (c *Coordinator) responseLanguageName() string {
	if c.bundle != nil && c.bundle.Locale() == i18n.LocaleEN {
		return "English"
	}
	return "Simplified Chinese (简体中文)"
}

func (c *Coordinator) buildActionSystemPrompt(act ai.Action) string {
	prompt := strings.TrimSpace(act.Prompt)
	if !ai.IsBuiltinActionID(act.ID) {
		return prompt
	}
	lang := c.responseLanguageName()
	switch act.ID {
	case "polish":
		return prompt + " Keep the polished output in the same language as the input text."
	case "code":
		return prompt + " Respond in " + lang + ". Format the response in clean Markdown with headings, bullet points, and fenced code blocks."
	default:
		return prompt + " Respond in " + lang + ". Use clean Markdown formatting when helpful."
	}
}

func (c *Coordinator) runActionMessages(act ai.Action, source string, images []string) {
	c.selectionGen.Add(1)
	cfg := c.Config()
	title := c.actionDisplayName(act)
	ctx, gen := c.panel.StartSource(c.ctx, title, source, "")
	c.panel.SetActiveAction(act.ID)
	go func() {
		defer c.panel.Finish(gen)
		c.panel.SetPhase(gen, loader.StateThinking, c.bundle.TNow(i18n.PanelThinking))
		client := c.newAIClientForRef(cfg, cfg.DefaultTextModel, false)
		messages := []ai.Message{
			{Role: "system", Content: c.buildActionSystemPrompt(act)},
			{Role: "user", Content: source, Images: images},
		}
		firstDelta := true
		var full strings.Builder
		err := client.StreamChat(ctx, messages, func(delta string) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if firstDelta && delta != "" {
				firstDelta = false
				c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelGenerating))
			}
			full.WriteString(delta)
			c.panel.Append(gen, delta)
			return nil
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				return
			}
			c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(i18n.PanelModelFailed))
			return
		}
		c.panel.SetPhase(gen, loader.StateDone, c.bundle.TNow(i18n.PanelDone))
		c.recordAIHistory(act, source, nil, full.String(), c.modelDisplayLabel(cfg, cfg.DefaultTextModel, false))
	}()
}

// RunImageAction streams a built-in or custom image-capable action for a pin image.
func (c *Coordinator) RunImageAction(actionID string, img *image.NRGBA) {
	if img == nil || img.Rect.Empty() || c.actions == nil {
		return
	}
	act, ok := c.actions.ActionByID(actionID)
	if !ok || !act.SupportsImage {
		return
	}
	c.streamImageAction(act, img)
}

func (c *Coordinator) streamImageAction(act ai.Action, img *image.NRGBA) {
	b64, err := encodeBase64PNG(img)
	if err != nil {
		c.showStatusKey(i18n.PanelTitleAI, i18n.PanelEncodeFailed)
		return
	}
	cfg := c.Config()
	title := c.actionDisplayName(act)
	ctx, gen := c.panel.StartMarkdown(c.ctx, title, "", 0)
	c.panel.SetActiveAction(act.ID)
	go func() {
		defer c.panel.Finish(gen)
		c.panel.SetPhase(gen, loader.StateThinking, c.bundle.TNow(i18n.PanelThinking))
		client := c.newAIClientForRef(cfg, cfg.DefaultVisionModel, true)
		messages := []ai.Message{
			{Role: "system", Content: c.buildActionSystemPrompt(act)},
			{Role: "user", Content: "Analyze this screen selection.", Images: []string{b64}},
		}
		firstDelta := true
		var full strings.Builder
		err := client.StreamChat(ctx, messages, func(delta string) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if firstDelta && delta != "" {
				firstDelta = false
				c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelGenerating))
			}
			full.WriteString(delta)
			c.panel.Append(gen, delta)
			return nil
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				return
			}
			c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(i18n.PanelModelFailed))
			return
		}
		c.panel.SetPhase(gen, loader.StateDone, c.bundle.TNow(i18n.PanelDone))
		c.recordAIHistory(act, "", img, full.String(), c.modelDisplayLabel(cfg, cfg.DefaultVisionModel, true))
	}()
}

func openActionsStore() (*ai.ActionStore, error) {
	path, err := ai.ActionsPath()
	if err != nil || path == "" {
		return ai.OpenActionStore("")
	}
	return ai.OpenActionStore(path)
}

func formatOCRTextOnly(res bridge.OCRResult) string {
	merger := ocr.NewParagraphMerger(ocr.MergeOptions{})
	return merger.Merge(res.Blocks)
}

func formatOCRText(res bridge.OCRResult) string {
	text := formatOCRTextOnly(res)
	if len(res.Barcodes) > 0 {
		barcodes := strings.Join(res.Barcodes, "\n")
		if text == "" {
			return barcodes
		}
		return text + "\n\n" + barcodes
	}
	return text
}

// AnalyzeImage streams a local AI description of the image into the result panel.
func (c *Coordinator) AnalyzeImage(img *image.NRGBA) {
	c.analyzeImage(img, 0)
}

func (c *Coordinator) analyzeImage(img *image.NRGBA, display int64) {
	b64, err := encodeBase64PNG(img)
	if err != nil {
		c.showStatusKey(i18n.PanelTitleAI, i18n.PanelEncodeFailed)
		return
	}
	cfg := c.Config()
	title := c.bundle.TNow(i18n.PanelTitleAI)
	ctx, gen := c.panel.StartMarkdown(c.ctx, title, "", display)
	go func() {
		defer c.panel.Finish(gen)
		c.panel.SetPhase(gen, loader.StateThinking, c.bundle.TNow(i18n.PanelThinking))
		client := c.newAIClientForRef(cfg, cfg.DefaultVisionModel, true)
		messages := []ai.Message{
			{Role: "system", Content: aiSystemPrompt + " Respond in " + c.responseLanguageName() + ". Use clean Markdown formatting."},
			{Role: "user", Content: "Analyze this screen selection.", Images: []string{b64}},
		}
		firstDelta := true
		var full strings.Builder
		err := client.StreamChat(ctx, messages, func(delta string) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if firstDelta && delta != "" {
				firstDelta = false
				c.panel.SetPhase(gen, loader.StateWorking, c.bundle.TNow(i18n.PanelGenerating))
			}
			full.WriteString(delta)
			c.panel.Append(gen, delta)
			return nil
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				return
			}
			c.panel.SetPhase(gen, loader.StateError, c.bundle.TNow(i18n.PanelModelFailed))
			return
		}
		c.panel.SetPhase(gen, loader.StateDone, c.bundle.TNow(i18n.PanelDone))
		c.recordAIHistory(ai.Action{ID: "screenshot-ai", Name: title}, "", img, full.String(), c.modelDisplayLabel(cfg, cfg.DefaultVisionModel, true))
	}()
}

func encodeBase64PNG(img *image.NRGBA) (string, error) {
	if img == nil || img.Rect.Empty() {
		return "", errors.New("empty image")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// ShowPermissions displays current Screen Recording and Accessibility status.
func (c *Coordinator) ShowPermissions() {
	status, err := bridge.PermissionStatus(c.ctx)
	if err != nil {
		c.showStatusKey(i18n.PanelTitlePermissions, i18n.PanelNativeMissing)
		return
	}
	format := func(ok bool) string {
		if ok {
			return c.bundle.TNow(i18n.PanelPermissionGranted)
		}
		return c.bundle.TNow(i18n.PanelPermissionDenied)
	}
	text := fmt.Sprintf("%s: %s\n%s: %s\n\n%s",
		c.bundle.TNow(i18n.SettingsPermissionScreenRecording), format(status.ScreenRecording),
		c.bundle.TNow(i18n.SettingsPermissionAccessibility), format(status.Accessibility),
		c.bundle.TNow(i18n.PanelPermissionGuide))
	c.showText(c.bundle.TNow(i18n.PanelTitlePermissions), "", text)
}

func (c *Coordinator) showPermissionPrompt(screenRecording bool, display int64) {
	titleKey := i18n.SettingsPermissionAccessibility
	msgKey := i18n.ErrorSelectionPermission
	actionKey := i18n.SettingsPermissionOpenAccessibility
	if screenRecording {
		titleKey = i18n.SettingsPermissionScreenRecording
		msgKey = i18n.SettingsPermissionScreenDesc
		actionKey = i18n.SettingsPermissionOpenScreen
	}
	c.panel.ShowNotice(c.ctx, intel.NoticeOptions{
		DisplayID:   display,
		Title:       c.bundle.TNow(titleKey),
		Message:     c.bundle.TNow(msgKey),
		ActionLabel: c.bundle.TNow(actionKey),
		IsWarning:   true,
		OnAction: func() {
			go func() {
				_ = bridge.OpenPermissionSettings(context.Background(), screenRecording)
			}()
		},
	})
}

func (c *Coordinator) showStatusKey(titleKey, statusKey i18n.Key) {
	c.panel.ShowNotice(c.ctx, intel.NoticeOptions{
		Title:     c.bundle.TNow(titleKey),
		Message:   c.bundle.TNow(statusKey),
		IsWarning: true,
	})
}

func (c *Coordinator) showText(title, status, text string) {
	_, gen := c.panel.Start(c.ctx, title, text)
	c.panel.SetStatus(gen, status)
	c.panel.Finish(gen)
}

// ClosePins closes all pin windows.
func (c *Coordinator) ClosePins() {
	c.pins.CloseAll()
}

// PinMenuState returns the currently available pin management actions.
func (c *Coordinator) PinMenuState() pin.MenuState {
	if c.pins == nil {
		return pin.MenuState{}
	}
	return c.pins.MenuState()
}

func (c *Coordinator) SetPinMenuChanged(fn func()) {
	c.pins.SetOnChange(fn)
}

// TogglePins toggles visibility of all pin windows (static + live) as one
// unit and returns the hidden state. A single nextHidden is computed from
// the combined state so the two pin families can never drift out of phase.
func (c *Coordinator) TogglePins() bool {
	lp := c.ensureLivePinState()
	lp.mu.Lock()
	liveHidden := lp.hidden
	liveCount := len(lp.ids)
	lp.mu.Unlock()
	staticHidden := false
	staticCount := 0
	if c.pins != nil {
		staticHidden = c.pins.Hidden()
		staticCount = c.pins.Count()
	}
	anyVisible := (staticCount > 0 && !staticHidden) || (liveCount > 0 && !liveHidden)
	nextHidden := anyVisible
	if c.pins != nil {
		if nextHidden {
			c.pins.HideAll()
		} else {
			c.pins.ShowAll()
		}
	}
	_ = bridge.LivePinSetAllHidden(nextHidden)
	lp.mu.Lock()
	lp.hidden = nextHidden
	lp.mu.Unlock()
	lp.notify()
	return nextHidden
}

// HideAllPins hides all pin windows.
func (c *Coordinator) HideAllPins() {
	if c.pins != nil {
		c.pins.HideAll()
	}
	_ = c.LivePinSetAllHidden(true)
}

// ShowAllPins shows all hidden pin windows.
func (c *Coordinator) ShowAllPins() {
	if c.pins != nil {
		c.pins.ShowAll()
	}
	_ = c.LivePinSetAllHidden(false)
}
