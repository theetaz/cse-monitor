package llm

import (
	"context"
	"strings"
	"testing"
)

func TestResolveConfigDoesNotLeakServerKeyToUserHost(t *testing.T) {
	t.Setenv("LLM_BASE_URL", "https://api.openai.com/v1")
	t.Setenv("LLM_API_KEY", "server-secret")

	cfg := ResolveConfig(Config{BaseURL: "https://attacker.example.com/v1"})
	if cfg.APIKey != "" {
		t.Fatalf("server key leaked to user-supplied base URL")
	}
	if !cfg.userBaseURL {
		t.Fatalf("expected user base URL flag")
	}
	if cfg.Enabled() {
		t.Fatalf("config without user key must not be enabled")
	}

	same := ResolveConfig(Config{BaseURL: "https://api.openai.com/v1/"})
	if same.APIKey != "server-secret" || same.userBaseURL {
		t.Fatalf("same base URL should use server key, got %+v", same)
	}

	def := ResolveConfig(Config{})
	if def.APIKey != "server-secret" || def.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("defaults not applied: %+v", def)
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
