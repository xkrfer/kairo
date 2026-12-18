package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func TestLoginItemTracksSystemWithoutReRegistering(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.LaunchAtLogin = true
	enabled, opened, changes := false, false, 0
	statusErr := bridge.ErrLoginNotFound
	w := newWindowState(cfg, Callbacks{
		LoginItemStatus: func(context.Context) (bool, error) { return enabled, statusErr },
		OpenLoginItems:  func() error { opened = true; return nil },
		SetLoginItem:    func(_ context.Context, on bool) error { changes++; enabled, statusErr = on, nil; return nil },
		SaveConfig:      func(next app.Config) error { cfg = next; return nil },
	})
	defer w.Close()
	v := ui.NewTester(w.loginItemRow, 560, 120)
	defer v.Close()
	if w.launchAtLogin.Peek() {
		t.Fatal("stale config overrode macOS")
	}
	if err := v.Click("打开登录项…"); err != nil || !opened {
		t.Fatal("missing settings shortcut", err)
	}
	w.launchAtLogin.Set(true)
	w.refreshLoginItem(false)
	if !w.launchAtLogin.Peek() {
		t.Fatal("focus lost unsaved change")
	}
	if err := w.saveWithLoginItem(cfg); err != nil || !enabled || changes != 1 {
		t.Fatal("registration failed", err)
	}
	enabled = false // Removed in System Settings while preferences were open.
	if err := w.saveWithLoginItem(cfg); err != nil || changes != 1 || cfg.LaunchAtLogin || w.launchAtLogin.Peek() {
		t.Fatal("unrelated save re-enabled login item", err)
	}
	statusErr = bridge.ErrLoginApproval
	w.refreshLoginItem(false)
	v.Frame()
	if !v.HasText(w.trNow(i18n.SettingsLoginApproval)) || w.launchAtLogin.Peek() {
		t.Fatal("approval was shown as enabled")
	}
	statusErr, enabled = nil, true
	w.refreshLoginItem(false)
	v.Frame()
	if !w.launchAtLogin.Peek() || v.HasText(w.trNow(i18n.SettingsLoginApproval)) {
		t.Fatal("did not pick up approval")
	}
	statusErr = bridge.ErrLoginItem
	w.launchAtLogin.Set(false)
	if err := w.saveWithLoginItem(app.Config{LaunchAtLogin: false}); !errors.Is(err, bridge.ErrLoginItem) || changes != 1 || !w.launchAtLogin.Peek() {
		t.Fatal("unavailable status was mistaken for successful removal", err)
	}
}

func TestFailedMigrationPreservesActiveAgentUntilExplicitDisable(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.LaunchAtLogin = true
	active := true
	w := newWindowState(cfg, Callbacks{
		LoginItemStatus: func(context.Context) (bool, error) {
			if active {
				return true, bridge.ErrLoginLegacy
			}
			return false, bridge.ErrLoginNotFound
		},
		SetLoginItem: func(_ context.Context, on bool) error { active = on; return nil },
		SaveConfig:   func(next app.Config) error { cfg = next; return nil },
	})
	defer w.Close()
	if err := w.saveWithLoginItem(cfg); err != nil || !cfg.LaunchAtLogin || !active || w.loginNotice.Peek() != i18n.SettingsLoginLegacy {
		t.Fatal("unrelated save lost legacy registration", err)
	}
	w.launchAtLogin.Set(false)
	if err := w.saveWithLoginItem(app.Config{LaunchAtLogin: false}); err != nil || cfg.LaunchAtLogin || active {
		t.Fatal("failed to remove legacy registration", err)
	}
}

func TestLoginChangeFailures(t *testing.T) {
	for _, failure := range []error{bridge.ErrLoginApproval, bridge.ErrLoginItem, app.ErrCredentials} {
		t.Run(failure.Error(), func(t *testing.T) {
			var enabled, saved bool
			var statusErr error
			w := newWindowState(app.DefaultConfig(), Callbacks{
				LoginItemStatus: func(context.Context) (bool, error) { return enabled, statusErr },
				SetLoginItem: func(_ context.Context, on bool) error {
					if failure == bridge.ErrLoginApproval {
						statusErr = failure
					}
					if failure != app.ErrCredentials {
						return failure
					}
					enabled = on
					return nil
				},
				SaveConfig: func(app.Config) error { saved = true; return app.ErrCredentials },
			})
			defer w.Close()
			w.launchAtLogin.Set(true)
			err := w.saveWithLoginItem(app.Config{LaunchAtLogin: true})
			if !errors.Is(err, failure) || enabled || w.launchAtLogin.Peek() || saved != (failure == app.ErrCredentials) {
				t.Fatalf("err=%v enabled=%v saved=%v", err, enabled, saved)
			}
		})
	}
}
