package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xkrfer/kairo/internal/intel/asr"
	"github.com/xkrfer/kairo/internal/subtitle"
)

func TestCaptionHistoryAcrossPauseAndLateReplacements(t *testing.T) {
	start := time.Now()
	s := captionSession{started: start, rows: map[int]captionRow{}}
	s.apply(subtitle.Line{Order: 1, Original: "one"}, start.Add(time.Second))
	s.apply(subtitle.Line{Order: 2, Original: "two"}, start.Add(2*time.Second))
	s.apply(subtitle.Line{Order: 1, Original: "one", Translation: "一"}, start.Add(3*time.Second))
	s.offset = s.last
	s.apply(subtitle.Line{Order: 1, Original: "three"}, start.Add(35*time.Second))
	if len(s.rows) != 3 || s.rows[1].Seconds != 1 || s.rows[1].Translation != "一" || s.rows[2].Original != "two" || s.view.Row.Order != 3 {
		t.Fatal(s.rows)
	}
	s.apply(subtitle.Line{Order: 1}, start.Add(36*time.Second))
	if len(s.rows) != 2 || s.last != 3 {
		t.Fatal(s.rows)
	}
}

func TestCaptionRevisionUsesOnlyApprovedTranslator(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		var data map[string]string
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "zh-CN") || json.Unmarshal([]byte(req.Messages[1].Content), &data) != nil || len(data) != 3 || data["original"] != "bank" || data["translation"] != "银行" || data["following"] != "of the river" {
			t.Error("unexpected context payload")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"岸\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	c := &Coordinator{aiHTTP: server.Client()}
	cfg := DefaultConfig()
	cfg.Providers = []AIProvider{{ID: "a", BaseURL: server.URL, Type: ProviderOpenAI, Models: []ProviderModel{{ID: "translator"}}}}
	cfg.TranslationModels = []TranslationModel{{ModelRef: "a/translator", Enabled: true}, {ModelRef: AppleTranslation, Enabled: true}}
	p := c.captionServices(cfg).processors
	if p.Polish != nil || p.Refine == nil {
		t.Fatal("context revision incorrectly depends on editing")
	}
	if result, err := p.Refine(t.Context(), "bank", "银行", "of the river"); err != nil || result != "岸" {
		t.Fatal(result, err)
	}
	cfg.Captions.Translator = AppleTranslation
	if c.captionServices(cfg).processors.Refine != nil {
		t.Fatal("offline translator must not send context")
	}
	cfg.Captions.Translator = "a/translator"
	cfg.Captions.Style.Mode = "original"
	if c.captionServices(cfg).processors.Refine != nil {
		t.Fatal("original-only mode must not send context")
	}
}

func TestCaptionProviderMigration(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, key, expected string }{
		{"untouched", asr.DefaultEndpoint, "", asr.Apple},
		{"configured", asr.DefaultEndpoint, "saved-test-key", asr.Realtime},
		{"local socket", "ws://localhost:5000/asr", "", asr.Realtime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			cfg := DefaultConfig()
			cfg.Captions.ASR.Endpoint = tc.endpoint
			cfg.Captions.ASR.APIKey = tc.key
			if err := SaveConfigTo(path, cfg); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var file map[string]any
			if err = json.Unmarshal(data, &file); err != nil {
				t.Fatal(err)
			}
			speech := file["captions"].(map[string]any)["asr"].(map[string]any)
			delete(speech, "provider")
			delete(speech, "appleLocale")
			legacy, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, legacy, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadConfigFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			a := got.Captions.ASR
			if a.Provider != tc.expected || a.AppleLocale != asr.DefaultAppleLocale || a.APIKey != tc.key || a.Endpoint != tc.endpoint {
				t.Fatal("provider migration lost an existing setting")
			}
			got.Captions.ASR.Provider = asr.Apple
			got.Captions.ASR.AppleLocale = "zh-CN"
			if err = SaveConfigTo(path, got); err != nil {
				t.Fatal(err)
			}
			reopened, err := LoadConfigFrom(path)
			if err != nil || reopened.Captions.ASR != got.Captions.ASR {
				t.Fatal("explicit Apple choice did not persist")
			}
		})
	}
}

func TestCaptionSettingsPersistWithoutExposingKey(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Captions.Polish || cfg.Captions.Style.Mode != "both" {
		t.Fatal("unexpected opt-in defaults")
	}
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
	if err != nil || got.Captions != cfg.Captions || got.Shortcuts.CaptionLock != cfg.Shortcuts.CaptionLock {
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
	cc.ASR.AppleLocale = "ja-JP"
	cc.ASR.Language = "de"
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
