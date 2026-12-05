package keywords

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
)

func mustCompile(t *testing.T, s Spec, names NameFunc) *Matcher {
	t.Helper()
	m, err := Compile(s, names)
	if err != nil {
		t.Fatalf("Compile(%+v): %v", s, err)
	}
	return m
}

func highlighted(text string, spans []Span, field string) string {
	var b strings.Builder
	last := 0
	for _, s := range spans {
		if s.Field != field {
			continue
		}
		b.WriteString(text[last:s.Start] + "[" + text[s.Start:s.End] + "]")
		last = s.End
	}
	b.WriteString(text[last:])
	return b.String()
}

func TestPhraseMatchingAndHighlight(t *testing.T) {
	m := mustCompile(t, Spec{Terms: []string{"rights issue", `"Central Bank"`}}, nil)
	cases := []struct {
		title string
		want  string // highlighted title, "" = no match
	}{
		{"Dialog announces Rights-Issue at Rs 10", "Dialog announces [Rights-Issue] at Rs 10"},
		{"RIGHTS  ISSUE: LOLC", "[RIGHTS  ISSUE]: LOLC"},
		{"Central Bank holds rates; rights issue next", "[Central Bank] holds rates; [rights issue] next"},
		{"Copyrights issued to authors", ""},
		{"Rights of minority shareholders", ""},
	}
	for _, c := range cases {
		res, ok := m.Match(Doc{Source: SourceNews, Title: c.title})
		if c.want == "" {
			if ok {
				t.Errorf("%q matched unexpectedly: %+v", c.title, res)
			}
			continue
		}
		if !ok {
			t.Errorf("%q did not match", c.title)
			continue
		}
		if got := highlighted(c.title, res.Spans, "title"); got != c.want {
			t.Errorf("highlight = %q, want %q", got, c.want)
		}
	}
}

func TestAcronymsAreCaseSensitiveAndWildcards(t *testing.T) {
	m := mustCompile(t, Spec{Terms: []string{"CBSL", "acqui*"}}, nil)
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "CBSL keeps policy rates steady"}); !ok {
		t.Error("CBSL should match")
	}
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "cbsl lower case is not the acronym"}); ok {
		t.Error("lower-case cbsl should not match the acronym")
	}
	res, ok := m.Match(Doc{Source: SourceNews, Title: "Hayleys completes acquisition of a stake"})
	if !ok || res.Matched[0] != "acqui*" {
		t.Errorf("wildcard: %+v %v", res, ok)
	}
}

func TestModeAllAndExclude(t *testing.T) {
	m := mustCompile(t, Spec{Terms: []string{"dividend", "bank"}, Mode: ModeAll, Exclude: []string{"interim"}}, nil)
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "Bank declares final dividend"}); !ok {
		t.Error("all terms present should match")
	}
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "Bank profits rise"}); ok {
		t.Error("mode all needs every term")
	}
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "Bank declares interim dividend"}); ok {
		t.Error("excluded word should suppress the match")
	}
}

func TestTickerMatchesCodeNameAndSymbol(t *testing.T) {
	names := func(sym string) string {
		if issuer(sym) == "JKH" {
			return "JOHN KEELLS HOLDINGS PLC"
		}
		return ""
	}
	m := mustCompile(t, Spec{Symbols: []string{"$jkh.n0000"}}, names)
	res, ok := m.Match(Doc{Source: SourceNews, Title: "John Keells Holdings to raise capital", Summary: "JKH said on Monday"})
	if !ok || len(res.Spans) != 2 || res.Matched[0] != "JKH.N0000" {
		t.Fatalf("name+code: %+v %v", res, ok)
	}
	if got := highlighted("JKH said on Monday", res.Spans, "summary"); got != "[JKH] said on Monday" {
		t.Errorf("summary highlight = %q", got)
	}
	if _, ok := m.Match(Doc{Source: SourceAnnouncement, Title: "CASH DIVIDEND", Symbol: "JKH.N0000"}); !ok {
		t.Error("announcement for the symbol should match without the code in text")
	}
	if _, ok := m.Match(Doc{Source: SourceNews, Title: "jkh lower case"}); ok {
		t.Error("ticker codes match only in capitals")
	}
}

func TestCategoryPresets(t *testing.T) {
	m := mustCompile(t, Spec{Categories: []string{"cbsl", "dividend"}}, nil)
	if res, ok := m.Match(Doc{Source: SourceNews, Title: "Monetary Board cuts the OPR by 25 bp"}); !ok || res.Matched[0] != "CBSL and monetary policy" || len(res.Spans) != 2 {
		t.Errorf("cbsl preset: %+v %v", res, ok)
	}
	if _, ok := m.Match(Doc{Source: SourceAnnouncement, Title: "CASH DISTRIBUTION", Category: alerts.CatDividend}); !ok {
		t.Error("announcement category should satisfy the dividend preset")
	}
	r := mustCompile(t, Spec{Categories: []string{"results"}, Sources: []string{SourceFiling}}, nil)
	if _, ok := r.Match(Doc{Source: SourceFiling, Title: "Interim Financial Statements 30.09.2026"}); !ok {
		t.Error("filings satisfy the results preset")
	}
	if _, ok := r.Match(Doc{Source: SourceNews, Title: "Interim financial statements"}); ok {
		t.Error("news is not a watched source here")
	}
}

func TestUTF16Spans(t *testing.T) {
	m := mustCompile(t, Spec{Terms: []string{"rupee"}}, nil)
	title := "📉 Rupee slips"
	res, ok := m.Match(Doc{Source: SourceNews, Title: title})
	if !ok || res.Spans[0].JSStart != 3 || res.Spans[0].JSEnd != 8 || title[res.Spans[0].Start:res.Spans[0].End] != "Rupee" {
		t.Fatalf("spans = %+v", res.Spans)
	}
}

func TestNormalizeErrors(t *testing.T) {
	bad := []Spec{
		{},
		{Terms: []string{"!!!"}},
		{Terms: []string{"x"}, Mode: "most"},
		{Categories: []string{"astrology"}},
		{Symbols: []string{"JK H"}},
		{Terms: []string{"x"}, Sources: []string{"twitter"}},
	}
	for _, s := range bad {
		if err := Normalize(&s); err == nil {
			t.Errorf("Normalize(%+v) accepted", s)
		}
	}
	s := Spec{Terms: []string{" Rights  issue ", "rights issue"}, Symbols: []string{"jkh", "JKH"}}
	if err := Normalize(&s); err != nil || len(s.Terms) != 1 || s.Terms[0] != "Rights issue" || len(s.Symbols) != 1 || len(s.Sources) != 3 {
		t.Fatalf("Normalize = %+v, %v", s, err)
	}
}

func TestCompanyStem(t *testing.T) {
	cases := map[string]string{
		"JOHN KEELLS HOLDINGS PLC":      "JOHN KEELLS HOLDINGS",
		"Commercial Bank of Ceylon PLC": "Commercial Bank of Ceylon",
		"Dialog Axiata PLC.":            "Dialog Axiata",
		"Hayleys PLC":                   "",
		"":                              "",
	}
	for in, want := range cases {
		if got := CompanyStem(in); got != want {
			t.Errorf("CompanyStem(%q) = %q, want %q", in, got, want)
		}
	}
}
