package llm

import (
	"context"
	"strings"
	"testing"
)

func TestResolveConfigDoesNotLeakServerKeyToUserHost(t *testing.T) {
	t.Setenv("LLM_BASE_URL", "https://api.openai.com/v1")
	t.Setenv("LLM_API_KEY", "server-secret")
	t.Setenv("LLM_MODEL", "")

	// A user key for another host: the user's host and key, never the server key.
	cfg := ResolveConfig(Config{BaseURL: "https://attacker.example.com/v1", APIKey: "user-key"})
	if cfg.APIKey != "user-key" || !cfg.userBaseURL || cfg.BaseURL != "https://attacker.example.com/v1" {
		t.Fatalf("user host config = %+v", cfg)
	}

	// A host without a key is not a user configuration: the server's own endpoint is used, so
	// the server key still only ever goes to LLM_BASE_URL.
	bare := ResolveConfig(Config{BaseURL: "https://attacker.example.com/v1"})
	if bare.userBaseURL || bare.BaseURL != "https://api.openai.com/v1" || bare.APIKey != "server-secret" {
		t.Fatalf("keyless foreign host should fall back to the server config, got %+v", bare)
	}

	same := ResolveConfig(Config{BaseURL: "https://api.openai.com/v1/", APIKey: ""})
	if same.APIKey != "server-secret" || same.userBaseURL {
		t.Fatalf("same base URL should use server key, got %+v", same)
	}

	def := ResolveConfig(Config{})
	if def.APIKey != "server-secret" || def.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("defaults not applied: %+v", def)
	}
}

// The browser's stored defaults (OpenAI URL and model, no key) must not override a server
// configured for another provider, for the base URL or the model.
func TestResolveConfigBrowserDefaultsKeepServerModel(t *testing.T) {
	t.Setenv("LLM_BASE_URL", "https://generativelanguage.googleapis.com/v1beta/openai")
	t.Setenv("LLM_API_KEY", "server-gemini-key")
	t.Setenv("LLM_MODEL", "gemini-2.5-flash")

	browserDefault := Config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini", APIKey: ""}
	for name, in := range map[string]Config{"browser default": browserDefault, "empty": {}, "model only": {Model: "gpt-4o"}} {
		cfg := ResolveConfig(in)
		if cfg.BaseURL != "https://generativelanguage.googleapis.com/v1beta/openai" || cfg.APIKey != "server-gemini-key" ||
			cfg.Model != "gemini-2.5-flash" || cfg.userBaseURL {
			t.Errorf("%s: got %+v, want the server config", name, cfg)
		}
		if !cfg.Enabled() {
			t.Errorf("%s: server config should be enabled", name)
		}
	}

	// A user key with the browser's URL and model: the user's own configuration in full.
	byok := ResolveConfig(Config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini", APIKey: "sk-user"})
	if byok.BaseURL != "https://api.openai.com/v1" || byok.APIKey != "sk-user" || byok.Model != "gpt-4o-mini" || !byok.userBaseURL {
		t.Errorf("BYOK config = %+v", byok)
	}
	// A user key without a model on the user's host falls back to the server model name.
	noModel := ResolveConfig(Config{BaseURL: "https://openrouter.ai/api/v1", APIKey: "or-key"})
	if noModel.Model != "gemini-2.5-flash" {
		t.Errorf("model fallback = %q", noModel.Model)
	}

	// A local endpoint needs no key and counts as the user's configuration.
	local := ResolveConfig(Config{BaseURL: "http://localhost:11434/v1", Model: "llama3.1"})
	if local.BaseURL != "http://localhost:11434/v1" || local.Model != "llama3.1" || local.APIKey != "" || !local.userBaseURL {
		t.Errorf("local config = %+v", local)
	}

	if !UserConfigured(Config{APIKey: " k "}) || UserConfigured(browserDefault) || !UserConfigured(Config{BaseURL: "http://127.0.0.1:8080/v1"}) {
		t.Error("UserConfigured")
	}
}

func TestValidateUserBaseURL(t *testing.T) {
	t.Setenv("LLM_ALLOW_PRIVATE_BASE_URL", "")
	t.Setenv("LLM_ALLOWED_HOSTS", "")

	for _, ok := range []string{
		"https://api.openai.com/v1",
		"https://generativelanguage.googleapis.com/v1beta/openai",
		"https://openrouter.ai/api/v1",
	} {
		if err := ValidateUserBaseURL(ok); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"http://localhost:11434/v1",
		"http://127.0.0.1:8090/api/v1",
		"https://169.254.169.254/",
		"https://example.com/v1",
		"http://api.openai.com/v1",
	} {
		if err := ValidateUserBaseURL(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}

	t.Setenv("LLM_ALLOW_PRIVATE_BASE_URL", "true")
	if err := ValidateUserBaseURL("http://localhost:11434/v1"); err != nil {
		t.Errorf("opt-in should allow local Ollama: %v", err)
	}
	if err := ValidateUserBaseURL("https://example.com/v1"); err == nil {
		t.Errorf("opt-in must not open arbitrary public hosts")
	}

	t.Setenv("LLM_ALLOWED_HOSTS", "example.com")
	if err := ValidateUserBaseURL("https://llm.example.com/v1"); err != nil {
		t.Errorf("LLM_ALLOWED_HOSTS entry rejected: %v", err)
	}
}

func TestCompleteRefusesBlockedUserBaseURL(t *testing.T) {
	t.Setenv("LLM_ALLOW_PRIVATE_BASE_URL", "")
	cfg := ResolveConfig(Config{BaseURL: "https://127.0.0.1/v1", APIKey: "k"})
	_, err := Complete(context.Background(), cfg, []Message{{Role: "user", Content: "hi"}})
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("expected rejection, got %v", err)
	}

	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_API_KEY", "")
	empty := ResolveConfig(Config{})
	if _, err := Complete(context.Background(), empty, nil); err == nil || !strings.Contains(err.Error(), "LLM not configured") {
		t.Fatalf("expected not-configured error, got %v", err)
	}
}
