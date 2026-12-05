package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

// Config holds OpenAI-compatible BYOK LLM settings (works with OpenAI, Gemini, OpenRouter, Groq, Ollama).
type Config struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`

	// Lang is the interface language ("en", "si" or "ta") the answer should be written in. It is
	// set by the server from the request (X-UI-Language) or the stored preference, never by the
	// browser's stored LLM settings. See LanguageInstruction.
	Lang string `json:"-"`

	// userBaseURL is set by ResolveConfig when BaseURL came from the request
	// rather than from server configuration.
	userBaseURL bool
}

// Message is a standard chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ResolveConfig merges per-request BYOK overrides with server environment defaults.
//
// The browser always sends its stored settings, and its defaults (the OpenAI base URL and model
// with no key) are not a choice the user made. So the override is used only when the user
// actually configured a model of their own: an API key, or a local endpoint such as Ollama on
// localhost. Otherwise the server's LLM_BASE_URL, LLM_API_KEY and LLM_MODEL apply in full, so a
// server configured for another provider is never overridden by the browser defaults. This is
// the same rule as agentLLMConfig() in the web app; every AI caller goes through here.
//
// A caller-supplied base URL that differs from the server's LLM_BASE_URL never inherits the
// server's LLM_API_KEY, so the operator's key cannot be sent to a host chosen by a browser user.
// Such URLs are also checked against the allowlist in Complete (see ValidateUserBaseURL).
func ResolveConfig(override Config) Config {
	user := Config{
		BaseURL: strings.TrimSpace(override.BaseURL),
		APIKey:  strings.TrimSpace(override.APIKey),
		Model:   strings.TrimSpace(override.Model),
	}
	if !UserConfigured(user) {
		user = Config{}
	}
	cfg := user
	serverBase := strings.TrimSpace(os.Getenv("LLM_BASE_URL"))
	if serverBase == "" {
		serverBase = "https://api.openai.com/v1"
	}
	if cfg.BaseURL == "" || sameBaseURL(cfg.BaseURL, serverBase) {
		cfg.BaseURL = serverBase
		if cfg.APIKey == "" {
			cfg.APIKey = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
		}
	} else {
		cfg.userBaseURL = true
	}
	if cfg.Model == "" {
		cfg.Model = strings.TrimSpace(os.Getenv("LLM_MODEL"))
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}
	cfg.Lang = strings.ToLower(strings.TrimSpace(override.Lang))
	return cfg
}

// UserConfigured reports whether request settings name a model the user set up: an API key, or a
// local endpoint (localhost or 127.0.0.1) that needs none.
func UserConfigured(c Config) bool {
	if strings.TrimSpace(c.APIKey) != "" {
		return true
	}
	return isLocalURL(c.BaseURL)
}

func isLocalURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(lower, "//localhost") || strings.Contains(lower, "//127.0.0.1")
}

func sameBaseURL(a, b string) bool {
	norm := func(s string) string { return strings.TrimRight(strings.ToLower(strings.TrimSpace(s)), "/") }
	return norm(a) == norm(b)
}

// NotConfiguredReason is the user-facing explanation returned when no LLM is available.
const NotConfiguredReason = "LLM not configured: no API key is set. Add a key under BYOK LLM settings in the app, or set LLM_API_KEY on the server."

// Enabled reports whether an API key (or an operator-approved local endpoint) is configured.
func (c Config) Enabled() bool {
	if c.APIKey != "" {
		return true
	}
	if c.userBaseURL && !allowPrivateBaseURL() {
		return false
	}
	lower := strings.ToLower(c.BaseURL)
	return strings.Contains(lower, "localhost") || strings.Contains(lower, "127.0.0.1")
}

// Complete sends a chat completion request to any OpenAI-compatible endpoint.
func Complete(ctx context.Context, cfg Config, messages []Message) (string, error) {
	if !cfg.Enabled() {
		return "", fmt.Errorf("%s", NotConfiguredReason)
	}
	if cfg.userBaseURL {
		if err := ValidateUserBaseURL(cfg.BaseURL); err != nil {
			return "", err
		}
	}

	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	payload := map[string]any{
		"model":       cfg.Model,
		"messages":    withLanguage(messages, cfg.Lang),
		"temperature": 0.25,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	// Operator-configured endpoints may be private (for example Ollama in the
	// same compose network); user-supplied ones are dial-checked.
	client := netguard.NewClient(45*time.Second, !cfg.userBaseURL || allowPrivateBaseURL())
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("llm request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode llm response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty llm response")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}
