package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLanguageInstruction(t *testing.T) {
	if LanguageInstruction("en") != "" || LanguageInstruction("") != "" || LanguageInstruction("fr") != "" {
		t.Fatal("English and unsupported languages must not change the prompt")
	}
	if !strings.Contains(LanguageInstruction("si"), "Sinhala") || !strings.Contains(LanguageInstruction(" TA "), "Tamil") {
		t.Fatal("missing language name")
	}
}

func TestWithLanguageMergesIntoSystemMessage(t *testing.T) {
	in := []Message{{Role: "system", Content: "You are an analyst."}, {Role: "user", Content: "hi"}}
	out := withLanguage(in, "si")
	if len(out) != 2 || out[0].Role != "system" || !strings.Contains(out[0].Content, "Sinhala") || out[1] != in[1] {
		t.Fatalf("unexpected messages %+v", out)
	}
	if in[0].Content != "You are an analyst." {
		t.Fatal("input slice was modified")
	}
	if got := withLanguage(in, "en"); len(got) != 2 || got[0].Content != in[0].Content {
		t.Fatal("English must leave the prompt unchanged")
	}
	noSys := withLanguage([]Message{{Role: "user", Content: "hi"}}, "ta")
	if len(noSys) != 2 || noSys[0].Role != "system" || !strings.Contains(noSys[0].Content, "Tamil") {
		t.Fatalf("expected a prepended system message, got %+v", noSys)
	}
}

func TestChatPayloadCarriesLanguage(t *testing.T) {
	cfg := Config{Model: "m"}.WithLang("ta")
	p := chatPayload(cfg, []wireMessage{{Role: "system", Content: "sys"}, {Role: "user", Content: "q"}}, nil, "", false)
	b, _ := json.Marshal(p)
	if !strings.Contains(string(b), "Tamil") {
		t.Fatalf("payload lacks language instruction: %s", b)
	}
}

func TestResolveConfigKeepsLanguage(t *testing.T) {
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_API_KEY", "")
	if got := ResolveConfig(Config{}.WithLang("SI")).Lang; got != "si" {
		t.Fatalf("Lang = %q, want si", got)
	}
	// The browser's stored LLM settings never carry a language.
	var c Config
	if err := json.Unmarshal([]byte(`{"model":"x","Lang":"ta","lang":"ta"}`), &c); err != nil || c.Lang != "" {
		t.Fatalf("Lang must not be decoded from request JSON, got %q", c.Lang)
	}
}
