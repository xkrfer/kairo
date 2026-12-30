package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel"
	"github.com/xkrfer/kairo/internal/intel/translate"
)

func TestTranslationMigrationAndExplicitEmpty(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Models = []ModelConfig{
		{ID: "p/default", Name: "p", Kind: ModelKindLLM, Protocol: ProviderOpenAI, Model: "default"},
		{ID: "p/org/model", Name: "p", Kind: ModelKindLLM, Protocol: ProviderOpenAI, Model: "org/model"},
	}
	cfg.TranslateEngine = "p/org/model"
	cfg.TranslationEngines = []TranslationEngine{{ID: "old", Enabled: true, Model: "legacy"}}
	cfg = NormalizeConfig(cfg)
	if !slices.Equal(cfg.TranslationModels, []TranslationModel{{"p/org/model", true}}) {
		t.Fatalf("unexpected migration: %+v", cfg.TranslationModels)
	}
	c := &Coordinator{bundle: i18n.NewManager("en", nil)}
	legacy := NormalizeConfig(Config{TranslationEngines: []TranslationEngine{{ID: "a", Model: "active", Enabled: true}, {ID: "b", Model: "disabled"}}})
	_, card := c.translationPlan(legacy, intel.TranslationRequest{Text: "two words"})
	if len(card.Options) != 1 || card.ModelID != "active" || len(legacy.TranslationModels) != 2 {
		t.Fatalf("legacy engine states lost: %+v", card)
	}
	for _, rows := range [][]TranslationModel{{}, {{"p/default", false}}, {{"p/missing", true}}} {
		cfg.TranslationModels = rows
		path := filepath.Join(t.TempDir(), "config.json")
		if err := SaveConfigTo(path, cfg); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadConfigFrom(path)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.TranslationModels == nil || !slices.Equal(loaded.TranslationModels, rows) {
			t.Fatalf("lost user selection: %#v", loaded.TranslationModels)
		}
		if active, _ := c.translationPlan(loaded, intel.TranslationRequest{Text: "hello world"}); active != nil {
			t.Fatal("silently fell back to a different model")
		}
	}
	cfg.TranslationModels = []TranslationModel{{"p/org/model", false}, {"p/default", true}}
	b := NewBackup(cfg, nil)
	b.Models.TranslationModels = append(b.Models.TranslationModels, TranslationModel{"p/org/model", true})
	path := filepath.Join(t.TempDir(), "translation.kairo")
	if err := b.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadBackup(path, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Models.DuplicatesRemoved || !slices.Equal(loaded.Models.TranslationModels, cfg.TranslationModels) {
		t.Fatalf("unexpected restored list: %+v", loaded.Models.TranslationModels)
	}
}

func TestLocalDefaultAndRetiredServices(t *testing.T) {
	c := &Coordinator{bundle: i18n.NewManager("en", nil)}
	cfg := NormalizeConfig(DefaultConfig())
	_, card := c.translationPlan(cfg, intel.TranslationRequest{Text: "hello world"})
	if len(card.Options) != 1 || card.ID != AppleTranslation {
		t.Fatalf("unexpected default: %+v", card)
	}
	path := filepath.Join(t.TempDir(), "old.kairo")
	old := `{"version":"kairo-backup/v1","models":{"translateTarget":"auto","ocrEngine":"system","anthropicTranslationModel":"old","translationModels":[{"modelRef":"builtin:deepl","enabled":true},{"modelRef":"builtin:anthropic","enabled":true},{"modelRef":"builtin:dictionary","enabled":true},{"modelRef":"builtin:apple","enabled":true}]}}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	backup, err := LoadBackup(path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(backup)
	if err != nil || strings.Contains(string(data), "anthropic") || strings.Contains(string(data), "deepl") {
		t.Fatalf("retired services survived import: %s, %v", data, err)
	}
	cfg.TranslationModels = backup.Models.TranslationModels
	_, card = c.translationPlan(cfg, intel.TranslationRequest{Text: "two words"})
	if len(card.Options) != 1 || card.ID != AppleTranslation {
		t.Fatal("inapplicable dictionary must be skipped")
	}
	provider, card := c.translationPlan(cfg, intel.TranslationRequest{Text: "word"})
	if len(card.Options) != 2 || card.ID != SystemDictionary || !provider.(translate.AppleProvider).Dictionary {
		t.Fatal("dictionary should be the first eligible model for a word")
	}
}

func TestTranslationSourceCorrection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 2 {
			t.Errorf("unexpected request: %+v, %v", body, err)
			return
		}
		prompt := body.Messages[0].Content
		if !strings.Contains(prompt, "German (de)") || !strings.Contains(prompt, "Simplified Chinese") || strings.Contains(prompt, "automatically") || body.Messages[1].Content != "Gift" {
			t.Errorf("source override lost: %+v", body.Messages)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"毒药\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	c := &Coordinator{bundle: i18n.NewManager("zh-CN", nil), aiHTTP: srv.Client()}
	cfg := DefaultConfig()
	cfg.Models = []ModelConfig{{ID: "p/m", Name: "p", Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: srv.URL, Model: "m"}}
	cfg.TranslationModels = []TranslationModel{{SystemDictionary, true}, {"p/m", true}, {AppleTranslation, true}}
	req := intel.TranslationRequest{Text: "Gift", ModelRef: SystemDictionary, SourceLang: translate.LanguageDE}
	provider, card := c.translationPlan(cfg, req)
	if card.ID != AppleTranslation || card.SourceLang != translate.LanguageDE || provider.(translate.AppleProvider).Source != translate.LanguageDE || len(card.Options) != 2 {
		t.Fatalf("expected offline translation of corrected word: %+v, %+v", card, provider)
	}
	cfg.TranslationModels = cfg.TranslationModels[:2]
	provider, card = c.translationPlan(cfg, req)
	if card.ID != SystemDictionary {
		t.Fatal("dictionary correction must never choose a remote service")
	}
	if _, err := provider.Translate(t.Context(), req.Text, translate.LanguageAuto, nil); !errors.Is(err, translate.ErrDictionaryLanguage) {
		t.Fatalf("expected explicit dictionary language error, got %v", err)
	}
	req.ModelRef = "p/m"
	provider, _ = c.translationPlan(cfg, req)
	result, err := provider.Translate(t.Context(), req.Text, translate.LanguageAuto, nil)
	if err != nil || result.Source != translate.LanguageDE || result.Target != translate.LanguageZhCN || result.Text != "毒药" {
		t.Fatalf("incorrect translation: %+v, %v", result, err)
	}
	provider, card = c.translationPlan(cfg, intel.TranslationRequest{Text: "Gift"})
	if !card.SourceLang.IsAuto() || !provider.(translate.AppleProvider).Dictionary {
		t.Fatalf("new request retained a source override: %+v", card)
	}
}

func TestTranslationRoutesOnlySelectedModel(t *testing.T) {
	var calls [2]atomic.Int32
	cfg := DefaultConfig()
	for i, id := range []string{"a", "b"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls[i].Add(1)
			var req struct {
				Model string `json:"model"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "org/same" || r.Header.Get("Authorization") != "Bearer "+id {
				t.Error("wrong endpoint, model or credentials")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			answer := "apple: 苹果"
			if id == "a" {
				answer = `{"word":"apple","definitions":["苹果"]}`
			}
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", answer)
		}))
		defer srv.Close()
		cfg.Models = append(cfg.Models,
			ModelConfig{ID: id + "/org/same", Name: id, Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: srv.URL, APIKey: id, Model: "org/same"},
			ModelConfig{ID: id + "/off", Name: id, Kind: ModelKindLLM, Protocol: ProviderOpenAI, BaseURL: srv.URL, APIKey: id, Model: "off"},
		)
	}
	cfg.TranslationModels = []TranslationModel{{"b/org/same", true}, {"a/off", false}, {"a/org/same", true}, {"b/org/same", true}}
	cfg = NormalizeConfig(cfg)
	c := &Coordinator{bundle: i18n.NewManager("zh-CN", nil), aiHTTP: http.DefaultClient}
	provider, card := c.translationPlan(cfg, intel.TranslationRequest{Text: "apple"})
	if len(card.Options) != 2 || card.Provider != "b" || card.Options[1].Provider != "a" || card.Name != "org/same" {
		t.Fatalf("unexpected selection: %+v", card)
	}
	result, err := provider.Translate(t.Context(), "apple", translate.LanguageAuto, nil)
	if err != nil || result.Text != "apple: 苹果" || calls[0].Load() != 0 || calls[1].Load() != 1 {
		t.Fatalf("expected only the first enabled model: %+v, %v", result, err)
	}
	provider, card = c.translationPlan(cfg, intel.TranslationRequest{Text: "apple", ModelRef: card.Options[1].ID})
	result, err = provider.Translate(t.Context(), "apple", translate.LanguageAuto, nil)
	if err != nil || !strings.Contains(result.Text, "释义") || card.Provider != "a" || calls[0].Load() != 1 || calls[1].Load() != 1 {
		t.Fatalf("wrong model after switching: %+v, %v", result, err)
	}
	for _, ref := range []string{"a/off", "b/missing"} {
		if provider, _ := c.translationPlan(cfg, intel.TranslationRequest{Text: "apple", ModelRef: ref}); provider != nil {
			t.Fatalf("silently fell back for %s", ref)
		}
	}
}
