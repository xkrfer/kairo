package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestToolbarSearchEncodesSelection(t *testing.T) {
	const text = " 日本語 &x=bad#fragment\n? + https://example.org"
	u, err := url.Parse(selectionSearch(text))
	if err != nil || u.Scheme != "https" || u.Host != "www.google.com" || len(u.Query()) != 1 || u.Query().Get("q") != text || u.Fragment != "" {
		t.Fatal("selection was not passed as a single search query")
	}
}

func TestCaptionSettingsPersistWithoutExposingKey(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.SelectionToolbar || cfg.Captions.Polish || cfg.Captions.Style.Mode != "both" {
		t.Fatal("unexpected opt-in defaults")
	}
	cfg.SelectionToolbar = true
	cfg.Captions.ASR.APIKey = "sample-speech-credential"
	cfg.Captions.Style.Opacity = 0
	cfg.Captions.Style.Mode = "original"
	cfg.Captions.Application = "org.example.video"
	cfg.Shortcuts.CaptionLock = "Alt+Shift+K"
	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfigFrom(path)
	if err != nil || got.Captions != cfg.Captions || !got.SelectionToolbar || got.Shortcuts.CaptionLock != cfg.Shortcuts.CaptionLock {
		t.Fatal("caption preferences did not round trip", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := json.Marshal(NewBackup(cfg, nil))
	if err != nil || bytes.Contains(data, []byte(cfg.Captions.ASR.APIKey)) || bytes.Contains(backup, []byte(cfg.Captions.ASR.APIKey)) {
		t.Fatal("plaintext recognition credential")
	}
	if err := os.WriteFile(path, bytes.ReplaceAll(data, []byte("api.openai.com"), []byte("other.example")), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadConfigFrom(path)
	if err != nil || got.Captions.ASR.APIKey != "" {
		t.Fatal("changed endpoint inherited the previous credential")
	}
}

func TestCaptionServicesIndependent(t *testing.T) {
	var edits, translations atomic.Int32
	server := func(count *atomic.Int32, model, want, reply string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			var req struct {
				Model    string
				Messages []struct{ Content string }
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model || len(req.Messages) != 2 || req.Messages[1].Content != want || !strings.Contains(req.Messages[0].Content, map[string]string{"translator": "from ja", "editor": "custom terms"}[model]) {
				t.Error("incorrect caption request", model)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", reply)
		}))
		t.Cleanup(s.Close)
		return s
	}
	edit := server(&edits, "editor", "Tokyo", "東京")
	trans := server(&translations, "translator", "東京", "东京")
	c := &Coordinator{aiHTTP: edit.Client()}
	cfg := DefaultConfig()
	cfg.Providers = []AIProvider{{ID: "a", BaseURL: edit.URL, Type: ProviderOpenAI, Models: []ProviderModel{{ID: "editor"}}}, {ID: "b", BaseURL: trans.URL, Type: ProviderOpenAI, Models: []ProviderModel{{ID: "translator"}}}}
	cfg.TranslationModels = []TranslationModel{{ModelRef: SystemDictionary, Enabled: true}, {ModelRef: "b/translator", Enabled: true}}
	cc := &cfg.Captions
	cc.ASR.Language = "ja"
	cc.PolishModel = "a/editor"
	cc.Prompt = "custom terms"
	ctx := context.Background()
	for _, polish := range []bool{false, true} {
		for _, mode := range []string{"original", "both", "translation"} {
			cc.Polish = polish
			cc.Style.Mode = mode
			f := c.captionServices(cfg).processors
			if (f.Polish != nil) != polish || (f.Translate != nil) != (mode != "original") {
				t.Fatal("independent toggle failed", polish, mode)
			}
			if polish {
				if out, err := f.Polish(ctx, "Tokyo"); err != nil || out != "東京" {
					t.Fatal(out, err)
				}
			}
			if mode != "original" {
				if out, err := f.Translate(ctx, "東京"); err != nil || out != "东京" {
					t.Fatal(out, err)
				}
			}
		}
	}
	if edits.Load() != 3 || translations.Load() != 4 {
		t.Fatal("unexpected provider calls")
	}
	cc.Translator = "gone/other"
	cc.PolishModel = "gone/other"
	f := c.captionServices(cfg).processors
	if f.Polish != nil || f.Translate != nil {
		t.Fatal("missing provider silently fell back to another service")
	}
}
