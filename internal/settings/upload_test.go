package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/upload"
)

func TestUploadS3SettingsAndCredentials(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionOutput)
	v := ui.NewTester(w.view, 920, 680)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if v.HasText("启用图片上传") {
		t.Fatal("upload controls still appear under output")
	}
	w.search.Set("S3")
	v.Frame()
	click("图片上传")
	if v.HasExactText("存储桶") || !w.validateUpload() {
		t.Fatal("disabled uploads need no S3 configuration")
	}
	click("启用图片上传")
	if !v.HasText("存储桶") || w.validateUpload() {
		t.Fatal("missing S3 credentials should block saving")
	}
	d := w.upload
	d.endpoint.Set("https://storage.example")
	v.Frame()
	d.bucket.Set(" screenshots ")
	d.prefix.Set("/工作/shots/")
	d.access.Set("test-id")
	d.secret.Set("test-only")
	v.Frame()
	if !v.HasText("路径预览　工作/shots/Kairo-<UUID>.png") || !w.validateUpload() || d.config().S3.Bucket != "screenshots" {
		t.Fatal("S3 form or preview did not accept the configured destination")
	}
	before := d.config()
	d.endpoint.Set("https://another.example")
	v.Frame()
	if d.access.Peek() != "" || d.secret.Peek() != "" || w.validateUpload() {
		t.Fatal("credentials followed a changed endpoint")
	}
	click("启用图片上传")
	if !w.validateUpload() || v.HasExactText("存储桶") || d.config().S3.Bucket != before.S3.Bucket {
		t.Fatal("disabled upload should hide the editor and retain settings")
	}
	if (upload.Config{Enabled: true, S3: before.S3}).Ready() != true {
		t.Fatal("expected valid S3 config to be ready")
	}
}
