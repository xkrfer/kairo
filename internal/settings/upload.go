package settings

import (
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
	endpoint, bucket, prefix, region, access, secret *ui.Signal[string]
}

func newUploadDraft(c upload.Config) uploadDraft {
	return uploadDraft{
		enabled:  ui.NewSignal(c.Enabled),
		endpoint: ui.NewSignal(c.S3.Endpoint), bucket: ui.NewSignal(c.S3.Bucket),
		prefix: ui.NewSignal(c.S3.Prefix), region: ui.NewSignal(c.S3.Region),
		access: ui.NewSignal(c.S3.AccessKey), secret: ui.NewSignal(c.S3.SecretKey),
	}
}

func (d uploadDraft) config() upload.Config {
	return upload.Config{
		Enabled: d.enabled.Peek(),
		S3: upload.S3Config{
			Endpoint: strings.TrimSpace(d.endpoint.Peek()), Bucket: strings.TrimSpace(d.bucket.Peek()),
			Prefix: strings.TrimSpace(d.prefix.Peek()), Region: strings.TrimSpace(d.region.Peek()),
			AccessKey: strings.TrimSpace(d.access.Peek()), SecretKey: strings.TrimSpace(d.secret.Peek()),
		},
	}
}

func (w *Window) validateUpload() bool {
	c := w.upload.config()
	if !c.Enabled || c.S3.Valid() {
		return true
	}
	key := i18n.SettingsUploadS3Invalid
	if c.S3.Bucket == "" || c.S3.AccessKey == "" || c.S3.SecretKey == "" {
		key = i18n.SettingsUploadS3Required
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
	})
	ui.Show(d.enabled, w.s3Settings)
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
