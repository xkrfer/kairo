package settings

import (
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/upload"
)

type uploadDraft struct {
	enabled                                          *ui.Signal[bool]
	provider, script                                 *ui.Signal[string]
	endpoint, bucket, prefix, region, access, secret *ui.Signal[string]
}

func newUploadDraft(c upload.Config) uploadDraft {
	if c.Provider == "" {
		c.Provider = upload.Custom
	}
	return uploadDraft{
		enabled: ui.NewSignal(c.Enabled), provider: ui.NewSignal(c.Provider), script: ui.NewSignal(c.Script),
		endpoint: ui.NewSignal(c.S3.Endpoint), bucket: ui.NewSignal(c.S3.Bucket),
		prefix: ui.NewSignal(c.S3.Prefix), region: ui.NewSignal(c.S3.Region),
		access: ui.NewSignal(c.S3.AccessKey), secret: ui.NewSignal(c.S3.SecretKey),
	}
}

func (d uploadDraft) config() upload.Config {
	return upload.Config{
		Enabled: d.enabled.Peek(), Provider: d.provider.Peek(), Script: d.script.Peek(),
		S3: upload.S3Config{
			Endpoint: strings.TrimSpace(d.endpoint.Peek()), Bucket: strings.TrimSpace(d.bucket.Peek()),
			Prefix: strings.TrimSpace(d.prefix.Peek()), Region: strings.TrimSpace(d.region.Peek()),
			AccessKey: strings.TrimSpace(d.access.Peek()), SecretKey: strings.TrimSpace(d.secret.Peek()),
		},
	}
}

func (w *Window) validateUpload() bool {
	c := w.upload.config()
	if !c.Enabled {
		return true
	}
	key := i18n.SettingsUploadInvalid
	if c.Provider == upload.S3 {
		if c.S3.Valid() {
			return true
		}
		key = i18n.SettingsUploadS3Invalid
		if c.S3.Bucket == "" || c.S3.AccessKey == "" || c.S3.SecretKey == "" {
			key = i18n.SettingsUploadS3Required
		}
	} else if c.Provider == upload.Custom && upload.Valid(c.Script) {
		return true
	}
	w.saveIsError.Set(true)
	w.saveStatus.Set(w.trNow(key))
	return false
}

func (w *Window) uploadSection() {
	d := w.upload
	w.settingsCard(func() {
		w.settingRow(i18n.SettingsUploadEnable, i18n.SettingsUploadDesc, func() {
			choice.Switch(d.enabled, choice.SwitchProps{Size: theme.Small}).Label(w.tr(i18n.SettingsUploadEnable))
		})
		ui.Show(d.enabled, func() {
			w.cardDivider()
			serviceRow(w.tr(i18n.SettingsUploadProvider), func() {
				w.compactSelect(d.provider, func() []field.SelectOption {
					return []field.SelectOption{
						{Value: upload.Custom, Label: w.tr(i18n.SettingsUploadCustom)},
						{Value: upload.S3, Label: "S3"},
					}
				}, nil, s.Fill)
			})
		})
	})
	ui.Show(d.enabled, func() {
		ui.DynamicOn(d.provider.Get, func(provider string) {
			switch provider {
			case upload.Custom:
				w.uploadEditor()
			case upload.S3:
				w.s3Settings()
			}
		})
	})
}

func (w *Window) s3Settings() {
	d := w.upload
	clearKeyOnEndpointChange(d.endpoint, d.access)
	clearKeyOnEndpointChange(d.endpoint, d.secret)
	w.settingsCard(func() {
		input := func(label string, sig *ui.Signal[string], placeholder, hint string) {
			serviceRowWithHint(label, hint, func() {
				field.Input(sig, field.InputProps{Size: theme.Small, Placeholder: placeholder}).Label(label).Style(s.MinWidth(0))
			})
			w.cardDivider()
		}
		input(w.tr(i18n.SettingsUploadEndpoint), d.endpoint, "https://<account>.r2.cloudflarestorage.com", w.tr(i18n.SettingsUploadEndpointHint))
		input(w.tr(i18n.SettingsUploadBucket), d.bucket, w.tr(i18n.SettingsUploadBucketName), "")
		input(w.tr(i18n.SettingsUploadPrefix), d.prefix, w.tr(i18n.SettingsUploadOptional), w.tr(i18n.SettingsUploadPrefixHint))
		input(w.tr(i18n.SettingsUploadRegion), d.region, w.tr(i18n.SettingsUploadRegionHint), "")
		input("Access Key", d.access, "AKIA…", "")
		serviceRow("Secret", func() {
			field.InputPassword(d.secret, field.InputProps{Size: theme.Small, Placeholder: "Secret Access Key"}).Label("Secret").Style(s.MinWidth(0))
		})
	})
	ui.Text(func() string {
		return w.bundle.TFReactive(i18n.SettingsUploadPath, upload.ObjectKey(d.prefix.Get(), "Kairo-<UUID>.png"))
	}).Style(s.FontSize(12), s.TextColor(theme.TokensOf().TextSecondary))
}

func (w *Window) uploadEditor() {
	tk := theme.TokensOf()
	message := ui.NewSignal("")
	failed := ui.NewSignal(false)
	var cancel context.CancelFunc
	reset := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		message.Set("")
	}
	ui.OnCleanup(reset)
	ui.Watch(w.upload.script.Get, func(string, string) { reset() })
	check := func() {
		reset()
		source := w.upload.script.Peek()
		ctx, stop := context.WithCancel(w.ctx)
		cancel = stop
		post := ui.Current().Post
		go func() {
			preview, err := upload.Check(ctx, source)
			post(func() {
				if ctx.Err() != nil {
					return
				}
				stop()
				cancel = nil
				failed.Set(err != nil)
				switch {
				case err == nil:
					message.Set(w.bundle.TF(i18n.SettingsUploadChecked, preview))
				case errors.Is(err, upload.ErrRequest):
					message.Set(w.trNow(i18n.SettingsUploadRequestError))
				case errors.Is(err, context.DeadlineExceeded):
					message.Set(w.trNow(i18n.SettingsCheckTimeout))
				default:
					message.Set(w.trNow(i18n.SettingsUploadRunError))
				}
			})
		}()
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(w.tr(i18n.SettingsUploadScript)).Style(s.Grow(1), s.FontSize(12.5), s.FontWeight(600), s.TextColor(tk.TextSecondary))
			w.smallButton(w.tr(i18n.SettingsUploadExample), func() { w.upload.script.Set(upload.ExampleScript) })
			w.smallButton(w.tr(i18n.SettingsUploadCheck), check)
		})
		field.TextArea(w.upload.script, field.TextAreaProps{MinRows: 8, MaxRows: 18, Placeholder: upload.ExampleScript}).Label(w.tr(i18n.SettingsUploadScript)).Style(s.Width(s.Fill), s.Font("monospace"), s.FontSize(12))
		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Text(message).Style(s.FontSize(11.5), s.TextColor(func() s.Color {
				if failed.Get() {
					return tk.TextSecondary
				}
				return tk.Primary
			}))
		})
		ui.Text(w.tr(i18n.SettingsUploadHint)).Style(s.FontSize(11.5), s.LineHeight(1.45), s.TextColor(tk.TextTertiary))
	})
}
