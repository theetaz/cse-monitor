package store

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestParseAILabel(t *testing.T) {
	l, err := parseAILabel("Here you go:\n```json\n{\"label\": \"Negative\", \"score\": 0.6, \"rationale\": \"Downgrade\"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if l.Label != "negative" || l.Score != -0.6 || l.Rationale != "Downgrade" {
		t.Fatalf("got %+v", l)
	}
	if l, err = parseAILabel(`{"label":"positive","score":3}`); err != nil || l.Score != 1 {
		t.Fatalf("clamp: %+v %v", l, err)
	}
	for _, bad := range []string{"no json", `{"label":"bullish","score":0.4}`, `{"label":`} {
		if _, err := parseAILabel(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}

func TestPublicKey(t *testing.T) {
	if publicKey("") != "" {
		t.Fatal("empty key must stay empty")
	}
	k := publicKey("ft|economynext.com/imf-approves")
	if !strings.HasPrefix(k, "s:") || len(k) != 18 {
		t.Fatalf("unexpected key %q", k)
	}
	if publicKey(k) != k {
		t.Fatal("hashed keys must be kept")
	}
	if publicKey("ft|economynext.com/imf-approves") != k {
		t.Fatal("keys must be stable")
	}
}

func TestDeriveNewsItemKeys(t *testing.T) {
	it := cse.NewsItem{Title: "IMF approves $340 million for Sri Lanka - EconomyNext",
		Link: "https://www.economynext.com/imf-approves/", Source: "EconomyNext", PublishedAt: "2026-11-30T08:00:00Z"}
	row := deriveNewsItem(nil, it, "wire", "en", nil)
	if row.ItemKey != "en|economynext.com/imf-approves" {
		t.Fatalf("item key %q", row.ItemKey)
	}
	if row.PublishedAt == nil || row.Publisher != "economynext" {
		t.Fatalf("row %+v", row)
	}
	if row.SentimentMethod == "" || row.Topic == "" {
		t.Fatalf("derived fields missing: %+v", row)
	}
	noLink := deriveNewsItem(nil, cse.NewsItem{Title: "Rupee steady", Source: "x"}, "wire", "x", nil)
	if !strings.HasPrefix(noLink.ItemKey, "x|t:") {
		t.Fatalf("headline key %q", noLink.ItemKey)
	}
}

func TestToneOf(t *testing.T) {
	if toneOf("negative") != "Risk-Off" || toneOf("positive") != "Constructive" || toneOf("neutral") != "Neutral" {
		t.Fatal("tone mapping")
	}
}
