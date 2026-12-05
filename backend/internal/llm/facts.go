package llm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Fact is one numbered statement of stored data that an AI answer may cite as [F#]. Facts are the
// only material the model is given, so every claim it makes can be traced back to a source.
type Fact struct {
	ID      string `json:"id"`      // F1, F2 ...
	Subject string `json:"subject"` // symbol the fact is about
	Section string `json:"section"` // Market, Financials, Valuation, Ownership, Dividends, Events, Announcements, News, Filing
	Label   string `json:"label"`
	Value   string `json:"value"`
	Source  string `json:"source"`
	AsOf    string `json:"asOf,omitempty"`
	Page    int    `json:"page,omitempty"` // filing page the number was read from
	// Volatile facts (live price, news) are left out of Hash, so a cached summary is refreshed
	// when filings, dividends, ownership or events change, not on every price tick.
	Volatile bool `json:"volatile,omitempty"`
}

// FactPack is the grounded context of one AI request.
type FactPack struct {
	Subject   string   `json:"subject"`
	Title     string   `json:"title"`
	Facts     []Fact   `json:"facts"`
	Gaps      []string `json:"gaps,omitempty"`      // data that is not available, with the reason
	PagesRead []int    `json:"pagesRead,omitempty"` // filing summaries: pages the parser read
	Pages     int      `json:"pages,omitempty"`     // filing summaries: pages in the document
}

// NewFactPack starts an empty pack.
func NewFactPack(subject, title string) *FactPack {
	return &FactPack{Subject: subject, Title: title, Facts: []Fact{}}
}

// Add appends a fact unless value is empty or "n/a", and returns its id ("" when skipped).
func (p *FactPack) Add(section, label, value, source, asOf string) string {
	return p.AddPage(section, label, value, source, asOf, 0)
}

// AddPage appends a fact read from a filing page.
func (p *FactPack) AddPage(section, label, value, source, asOf string, page int) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "n/a") {
		return ""
	}
	id := "F" + strconv.Itoa(len(p.Facts)+1)
	p.Facts = append(p.Facts, Fact{ID: id, Subject: p.Subject, Section: section, Label: label, Value: value,
		Source: source, AsOf: asOf, Page: page})
	return id
}

// AddVolatile appends a fact that changes intraday (see Fact.Volatile).
func (p *FactPack) AddVolatile(section, label, value, source, asOf string) string {
	id := p.Add(section, label, value, source, asOf)
	if id != "" {
		p.Facts[len(p.Facts)-1].Volatile = true
	}
	return id
}

// Gap records data that could not be included.
func (p *FactPack) Gap(section, reason string) {
	p.Gaps = append(p.Gaps, section+": "+reason)
}

// Lookup finds a fact by id.
func (p *FactPack) Lookup(id string) (Fact, bool) {
	for _, f := range p.Facts {
		if f.ID == id {
			return f, true
		}
	}
	return Fact{}, false
}

// Hash identifies the content of the pack (not the ids), so a cached summary is reused only
// while the underlying data is unchanged.
func (p *FactPack) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s\n", p.Subject, p.Title)
	for _, f := range p.Facts {
		if f.Volatile {
			continue
		}
		fmt.Fprintf(h, "%s|%s|%s|%s|%s|%s|%d\n", f.Subject, f.Section, f.Label, f.Value, f.Source, f.AsOf, f.Page)
	}
	for _, g := range p.Gaps {
		fmt.Fprintf(h, "gap|%s\n", g)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Render lists the facts for a prompt, one per line.
func (p *FactPack) Render() string {
	var b strings.Builder
	for _, f := range p.Facts {
		b.WriteString(FactLine(f))
		b.WriteByte('\n')
	}
	if len(p.Gaps) > 0 {
		b.WriteString("\nNot available:\n")
		for _, g := range p.Gaps {
			b.WriteString("- " + g + "\n")
		}
	}
	return b.String()
}

// FactLine renders one fact: "[F3] JKH.N0000 · Financials · Revenue (TTM): LKR 312.4bn (parsed filings, 2026-09-30, p.4)".
func FactLine(f Fact) string {
	var src []string
	if f.Source != "" {
		src = append(src, f.Source)
	}
	if f.AsOf != "" {
		src = append(src, f.AsOf)
	}
	if f.Page > 0 {
		src = append(src, "p."+strconv.Itoa(f.Page))
	}
	line := fmt.Sprintf("[%s] %s · %s · %s: %s", f.ID, f.Subject, f.Section, f.Label, f.Value)
	if len(src) > 0 {
		line += " (" + strings.Join(src, ", ") + ")"
	}
	return line
}

// MergePacks combines packs (compare mode), renumbering fact ids F1..Fn across all of them.
func MergePacks(packs ...*FactPack) *FactPack {
	var subjects, titles []string
	out := &FactPack{Facts: []Fact{}}
	for _, p := range packs {
		if p == nil {
			continue
		}
		subjects = append(subjects, p.Subject)
		titles = append(titles, p.Title)
		for _, f := range p.Facts {
			f.ID = "F" + strconv.Itoa(len(out.Facts)+1)
			out.Facts = append(out.Facts, f)
		}
		for _, g := range p.Gaps {
			out.Gaps = append(out.Gaps, p.Subject+" "+g)
		}
	}
	out.Subject = strings.Join(subjects, " vs ")
	out.Title = strings.Join(titles, " vs ")
	return out
}

// Citations are [F#] for stored facts and [T#] for tool results (tool-calling chat).
var citationRe = regexp.MustCompile(`\[([FT]\d+(?:\s*[,;]\s*[FT]\d+)*)\]`)
var citationIDRe = regexp.MustCompile(`[FT]\d+`)

// ParseCitations returns the facts cited in text as [F#] or [F1, F2], in order of first use,
// and the cited ids that do not exist in the pack.
func ParseCitations(text string, p *FactPack) (cited []Fact, unknown []string) {
	seen := map[string]bool{}
	cited = []Fact{}
	for _, m := range citationRe.FindAllStringSubmatch(text, -1) {
		for _, id := range citationIDRe.FindAllString(m[1], -1) {
			if seen[id] {
				continue
			}
			seen[id] = true
			if f, ok := p.Lookup(id); ok {
				cited = append(cited, f)
			} else {
				unknown = append(unknown, id)
			}
		}
	}
	return cited, unknown
}

// ---- number formatting for fact values ----

// LKR formats an amount in rupees with a bn / mn suffix.
func LKR(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return fmt.Sprintf("LKR %sbn", trimFloat(v/1e9, 2))
	case a >= 1e6:
		return fmt.Sprintf("LKR %smn", trimFloat(v/1e6, 1))
	}
	return "LKR " + trimFloat(v, 2)
}

// PerShare formats a per-share amount.
func PerShare(v float64) string { return "LKR " + trimFloat(v, 2) }

// Pct formats a percentage (two decimals under 10%, one above).
func Pct(v float64) string {
	if math.Abs(v) < 10 {
		return trimFloat(v, 2) + "%"
	}
	return trimFloat(v, 1) + "%"
}

// SignedPct formats a change with its sign.
func SignedPct(v float64) string {
	if v > 0 {
		return "+" + Pct(v)
	}
	return Pct(v)
}

// Times formats a multiple.
func Times(v float64) string { return trimFloat(v, 1) + "x" }

func trimFloat(v float64, dp int) string {
	s := strconv.FormatFloat(v, 'f', dp, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// sectionOrder fixes the order of the structured (non-AI) summary.
var sectionOrder = []string{"Filing", "Macro", "Market", "Price", "Movers", "Foreign flow", "Indicators", "Signals", "Levels",
	"Financials", "Valuation", "Dividends", "Ownership", "Events", "Holdings", "Watchlist", "Announcements", "News", "Tool"}

func orderedSections(facts []Fact) []string {
	present := map[string]bool{}
	for _, f := range facts {
		present[f.Section] = true
	}
	var out []string
	for _, s := range sectionOrder {
		if present[s] {
			out = append(out, s)
			delete(present, s)
		}
	}
	var rest []string
	for s := range present {
		rest = append(rest, s)
	}
	sort.Strings(rest)
	return append(out, rest...)
}
