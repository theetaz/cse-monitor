package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestIsPublicAddr(t *testing.T) {
	cases := map[string]bool{
		"8.8.8.8":          true,
		"1.1.1.1":          true,
		"2606:4700::1111":  true,
		"127.0.0.1":        false,
		"10.1.2.3":         false,
		"172.20.0.5":       false,
		"192.168.1.10":     false,
		"169.254.169.254":  false,
		"100.100.100.100":  false,
		"0.0.0.0":          false,
		"224.0.0.1":        false,
		"::1":              false,
		"fd00::1":          false,
		"fe80::1":          false,
		"::ffff:127.0.0.1": false,
		"::ffff:10.0.0.1":  false,
	}
	for in, want := range cases {
		if got := IsPublicAddr(netip.MustParseAddr(in)); got != want {
			t.Errorf("IsPublicAddr(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestValidateURL(t *testing.T) {
	ok := []string{
		"https://hooks.slack.com/services/abc",
		"https://discord.com/api/webhooks/1/x",
		"https://8.8.8.8/hook",
	}
	for _, raw := range ok {
		if _, err := ValidateURL(raw, Options{}); err != nil {
			t.Errorf("ValidateURL(%q) unexpected error: %v", raw, err)
		}
	}
	bad := []string{
		"",
		"ftp://example.com/x",
		"http://example.com/x", // http not allowed by default
		"https://localhost/x",
		"https://127.0.0.1/x",
		"https://[::1]/x",
		"https://10.0.0.8/x",
		"https://169.254.169.254/latest/meta-data",
		"https://user:pw@example.com/x",
		"https://intranet/x",
		"https://db.internal/x",
		"https://home-server.example-tailnet.ts.net/x",
		"https://printer.local/x",
	}
	for _, raw := range bad {
		if _, err := ValidateURL(raw, Options{}); err == nil {
			t.Errorf("ValidateURL(%q) expected error", raw)
		}
	}
	if _, err := ValidateURL("http://localhost:11434/v1", Options{AllowPrivate: true}); err != nil {
		t.Errorf("AllowPrivate should permit local ollama: %v", err)
	}
	if _, err := ValidateURL("http://example.com/x", Options{AllowHTTP: true}); err != nil {
		t.Errorf("AllowHTTP should permit http: %v", err)
	}
	if _, err := ValidateURL("https://api.openai.com/v1", Options{AllowedHosts: []string{"openai.com"}}); err != nil {
		t.Errorf("subdomain of allowlisted host rejected: %v", err)
	}
	if _, err := ValidateURL("https://evil-openai.com/v1", Options{AllowedHosts: []string{"openai.com"}}); err == nil {
		t.Errorf("non-allowlisted host accepted")
	}
}

func TestResolveCheckLiteral(t *testing.T) {
	if err := ResolveCheck(context.Background(), "127.0.0.1"); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("expected blocked address, got %v", err)
	}
	if err := ResolveCheck(context.Background(), "8.8.4.4"); err != nil {
		t.Fatalf("public literal rejected: %v", err)
	}
}

func TestGuardedClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	guarded := NewClient(2*time.Second, false)
	_, err := guarded.Get(srv.URL)
	if err == nil || !strings.Contains(err.Error(), ErrBlockedAddress.Error()) {
		t.Fatalf("expected loopback dial to be blocked, got %v", err)
	}

	open := NewClient(2*time.Second, true)
	resp, err := open.Get(srv.URL)
	if err != nil {
		t.Fatalf("allowPrivate client failed: %v", err)
	}
	_ = resp.Body.Close()
}
