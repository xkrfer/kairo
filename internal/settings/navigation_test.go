package settings

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
)

func TestSettingsNavigation(t *testing.T) {
	var seen [sectionCount]bool
	pages := 0
	for _, group := range sidebarGroups {
		pages += len(group.pages)
		for _, page := range group.pages {
			for _, tab := range page.tabs {
				if seen[tab.idx] || pageFor(tab.idx).titleKey != page.titleKey {
					t.Fatalf("duplicate or misplaced section %d", tab.idx)
				}
				seen[tab.idx] = true
			}
		}
	}
	if pages != 15 {
		t.Fatalf("got %d sidebar pages, want 15", pages)
	}
	for idx, ok := range seen {
		if !ok {
			t.Fatalf("unreachable settings section %d", idx)
		}
	}
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	v := ui.NewTester(w.view, 920, 680)
	defer v.Close()
	click := func(label string, section int) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
		v.Advance(250 * time.Millisecond)
		if w.section.Peek() != section {
			t.Fatalf("%s opened %d, want %d", label, w.section.Peek(), section)
		}
	}
	click("权限", sectionPermissions)
	click("截屏", sectionCapture)
	if !v.HasText("选区边框") || v.HasText("模板名称") {
		t.Fatal("capture display tab should only show display settings")
	}
	click("背景模板", sectionTemplates)
	if !v.HasText("模板名称") || v.HasText("选区边框") {
		t.Fatal("background tab should only show template settings")
	}
	w.selectedTemplate.Set(w.templates[1].id)
	v.Frame()
	click("截屏显示", sectionCapture)
	w.goBack()
	v.Frame()
	if w.section.Peek() != sectionTemplates || !v.HasText(w.templates[1].name.Peek()) {
		t.Fatal("history did not restore the selected background template")
	}
	click("贴图与悬浮", sectionPin)
	click("实时悬浮", sectionLivePin)
	w.search.Set("渐变")
	v.Frame()
	click("背景模板", sectionTemplates)
	w.search.Set("")
	v.Frame()
	click("文字识别", sectionOCR)
	click("翻译", sectionTranslate)
	w.goBack()
	v.Frame()
	if w.section.Peek() != sectionOCR {
		t.Fatal("history did not restore OCR")
	}
	w.goForward()
	v.Frame()
	if w.section.Peek() != sectionTranslate {
		t.Fatal("history did not restore Translate")
	}
	w.search.Set("S3")
	v.Frame()
	click("图片上传", sectionUpload)
	w.search.Set("")
	v.Frame()
	click("输出", sectionOutput)
	click("模型", sectionModel)
	click("动作", sectionActions)
	click("语音朗读", sectionSpeech)
	w.search.Set("备份")
	v.Frame()
	click("备份", sectionBackup)
}

func TestSettingsTabKeyboardNavigation(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageEN
	w := newWindowState(cfg, Callbacks{})
	defer w.Close()
	w.navigate(sectionCapture)
	v := ui.NewTester(w.view, 920, 680)
	defer v.Close()
	if err := v.Click("Capture Display"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Key(0, ui.KeyRight)
	v.Frame()
	if got := w.section.Peek(); got != sectionTemplates {
		t.Fatalf("right arrow selected %d, want %d", got, sectionTemplates)
	}
	w.navigate(sectionPin)
	v.Frame()
	if err := v.Click("Pin"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Key(0, ui.KeyRight)
	v.Frame()
	if got := w.section.Peek(); got != sectionLivePin {
		t.Fatalf("right arrow selected %d, want %d", got, sectionLivePin)
	}
}
