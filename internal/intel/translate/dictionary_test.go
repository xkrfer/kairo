package translate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xkrfer/kairo/internal/intel/ai"
)

func TestIsSingleEnglishWord(t *testing.T) {
	good := []string{"hello", "Hello", " serendipity ", "don't", "well-known", "a"}
	for _, raw := range good {
		if !IsSingleEnglishWord(raw) {
			t.Errorf("IsSingleEnglishWord(%q) = false, want true", raw)
		}
	}
	bad := []string{"", "  ", "hello world", "你好", "hello123", "hello_world", "-hello", "hello-", "a--b", "café", "a\nb"}
	for _, raw := range bad {
		if IsSingleEnglishWord(raw) {
			t.Errorf("IsSingleEnglishWord(%q) = true, want false", raw)
		}
	}
}

func TestParseDictionaryResponseStructuredAndFallback(t *testing.T) {
	valid := "```json\n{\"word\":\"serendipity\",\"phonetic\":\"/ˌserənˈdɪpəti/\",\"partOfSpeech\":\"noun\",\"definitions\":[\"意外发现珍奇事物的运气\"],\"examples\":[\"Finding the cafe was pure serendipity.\"]}\n```"
	entry, ok := ParseDictionaryResponse(valid)
	if !ok {
		t.Fatal("structured dictionary JSON failed to parse")
	}
	if entry.Word != "serendipity" || entry.Phonetic != "/ˌserənˈdɪpəti/" || entry.PartOfSpeech != "noun" ||
		len(entry.Definitions) != 1 || len(entry.Examples) != 1 {
		t.Fatalf("parsed entry = %+v", entry)
	}
	formatted := FormatDictionaryEntry(entry, LanguageZhCN)
	for _, want := range []string{"serendipity", "音标", "词性", "释义", "例句", "noun"} {
		if !strings.Contains(formatted, want) {
			t.Errorf("formatted dictionary missing %q:\n%s", want, formatted)
		}
	}
	// List-valued partOfSpeech and object definitions are accepted.
	flexible := `{"word":"run","phonetic":"/rʌn/","partOfSpeech":["verb","noun"],"definitions":[{"definition":"move fast"}],"examples":"Run fast."}`
	entry2, ok := ParseDictionaryResponse(flexible)
	if !ok || entry2.PartOfSpeech != "verb, noun" || len(entry2.Definitions) != 1 || len(entry2.Examples) != 1 {
		t.Fatalf("flexible parsed = %+v ok=%v", entry2, ok)
	}
	// Unstructured prose falls back cleanly.
	if _, ok := ParseDictionaryResponse("serendipity means finding something nice by chance."); ok {
		t.Fatal("unstructured text must not parse as dictionary JSON")
	}
	if _, ok := ParseDictionaryResponse(`{"unrelated":true}`); ok {
		t.Fatal("unrelated JSON must not parse as dictionary entry")
	}
	if !strings.Contains(BuildDictionaryMessages("hello", LanguageZhCN)[0].Content, "phonetic") {
		t.Fatal("dictionary prompt missing structured fields")
	}
}

func jsonString(v string) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func TestDefineWordStreamsStructuredAndFallback(t *testing.T) {
	structured := `{"word":"apple","phonetic":"/ˈæpəl/","partOfSpeech":"noun","definitions":["苹果"],"examples":["An apple a day."]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		// Split JSON across two streamed chunks.
		mid := len(structured) / 2
		first, _ := jsonString(structured[:mid])
		second, _ := jsonString(structured[mid:])
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":` + first + `}}]}` + "\n\n"))
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":` + second + `}}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	client := ai.NewClient(server.URL, ai.ProviderOpenAI, "model", server.Client())
	entry, raw, err := DefineWord(context.Background(), client, "apple", LanguageZhCN, nil)
	if err != nil {
		t.Fatalf("DefineWord: %v", err)
	}
	if entry.Word != "apple" || entry.Phonetic == "" || len(entry.Definitions) != 1 {
		t.Fatalf("entry = %+v raw=%q", entry, raw)
	}
	// Unstructured response keeps raw text fallback.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":"apple: 苹果"}}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer plain.Close()
	client2 := ai.NewClient(plain.URL, ai.ProviderOpenAI, "model", plain.Client())
	entry2, raw2, err := DefineWord(context.Background(), client2, "apple", LanguageZhCN, nil)
	if err != nil {
		t.Fatalf("fallback DefineWord: %v", err)
	}
	if entry2.Unstructured != "apple: 苹果" || raw2 != "apple: 苹果" {
		t.Fatalf("fallback entry=%+v raw=%q", entry2, raw2)
	}
}
