package cse

import (
	"regexp"
	"sort"
	"strings"
)

// nameStopWords are legal-form and filler tokens ignored when comparing
// company names ("JOHN KEELLS HOLDINGS PLC" == "John Keells Holdings Limited").
var nameStopWords = map[string]bool{
	"PLC": true, "LIMITED": true, "LTD": true, "THE": true, "COMPANY": true,
	"CO": true, "UNITS": true, "PVT": true, "PRIVATE": true, "INC": true,
}

var (
	parenRe   = regexp.MustCompile(`\([^)]*\)`)
	nonAlnum  = regexp.MustCompile(`[^A-Z0-9]+`)
	quoteRepl = strings.NewReplacer("“", " ", "”", " ", "\"", " ", "’", "", "'", "")
)

// NameTokens normalises a company name into comparable tokens: upper case,
// "&" spelled as AND, punctuation removed, legal-form words (PLC, Limited,
// Ltd, Company ...) dropped.
func NameTokens(name string) []string {
	s := strings.ToUpper(quoteRepl.Replace(name))
	s = strings.ReplaceAll(s, "&", " AND ")
	s = nonAlnum.ReplaceAllString(s, " ")
	fields := strings.Fields(s)
	out := fields[:0]
	for _, f := range fields {
		if !nameStopWords[f] {
			out = append(out, f)
		}
	}
	return out
}

// NormalizeCompanyName returns the resolver key for a company name. Tokens are
// joined without spaces so that "C T HOLDINGS", "C.T. Holdings" and
// "CT HOLDINGS" share one key.
func NormalizeCompanyName(name string) string {
	return strings.Join(NameTokens(name), "")
}

// nameKeys returns the primary key plus a variant with parenthesised text
// removed ("CEYLON HOSPITALS PLC (DURDANS)" → also "CEYLONHOSPITALS").
func nameKeys(name string) []string {
	k1 := NormalizeCompanyName(name)
	k2 := NormalizeCompanyName(parenRe.ReplaceAllString(name, " "))
	if k2 == "" || k2 == k1 {
		return []string{k1}
	}
	return []string{k1, k2}
}

// Resolution is the outcome of resolving a company name to CSE securities.
type Resolution struct {
	Symbol      string   `json:"symbol"`      // preferred line: voting (N) if listed
	CompanyCode string   `json:"companyCode"` // symbol root
	Symbols     []string `json:"symbols"`     // every listed line of the company
	Match       string   `json:"match"`       // "exact" | "prefix"
}

// NameResolver maps company names (as printed on CSE announcements, filings
// and news) to symbols, using the security master.
type NameResolver struct {
	byKey    map[string][]string // name key → company codes
	byCode   map[string][]string // company code → symbols (preferred first)
	keys     []string            // sorted keys for prefix lookup
	mentions []mentionPattern
}

type mentionPattern struct {
	tokens []string
	code   string
}

// NewNameResolver indexes securities by normalised company name.
func NewNameResolver(securities []Security) *NameResolver {
	r := &NameResolver{
		byKey:  make(map[string][]string),
		byCode: make(map[string][]string),
	}
	seenPattern := make(map[string]bool)
	for _, s := range securities {
		code := s.CompanyCode
		if code == "" {
			code = CompanyCode(s.Symbol)
		}
		if code == "" || s.Symbol == "" {
			continue
		}
		if s.ListingStatus == ListingNotListed {
			continue
		}
		r.byCode[code] = appendUnique(r.byCode[code], s.Symbol)
		for _, k := range nameKeys(s.CompanyName) {
			if k != "" {
				r.byKey[k] = appendUnique(r.byKey[k], code)
			}
		}
		toks := NameTokens(parenRe.ReplaceAllString(s.CompanyName, " "))
		pk := code + "|" + strings.Join(toks, " ")
		if mentionable(toks) && !seenPattern[pk] {
			seenPattern[pk] = true
			r.mentions = append(r.mentions, mentionPattern{tokens: toks, code: code})
		}
	}
	for code, syms := range r.byCode {
		sort.Slice(syms, func(i, j int) bool {
			return symbolRank(syms[i]) < symbolRank(syms[j]) || (symbolRank(syms[i]) == symbolRank(syms[j]) && syms[i] < syms[j])
		})
		r.byCode[code] = syms
	}
	for k := range r.byKey {
		r.keys = append(r.keys, k)
	}
	sort.Strings(r.keys)
	// Longer names first so "HNB FINANCE" wins over "HNB" style overlaps.
	sort.SliceStable(r.mentions, func(i, j int) bool { return len(r.mentions[i].tokens) > len(r.mentions[j].tokens) })
	return r
}

// symbolRank orders share lines: voting, non-voting, bare code, everything else.
func symbolRank(symbol string) int {
	switch ParseShareClass(symbol).Code {
	case "N":
		return 0
	case "X":
		return 1
	case "":
		return 2
	default:
		return 3
	}
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// Len reports how many companies are indexed.
func (r *NameResolver) Len() int {
	if r == nil {
		return 0
	}
	return len(r.byCode)
}

// Resolve maps a company name to its securities. It tries an exact match on
// the normalised name, then a unique prefix match (minimum 8 characters) to
// absorb truncated or extended names. Ambiguous names do not resolve.
func (r *NameResolver) Resolve(name string) (Resolution, bool) {
	if r == nil {
		return Resolution{}, false
	}
	for _, k := range nameKeys(name) {
		if codes := r.byKey[k]; len(codes) == 1 {
			return r.resolution(codes[0], "exact"), true
		}
	}
	k := NormalizeCompanyName(name)
	if len(k) < 8 {
		return Resolution{}, false
	}
	var found string
	for _, cand := range r.prefixCandidates(k) {
		if found != "" && found != cand {
			return Resolution{}, false
		}
		found = cand
	}
	if found == "" {
		return Resolution{}, false
	}
	return r.resolution(found, "prefix"), true
}

func (r *NameResolver) prefixCandidates(k string) []string {
	var out []string
	add := func(codes []string) {
		for _, c := range codes {
			out = appendUnique(out, c)
		}
	}
	// Master keys that extend the query ("CEYLONHOSPITALS" → "CEYLONHOSPITALSDURDANS").
	i := sort.SearchStrings(r.keys, k)
	for ; i < len(r.keys) && strings.HasPrefix(r.keys[i], k); i++ {
		add(r.byKey[r.keys[i]])
	}
	// Query keys that extend a master key ("SINGERSRILANKAGROUP" → "SINGERSRILANKA").
	for j := len(k) - 1; j >= 8; j-- {
		if codes, ok := r.byKey[k[:j]]; ok {
			add(codes)
			break
		}
	}
	return out
}

func (r *NameResolver) resolution(code, match string) Resolution {
	syms := r.byCode[code]
	res := Resolution{CompanyCode: code, Symbols: append([]string(nil), syms...), Match: match}
	if len(syms) > 0 {
		res.Symbol = syms[0]
	}
	return res
}

// SymbolsForCode returns every indexed symbol of a company code, preferred first.
func (r *NameResolver) SymbolsForCode(code string) []string {
	if r == nil {
		return nil
	}
	return append([]string(nil), r.byCode[strings.ToUpper(code)]...)
}

// mentionable filters out names too short or generic to be matched inside
// free text without false positives.
func mentionable(tokens []string) bool {
	if len(tokens) >= 2 {
		return len(strings.Join(tokens, "")) >= 8
	}
	return len(tokens) == 1 && len(tokens[0]) >= 9
}

// FindMentions returns the preferred symbols of companies whose full
// normalised name (legal-form words dropped) appears as a token sequence in
// free text such as a news headline. It is a conservative helper intended
// for tagging news; it does not match bare ticker codes.
func (r *NameResolver) FindMentions(text string) []string {
	if r == nil {
		return nil
	}
	toks := NameTokens(text)
	if len(toks) == 0 {
		return nil
	}
	used := make([]bool, len(toks))
	var out []string
	for _, m := range r.mentions {
		n := len(m.tokens)
		for i := 0; i+n <= len(toks); i++ {
			match := true
			for j := 0; j < n; j++ {
				if used[i+j] || toks[i+j] != m.tokens[j] {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			for j := 0; j < n; j++ {
				used[i+j] = true
			}
			if syms := r.byCode[m.code]; len(syms) > 0 {
				out = appendUnique(out, syms[0])
			}
			break
		}
	}
	return out
}
