package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xkrfer/kairo/internal/i18n"
	"github.com/xkrfer/kairo/internal/intel/translate"
)

func TestTranslationMigrationAndExplicitEmpty(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers = []AIProvider{{ID: "p", Models: []ProviderModel{{ID: "default"}, {ID: "org/model"}}}}
	cfg.TranslateEngine = "p/org/model"
	cfg.TranslationEngines = []TranslationEngine{{ID: "old", Enabled: true, Model: "legacy"}}
	cfg = NormalizeConfig(cfg)
	if !slices.Equal(cfg.TranslationModels, []TranslationModel{{"p/org/model", true}}) {
		t.Fatalf("unexpected migration: %+v", cfg.TranslationModels)
	}
	c := &Coordinator{bundle: i18n.NewManager("en", nil)}
	legacy := NormalizeConfig(Config{TranslationEngines: []TranslationEngine{{ID: "a", Model: "active", Enabled: true}, {ID: "b", Model: "disabled"}}})
	_, cards := c.translationPlan(legacy, "two words", "")
	if len(cards) != 1 || cards[0].ModelID != "active" || len(legacy.TranslationModels) != 2 {
		t.Fatalf("legacy engine states lost: %+v", cards)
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
		if active, _ := c.translationPlan(loaded, "hello world", ""); len(active) != 0 {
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

func TestLocalDefaultAndIndependentServices(t *testing.T) {
	c := &Coordinator{bundle: i18n.NewManager("en", nil)}
	cfg := NormalizeConfig(DefaultConfig())
	engines, _ := c.translationPlan(cfg, "hello world", "")
	if len(engines) != 1 || engines[0].ID != AppleTranslation {
		t.Fatalf("unexpected default engines: %v", engines)
	}
	cfg.TranslationModels = []TranslationModel{{SystemDictionary, true}, {AppleTranslation, true}, {DeepLTranslation, true}, {AnthropicTranslation, true}}
	cfg.AnthropicModel = "example-model"
	cfg.DeepLKey, cfg.AnthropicKey = "example:fx", "example-anthropic"
	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveConfigTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfigFrom(path)
	if err != nil || loaded.DeepLKey != cfg.DeepLKey || loaded.AnthropicKey != cfg.AnthropicKey {
		t.Fatal("credentials lost", err)
	}
	data, err := json.Marshal(NewBackup(loaded, nil))
	if err != nil || strings.Contains(string(data), cfg.AnthropicKey) || strings.Contains(string(data), cfg.DeepLKey) {
		t.Fatal("translation credentials in backup")
	}
	engines, _ = c.translationPlan(loaded, "two words", "")
	if len(engines) != 3 || engines[0].ID != AppleTranslation || engines[1].Provider.(*translate.DeepLProvider).BaseURL != "https://api-free.deepl.com" || engines[2].Provider.(*translate.AnthropicProvider).Model != cfg.AnthropicModel {
		t.Fatal("wrong service dispatch")
	}
	engines, _ = c.translationPlan(loaded, "word", SystemDictionary)
	if len(engines) != 1 || !engines[0].Provider.(translate.AppleProvider).Dictionary {
		t.Fatal("dictionary lookup must remain local")
	}
}

func TestTranslationRoutesOnlyEnabledModelsAndRetriesOne(t *testing.T) {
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
		cfg.Providers = append(cfg.Providers, AIProvider{ID: id, Name: id, BaseURL: srv.URL, APIKey: id, Models: []ProviderModel{{ID: "org/same", DisplayName: "Model"}, {ID: "off"}}})
	}
	cfg.TranslationModels = []TranslationModel{{"b/org/same", true}, {"a/off", false}, {"a/org/same", true}, {"b/org/same", true}}
	cfg = NormalizeConfig(cfg)
	c := &Coordinator{bundle: i18n.NewManager("zh-CN", nil), aiHTTP: http.DefaultClient}
	engines, cards := c.translationPlan(cfg, "apple", "")
	if len(cards) != 2 || cards[0].Provider != "b" || cards[1].Provider != "a" || cards[1].Name != "Model" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
	results, err := translate.NewMultiTranslator(engines).Translate(context.Background(), "apple", translate.LanguageAuto, nil)
	if err != nil || len(results) != 2 || results[0].Text != "apple: 苹果" || !strings.Contains(results[1].Text, "释义") {
		t.Fatalf("dictionary output: %+v, %v", results, err)
	}
	retry, _ := c.translationPlan(cfg, "apple", cards[0].ID)
	if _, err = translate.NewMultiTranslator(retry).Translate(context.Background(), "apple", translate.LanguageAuto, nil); err != nil {
		t.Fatal(err)
	}
	if calls[0].Load() != 1 || calls[1].Load() != 2 {
		t.Fatal("retry sent unrelated requests")
	}
}
