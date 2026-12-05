package store

import (
	"context"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

func TestValidateBriefSettings(t *testing.T) {
	ok := db.BriefSettings{MorningTime: "08:45", DigestTime: "16:00"}
	if err := ValidateBriefSettings(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []db.BriefSettings{
		{MorningTime: "09:31", DigestTime: "16:00"}, // after the open
		{MorningTime: "04:59", DigestTime: "16:00"},
		{MorningTime: "8:45", DigestTime: "16:00"},
		{MorningTime: "08:45", DigestTime: "14:00"}, // before the close
		{MorningTime: "08:45", DigestTime: "21:01"},
		{MorningTime: "08:45", DigestTime: "24:00"},
	} {
		if ValidateBriefSettings(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestBriefTitleAndMessage(t *testing.T) {
	if got := BriefTitle(BriefMorning, "2026-12-04"); got != "Morning brief · Fri 4 Dec 2026" {
		t.Fatalf("title = %q", got)
	}
	if got := BriefTitle(BriefDigest, "bad"); got != "News digest · bad" {
		t.Fatalf("title = %q", got)
	}
	b := db.Brief{ID: 7, Kind: BriefMorning, ForDate: "2026-12-04", Title: "Morning brief · Fri 4 Dec 2026"}
	sum := llm.Summary{Label: "AI summary", Text: "## Market\n- ASPI rose **1.2%** [F1].", Disclaimer: "Not financial advice.", UsedLLM: true,
		Citations: []llm.Fact{{ID: "F1", Label: "ASPI", Value: "+1.2%", Source: "CSE"}}}
	m := NewBriefMessage(b, sum)
	if m.Link != "/?desk=ai&brief=7" || !m.UsedLLM || m.Label != "AI summary" {
		t.Fatalf("message = %+v", m)
	}
	if !strings.Contains(m.Markdown, "Sources:") || !strings.Contains(m.Markdown, "[F1]") || !strings.Contains(m.Markdown, "Not financial advice.") {
		t.Fatalf("markdown = %s", m.Markdown)
	}
	if strings.Contains(m.Text, "**") || strings.Contains(m.Text, "## ") || strings.Contains(m.Text, "_AI summary_") {
		t.Fatalf("plain text kept markup: %s", m.Text)
	}
}

func TestFirstLines(t *testing.T) {
	md := "# Morning brief\n_AI summary_\n\n- ASPI closed up 1.2% [F1, F2].\n- Foreign net buying [T3]\n- third\n"
	if got := firstLines(md, 2); got != "ASPI closed up 1.2%. · Foreign net buying" {
		t.Fatalf("firstLines = %q", got)
	}
	long := strings.Repeat("x", 400)
	if got := firstLines(long, 1); len(got) > 290 || !strings.HasSuffix(got, "…") {
		t.Fatalf("not truncated: %d", len(got))
	}
}

func TestMacroValue(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := map[string]MacroTickerItem{
		"":                    {Unit: "pct"},
		"LKR 299.5 per USD":   {Unit: "lkr_per_usd", Value: f(299.5)},
		"USD 82.1 per barrel": {Unit: "usd_bbl", Value: f(82.1)},
		"1.5x":                {Unit: "x", Value: f(1.5)},
		"7.5% (+25 bps)":      {Unit: "pct", Value: f(7.5), Change: f(25), ChangeUnit: "bps"},
	}
	for want, it := range cases {
		if got := macroValue(it); got != want {
			t.Errorf("macroValue(%+v) = %q, want %q", it, got, want)
		}
	}
}

func TestChartFactPack(t *testing.T) {
	if p := ChartFactPack(&ChartAnalysis{Symbol: "X.N0000"}); len(p.Facts) != 0 || len(p.Gaps) == 0 {
		t.Fatalf("empty analysis should be a gap: %+v", p)
	}
	r := 4.2
	a := &ChartAnalysis{Symbol: "JKH.N0000", Name: "John Keells", AsOf: "2026-12-04", Close: 20.5, Bars: 300,
		Returns:    map[string]*float64{"1M": &r, "1Y": nil},
		Indicators: []IndicatorValue{{Key: "rsi:14", Label: "RSI 14", Values: map[string]float64{"rsi": 61.234}}, {Key: "sma:200", Label: "SMA 200"}},
		Readings:   []prices.SignalReading{{Title: "Trend", Value: "Above SMA 200", Tone: prices.TonePositive}, {Title: "Cross", Tone: prices.ToneNA}},
		Levels:     []prices.Level{{Kind: "support", Price: 19.8, Low: 19.5, High: 20, Touches: 3, LastTouch: "2026-11-20", DistancePct: -3.4}},
	}
	p := ChartFactPack(a)
	text := p.Render()
	for _, want := range []string{"LKR 20.5", "Return over 1M", "RSI 14", "rsi 61.23", "Trend (heuristic, positive)", "Support zone", "3 touches"} {
		if !strings.Contains(text, want) {
			t.Errorf("pack misses %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Cross") || strings.Contains(text, "SMA 200:") || strings.Contains(text, "1Y") {
		t.Errorf("pack kept n/a values:\n%s", text)
	}
	// Without a model the chart read is the labelled structured template.
	sum := llm.Summarize(context.Background(), llm.Config{}, p, llm.KindChart)
	if sum.UsedLLM || sum.Text == "" || sum.Disclaimer == "" {
		t.Fatalf("fallback = %+v", sum)
	}
}
