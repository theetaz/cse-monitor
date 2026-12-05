// Package keywords matches user-defined monitors (words, phrases, tickers and
// preset categories) against news headlines, CSE announcements and financial
// filings, and reports where each term matched so the UI can highlight it.
// It does no I/O.
//
// Matching is token based: text is split into runs of letters and digits, so
// "rights issue" matches "Rights-Issue", "RIGHTS  ISSUE" and "rights issue,"
// but not "copyrights issued". A trailing * matches any word ending
// ("acqui*" matches acquire, acquired, acquisition). Short all-capital terms
// such as "CBSL", "IMF" or "OPR" are matched case-sensitively, so they do not
// fire on ordinary words.
package keywords

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sources a monitor can watch.
const (
	SourceNews         = "news"
	SourceAnnouncement = "announcement"
	SourceFiling       = "filing"
)

// AllSources lists the sources in display order.
var AllSources = []string{SourceNews, SourceAnnouncement, SourceFiling}

// Match modes.
const (
	ModeAny = "any" // at least one term, ticker or category
	ModeAll = "all" // every term, ticker and category
)

// Limits keep monitors cheap to evaluate.
const (
	MaxTerms    = 20
	MaxTermLen  = 80
	MaxSymbols  = 10
	MaxMonitors = 25
)

// Spec is a monitor definition.
type Spec struct {
	Terms      []string `json:"terms"`
	Exclude    []string `json:"exclude"`
	Symbols    []string `json:"symbols"`
	Categories []string `json:"categories"`
	Mode       string   `json:"mode"`
	Sources    []string `json:"sources"`
}

// Doc is one item to match.
type Doc struct {
	Source  string
	Title   string
	Summary string
	// Symbol is the listed security the item is about, when known.
	Symbol string
	// Category is the alert category of an announcement (see alerts.Classify).
	Category string
}

// Span is a highlighted range of a field, in bytes of the UTF-8 string and
// in UTF-16 code units (for JavaScript string slicing).
type Span struct {
	Field string `json:"field"` // title | summary
	Start int    `json:"start"`
	End   int    `json:"end"`
	// JSStart/JSEnd index the same range in UTF-16 code units.
	JSStart int    `json:"jsStart"`
	JSEnd   int    `json:"jsEnd"`
	Term    string `json:"term"`
}

// Result is a successful match.
type Result struct {
	Matched []string `json:"matched"` // the terms, tickers and categories that matched
	Spans   []Span   `json:"spans"`
}

// Normalize validates and cleans a spec in place.
func Normalize(s *Spec) error {
	clean := func(in []string, max int, what string) ([]string, error) {
		out := make([]string, 0, len(in))
		seen := map[string]bool{}
		for _, t := range in {
			t = strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(t), `"'“”‘’`)), " ")
			if t == "" {
				continue
			}
			if utf8.RuneCountInString(t) > MaxTermLen {
				return nil, fmt.Errorf("%s %q is too long (max %d characters)", what, t, MaxTermLen)
			}
			if len(tokenize(t)) == 0 {
				return nil, fmt.Errorf("%s %q has no letters or digits", what, t)
			}
			k := strings.ToLower(t)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, t)
		}
		if len(out) > max {
			return nil, fmt.Errorf("too many %ss (max %d)", what, max)
		}
		return out, nil
	}
	var err error
	if s.Terms, err = clean(s.Terms, MaxTerms, "term"); err != nil {
		return err
	}
	if s.Exclude, err = clean(s.Exclude, MaxTerms, "excluded term"); err != nil {
		return err
	}
	syms := make([]string, 0, len(s.Symbols))
	seen := map[string]bool{}
	for _, sym := range s.Symbols {
		sym = strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sym), "$")))
		if sym == "" || seen[sym] {
			continue
		}
		if !validSymbol(sym) {
			return fmt.Errorf("ticker %q is not a CSE symbol such as JKH or JKH.N0000", sym)
		}
		seen[sym] = true
		syms = append(syms, sym)
	}
	if len(syms) > MaxSymbols {
		return fmt.Errorf("too many tickers (max %d)", MaxSymbols)
	}
	s.Symbols = syms
	cats := make([]string, 0, len(s.Categories))
	seen = map[string]bool{}
	for _, c := range s.Categories {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" || seen[c] {
			continue
		}
		if _, ok := PresetByKey(c); !ok {
			return fmt.Errorf("unknown category %q", c)
		}
		seen[c] = true
		cats = append(cats, c)
	}
	s.Categories = cats
	if len(s.Terms)+len(s.Symbols)+len(s.Categories) == 0 {
		return errors.New("add at least one word, phrase, ticker or category")
	}
	s.Mode = strings.ToLower(strings.TrimSpace(s.Mode))
	if s.Mode == "" {
		s.Mode = ModeAny
	}
	if s.Mode != ModeAny && s.Mode != ModeAll {
		return errors.New("mode must be any or all")
	}
	srcs := make([]string, 0, len(s.Sources))
	seen = map[string]bool{}
	for _, src := range s.Sources {
		src = strings.ToLower(strings.TrimSpace(src))
		if src == "" || seen[src] {
			continue
		}
		if src != SourceNews && src != SourceAnnouncement && src != SourceFiling {
			return fmt.Errorf("unknown source %q (use news, announcement or filing)", src)
		}
		seen[src] = true
		srcs = append(srcs, src)
	}
	if len(srcs) == 0 {
		srcs = append(srcs, AllSources...)
	}
	s.Sources = srcs
	return nil
}

func validSymbol(s string) bool {
	if len(s) < 2 || len(s) > 12 {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' && i > 0:
		default:
			return false
		}
	}
	return true
}

// issuer is the company code shared by every share line (JKH for JKH.N0000).
func issuer(sym string) string {
	return strings.SplitN(strings.ToUpper(strings.TrimSpace(sym)), ".", 2)[0]
}

// ---- tokenizer ----

type token struct {
	start, end int    // byte offsets in the original text
	lower      string // lower-cased token
	raw        string
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func tokenize(s string) []token {
	var out []token
	start := -1
	for i, r := range s {
		if isWordRune(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			out = append(out, token{start: start, end: i, lower: strings.ToLower(s[start:i]), raw: s[start:i]})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, token{start: start, end: len(s), lower: strings.ToLower(s[start:]), raw: s[start:]})
	}
	return out
}

// ---- compiled patterns ----

// word is one element of a phrase pattern.
type word struct {
	text      string // lower-case, or exact when caseExact
	prefix    bool   // trailing * wildcard
	caseExact bool
}

type phrase struct {
	words []word
	label string
}

// compilePhrase turns "rights issue" or "acquir*" into a pattern.
func compilePhrase(term string) (phrase, bool) {
	p := phrase{label: term}
	fields := strings.Fields(term)
	for i, f := range fields {
		prefix := false
		if i == len(fields)-1 && strings.HasSuffix(f, "*") {
			prefix = true
			f = strings.TrimSuffix(f, "*")
		}
		toks := tokenize(f)
		for j, t := range toks {
			w := word{text: t.lower, prefix: prefix && j == len(toks)-1}
			if isAcronym(t.raw) {
				w.text, w.caseExact = t.raw, true
			}
			p.words = append(p.words, w)
		}
	}
	return p, len(p.words) > 0
}

// isAcronym: 2–5 characters, all capital letters (digits allowed), at least
// one letter. Such terms match case-sensitively.
func isAcronym(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < 2 || n > 5 {
		return false
	}
	letters := 0
	for _, r := range s {
		switch {
		case unicode.IsUpper(r):
			letters++
		case unicode.IsDigit(r):
		default:
			return false
		}
	}
	return letters > 0
}

func (w word) matches(t token) bool {
	if w.caseExact {
		if w.prefix {
			return strings.HasPrefix(t.raw, w.text)
		}
		return t.raw == w.text
	}
	if w.prefix {
		return strings.HasPrefix(t.lower, w.text)
	}
	return t.lower == w.text
}

// find returns every [startToken, endToken) occurrence of p in toks.
func (p phrase) find(toks []token) [][2]int {
	var out [][2]int
	n := len(p.words)
	for i := 0; i+n <= len(toks); i++ {
		ok := true
		for j := 0; j < n; j++ {
			if !p.words[j].matches(toks[i+j]) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, [2]int{i, i + n})
		}
	}
	return out
}

// group is one requirement of a monitor: a term, a ticker or a category.
// It is satisfied when any of its phrases matches (or a structural check holds).
type group struct {
	label    string
	phrases  []phrase
	symbol   string   // issuer code for ticker groups
	annCats  []string // announcement categories that satisfy a category group
	filingOK bool     // any financial filing satisfies the category
}

// Matcher is a compiled monitor.
type Matcher struct {
	groups  []group
	exclude []phrase
	mode    string
	sources map[string]bool
}

// NameFunc returns the company name of a symbol ("" when unknown).
type NameFunc func(symbol string) string

// Compile builds a matcher from a normalised spec. names resolves tickers to
// company names so that headlines naming the company match too.
func Compile(s Spec, names NameFunc) (*Matcher, error) {
	if err := Normalize(&s); err != nil {
		return nil, err
	}
	m := &Matcher{mode: s.Mode, sources: map[string]bool{}}
	for _, src := range s.Sources {
		m.sources[src] = true
	}
	for _, t := range s.Terms {
		if p, ok := compilePhrase(t); ok {
			m.groups = append(m.groups, group{label: t, phrases: []phrase{p}})
		}
	}
	for _, sym := range s.Symbols {
		iss := issuer(sym)
		g := group{label: sym, symbol: iss}
		// The ticker code itself, matched exactly in capitals.
		g.phrases = append(g.phrases, phrase{label: sym, words: []word{{text: iss, caseExact: true}}})
		if names != nil {
			if name := CompanyStem(names(sym)); name != "" {
				if p, ok := compilePhrase(name); ok {
					p.label = sym
					// Company names match case-insensitively even when written in capitals.
					for i := range p.words {
						p.words[i].caseExact = false
						p.words[i].text = strings.ToLower(p.words[i].text)
					}
					g.phrases = append(g.phrases, p)
				}
			}
		}
		m.groups = append(m.groups, g)
	}
	for _, c := range s.Categories {
		pre, _ := PresetByKey(c)
		g := group{label: pre.Label, annCats: pre.AnnouncementCategories, filingOK: pre.AllFilings}
		for _, ph := range pre.Phrases {
			if p, ok := compilePhrase(ph); ok {
				p.label = pre.Label
				g.phrases = append(g.phrases, p)
			}
		}
		m.groups = append(m.groups, g)
	}
	for _, t := range s.Exclude {
		if p, ok := compilePhrase(t); ok {
			m.exclude = append(m.exclude, p)
		}
	}
	return m, nil
}

// CompanyStem strips legal suffixes from a company name ("John Keells Holdings
// PLC" -> "John Keells Holdings") so headlines that drop them still match.
// Names shorter than two words are not used (too ambiguous).
func CompanyStem(name string) string {
	fields := strings.Fields(strings.NewReplacer(",", " ", ".", " ").Replace(name))
	for len(fields) > 0 {
		last := strings.ToUpper(fields[len(fields)-1])
		if last == "PLC" || last == "LIMITED" || last == "LTD" || last == "COMPANY" || last == "CO" || last == "(PVT)" {
			fields = fields[:len(fields)-1]
			continue
		}
		break
	}
	if len(fields) < 2 {
		return ""
	}
	return strings.Join(fields, " ")
}

// Watches reports whether the monitor looks at a source.
func (m *Matcher) Watches(source string) bool { return m.sources[source] }

type field struct {
	name string
	text string
	toks []token
}

// Match tests a document. It returns the matched labels and highlight spans.
func (m *Matcher) Match(d Doc) (Result, bool) {
	if !m.sources[d.Source] {
		return Result{}, false
	}
	fields := []field{{name: "title", text: d.Title}, {name: "summary", text: d.Summary}}
	for i := range fields {
		fields[i].toks = tokenize(fields[i].text)
	}
	for _, ex := range m.exclude {
		for _, f := range fields {
			if len(ex.find(f.toks)) > 0 {
				return Result{}, false
			}
		}
	}
	var res Result
	hits := 0
	for _, g := range m.groups {
		ok := false
		for _, f := range fields {
			for _, p := range g.phrases {
				for _, occ := range p.find(f.toks) {
					ok = true
					st, en := f.toks[occ[0]].start, f.toks[occ[1]-1].end
					res.Spans = append(res.Spans, Span{Field: f.name, Start: st, End: en,
						JSStart: utf16Len(f.text[:st]), JSEnd: utf16Len(f.text[:en]), Term: g.label})
				}
			}
		}
		if g.symbol != "" && d.Symbol != "" && issuer(d.Symbol) == g.symbol {
			ok = true
		}
		if !ok && d.Source == SourceAnnouncement && d.Category != "" {
			for _, c := range g.annCats {
				if c == d.Category {
					ok = true
				}
			}
		}
		if !ok && d.Source == SourceFiling && g.filingOK {
			ok = true
		}
		if ok {
			hits++
			res.Matched = append(res.Matched, g.label)
		} else if m.mode == ModeAll {
			return Result{}, false
		}
	}
	if hits == 0 {
		return Result{}, false
	}
	res.Spans = mergeSpans(res.Spans)
	return res, true
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// mergeSpans sorts spans and merges overlapping ones per field.
func mergeSpans(in []Span) []Span {
	if len(in) <= 1 {
		return in
	}
	sort.Slice(in, func(i, j int) bool {
		if in[i].Field != in[j].Field {
			return in[i].Field > in[j].Field // title before summary
		}
		if in[i].Start != in[j].Start {
			return in[i].Start < in[j].Start
		}
		return in[i].End > in[j].End
	})
	out := []Span{in[0]}
	for _, s := range in[1:] {
		last := &out[len(out)-1]
		if s.Field == last.Field && s.Start < last.End {
			if s.End > last.End {
				last.End, last.JSEnd = s.End, s.JSEnd
			}
			continue
		}
		out = append(out, s)
	}
	return out
}
