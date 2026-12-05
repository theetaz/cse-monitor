package screener

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// MinFuzzyScore is the relevance below which a row does not match a text query.
const MinFuzzyScore = 45

var (
	listSplit   = regexp.MustCompile(`[\s,;|]+`)
	tickerToken = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9&]{0,7}(\.[A-Za-z][0-9]{4})?$`)
)

// SplitSymbolList splits pasted text ("JKH, COMB.N0000\nHNB") into tokens.
func SplitSymbolList(text string) []string {
	var out []string
	for _, t := range listSplit.Split(strings.TrimSpace(text), -1) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// LooksLikeSymbolList reports whether text is a pasted list of tickers rather
// than a free-text search: two or more tokens that all look like tickers, at
// least one of them separated by a comma, semicolon or newline, or every token
// written in capitals ("JKH COMB HNB").
func LooksLikeSymbolList(text string) bool {
	toks := SplitSymbolList(text)
	if len(toks) < 2 {
		return false
	}
	for _, t := range toks {
		if !tickerToken.MatchString(t) {
			return false
		}
	}
	if strings.ContainsAny(text, ",;\n|") {
		return true
	}
	for _, t := range toks {
		if strings.ToUpper(t) != t {
			return false
		}
	}
	return true
}

// ResolveSymbols maps pasted tokens to rows by full symbol ("CIC.X0000") or
// company code ("CIC", which picks the voting line, else the non-voting one). It
// returns matched symbols in paste order and the tokens it could not resolve.
func ResolveSymbols(rows []Row, tokens []string) (matched []string, unresolved []string) {
	full := map[string]string{}
	short := map[string][]string{}
	for i := range rows {
		s := strings.ToUpper(rows[i].Symbol)
		full[s] = rows[i].Symbol
		k := strings.ToUpper(rows[i].ShortSymbol)
		if k == "" {
			k = issuerOf(s)
		}
		short[k] = append(short[k], rows[i].Symbol)
	}
	for k := range short {
		sort.Slice(short[k], func(i, j int) bool { return classRank(short[k][i]) < classRank(short[k][j]) })
	}
	seen := map[string]bool{}
	for _, t := range tokens {
		u := strings.ToUpper(strings.TrimSpace(t))
		if u == "" {
			continue
		}
		var hit string
		if s, ok := full[u]; ok {
			hit = s
		} else if lines, ok := short[u]; ok && len(lines) > 0 {
			hit = lines[0]
		}
		if hit == "" {
			unresolved = append(unresolved, t)
			continue
		}
		if !seen[hit] {
			seen[hit] = true
			matched = append(matched, hit)
		}
	}
	return matched, unresolved
}

// FuzzyScore rates how well a row matches a free-text query, 0–100. It tolerates
// a missing "PLC", word order, a one-letter ticker typo and abbreviations
// written as initials ("cic" for "C I C Holdings").
func FuzzyScore(query string, r *Row) float64 {
	q := normalize(query)
	if q == "" {
		return 0
	}
	sym := strings.ToLower(r.Symbol)
	short := strings.ToLower(r.ShortSymbol)
	if short == "" {
		short = strings.ToLower(issuerOf(r.Symbol))
	}
	name := normalize(r.Name)
	compact := strings.ReplaceAll(name, " ", "")
	qc := strings.ReplaceAll(q, " ", "")

	switch {
	case qc == short || qc == strings.ReplaceAll(sym, ".", ""):
		return 100
	case strings.HasPrefix(short, qc) || strings.HasPrefix(sym, q):
		return 92 - float64(len(short)-len(qc))
	case name == q || compact == qc:
		return 90
	case strings.HasPrefix(name, q) || strings.HasPrefix(compact, qc):
		return 85
	}
	best := 0.0
	// Every query word starts a word of the name.
	words := strings.Fields(name)
	if qw := strings.Fields(q); len(qw) > 0 {
		all := true
		for _, w := range qw {
			found := false
			for _, nw := range words {
				if strings.HasPrefix(nw, w) {
					found = true
					break
				}
			}
			if !found {
				all = false
				break
			}
		}
		if all {
			best = 78
		}
	}
	if best < 70 && strings.Contains(compact, qc) && len(qc) >= 3 {
		best = 70
	}
	if best < 65 && len(qc) >= 2 {
		initials := ""
		for _, w := range words {
			initials += w[:1]
		}
		if strings.HasPrefix(initials, qc) {
			best = 65
		}
	}
	if best < 55 && len(qc) >= 3 && len(short) >= 3 && levenshtein(qc, short) == 1 {
		best = 55
	}
	if best < 45 && len(qc) >= 4 && isSubsequence(qc, compact) {
		best = 45
	}
	return best
}

var dropWords = map[string]bool{"plc": true, "limited": true, "ltd": true, "the": true, "company": true, "co": true}

// normalize lowercases, strips punctuation and corporate suffixes, and joins
// runs of single letters ("C I C" → "cic").
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '&':
			b.WriteString(" and ")
		default:
			b.WriteRune(' ')
		}
	}
	var words []string
	pending := ""
	for _, w := range strings.Fields(b.String()) {
		if dropWords[w] {
			continue
		}
		if len(w) == 1 {
			pending += w
			continue
		}
		if pending != "" {
			words = append(words, pending)
			pending = ""
		}
		words = append(words, w)
	}
	if pending != "" {
		words = append(words, pending)
	}
	return strings.Join(words, " ")
}

func isSubsequence(q, s string) bool {
	i := 0
	for j := 0; j < len(s) && i < len(q); j++ {
		if s[j] == q[i] {
			i++
		}
	}
	return i == len(q)
}

// levenshtein is the optimal-string-alignment edit distance: insertions,
// deletions, substitutions and adjacent transpositions ("JHK" → "JKH") cost 1.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
