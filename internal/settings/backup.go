package settings

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
)

// Translation and OCR selections refer to provider models, so travel together.
var backupItems = []navItem{
	{idx: sectionGeneral, labelKey: i18n.SettingsGeneral, icon: lucide.SlidersHorizontal, badgeBg: macSlate},
	{idx: sectionShortcuts, labelKey: i18n.SettingsShortcuts, icon: lucide.Command, badgeBg: macDark},
	{idx: sectionCapture, labelKey: i18n.SettingsCapture, icon: lucide.Crop, badgeBg: macSky},
	{idx: sectionPin, labelKey: i18n.SettingsPin, icon: lucide.Pin, badgeBg: macPink},
	{idx: sectionOutput, labelKey: i18n.SettingsOutput, icon: lucide.FolderOutput, badgeBg: macGreen},
	{idx: sectionSpeech, labelKey: i18n.SettingsSpeech, icon: lucide.Volume2, badgeBg: macBlue},
	{idx: sectionModel, labelKey: i18n.BackupModels, icon: lucide.Sparkles, badgeBg: macPurple},
	{idx: sectionActions, labelKey: i18n.SettingsActionsCustom, icon: lucide.WandSparkles, badgeBg: macIndigo},
}

var backupFilters = []mygo.FileFilter{{Name: "Kairo", Extensions: []string{"kairo"}}}

func (w *Window) backupSection() {
	tk := theme.TokensOf()
	count := ui.NewMemo(func() int {
		n := 0
		for _, checked := range w.backupSelection {
			if checked.Get() {
				n++
			}
		}
		return n
	})
	group := func(title i18n.Key, children func()) {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			w.groupHeader(title)
			w.settingsCard(children)
		})
	}
	group(i18n.BackupExport, func() {
		w.settingRow(i18n.BackupExportTitle, i18n.BackupExportHint, func() {
			w.iconButton(lucide.FileDown(), i18n.BackupExportButton, action.Default, w.exportBackup).
				Disabled(func() bool { return count.Get() == 0 })
		})
		w.cardDivider()
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 8, 16), s.Gap(9)).Children(func() {
			for i := 0; i < len(backupItems); i += 2 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, item := range backupItems[i:min(i+2, len(backupItems))] {
						checked := w.backupSelection[item.idx]
						label := func() string { return w.tr(item.labelKey) }
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(8)).Children(func() {
							choice.Checkbox(checked, "", choice.CheckboxProps{}).Label(label)
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer)).OnClick(func() {
								checked.Set(!checked.Peek())
							}).Children(func() {
								iconBadge(item.icon(), item.badgeBg, tcRowIconTile, tcRowIconGlyph, 5)
								ui.Text(label).Style(s.FontSize(12.5), s.TextColor(tk.Text))
							})
						})
					}
				})
			}
			ui.Row().Children(func() {
				ui.DynamicOn(func() bool { return count.Get() == len(backupItems) }, func(all bool) {
					key := i18n.BackupSelectAll
					if all {
						key = i18n.BackupDeselectAll
					}
					w.button(key, action.Text, func() {
						for _, checked := range w.backupSelection {
							checked.Set(!all)
						}
					}).Style(s.TextColor(tk.Primary))
				})
			})
		})
	})
	group(i18n.BackupExclusions, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.Gap(9)).Children(func() {
			iconBadge(lucide.ShieldCheck(), macSlate, tcRowIconTile, tcRowIconGlyph, 5)
			ui.Text(func() string { return w.tr(i18n.BackupExcludedItems) }).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(tk.TextSecondary))
		})
	})
	group(i18n.BackupImport, func() {
		w.settingRow(i18n.BackupFile, i18n.BackupImportHint, func() {
			w.iconButton(lucide.FolderOpen(), i18n.BackupChoose, action.Default, w.importBackup)
		})
	})
}

func (w *Window) backupStatus(key i18n.Key, failed bool) {
	w.saveIsError.Set(failed)
	w.saveStatus.Set(w.trNow(key))
}

func (w *Window) selectedBackup() app.Backup {
	cfg := w.cb.CurrentConfig()
	w.refreshLoginItem(false)
	cfg.LaunchAtLogin = w.loginEnabled
	b := app.NewBackup(cfg, w.cb.Actions())
	if !w.backupSelection[sectionGeneral].Peek() {
		b.General = nil
	}
	if !w.backupSelection[sectionShortcuts].Peek() {
		b.Shortcuts = nil
	}
	if !w.backupSelection[sectionCapture].Peek() {
		b.Capture = nil
	}
	if !w.backupSelection[sectionPin].Peek() {
		b.Pin = nil
	}
	if !w.backupSelection[sectionOutput].Peek() {
		b.Output = nil
	}
	if !w.backupSelection[sectionModel].Peek() {
		b.Models = nil
	}
	if !w.backupSelection[sectionSpeech].Peek() {
		b.Speech = nil
	}
	if !w.backupSelection[sectionActions].Peek() {
		b.Actions = nil
	}
	return b
}

func (w *Window) exportBackup() {
	if w.cb.CurrentConfig == nil || w.cb.Actions == nil {
		w.backupStatus(i18n.BackupExportFailed, true)
		return
	}
	b := w.selectedBackup()
	home, _ := os.UserHomeDir()
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: w.win, Title: w.trNow(i18n.BackupExportTitle), Filters: backupFilters, CreateDirectories: true,
		DefaultPath: filepath.Join(home, "Desktop", "Kairo-"+time.Now().Format("2006-01-02")+".kairo"),
	})
	if err != nil {
		w.backupStatus(i18n.BackupExportFailed, true)
		return
	}
	if path == "" {
		return
	}
	go func() {
		err := b.Save(path)
		w.win.Update(func() {
			if err != nil {
				w.backupStatus(i18n.BackupExportFailed, true)
			} else {
				w.backupStatus(i18n.BackupExported, false)
			}
		})
	}()
}

func (w *Window) importBackup() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Title: w.trNow(i18n.BackupFile), Filters: backupFilters})
	if err != nil || w.cb.CurrentConfig == nil {
		w.backupStatus(i18n.BackupImportFailed, true)
		return
	}
	if len(paths) == 0 {
		return
	}
	local := w.cb.CurrentConfig()
	go func() {
		b, err := app.LoadBackup(paths[0], local)
		if err != nil {
			w.win.Update(func() { w.backupStatus(i18n.BackupImportFailed, true) })
			return
		}
		present := map[int]bool{
			sectionGeneral: b.General != nil, sectionShortcuts: b.Shortcuts != nil,
			sectionCapture: b.Capture != nil, sectionPin: b.Pin != nil, sectionOutput: b.Output != nil,
			sectionModel: b.Models != nil, sectionSpeech: b.Speech != nil, sectionActions: b.Actions != nil,
		}
		var names []string
		for _, item := range backupItems {
			if present[item.idx] {
				names = append(names, w.trNow(item.labelKey))
			}
		}
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageQuestion, Message: w.trNow(i18n.BackupConfirm),
			Detail:  strings.Join(names, " · ") + "\n\n" + w.trNow(i18n.BackupConfirmDetail),
			Buttons: []string{w.trNow(i18n.BackupImport), w.trNow(i18n.ActionCancel)}, CancelButton: 1,
		})
		w.win.Update(func() {
			if err != nil {
				w.backupStatus(i18n.BackupImportFailed, true)
			} else if result.Button == 0 && w.section.Peek() == sectionBackup {
				w.stageBackup(b)
				w.backupStatus(i18n.BackupImported, false)
				if b.Models != nil && b.Models.DuplicatesRemoved {
					w.backupStatus(i18n.TranslateDuplicates, false)
				}
			}
		})
	}()
}

// Stage only the groups in the file. The ordinary Save path then validates
// the combined drafts, encrypts keys and re-registers shortcuts.
func (w *Window) stageBackup(b app.Backup) {
	if g := b.General; g != nil {
		w.langMode.Set(g.Language)
		w.appearance.Set(g.Appearance)
		w.launchAtLogin.Set(g.LaunchAtLogin)
		w.pinOpacity.Set(g.PinOpacity)
		w.pinFollowSpaces.Set(g.PinFollowSpaces)
	}
	if b.Shortcuts != nil {
		for _, f := range app.ShortcutFieldOrder {
			w.shortcuts[f].Set(toHotkeyDisplay(b.Shortcuts.Value(f)))
		}
		w.shortcutErr.Set("")
	}
	if b.Capture != nil {
		w.resetCaptureDraft(*b.Capture)
	}
	if b.Pin != nil {
		w.resetPinDraft(*b.Pin)
	}
	if b.Output != nil {
		w.resetOutputDraft(*b.Output)
	}
	if m := b.Models; m != nil {
		w.anthropicModel.Set(m.AnthropicModel)
		w.anthropicKey.Set("")
		w.deepLKey.Set("")
		w.resetProviderDrafts(m.Providers)
		w.providersErr.Set("")
		w.defaultTextModel.Set(m.DefaultTextModel)
		w.defaultVisionModel.Set(m.DefaultVisionModel)
		w.translationModels.Set(translationDrafts(m.TranslationModels))
		w.translateTarget.Set(m.TranslateTarget)
		w.ocrEngine.Set(m.OCREngine)
		w.translationEngines = m.TranslationEngines
	}
	if b.Speech != nil {
		w.speech = newSpeechDraft(*b.Speech)
	}
	if b.Actions != nil {
		w.resetActionDrafts(*b.Actions)
		w.actionsErr.Set("")
	}
}
