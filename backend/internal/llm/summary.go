package llm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Summary kinds.
const (
	KindStock   = "stock"   // one company (I1)
	KindFiling  = "filing"  // one filing PDF, from its parsed facts (I10)
	KindCompare = "compare" // two companies side by side (I2)
	KindChart   = "chart"   // technical read of one daily chart (C8)
	KindMorning = "morning" // pre-open morning brief (I9)
	KindDigest  = "digest"  // end-of-day news digest (I12)
	// KindDiversification is the narrative of a portfolio diversification report (I11).
	KindDiversification = "diversification"
)

// Labels shown with every answer, so a reader always knows whether a model wrote it.
const (
	LabelAI       = "AI summary"
	LabelTemplate = "Structured summary (no AI)"
	Disclaimer    = "Generated from stored CSE data for research. Not investment advice; check the cited sources."
)

// Summary is an AI or structured summary with the facts it rests on.
type Summary struct {
	Kind        string   `json:"kind"`
	Subject     string   `json:"subject"`
	Title       string   `json:"title"`
	Label       string   `json:"label"`
	Text        string   `json:"text"` // Markdown with [F#] citations
	UsedLLM     bool     `json:"usedLlm"`
	Model       string   `json:"model,omitempty"`
	Reason      string   `json:"reason,omitempty"` // why no model was used
	Citations   []Fact   `json:"citations"`
	Unknown     []string `json:"unknownCitations,omitempty"` // ids the model cited that do not exist
	Facts       []Fact   `json:"facts"`
	Gaps        []string `json:"gaps,omitempty"`
	PagesRead   []int    `json:"pagesRead,omitempty"`
	Pages       int      `json:"pages,omitempty"`
	FactsHash   string   `json:"factsHash"`
	GeneratedAt string   `json:"generatedAt"`
	Cached      bool     `json:"cached"`
	Disclaimer  string   `json:"disclaimer"`
}

const groundingRules = `Rules:
- Use only the numbered facts below. Do not use outside knowledge, and do not guess numbers.
- After every sentence that uses a fact, cite it as [F#] (several as [F1, F4]).
- If something is not in the facts, say it is not in the data. Never invent a value.
- Estimates, heuristics and model outputs in the facts must be described as such.
- No price targets, buy/sell/hold calls or investment advice.
- Write plain, short sentences. Use Markdown headings and bullet points.`

func summaryInstruction(kind string) string {
	switch kind {
	case KindFiling:
		return "Summarise this interim financial filing for an equity analyst: headline results versus the comparative period, " +
			"balance sheet and per-share figures, and any figures flagged for review. Mention which pages the figures came from."
	case KindChart:
		return "Write a short technical read of this daily chart for a retail investor, with sections: Trend, Momentum, " +
			"Volatility and volume, Support and resistance, and Recent events. Use the moving averages, RSI, MACD, Bollinger " +
			"and ADX values, the heuristic signal readings and the support/resistance zones in the facts. Keep it under 200 words. " +
			"Say plainly that these are heuristic readings of past prices, not forecasts or trading signals."
	case KindMorning:
		return "Write a pre-open morning brief for a Colombo Stock Exchange investor, with sections: Overnight and macro, " +
			"Yesterday's market, Movers, Foreign flow, Today's events, and Your holdings and watchlist. One to three short " +
			"bullets per section; skip a section with no facts. Keep it under 300 words."
	case KindDigest:
		return "Write an end-of-day news digest for a Colombo Stock Exchange investor, with sections: Market close, " +
			"Top stories, Company announcements, and Your holdings and watchlist. Group related headlines, one bullet each, " +
			"and say which companies they name. Keep it under 300 words."
	case KindDiversification:
		return "Explain how this portfolio's value is spread for a retail investor, with sections: Overview, Sectors, " +
			"Business lines, Rupee sensitivity, Concentration, and Data gaps. Say which holdings and sectors carry most of the " +
			"value, what the stated principal activities show about overlapping business lines (they are company descriptions, " +
			"not revenue splits), how the USD/LKR estimates are measured (past co-movement, not a forecast), and which heuristic " +
			"flags were raised. Describe; do not recommend trades, target weights or any purchase or sale. Keep it under 300 words."
	case KindCompare:
		return "Compare the two companies for an equity analyst: size, growth, profitability, valuation, dividends, ownership " +
			"and upcoming events. Put the key numbers side by side in a Markdown table, then a few bullet points on the main differences."
	}
	return "Write a research brief on this Colombo Stock Exchange company for an equity analyst, with sections: " +
		"Snapshot, Results and trend, Valuation, Dividends, Ownership, Upcoming events and recent news, and Data gaps. " +
		"Keep it under 300 words."
}

// SummaryMessages builds the prompt of a summary.
func SummaryMessages(p *FactPack, kind string) []Message {
	sys := "You are a careful equity research assistant for the Colombo Stock Exchange.\n" + groundingRules
	user := fmt.Sprintf("%s\n\nSubject: %s (%s)\n\nFacts:\n%s", summaryInstruction(kind), p.Subject, p.Title, p.Render())
	return []Message{{Role: "system", Content: sys}, {Role: "user", Content: user}}
}

// Summarize writes an AI summary of the pack, or a labelled structured summary when no model is
// configured or the request fails. It never returns an empty text.
func Summarize(ctx context.Context, cfg Config, p *FactPack, kind string) Summary {
	out := Summary{Kind: kind, Subject: p.Subject, Title: p.Title, Facts: p.Facts, Gaps: p.Gaps, PagesRead: p.PagesRead,
		Pages: p.Pages, FactsHash: p.Hash(), GeneratedAt: time.Now().UTC().Format(time.RFC3339), Disclaimer: Disclaimer,
		Citations: []Fact{}}
	if len(p.Facts) > 0 && cfg.Enabled() {
		text, err := Complete(ctx, cfg, SummaryMessages(p, kind))
		if err == nil && strings.TrimSpace(text) != "" {
			out.Text = strings.TrimSpace(text)
			out.UsedLLM = true
			out.Model = cfg.Model
			out.Label = LabelAI
			out.Citations, out.Unknown = ParseCitations(out.Text, p)
			return out
		}
		if err != nil {
			out.Reason = "AI request failed, showing the structured summary instead: " + err.Error()
		} else {
			out.Reason = "AI model returned an empty reply, showing the structured summary instead."
		}
	} else if len(p.Facts) == 0 {
		out.Reason = "No stored data for this subject yet."
	} else {
		out.Reason = NotConfiguredReason
	}
	out.Label = LabelTemplate
	out.Text = TemplateSummary(p, kind)
	out.Citations, _ = ParseCitations(out.Text, p)
	return out
}

// TemplateSummary is the structured non-AI summary: every fact, grouped by section, with its
// citation, and the gaps. A compare pack is laid out as a table.
func TemplateSummary(p *FactPack, kind string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "_%s: assembled from stored data without an AI model._\n\n", LabelTemplate)
	if len(p.Facts) == 0 {
		b.WriteString("No stored data is available for " + p.Subject + " yet.\n")
	} else if kind == KindCompare {
		writeCompareTable(&b, p)
	} else {
		if kind == KindFiling && p.Pages > 0 {
			fmt.Fprintf(&b, "Document: %d pages; figures below were read from pages %s.\n\n", p.Pages, joinInts(p.PagesRead))
		}
		for _, sec := range orderedSections(p.Facts) {
			fmt.Fprintf(&b, "### %s\n", sec)
			for _, f := range p.Facts {
				if f.Section != sec {
					continue
				}
				line := fmt.Sprintf("- %s: %s", f.Label, f.Value)
				if f.Page > 0 {
					line += fmt.Sprintf(" (p.%d)", f.Page)
				}
				fmt.Fprintf(&b, "%s [%s]\n", line, f.ID)
			}
			b.WriteString("\n")
		}
	}
	if len(p.Gaps) > 0 {
		b.WriteString("### Not available\n")
		for _, g := range p.Gaps {
			b.WriteString("- " + g + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func writeCompareTable(b *strings.Builder, p *FactPack) {
	var subjects []string
	seenSub := map[string]bool{}
	type key struct{ section, label string }
	var keys []key
	seenKey := map[key]bool{}
	cell := map[key]map[string]Fact{}
	for _, f := range p.Facts {
		if !seenSub[f.Subject] {
			seenSub[f.Subject] = true
			subjects = append(subjects, f.Subject)
		}
		k := key{f.Section, f.Label}
		if !seenKey[k] {
			seenKey[k] = true
			keys = append(keys, k)
			cell[k] = map[string]Fact{}
		}
		if _, dup := cell[k][f.Subject]; !dup {
			cell[k][f.Subject] = f
		}
	}
	b.WriteString("| Section | Item | " + strings.Join(subjects, " | ") + " |\n")
	b.WriteString("|---|---|" + strings.Repeat("---|", len(subjects)) + "\n")
	for _, sec := range orderedSections(p.Facts) {
		for _, k := range keys {
			if k.section != sec {
				continue
			}
			row := []string{k.section, k.label}
			for _, s := range subjects {
				if f, ok := cell[k][s]; ok {
					row = append(row, fmt.Sprintf("%s [%s]", escapeCell(f.Value), f.ID))
				} else {
					row = append(row, "n/a")
				}
			}
			b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		}
	}
	b.WriteString("\n")
}

func escapeCell(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

func joinInts(xs []int) string {
	if len(xs) == 0 {
		return "n/a"
	}
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, ", ")
}
