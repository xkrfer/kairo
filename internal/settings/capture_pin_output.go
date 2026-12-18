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
)

func (w *Window) resetCaptureDraft(c app.CaptureConfig) {
	w.templates = newTemplateDrafts(c.Templates)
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
						return "自动 (-1)"
					}
					return fmt.Sprintf("%d%%", v)
				}
				return fmt.Sprintf("%d%s", v, suffix)
			}).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(theme.TokensOf().Text), s.SingleLine(true))
		})
	})
}

func stepperButtons(sig *ui.Signal[int], minV, maxV, step int, value func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		btn := func(svg *ui.SVG, delta int) {
			ui.ButtonBase().Style(
				s.Width(24), s.Height(24), s.Radius(6),
				s.Background(tk.BgLayout),
				s.BorderWidth(1), s.BorderColor(surfaceCardBorder(tk)),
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
				ui.Icon(svg).Style(s.FontSize(12), s.TextColor(tk.Text))
			})
		}
		btn(lucide.Minus(), -step)
		value()
		btn(lucide.Plus(), step)
	})
}

func (w *Window) rowDivider() {
	tk := theme.TokensOf()
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tk.Split))
}

func (w *Window) plainRow(title, desc string, control func()) {
	tk := theme.TokensOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(11, 14), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.SingleLine(true))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(tk.TextTertiary))
			}
		})
		if control != nil {
			control()
		}
	})
}

func (w *Window) plainHeader(title string) {
	tk := theme.TokensOf()
	ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(tk.Text), s.Padding(0, 4, 6, 4))
}

func (w *Window) smallButton(label string, onClick func()) {
	tk := theme.TokensOf()
	ui.ButtonBase().Style(
		s.Height(26), s.Padding(0, 10), s.Radius(6),
		s.Background(tk.BgLayout),
		s.BorderWidth(1), s.BorderColor(surfaceCardBorder(tk)),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.NoShrink(true),
		s.Hover(s.Background(tk.FillTertiary)),
		s.Pressed(s.Scale(0.96)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(tk.Text), s.SingleLine(true))
	})
}

func (w *Window) captureSection() {
	w.plainHeader("截屏显示")
	w.settingsCard(func() {
		w.plainRow("边框宽度", "选区外框线条粗细（像素）。", func() {
			w.intStepper(w.capBorderWidth, 1, 6, 1, " px")
		})
		w.rowDivider()
		w.plainRow("遮罩不透明度", "选区外暗幕浓度，0% 为全透明。", func() {
			w.intStepper(w.capMaskOpacity, 0, 80, 5, "%")
		})
		w.rowDivider()
		w.plainRow("显示锚点", "在选区四角与四边中点显示调节锚点。", func() {
			choice.Switch(w.capShowAnchors, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("显示全屏十字线", "框选前在鼠标位置显示贯穿全屏的对齐参考线。", func() {
			choice.Switch(w.capCrosshairLines, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("放大镜显示快捷键提示", "在放大镜底部显示复制、贴色卡与格式切换提示。", func() {
			choice.Switch(w.capShowHints, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow(w.tr(i18n.RawHistory), w.tr(i18n.RawHistoryHint), func() { choice.Switch(w.capHistory, choice.SwitchProps{Size: theme.Small}) })
		w.rowDivider()
		w.plainRow(w.tr(i18n.ImageBudget), "", func() { w.intStepper(w.capHistoryMiB, 32, 512, 32, " MiB") })
	})

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		w.smallButton("恢复默认", func() {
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
	w.templateSection()
}

func (w *Window) pinSection() {
	w.plainHeader("显示")
	w.settingsCard(func() {
		w.plainRow("窗口阴影", "为置顶贴图窗口显示柔和阴影。", func() {
			choice.Switch(w.pinShadow, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("默认不透明度", "新建贴图的初始不透明度。", func() {
			tk := theme.TokensOf()
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(130)).Children(func() {
					choice.Slider(w.pinOpacity, choice.SliderProps{Min: 0.2, Max: 1.0, Step: 0.05})
				})
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(w.pinOpacity.Get()*100+0.5))
				}).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.MinWidth(38))
			})
		})
		w.rowDivider()
		w.plainRow("最大窗口尺寸", "单张贴图允许的最大边长（像素）。", func() {
			w.intStepper(w.pinMaxSize, 1000, 24000, 1000, " px")
		})
		w.rowDivider()
		w.plainRow("快速缩略图大小", "双击折叠贴图后的缩略图边长。", func() {
			w.intStepper(w.pinThumbnailSize, 32, 160, 10, " px")
		})
	})

	w.plainHeader("行为")
	w.settingsCard(func() {
		w.plainRow("固定到所有虚拟桌面", "切换 macOS 桌面空间时保持贴图跟随显示。", func() {
			choice.Switch(w.pinFollowSpaces, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("使用截屏时的位置", "贴图创建时默认定位在原截图区域位置。", func() {
			choice.Switch(w.pinUseCapturePos, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("鼠标滚轮缩放以指针为中心", "缩放贴图时锚定当前指针所在像素。", func() {
			choice.Switch(w.pinZoomAtCursor, choice.SwitchProps{Size: theme.Small})
		})
	})

	w.plainHeader("文字转图片")
	w.settingsCard(func() {
		w.plainRow("启用文字转图片", "剪贴板为纯文本时，贴图自动渲染为文字卡片。", func() {
			choice.Switch(w.pinTextToImage, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("忽略 HTML 格式", "转换剪贴板内容时仅保留纯文本。", func() {
			choice.Switch(w.pinIgnoreHTML, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow("页边距", "文字卡片内容四周边距。", func() {
			w.intStepper(w.pinTextPadding, 4, 40, 2, " px")
		})
		w.rowDivider()
		w.plainRow("图片最大宽度", "超过宽度时自动换行。", func() {
			w.intStepper(w.pinTextMaxWidth, 240, 1400, 40, " px")
		})
		w.rowDivider()
		w.plainRow("字号", "文字卡片默认字号。", func() {
			w.intStepper(w.pinTextFontSize, 10, 32, 1, " pt")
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

	w.plainHeader("文件与手动保存")
	w.settingsCard(func() {
		w.plainRow(w.tr(i18n.Watermark), w.tr(i18n.WatermarkHint), func() {
			ui.Box().Style(s.Width(230)).Children(func() {
				field.Input(w.outWatermark, field.InputProps{
					Placeholder: w.tr(i18n.WatermarkPlaceholder),
				}).Style(s.FontSize(12.5))
			})
		})
		w.rowDivider()
		w.plainRow("图像质量", "JPEG / HEIC 导出质量（-1 表示自动高质量）。", func() {
			w.intStepper(w.outImageQuality, -1, 100, 5, "quality")
		})
		w.rowDivider()
		ui.Column().Style(s.Width(s.Fill), s.Padding(11, 14), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("文件名模板").Style(s.FontSize(13), s.FontWeight(500), s.TextColor(tk.Text), s.Width(84), s.NoShrink(true))
				ui.Box().Style(s.Grow(1)).Children(func() {
					field.Input(w.outFilenameTemplate, field.InputProps{
						Placeholder: "Kairo_$yyyy-MM-dd_HH-mm-ss$.png",
					}).Style(s.FontSize(12.5))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("预览").Style(s.FontSize(12), s.TextColor(tk.TextTertiary), s.Width(84), s.NoShrink(true))
				ui.Text(func() string {
					return app.FormatSaveFilename(w.outFilenameTemplate.Get(), time.Now())
				}).Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.Grow(1), s.SingleLine(true))
			})
		})
		w.rowDivider()
		w.plainRow("记住上一次使用的图片扩展名", "下次打开「另存为」时自动沿用上次选择的 PNG/JPEG/HEIC 格式。", func() {
			choice.Switch(w.outRememberLastFormat, choice.SwitchProps{Size: theme.Small})
		})
	})

	w.plainHeader("保存与自动保存")
	w.settingsCard(func() {
		w.plainRow("保存后显示通知", "保存完成后在菜单栏给出状态提示。", func() {
			choice.Switch(w.outShowNotification, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		w.plainRow(w.trNow(i18n.ScreenshotCard), "", func() { choice.Switch(w.outShowCard, choice.SwitchProps{Size: theme.Small}) })
		w.rowDivider()
		w.plainRow(w.trNow(i18n.AdaptiveClipboard), w.trNow(i18n.AdaptiveClipboardHint), func() {
			choice.Switch(w.outAdaptiveClipboard, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		ui.Column().Style(s.Width(s.Fill), s.Padding(11, 14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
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
		w.plainRow("复制截图时自动保存", "点击复制截图的同时自动留存一份副本到下方目录。", func() {
			choice.Switch(w.outAutoSaveEnabled, choice.SwitchProps{Size: theme.Small})
		})
		w.rowDivider()
		ui.Column().Style(s.Width(s.Fill), s.Padding(11, 14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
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

	w.plainHeader("配置文件存储位置")
	w.settingsCard(func() {
		cfgPath, _ := app.ConfigPath()
		ui.Column().Style(s.Width(s.Fill), s.Padding(11, 14), s.Gap(8)).Children(func() {
			ui.Text(cfgPath).Selectable().Style(s.FontSize(12), s.TextColor(tk.TextSecondary), s.SingleLine(true))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				w.smallButton("打开所在文件夹", func() {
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
