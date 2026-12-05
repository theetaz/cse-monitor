package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func samplePack() *FactPack {
	p := NewFactPack("JKH.N0000", "JOHN KEELLS HOLDINGS PLC")
	p.Add("Market", "Last price", PerShare(21.4), "CSE market data", "2026-12-05")
	p.Add("Financials", "Revenue (TTM)", LKR(312.44e9), "parsed filings", "2026-09-30")
	p.Add("Financials", "Profit to owners (TTM)", LKR(-1.25e9), "parsed filings", "2026-09-30")
	p.Add("Valuation", "P/E (TTM)", "n/a", "valuation model", "") // skipped
	p.Add("Dividends", "Dividend yield (TTM)", Pct(0.47), "dividend notices", "")
	p.Gap("Ownership", "no top-20 table parsed yet")
	return p
}

func TestFactPackBasics(t *testing.T) {
	p := samplePack()
	if len(p.Facts) != 4 || p.Facts[3].ID != "F4" || p.Facts[1].Value != "LKR 312.44bn" || p.Facts[2].Value != "LKR -1.25bn" {
		t.Fatalf("facts = %+v", p.Facts)
	}
	r := p.Render()
	if !strings.Contains(r, "[F2] JKH.N0000 · Financials · Revenue (TTM): LKR 312.44bn (parsed filings, 2026-09-30)") ||
		!strings.Contains(r, "Not available:\n- Ownership: no top-20 table parsed yet") {
		t.Fatalf("render:\n%s", r)
	}
	h := p.Hash()
	q := samplePack()
	if q.Hash() != h {
		t.Fatal("hash not stable")
	}
	q.Facts[1].Value = "LKR 313bn"
	if q.Hash() == h {
		t.Fatal("hash ignores values")
	}
	v := samplePack()
	v.AddVolatile("Market", "Change today", SignedPct(1.2), "CSE market data", "")
	if v.Hash() != h || !v.Facts[len(v.Facts)-1].Volatile {
		t.Fatal("volatile facts must not change the hash")
	}
	if got := SignedPct(14.26); got != "+14.3%" {
		t.Errorf("SignedPct = %s", got)
	}
	if got := Times(12.04); got != "12x" {
		t.Errorf("Times = %s", got)
	}
}

func TestParseCitations(t *testing.T) {
	p := samplePack()
	cited, unknown := ParseCitations("Revenue was LKR 312bn [F2], losses [F3; F2]. Yield [F4,F9]. Not a cite [X1] or F1.", p)
	if len(cited) != 3 || cited[0].ID != "F2" || cited[1].ID != "F3" || cited[2].ID != "F4" {
		t.Fatalf("cited = %+v", cited)
	}
	if len(unknown) != 1 || unknown[0] != "F9" {
		t.Fatalf("unknown = %v", unknown)
	}
}

func TestMergePacksRenumbers(t *testing.T) {
	a := samplePack()
	b := NewFactPack("COMB.N0000", "COMMERCIAL BANK OF CEYLON PLC")
	b.Add("Market", "Last price", PerShare(180), "CSE market data", "")
	m := MergePacks(a, b)
	if m.Subject != "JKH.N0000 vs COMB.N0000" || len(m.Facts) != 5 || m.Facts[4].ID != "F5" || m.Facts[4].Subject != "COMB.N0000" {
		t.Fatalf("merged = %+v", m)
	}
	txt := TemplateSummary(m, KindCompare)
	if !strings.Contains(txt, "| Market | Last price | LKR 21.4 [F1] | LKR 180 [F5] |") ||
		!strings.Contains(txt, "| Financials | Revenue (TTM) | LKR 312.44bn [F2] | n/a |") {
		t.Fatalf("compare table:\n%s", txt)
	}
}

func TestSummarizeWithoutKeyIsLabelledTemplate(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_BASE_URL", "")
	s := Summarize(context.Background(), ResolveConfig(Config{}), samplePack(), KindStock)
	if s.UsedLLM || s.Label != LabelTemplate || s.Reason != NotConfiguredReason || s.Text == "" {
		t.Fatalf("summary = %+v", s)
	}
	if !strings.Contains(s.Text, "### Financials\n- Revenue (TTM): LKR 312.44bn [F2]") || !strings.Contains(s.Text, "### Not available") {
		t.Fatalf("template:\n%s", s.Text)
	}
	if len(s.Citations) != 4 {
		t.Fatalf("template should cite every fact, got %d", len(s.Citations))
	}
	empty := Summarize(context.Background(), ResolveConfig(Config{}), NewFactPack("XYZ.N0000", "XYZ"), KindStock)
	if empty.Text == "" || empty.UsedLLM {
		t.Fatalf("empty pack summary = %+v", empty)
	}
}

func fakeLLM(t *testing.T, reply string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) < 2 || !strings.Contains(body.Messages[0].Content, "cite it as [F#]") {
			t.Errorf("prompt missing grounding rules: %+v", body.Messages)
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": reply}}}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSummarizeWithModel(t *testing.T) {
	srv := fakeLLM(t, "## Snapshot\nRevenue LKR 312bn [F2] with a loss [F3]; [F7] is invented.", 200)
	t.Setenv("LLM_BASE_URL", srv.URL)
	t.Setenv("LLM_API_KEY", "test-key")
	t.Setenv("LLM_MODEL", "test-model")
	s := Summarize(context.Background(), ResolveConfig(Config{}), samplePack(), KindStock)
	if !s.UsedLLM || s.Label != LabelAI || s.Model != "test-model" || len(s.Citations) != 2 || len(s.Unknown) != 1 {
		t.Fatalf("summary = %+v", s)
	}
}

func TestSummarizeFallsBackOnError(t *testing.T) {
	srv := fakeLLM(t, "", 500)
	t.Setenv("LLM_BASE_URL", srv.URL)
	t.Setenv("LLM_API_KEY", "test-key")
	s := Summarize(context.Background(), ResolveConfig(Config{}), samplePack(), KindStock)
	if s.UsedLLM || s.Label != LabelTemplate || !strings.HasPrefix(s.Reason, "AI request failed") || s.Text == "" {
		t.Fatalf("summary = %+v", s)
	}
}

func TestChatWithModelSendsHistory(t *testing.T) {
	var got []Message
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = body.Messages
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "Yield is 0.47% [F4]."}}}})
	}))
	defer srv.Close()
	t.Setenv("LLM_BASE_URL", srv.URL)
	t.Setenv("LLM_API_KEY", "k")
	var hist []Message
	for i := 0; i < 20; i++ {
		hist = append(hist, Message{Role: "user", Content: "q"}, Message{Role: "assistant", Content: "a"})
	}
	r := Chat(context.Background(), ResolveConfig(Config{}), samplePack(), hist, "What is the dividend yield?")
	if !r.UsedLLM || len(r.Citations) != 1 || r.Citations[0].ID != "F4" {
		t.Fatalf("reply = %+v", r)
	}
	if len(got) != 1+MaxChatHistory+1 || got[len(got)-1].Content != "What is the dividend yield?" {
		t.Fatalf("sent %d messages", len(got))
	}
}

func TestFactLookupWithoutModel(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_BASE_URL", "")
	r := Chat(context.Background(), ResolveConfig(Config{}), samplePack(), nil, "How much profit did it make?")
	if r.UsedLLM || r.Label != "Fact lookup (no AI)" || len(r.Citations) == 0 || r.Citations[0].ID != "F3" {
		t.Fatalf("lookup = %+v", r)
	}
	r = FactLookup(samplePack(), "weather tomorrow")
	if len(r.Citations) != 0 || !strings.Contains(r.Text, "Data available for JKH.N0000: Market, Financials, Dividends") {
		t.Fatalf("no-match lookup = %+v", r)
	}
}

func TestConversationMarkdown(t *testing.T) {
	p := samplePack()
	at := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	md := ConversationMarkdown("JKH dividends", []string{"JKH.N0000"}, []ExportMessage{
		{Role: "user", Content: "Dividend yield?", At: at},
		{Role: "assistant", Content: "0.47% [F4].", UsedLLM: true, Model: "m", Citations: []Fact{p.Facts[3]}, At: at},
	}, at)
	for _, want := range []string{"# JKH dividends", "- Symbols: JKH.N0000", "## Question · 2026-12-05 06:00 UTC", "## AI answer (m)",
		"**Sources**", "- [F4] JKH.N0000 · Dividends · Dividend yield (TTM): 0.47% (dividend notices)"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}
