package settings

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/bridge"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/spacing"
)

func (w *Window) resetCaptureDraft(c app.CaptureConfig) {
	w.templates = newTemplateDrafts(c.Templates)
	w.selectedTemplate = ui.NewSignal(w.templates[0].id)
	w.capBorderWidth = ui.NewSignal(c.BorderWidth)
	w.capMaskOpacity = ui.NewSignal(c.MaskOpacity)
	w.capShowAnchors = ui.NewSignal(c.ShowAnchors)
	w.capCrosshairLines = ui.NewSignal(c.CrosshairLines)
	w.capShowHints = ui.NewSignal(c.ShowHints)
	w.capHistory = ui.NewSignal(!c.DisableHistory)
	w.capHistoryMiB = ui.NewSignal(c.HistoryMiB)
}

func (w *Window) resetPinDraft(p app.PinConfig) {
	w.pinShadow = ui.NewSignal(p.Shadow)
	w.pinMaxSize = ui.NewSignal(p.MaxSize)
	w.pinThumbnailSize = ui.NewSignal(p.ThumbnailSize)
	w.pinUseCapturePos = ui.NewSignal(p.UseCapturePos)
	w.pinZoomAtCursor = ui.NewSignal(p.ZoomAtCursor)
	w.pinTextToImage = ui.NewSignal(p.TextToImage)
	w.pinIgnoreHTML = ui.NewSignal(p.IgnoreHTML)
	w.pinTextPadding = ui.NewSignal(p.TextPadding)
	w.pinTextMaxWidth = ui.NewSignal(p.TextMaxWidth)
	w.pinTextFontSize = ui.NewSignal(p.TextFontSize)
}

func (w *Window) resetOutputDraft(o app.OutputConfig) {
	w.outImageQuality = ui.NewSignal(o.ImageQuality)
	w.outFilenameTemplate = ui.NewSignal(o.FilenameTemplate)
	w.outWatermark = ui.NewSignal(o.Watermark)
	w.outRememberLastFormat = ui.NewSignal(o.RememberLastFormat)
	w.outLastFormat = ui.NewSignal(o.LastFormat)
	w.outQuickSaveDir = ui.NewSignal(o.QuickSaveDir)
	w.outShowNotification = ui.NewSignal(o.ShowNotification)
	w.outShowCard = ui.NewSignal(o.ShowCard)
	w.outAdaptiveClipboard = ui.NewSignal(o.AdaptiveClipboard)
	w.outAutoSaveEnabled = ui.NewSignal(o.AutoSaveEnabled)
	w.outAutoSaveDir = ui.NewSignal(o.AutoSaveDir)
}

func (w *Window) intStepper(sig *ui.Signal[int], minV, maxV, step int, suffix string) {
	stepperButtons(sig, minV, maxV, step, func() {
		ui.Box().Style(s.MinWidth(52), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(func() string {
				v := sig.Get()
				if suffix == "quality" {
					if v <= 0 {
						return "自动"
					}
					return fmt.Sprintf("%d%%", v)
				}
				return fmt.Sprintf("%d%s", v, suffix)
			}).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.FontFeatures("tnum"), s.SingleLine(true))
		})
	})
}

func stepperButtons(sig *ui.Signal[int], minV, maxV, step int, value func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		btn := func(svg *ui.SVG, delta int) {
			ui.ButtonBase().Style(
				s.Width(24), s.Height(24), s.Radius(6),
				s.Background(s.Transparent),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(tk.FillTertiary)),
				s.Pressed(s.Scale(0.92)),
			).OnClick(func() {
				next := sig.Peek() + delta
				if next < minV {
					next = minV
				}
				if next > maxV {
					next = maxV
				}
				sig.Set(next)
			}).Children(func() {
				ui.Icon(svg).Style(s.FontSize(12), s.TextColor(tk.TextSecondary))
			})
		}
		btn(lucide.Minus(), -step)
		value()
		btn(lucide.Plus(), step)
	})
}

func (w *Window) rowDivider() {
	w.cardDivider()
}

func (w *Window) plainRow(title, desc string, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(tk.TextSecondary))
			}
		})
		if control != nil {
			control()
		}
	})
}

func (w *Window) plainHeader(title string) {
	tk := theme.TokensOf()
	ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(tk.TextSecondary), s.Padding(0, 0, spacing.Related, 0))
}

func (w *Window) smallButton(label string, onClick func()) {
	w.ghostTextAction(nil, func() string { return label }, false, tcActionBtnWidth, onClick)
}

func (w *Window) captureSection() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.settingsCard(func() {
			w.settingRow(i18n.SettingsCaptureBorder, "", func() {
				w.intStepper(w.capBorderWidth, 1, 6, 1, " px")
			})
			w.rowDivider()
			w.settingRow(i18n.SettingsCaptureMask, "", func() {
				w.intStepper(w.capMaskOpacity, 0, 80, 5, "%")
			})
			w.rowDivider()
			w.settingRow(i18n.SettingsCaptureAnchors, "", func() {
				choice.Switch(w.capShowAnchors, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.settingRow(i18n.SettingsCaptureCrosshair, "", func() {
				choice.Switch(w.capCrosshairLines, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.settingRow(i18n.SettingsCaptureHints, "", func() {
				choice.Switch(w.capShowHints, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.settingRow(i18n.RawHistory, i18n.RawHistoryHint, func() { choice.Switch(w.capHistory, choice.SwitchProps{Size: theme.Small}) })
			ui.Show(w.capHistory, func() {
				w.rowDivider()
				w.settingRow(i18n.ImageBudget, "", func() { w.intStepper(w.capHistoryMiB, 32, 512, 32, " MiB") })
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(spacing.Related, 0, 0, 0)).Children(func() {
			w.smallButton(w.tr(i18n.SettingsShortcutsReset), func() {
				def := app.DefaultCaptureConfig()
				w.capBorderWidth.Set(def.BorderWidth)
				w.capMaskOpacity.Set(def.MaskOpacity)
				w.capShowAnchors.Set(def.ShowAnchors)
				w.capCrosshairLines.Set(def.CrosshairLines)
				w.capShowHints.Set(def.ShowHints)
				w.capHistory.Set(!def.DisableHistory)
				w.capHistoryMiB.Set(def.HistoryMiB)
			})
		})
	})
}

func (w *Window) pinSection() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("显示")
		w.settingsCard(func() {
			w.plainRow("窗口阴影", "", func() {
				choice.Switch(w.pinShadow, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow("默认不透明度", "", func() {
				tk := theme.TokensOf()
				ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
					choice.Slider(w.pinOpacity, choice.SliderProps{Min: 0.2, Max: 1.0, Step: 0.05}).Style(s.Grow(1))
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(w.pinOpacity.Get()*100+0.5))
					}).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Width(34), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
				})
			})
			w.rowDivider()
			w.plainRow("最大尺寸", "", func() {
				w.intStepper(w.pinMaxSize, 1000, 24000, 1000, " px")
			})
			w.rowDivider()
			w.plainRow("折叠缩略图大小", "", func() {
				w.intStepper(w.pinThumbnailSize, 32, 160, 10, " px")
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("行为")
		w.settingsCard(func() {
			w.plainRow("固定到所有桌面空间", "", func() {
				choice.Switch(w.pinFollowSpaces, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow("沿用截屏位置", "", func() {
				choice.Switch(w.pinUseCapturePos, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow("以鼠标为中心缩放", "", func() {
				choice.Switch(w.pinZoomAtCursor, choice.SwitchProps{Size: theme.Small})
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("文字卡片")
		w.settingsCard(func() {
			w.plainRow("纯文本自动转为图片贴图", "", func() {
				choice.Switch(w.pinTextToImage, choice.SwitchProps{Size: theme.Small})
			})
			ui.Show(w.pinTextToImage, func() {
				w.rowDivider()
				w.plainRow("忽略 HTML 格式", "", func() {
					choice.Switch(w.pinIgnoreHTML, choice.SwitchProps{Size: theme.Small})
				})
				w.rowDivider()
				w.plainRow("页边距", "", func() {
					w.intStepper(w.pinTextPadding, 4, 40, 2, " px")
				})
				w.rowDivider()
				w.plainRow("最大宽度", "", func() {
					w.intStepper(w.pinTextMaxWidth, 240, 1400, 40, " px")
				})
				w.rowDivider()
				w.plainRow("字号", "", func() {
					w.intStepper(w.pinTextFontSize, 10, 32, 1, " pt")
				})
			})
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		w.smallButton("恢复默认", func() {
			def := app.DefaultPinConfig()
			w.pinOpacity.Set(1.0)
			w.pinFollowSpaces.Set(true)
			w.pinShadow.Set(def.Shadow)
			w.pinMaxSize.Set(def.MaxSize)
			w.pinThumbnailSize.Set(def.ThumbnailSize)
			w.pinUseCapturePos.Set(def.UseCapturePos)
			w.pinZoomAtCursor.Set(def.ZoomAtCursor)
			w.pinTextToImage.Set(def.TextToImage)
			w.pinIgnoreHTML.Set(def.IgnoreHTML)
			w.pinTextPadding.Set(def.TextPadding)
			w.pinTextMaxWidth.Set(def.TextMaxWidth)
			w.pinTextFontSize.Set(def.TextFontSize)
		})
	})
}

func (w *Window) outputSection() {
	tk := theme.TokensOf()

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("文件与格式")
		w.settingsCard(func() {
			w.plainRow(w.tr(i18n.Watermark), w.tr(i18n.WatermarkHint), func() {
				ui.Box().Style(s.Width(tcControlWidth)).Children(func() {
					field.Input(w.outWatermark, field.InputProps{
						Placeholder: w.tr(i18n.WatermarkPlaceholder),
						Size:        theme.Small,
					}).Style(s.Width(s.Fill))
				})
			})
			w.rowDivider()
			w.plainRow("导出画质", "适用于 JPEG 与 HEIC", func() {
				w.intStepper(w.outImageQuality, -1, 100, 5, "quality")
			})
			w.rowDivider()
			serviceRowWithHint("文件名模板", app.FormatSaveFilename(w.outFilenameTemplate.Get(), time.Now()), func() {
				field.Input(w.outFilenameTemplate, field.InputProps{
					Placeholder: "Kairo_$yyyy-MM-dd_HH-mm-ss$.png",
					Size:        theme.Small,
				}).Style(s.Width(s.Fill))
			})
			w.rowDivider()
			w.plainRow("记住上次保存格式", "", func() {
				choice.Switch(w.outRememberLastFormat, choice.SwitchProps{Size: theme.Small})
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("保存与剪贴板")
		w.settingsCard(func() {
			w.plainRow("保存后提示", "", func() {
				choice.Switch(w.outShowNotification, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			w.plainRow(w.trNow(i18n.ScreenshotCard), "", func() { choice.Switch(w.outShowCard, choice.SwitchProps{Size: theme.Small}) })
			w.rowDivider()
			w.plainRow(w.trNow(i18n.AdaptiveClipboard), w.trNow(i18n.AdaptiveClipboardHint), func() {
				choice.Switch(w.outAdaptiveClipboard, choice.SwitchProps{Size: theme.Small})
			})
			w.rowDivider()
			ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("默认保存目录").Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.Grow(1))
					w.smallButton("打开文件夹", func() {
						dir := w.outQuickSaveDir.Peek()
						go func() { _ = bridge.RevealInFinder(context.Background(), dir) }()
					})
					w.smallButton("更改文件夹", func() {
						cur := w.outQuickSaveDir.Peek()
						go func() {
							picked, err := bridge.PickDirectory(context.Background(), cur)
							if err == nil && picked != "" {
								mygo.RunOnMain(func() { w.outQuickSaveDir.Set(picked) })
							}
						}()
					})
				})
				ui.Text(func() string {
					return filepath.Join(w.outQuickSaveDir.Get(), app.FormatSaveFilename(w.outFilenameTemplate.Get(), time.Now()))
				}).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true))
			})
			w.rowDivider()
			w.plainRow("复制截图时自动保存", "", func() {
				choice.Switch(w.outAutoSaveEnabled, choice.SwitchProps{Size: theme.Small})
			})
			ui.Show(w.outAutoSaveEnabled, func() {
				w.rowDivider()
				ui.Column().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text("自动保存目录").Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.Grow(1))
						w.smallButton("打开文件夹", func() {
							dir := w.outAutoSaveDir.Peek()
							go func() { _ = bridge.RevealInFinder(context.Background(), dir) }()
						})
						w.smallButton("更改文件夹", func() {
							cur := w.outAutoSaveDir.Peek()
							go func() {
								picked, err := bridge.PickDirectory(context.Background(), cur)
								if err == nil && picked != "" {
									mygo.RunOnMain(func() { w.outAutoSaveDir.Set(picked) })
								}
							}()
						})
					})
					ui.Text(w.outAutoSaveDir).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary), s.SingleLine(true))
				})
			})
		})
	})

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w.plainHeader("配置文件")
		w.settingsCard(func() {
			cfgPath, _ := app.ConfigPath()
			ui.Row().Style(s.Width(s.Fill), s.Padding(tcCardPadY, tcCardPadX), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(cfgPath).Selectable().Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				w.smallButton("在访达中显示", func() {
					if cfgPath != "" {
						go func() { _ = bridge.RevealInFinder(context.Background(), cfgPath) }()
					}
				})
			})
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		w.smallButton("恢复默认", func() {
			def := app.DefaultOutputConfig()
			w.outImageQuality.Set(def.ImageQuality)
			w.outFilenameTemplate.Set(def.FilenameTemplate)
			w.outWatermark.Set(def.Watermark)
			w.outRememberLastFormat.Set(def.RememberLastFormat)
			w.outLastFormat.Set(def.LastFormat)
			w.outQuickSaveDir.Set(def.QuickSaveDir)
			w.outShowNotification.Set(def.ShowNotification)
			w.outShowCard.Set(def.ShowCard)
			w.outAdaptiveClipboard.Set(def.AdaptiveClipboard)
			w.outAutoSaveEnabled.Set(def.AutoSaveEnabled)
			w.outAutoSaveDir.Set(def.AutoSaveDir)
		})
	})
}
