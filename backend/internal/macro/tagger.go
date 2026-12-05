package macro

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Tag links a news headline (or summary) to a listed company.
type Tag struct {
	Symbol      string `json:"symbol"`      // preferred line, e.g. JKH.N0000
	CompanyCode string `json:"companyCode"` // e.g. JKH
	Company     string `json:"company"`     // legal name from the security master
	Match       string `json:"match"`       // the text that matched, as written
	Kind        string `json:"kind"`        // name | alias | ticker
}

type tagPattern struct {
	tokens []string
	code   string
	kind   string // name | alias
	// acronym aliases ("SLT", "DCSL") must appear in capitals; single-word patterns must at least
	// be capitalised.
	upper bool
}

// Tagger finds listed companies in free text using the security master: full company names
// (legal-form words dropped), the press aliases in CompanyAliases, and bare ticker codes written
// in capitals. Longer patterns win, and each word is used by one match only, so "John Keells
// Hotels" tags KHL and not JKH.
type Tagger struct {
	patterns []tagPattern
	symbols  map[string]string // company code -> preferred symbol
	names    map[string]string // company code -> legal name
	aliases  map[string][]string
}

var (
	tokenSplitRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	possessiveRe = regexp.MustCompile(`(?i)(\p{L})['’]s\b`)
	quoteDropRe  = regexp.MustCompile(`['’‘“”"]`)
)

// tagStopWords are dropped from names and text alike (same set as the CSE name resolver).
var tagStopWords = map[string]bool{
	"PLC": true, "LIMITED": true, "LTD": true, "THE": true, "COMPANY": true, "CO": true, "UNITS": true,
	"PVT": true, "PRIVATE": true, "INC": true,
}

type textToken struct {
	norm  string // upper case
	orig  string
	cap   bool // first letter upper case
	upper bool // all letters upper case
}

// tokenize splits text into comparable words. Possessive 's is dropped ("Morison's" → MORISON),
// other apostrophes are removed ("People's" → PEOPLES is avoided by the possessive rule), "&" is
// read as AND, and legal-form words are skipped.
func tokenize(text string) []textToken {
	s := possessiveRe.ReplaceAllString(text, "$1")
	s = quoteDropRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&", " and ")
	parts := tokenSplitRe.Split(s, -1)
	out := make([]textToken, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		n := strings.ToUpper(p)
		if tagStopWords[n] {
			continue
		}
		r := []rune(p)
		hasLower := false
		for _, c := range r {
			if unicode.IsLower(c) {
				hasLower = true
				break
			}
		}
		out = append(out, textToken{norm: n, orig: p, cap: unicode.IsUpper(r[0]) || unicode.IsDigit(r[0]), upper: !hasLower})
	}
	return out
}

func normTokens(s string) []string {
	toks := tokenize(s)
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.norm
	}
	return out
}

func allGeneric(tokens []string) bool {
	for _, t := range tokens {
		if !genericNameWords[t] {
			return false
		}
	}
	return true
}

var parenText = regexp.MustCompile(`\([^)]*\)`)

func shareRank(symbol string) int {
	switch cse.ParseShareClass(symbol).Code {
	case "N":
		return 0
	case "X":
		return 1
	case "":
		return 2
	case "D":
		return 4
	default:
		return 3
	}
}

// NewTagger indexes the listed securities. Securities no longer listed are ignored.
func NewTagger(secs []cse.Security) *Tagger {
	t := &Tagger{symbols: map[string]string{}, names: map[string]string{}, aliases: map[string][]string{}}
	for _, s := range secs {
		if s.ListingStatus == cse.ListingNotListed || s.Symbol == "" {
			continue
		}
		code := s.CompanyCode
		if code == "" {
			code = cse.CompanyCode(s.Symbol)
		}
		if cur, ok := t.symbols[code]; !ok || shareRank(s.Symbol) < shareRank(cur) || (shareRank(s.Symbol) == shareRank(cur) && s.Symbol < cur) {
			t.symbols[code] = s.Symbol
		}
		if _, ok := t.names[code]; !ok || s.ShareClass == "N" {
			t.names[code] = strings.TrimSpace(s.CompanyName)
		}
	}

	type candidate struct {
		p     tagPattern
		alias bool
	}
	byKey := map[string][]candidate{}
	add := func(tokens []string, code, kind string, upper bool) {
		if len(tokens) == 0 {
			return
		}
		key := strings.Join(tokens, " ")
		for i, c := range byKey[key] {
			if c.p.code == code {
				if kind == "alias" && !c.alias { // a curated alias outranks the derived name
					byKey[key][i] = candidate{p: tagPattern{tokens: tokens, code: code, kind: kind, upper: upper}, alias: true}
				}
				return
			}
		}
		byKey[key] = append(byKey[key], candidate{p: tagPattern{tokens: tokens, code: code, kind: kind, upper: upper}, alias: kind == "alias"})
	}

	codes := make([]string, 0, len(t.names))
	for code := range t.names {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		name := parenText.ReplaceAllString(t.names[code], " ")
		toks := normTokens(name)
		joined := strings.Join(toks, "")
		mentionable := (len(toks) >= 2 && len(joined) >= 8) || (len(toks) == 1 && len(joined) >= 9)
		if mentionable && !allGeneric(toks) {
			add(toks, code, "name", false)
		}
		// "John Keells Holdings" is usually written "John Keells": drop a trailing Holdings / Group
		// when what is left is still a specific two-word name.
		if n := len(toks); n >= 3 && (toks[n-1] == "HOLDINGS" || toks[n-1] == "GROUP") {
			short := toks[:n-1]
			if len(strings.Join(short, "")) >= 8 && !allGeneric(short) {
				add(short, code, "name", false)
			}
		}
		for _, a := range CompanyAliases[code] {
			at := normTokens(a)
			upper := len(at) == 1 && strings.ToUpper(a) == a && len(a) <= 6
			add(at, code, "alias", upper)
			t.aliases[code] = append(t.aliases[code], a)
		}
	}

	for _, cands := range byKey {
		// One company per pattern. A curated alias settles a clash with an automatic name
		// ("John Keells" is JKH, not John Keells PLC); otherwise an ambiguous name is dropped.
		var aliasC []candidate
		for _, c := range cands {
			if c.alias {
				aliasC = append(aliasC, c)
			}
		}
		switch {
		case len(cands) == 1:
			t.patterns = append(t.patterns, cands[0].p)
		case len(aliasC) == 1:
			t.patterns = append(t.patterns, aliasC[0].p)
		}
	}
	sort.SliceStable(t.patterns, func(i, j int) bool {
		a, b := t.patterns[i], t.patterns[j]
		if len(a.tokens) != len(b.tokens) {
			return len(a.tokens) > len(b.tokens)
		}
		la, lb := len(strings.Join(a.tokens, "")), len(strings.Join(b.tokens, ""))
		if la != lb {
			return la > lb
		}
		return strings.Join(a.tokens, " ") < strings.Join(b.tokens, " ")
	})
	return t
}

// Len reports how many companies the tagger knows.
func (t *Tagger) Len() int {
	if t == nil {
		return 0
	}
	return len(t.symbols)
}

// SymbolFor returns the preferred symbol of a company code.
func (t *Tagger) SymbolFor(code string) string {
	if t == nil {
		return ""
	}
	return t.symbols[strings.ToUpper(code)]
}

// NamesFor returns the legal name and press aliases of a company, for display ("matched on").
func (t *Tagger) NamesFor(code string) (string, []string) {
	if t == nil {
		return "", nil
	}
	code = strings.ToUpper(code)
	return t.names[code], append([]string(nil), t.aliases[code]...)
}

// mostlyUpper reports whether a text is written in capitals (an all-caps headline), where
// capitalisation says nothing about names or tickers.
func mostlyUpper(toks []textToken) bool {
	letters, upper := 0, 0
	for _, t := range toks {
		for _, r := range t.orig {
			if unicode.IsLetter(r) {
				letters++
				if unicode.IsUpper(r) {
					upper++
				}
			}
		}
	}
	return letters >= 12 && upper*10 >= letters*7
}

// Tag returns the companies mentioned in text, in order of appearance.
func (t *Tagger) Tag(text string) []Tag {
	if t == nil || len(t.symbols) == 0 {
		return nil
	}
	toks := tokenize(text)
	if len(toks) == 0 {
		return nil
	}
	caps := mostlyUpper(toks)
	used := make([]bool, len(toks))
	type hit struct {
		pos int
		tag Tag
	}
	var hits []hit
	seen := map[string]bool{}
	record := func(pos int, code, kind, match string) {
		if seen[code] {
			return
		}
		sym := t.symbols[code]
		if sym == "" {
			return
		}
		seen[code] = true
		hits = append(hits, hit{pos: pos, tag: Tag{Symbol: sym, CompanyCode: code, Company: t.names[code], Match: match, Kind: kind}})
	}
	for _, p := range t.patterns {
		n := len(p.tokens)
		for i := 0; i+n <= len(toks); i++ {
			ok := true
			for j := 0; j < n; j++ {
				if used[i+j] || toks[i+j].norm != p.tokens[j] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			if n == 1 && !caps {
				if p.upper && !toks[i].upper {
					continue
				}
				if !toks[i].cap {
					continue
				}
			}
			words := make([]string, n)
			for j := 0; j < n; j++ {
				used[i+j] = true
				words[j] = toks[i+j].orig
			}
			record(i, p.code, p.kind, strings.Join(words, " "))
			break
		}
	}
	// Bare ticker codes written in capitals ("JKH", "JXG secures ..."), skipped in all-caps text.
	if !caps {
		for i, tk := range toks {
			if used[i] || !tk.upper || len(tk.norm) < 3 || tickerBlocklist[tk.norm] {
				continue
			}
			if _, ok := t.symbols[tk.norm]; ok {
				used[i] = true
				record(i, tk.norm, "ticker", tk.orig)
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	out := make([]Tag, len(hits))
	for i, h := range hits {
		out[i] = h.tag
	}
	return out
}

// HasSymbol reports whether tags include the company of symbol (any share class).
func HasSymbol(tags []Tag, symbol string) bool {
	code := cse.CompanyCode(symbol)
	for _, t := range tags {
		if t.CompanyCode == code {
			return true
		}
	}
	return false
}
