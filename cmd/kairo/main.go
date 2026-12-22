package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/xkrfer/kairo/assets/brand"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/ai"
	"github.com/xkrfer/kairo/internal/ipc"
	"github.com/xkrfer/kairo/internal/notification"
	"github.com/xkrfer/kairo/internal/settings"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--kairo-occlusion-guardian" {
		_ = bridge.LivePinRunOcclusionGuardian()
		os.Exit(0)
	}
	if handled, code := ipc.RunCLI(os.Args[1:], os.Stderr); handled {
		os.Exit(code)
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	// Keep the menu bar app alive when its last overlay or pin window closes.
	mygo.App.OnWindowAllClosed(func() {})
	if err := mygo.App.Run(); err != nil {
		log.Printf("kairo: application failed: %v", err)
		os.Exit(1)
	}
}

func init() {
	// Launch Services can deliver its first URL before App.Run is ready.
	mygo.App.OnOpenURL(func(raw string) {
		action, err := ipc.ParseOpenURL(raw)
		if err != nil {
			return
		}
		mygo.App.WhenReady(func() {
			go func() {
				if path, err := ipc.DefaultSocketPath(); err == nil {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
					_, _ = ipc.Send(ctx, path, action)
				}
			}()
		})
	})
	mygo.App.WhenReady(func() {
		start()
	})
}

func start() {
	cfg, err := app.LoadConfig()
	legacyRetained := errors.Is(err, app.ErrCredentialCleanup)
	importPending := errors.Is(err, app.ErrCredentialImport)
	credentialsLocked := errors.Is(err, app.ErrCredentials)
	if err != nil && !credentialsLocked && !legacyRetained && !importPending {
		// Local fallback: keep defaults without logging config contents.
		cfg = app.DefaultConfig()
	}

	resolver := i18n.FuncResolver(func(ctx context.Context) (string, error) {
		tag, err := bridge.SystemLocale(ctx)
		if err == nil && tag != "" {
			return tag, nil
		}
		// Native query is preferred; environment fallback is only a safety net.
		if env := os.Getenv("LANG"); env != "" {
			return env, nil
		}
		return "", err
	})
	bundle := i18n.NewManager(cfg.Language, resolver)
	notifications := notification.NewStore()
	if importPending {
		go mygo.Dialog.Error("Kairo", bundle.TNow(i18n.SettingsCredentialsImport))
	} else if legacyRetained {
		go mygo.Dialog.Error("Kairo", bundle.TNow(i18n.SettingsCredentialsRetained))
	}
	if err == nil || legacyRetained {
		migration := bridge.MigrateLoginItem(cfg.LaunchAtLogin)
		switch {
		case errors.Is(migration, bridge.ErrLoginApproval):
			go mygo.Dialog.Error("Kairo", bundle.TNow(i18n.SettingsLoginApproval))
		case migration != nil:
			go mygo.Dialog.Error("Kairo", bundle.TNow(i18n.SettingsLoginMigrationFailed))
		default:
			if enabled, statusErr := bridge.LoginItemStatus(context.Background()); statusErr == nil || errors.Is(statusErr, bridge.ErrLoginApproval) {
				cfg.LaunchAtLogin = enabled
			}
		}
	}
	coord := app.NewCoordinator(cfg, bundle)
	coord.SetNotificationStore(notifications)
	var saveMu sync.Mutex
	if credentialsLocked {
		// Never overwrite inaccessible credentials with empty values.
		go mygo.Dialog.Error("Kairo", bundle.TNow(i18n.SettingsCredentialsLocked))
	} else {
		coord.SetConfigPersister(func(app.Config) error {
			// A queued autosave must not restore keys cleared in Preferences.
			saveMu.Lock()
			defer saveMu.Unlock()
			// Preserve the migration opportunity until the user explicitly saves.
			if importPending {
				return app.ErrCredentialImport
			}
			return app.SaveConfig(coord.Config())
		})
	}

	var settingsWin *settings.Window
	var tray *mygo.Tray
	var ipcServer *ipc.Server
	var statusGen atomic.Uint64

	refreshTray := func() {
		if tray == nil || settingsWin == nil {
			return
		}
		tray.SetMenu(buildTrayMenu(coord, settingsWin, bundle))
	}

	registry := &shortcutRegistry{host: mygo.GlobalShortcut}
	registerShortcuts := func() string {
		finish, failed := registry.prepare(desiredBindings(coord, coord.Config().Shortcuts, coord.CustomActions()))
		finish(true)
		return strings.Join(failed, ", ")
	}

	applyAndSave := func(next app.Config) error {
		if credentialsLocked {
			return app.ErrCredentials
		}
		normalized := app.NormalizeConfig(next)
		saveMu.Lock()
		if err := app.SaveConfig(normalized); err != nil {
			saveMu.Unlock()
			return err
		}
		coord.ApplyConfig(normalized)
		importPending = false
		saveMu.Unlock()
		bundle.SetMode(normalized.Language)
		refreshTray()
		return nil
	}

	settingsWin = settings.NewWindow(cfg, settings.Callbacks{
		RetryShortcuts: registerShortcuts,
		PrepareShortcuts: func(sc app.ShortcutConfig, custom []ai.Action) (func(bool), string) {
			finish, failed := registry.prepare(desiredBindings(coord, sc, custom))
			for _, key := range failed {
				if !slices.Contains(registry.missing, key) {
					finish(false)
					return nil, strings.Join(failed, ", ")
				}
			}
			return finish, ""
		},
		Bundle:          bundle,
		CurrentConfig:   coord.Config,
		SaveConfig:      applyAndSave,
		LoginItemStatus: bridge.LoginItemStatus,
		SetLoginItem:    bridge.SetLoginItem,
		OpenLoginItems:  bridge.OpenLoginItemSettings,
		TestProvider:    coord.TestProvider,
		TestSpeech:      coord.TestSpeech,
		PreviewLanguage: func(mode string) {
			bundle.SetMode(mode)
			refreshTray()
		},
		DiscoverModels: func(ctx context.Context, baseURL string) ([]ai.Model, error) {
			return coord.DiscoverModels(ctx, baseURL)
		},
		DiscoverProviderModels: func(ctx context.Context, baseURL, apiKey string) ([]ai.Model, error) {
			return coord.DiscoverModelsForProvider(ctx, baseURL, apiKey)
		},
		RefreshPermissions: func(ctx context.Context) (bridge.PermissionState, error) {
			return bridge.PermissionStatus(ctx)
		},
		OpenPermissionSettings: func(ctx context.Context, screenRecording bool) error {
			return bridge.OpenPermissionSettings(ctx, screenRecording)
		},
		Actions: coord.CustomActions,
		SaveActions: func(custom []ai.Action) error {
			if err := coord.SaveCustomActions(custom); err != nil {
				return err
			}
			refreshTray()
			return nil
		},
		OpenURL: func(raw string) error {
			return bridge.OpenURL(context.Background(), raw)
		},
		Notifications:         notifications,
		ClearClipboardHistory: coord.ClearClipboardHistory,
	})

	coord.OpenTranslationSettings = settingsWin.ShowTranslation
	coord.SetLivePinMenuChanged(refreshTray)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		if settingsWin != nil {
			settingsWin.Close()
		}
		coord.Close()
	})

	tray, err = mygo.NewTray(mygo.TrayOptions{
		ID:             "kairo",
		Icon:           brand.TrayPNG,
		IconIsTemplate: true,
		ToolTip:        "Kairo",
		Menu:           buildTrayMenu(coord, settingsWin, bundle),
	})
	if err != nil {
		log.Printf("kairo: tray unavailable")
	}

	coord.SetStatusReporter(func(msg string, ok bool) {
		if msg == "" {
			return
		}
		if !ok {
			notifications.Add(bundle.TNow(i18n.NotificationTitle), msg)
		}
		if tray == nil {
			return
		}
		gen := statusGen.Add(1)
		badge := "✓"
		if !ok {
			badge = "!"
		}
		mygo.RunOnMain(func() {
			if tray == nil || statusGen.Load() != gen {
				return
			}
			tray.SetToolTip(msg)
			tray.SetTitle(badge)
		})
		go func() {
			time.Sleep(2 * time.Second)
			if statusGen.Load() != gen {
				return
			}
			mygo.RunOnMain(func() {
				if tray == nil || statusGen.Load() != gen {
					return
				}
				tray.SetTitle("")
				tray.SetToolTip("Kairo")
			})
		}()
	})

	if socketPath, err := ipc.DefaultSocketPath(); err == nil {
		ipcServer, err = ipc.Listen(socketPath, func(action string) error {
			switch action {
			case "capture":
				coord.StartCapture()
			case "long-shot":
				coord.StartLongShot()
			case "input-translate":
				mygo.RunOnMain(coord.ManualTranslation)
			case "shelf":
				mygo.RunOnMain(coord.ShowShelf)
			case "batch-ocr":
				mygo.RunOnMain(coord.BatchOCR)
			case "ocr":
				coord.StartScreenshotOCR()
			case "silent-ocr":
				coord.StartSilentOCR()
			case "translate":
				coord.StartScreenshotTranslate()
			case "grab-translate":
				mygo.RunOnMain(coord.TranslateSelection)
			case "pin-clipboard":
				coord.PinFromClipboard()
			case "clipboard":
				mygo.RunOnMain(coord.ShowClipboardHistory)
			case "live-pin":
				mygo.RunOnMain(coord.StartLivePin)
			case "live-pin-window":
				mygo.RunOnMain(coord.StartLivePinWindow)
			case "live-pin-display":
				mygo.RunOnMain(coord.StartLivePinDisplay)
			case "screenshot-ai":
				coord.StartScreenshotAI()
			case "preferences":
				if settingsWin != nil {
					mygo.RunOnMain(func() { settingsWin.Show(0) })
				}
			default:
				return errors.New("unknown action")
			}
			return nil
		})
		if err != nil {
			log.Printf("kairo: automation ipc unavailable")
		}
	}

	mygo.App.OnQuit(func() {
		if ipcServer != nil {
			_ = ipcServer.Close()
		}
		coord.Close()
		if settingsWin != nil {
			settingsWin.Close()
		}
	})

	if missing := registerShortcuts(); missing != "" {
		settingsWin.SetUnavailableKeys(missing)
		message := fmt.Sprintf(bundle.TNow(i18n.UnavailableKeys), missing)
		bridge.ShowToast(0, message, true)
		notifications.Add(bundle.TNow(i18n.NotificationTitle), message, notification.Action{
			Label: bundle.TNow(i18n.NotificationOpenSettings),
			Run:   settingsWin.ShowShortcuts,
		})
	}
}

func buildTrayMenu(coord *app.Coordinator, settingsWin *settings.Window, bundle *i18n.Manager) *mygo.Menu {
	sc := coord.Config().Shortcuts
	item := func(id string, label i18n.Key, shortcut string, run func()) *mygo.MenuItem {
		return &mygo.MenuItem{ID: id, Label: bundle.TNow(label), Accelerator: shortcut, Click: func(*mygo.MenuItem, *mygo.Window) { run() }}
	}
	items := []*mygo.MenuItem{
		item("capture", i18n.TrayCapture, sc.Capture, coord.StartCapture),
		item("pin-clipboard", i18n.TrayPinClipboard, sc.PinFromClipboard, coord.PinFromClipboard),
		item("ocr", i18n.ActionOCR, sc.OCR, coord.StartScreenshotOCR),
		item("record-area", i18n.TrayRecord, sc.RecordArea, coord.StartRecording),
		mygo.Separator(),
		item("clipboard-history", i18n.TrayClipboardHistory, sc.ClipboardHistory, coord.ShowClipboardHistory),
		item("shelf", i18n.Shelf, sc.Shelf, coord.ShowShelf),
		mygo.Separator(),
	}
	liveState := coord.LivePinMenuState()
	items = append(items, item("live-pin", i18n.LivePin, sc.LivePin, coord.StartLivePin))
	if pinState := coord.PinMenuState(); pinState.ClickThrough || liveState.ClickThrough {
		items = append(items,
			mygo.Separator(),
			item("reset-click-through", i18n.TrayResetPinClickThrough, "", func() { coord.ResetPinClickThrough() }),
		)
	}
	items = append(items,
		mygo.Separator(),
		item("preferences", i18n.TrayPreferences, "Cmd+,", func() { settingsWin.Show(0) }),
		item("notifications", i18n.Notifications, "Cmd+I", settingsWin.ShowNotifications),
		mygo.Separator(),
		item("quit", i18n.TrayQuit, "Cmd+Q", mygo.App.Quit),
	)
	return mygo.NewMenu(items)
}
