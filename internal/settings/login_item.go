package settings

import (
	"errors"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
)

func (w *Window) loginItemRow() {
	ui.DynamicOn(w.loginNotice.Get, func(notice i18n.Key) {
		desc := notice
		if desc == "" {
			desc = i18n.SettingsLaunchAtLoginDesc
		}
		w.settingRow(i18n.SettingsLaunchAtLogin, desc, func() {
			if w.cb.OpenLoginItems != nil {
				w.button(i18n.SettingsLoginOpen, action.Filled, func() {
					if w.cb.OpenLoginItems() != nil {
						w.saveIsError.Set(true)
						w.saveStatus.Set(w.trNow(i18n.SettingsLoginFailed))
					}
				})
			}
			choice.Switch(w.launchAtLogin, choice.SwitchProps{Size: theme.Small}).
				Label(func() string { return w.tr(i18n.SettingsLaunchAtLogin) }).Disabled(notice == i18n.SettingsLoginApproval || notice == i18n.SettingsLoginUnavailable)
		})
	})
}

// Keep the last observed macOS state separate from unsaved edits (including
// imported preferences). Returning from System Settings must not lose a draft.
func (w *Window) refreshLoginItem(reset bool) {
	if w.cb.LoginItemStatus == nil {
		return
	}
	enabled, err := w.cb.LoginItemStatus(w.ctx)
	var notice i18n.Key
	switch {
	case errors.Is(err, bridge.ErrLoginApproval):
		notice = i18n.SettingsLoginApproval
	case errors.Is(err, bridge.ErrLoginNotFound):
		notice = i18n.SettingsLoginNotFound
	case errors.Is(err, bridge.ErrLoginLegacy):
		notice = i18n.SettingsLoginLegacy
	case err != nil:
		// A failed status query isn't evidence that the user disabled the item.
		w.loginNotice.Set(i18n.SettingsLoginUnavailable)
		w.launchAtLogin.Set(w.loginEnabled)
		return
	}
	if reset || w.launchAtLogin.Peek() == w.loginEnabled || notice == i18n.SettingsLoginApproval {
		w.launchAtLogin.Set(enabled)
	}
	if w.loginNotice.Peek() == i18n.SettingsLoginApproval && notice == "" && w.saveStatus.Peek() == w.trNow(i18n.SettingsLoginApproval) {
		w.saveStatus.Set("")
		w.saveIsError.Set(false)
	}
	w.loginEnabled = enabled
	w.loginNotice.Set(notice)
}

func (w *Window) saveWithLoginItem(cfg app.Config) error {
	if w.cb.LoginItemStatus == nil || w.cb.SetLoginItem == nil {
		return w.cb.SaveConfig(cfg)
	}
	changed := cfg.LaunchAtLogin != w.loginEnabled
	w.refreshLoginItem(false)
	previous := w.loginEnabled
	if !changed {
		// Saving an unrelated preference must never re-enable a removed item.
		cfg.LaunchAtLogin = previous
		return w.cb.SaveConfig(cfg)
	}
	if w.loginNotice.Peek() == i18n.SettingsLoginApproval {
		return bridge.ErrLoginApproval
	}
	if w.loginNotice.Peek() == i18n.SettingsLoginUnavailable || (w.loginNotice.Peek() == i18n.SettingsLoginNotFound && !cfg.LaunchAtLogin) {
		return bridge.ErrLoginItem
	}
	if cfg.LaunchAtLogin == previous {
		return w.cb.SaveConfig(cfg)
	}
	removingLegacy := w.loginNotice.Peek() == i18n.SettingsLoginLegacy && !cfg.LaunchAtLogin
	err := w.cb.SetLoginItem(w.ctx, cfg.LaunchAtLogin)
	w.refreshLoginItem(true)
	if errors.Is(err, bridge.ErrLoginApproval) || w.loginNotice.Peek() == i18n.SettingsLoginApproval {
		return bridge.ErrLoginApproval
	}
	legacyRemoved := removingLegacy && w.loginNotice.Peek() == i18n.SettingsLoginNotFound
	if err != nil || (w.loginNotice.Peek() != "" && !legacyRemoved) || w.loginEnabled != cfg.LaunchAtLogin {
		return bridge.ErrLoginItem
	}
	if err := w.cb.SaveConfig(cfg); err != nil {
		rollback := w.cb.SetLoginItem(w.ctx, previous)
		w.refreshLoginItem(true)
		if rollback != nil {
			return bridge.ErrLoginItem
		}
		return err
	}
	return nil
}
