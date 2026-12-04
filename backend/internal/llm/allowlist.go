package llm

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

// defaultAllowedHosts are the OpenAI-compatible providers a browser user may
// point the BYOK base URL at without any server configuration.
var defaultAllowedHosts = []string{
	"api.openai.com",
	"generativelanguage.googleapis.com",
	"openrouter.ai",
	"api.groq.com",
	"api.anthropic.com",
	"api.mistral.ai",
	"api.together.xyz",
	"api.deepseek.com",
	"api.x.ai",
	"api.fireworks.ai",
	"api.perplexity.ai",
}

// allowPrivateBaseURL reports whether the operator opted in to user-supplied
// base URLs on loopback or private networks (for a local Ollama server).
func allowPrivateBaseURL() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("LLM_ALLOW_PRIVATE_BASE_URL"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// allowedHosts returns the effective host allowlist for user-supplied base
// URLs. LLM_ALLOWED_HOSTS (comma separated) extends the defaults; the single
// entry "*" allows any public host. A nil result means any public host.
func allowedHosts() []string {
	extra := strings.TrimSpace(os.Getenv("LLM_ALLOWED_HOSTS"))
	if extra == "*" {
		return nil
	}
	out := append([]string(nil), defaultAllowedHosts...)
	for _, h := range strings.Split(extra, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

func isLocalHost(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "host.docker.internal" {
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		return !netguard.IsPublicAddr(addr)
	}
	return !strings.Contains(h, ".") && net.ParseIP(h) == nil
}

// ValidateUserBaseURL checks a base URL supplied by a browser user against the
// provider allowlist. Loopback and private hosts are refused unless the
// operator set LLM_ALLOW_PRIVATE_BASE_URL=true.
func ValidateUserBaseURL(raw string) error {
	opt := netguard.Options{AllowedHosts: allowedHosts()}
	if allowPrivateBaseURL() {
		u, err := netguard.ValidateURL(raw, netguard.Options{AllowPrivate: true})
		if err != nil {
			return fmt.Errorf("LLM base URL rejected: %w", err)
		}
		if isLocalHost(u.Hostname()) {
			return nil
		}
	}
	if _, err := netguard.ValidateURL(raw, opt); err != nil {
		return fmt.Errorf("LLM base URL rejected: %w (allowed providers can be extended with LLM_ALLOWED_HOSTS)", err)
	}
	return nil
}

// Validate returns an error when a caller-supplied base URL is not allowed.
// Server-configured base URLs are always accepted.
func (c Config) Validate() error {
	if !c.userBaseURL {
		return nil
	}
	return ValidateUserBaseURL(c.BaseURL)
}
