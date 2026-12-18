package settings

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/upload"
)

func TestUploadEditor(t *testing.T) {
	w := Window{ctx: t.Context(), bundle: i18n.NewManager("zh-CN", nil),
		upload:      newUploadDraft(upload.Config{}),
		saveIsError: ui.NewSignal(false), saveStatus: ui.NewSignal(""),
	}
	v := ui.NewTester(func() {
		theme.Apply()
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(w.uploadSection)
	}, 620, 540)
	defer v.Close()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if v.HasText("检查脚本") || !w.validateUpload() {
		t.Fatal("disabled uploads need no script")
	}
	click("启用图片上传")
	if w.validateUpload() {
		t.Fatal("enabled upload saved without a script")
	}
	click("填入示例")
	if !w.validateUpload() {
		t.Fatal("example script failed validation")
	}
	click("检查脚本")
	const ok = "脚本检查通过 · POST  example.com"
	deadline := time.Now().Add(2 * time.Second)
	for !v.HasText(ok) && time.Now().Before(deadline) {
		v.Frame()
	}
	if !v.HasText(ok) {
		t.Fatal(v.Texts())
	}
	w.upload.script.Set(upload.ExampleScript + "\n// edit")
	v.Frame()
	if v.HasText(ok) {
		t.Fatal("previous result survived an edit")
	}
	click("启用图片上传")
	if v.HasText("检查脚本") || w.upload.script.Peek() != upload.ExampleScript+"\n// edit" {
		t.Fatal("disabling should hide the editor but keep the draft")
	}
}

func TestUploadProviderSwitchAndCredentials(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	cfg.Upload = upload.Config{Enabled: true, Script: upload.ExampleScript}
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
	if !v.HasText("检查脚本") || !w.validateUpload() {
		t.Fatal("legacy configuration did not open the custom editor")
	}
	click("自定义（moejs）")
	click("S3")
	if v.HasText("检查脚本") || !v.HasText("存储桶") || w.validateUpload() {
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
	click("S3")
	click("自定义（moejs）")
	if !v.HasText("检查脚本") || d.config().Script != cfg.Upload.Script {
		t.Fatal("custom script was lost switching providers")
	}
	click("自定义（moejs）")
	click("S3")
	if d.config() != before {
		t.Fatal("S3 settings were lost switching providers")
	}
	d.endpoint.Set("https://another.example")
	v.Frame()
	if d.access.Peek() != "" || d.secret.Peek() != "" || w.validateUpload() {
		t.Fatal("credentials followed a changed endpoint")
	}
	click("启用图片上传")
	if !w.validateUpload() || v.HasExactText("存储桶") || d.config().S3.Bucket != before.S3.Bucket {
		t.Fatal("disabled upload should hide the editor and retain settings")
	}
}
