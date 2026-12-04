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
)

// Config holds OpenAI-compatible BYOK LLM settings (works with OpenAI, Gemini, OpenRouter, Groq, Ollama).
type Config struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
}

// Message is a standard chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ResolveConfig merges per-request BYOK overrides with server environment defaults.
func ResolveConfig(override Config) Config {
	cfg := Config{
		BaseURL: strings.TrimSpace(override.BaseURL),
		APIKey:  strings.TrimSpace(override.APIKey),
		Model:   strings.TrimSpace(override.Model),
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = strings.TrimSpace(os.Getenv("LLM_BASE_URL"))
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.APIKey == "" {
		cfg.APIKey = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	}
	if cfg.Model == "" {
		cfg.Model = strings.TrimSpace(os.Getenv("LLM_MODEL"))
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}
	return cfg
}

// Enabled reports whether an API key (or local Ollama endpoint) is configured.
func (c Config) Enabled() bool {
	if c.APIKey != "" {
		return true
	}
	lower := strings.ToLower(c.BaseURL)
	return strings.Contains(lower, "localhost") || strings.Contains(lower, "127.0.0.1")
}

// Complete sends a chat completion request to any OpenAI-compatible endpoint.
func Complete(ctx context.Context, cfg Config, messages []Message) (string, error) {
	if !cfg.Enabled() {
		return "", fmt.Errorf("no LLM API key configured")
	}

	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	payload := map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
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

	client := &http.Client{Timeout: 45 * time.Second}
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
