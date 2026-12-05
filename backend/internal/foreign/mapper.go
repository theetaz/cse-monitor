package foreign

import (
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Match methods, strongest first.
const (
	MethodOverride   = "override"    // reviewed entry in Overrides
	MethodTurnover   = "turnover"    // same-day turnover (and close) equal to a stored daily candle
	MethodPrior      = "prior"       // same report name mapped by turnover on an earlier report
	MethodNameListed = "name_listed" // name match and listed shares equal shares in issue
	MethodListed     = "listed"      // listed shares equal the shares in issue of exactly one security
	MethodName       = "name"        // unambiguous name match only
)

var methodRank = map[string]int{MethodOverride: 0, MethodTurnover: 1, MethodPrior: 2, MethodNameListed: 3, MethodListed: 4, MethodName: 5}

// StrongMethod reports whether a mapping may be reused for later reports.
func StrongMethod(m string) bool {
	return m == MethodOverride || m == MethodTurnover || m == MethodNameListed
}

// Overrides maps "REPORT NAME|TYPE" to a symbol for names the automatic
// matcher cannot resolve or resolves wrongly. Every entry was reviewed against
// the security master and the section 05 listed shares.
var Overrides = map[string]string{}

// Candle is the part of a stored daily candle the matcher uses.
type Candle struct {
	Symbol   string
	Close    float64
	High     float64
	Low      float64
	Turnover float64
}

// Security is the part of the security master the matcher uses.
type Security struct {
	Symbol        string
	CompanyCode   string
	CompanyName   string
	ShareClass    string
	SharesInIssue int64
	Active        bool
}

// SecurityFromCSE converts a security master row.
func SecurityFromCSE(s cse.Security) Security {
	out := Security{Symbol: strings.ToUpper(s.Symbol), CompanyCode: strings.ToUpper(s.CompanyCode), CompanyName: s.CompanyName,
		ShareClass: s.ShareClass, Active: s.ListingStatus == "" || s.ListingStatus == "active"}
	if out.ShareClass == "" {
		out.ShareClass = cse.ParseShareClass(out.Symbol).Code
	}
	if s.SharesInIssue != nil {
		out.SharesInIssue = *s.SharesInIssue
	}
	return out
}

// MapInput is everything the matcher needs for one report.
type MapInput struct {
	Rows       []Row
	Caps       []CapRow
	Candles    map[string][]Candle // by trade date (YYYY-MM-DD)
	Securities []Security
	Prior      map[string]string // RowKey -> symbol from earlier reports (strong methods only)
	Overrides  map[string]string // RowKey -> symbol; nil means the package Overrides
}

// Match is one section 02 row with its symbol (empty when unmatched).
type Match struct {
	Row
	Key          string `json:"key"`
	Symbol       string `json:"symbol,omitempty"`
	Method       string `json:"method,omitempty"`
	ListedShares int64  `json:"listedShares,omitempty"` // section 05 Indexed Quantity, 0 when not found
	Note         string `json:"note,omitempty"`
}

// MapRows assigns a symbol to every row it can. A symbol is never given to
// two rows of the same report: the stronger method keeps it.
func MapRows(in MapInput) []Match {
	overrides := in.Overrides
	if overrides == nil {
		overrides = Overrides
	}
	listed := ListedShares(in.Caps)
	bySymbol := map[string]Security{}
	for _, s := range in.Securities {
		bySymbol[s.Symbol] = s
	}
	out := make([]Match, len(in.Rows))
	for i, r := range in.Rows {
		m := Match{Row: r, Key: RowKey(r.Name, r.Type), ListedShares: listed[RowKey(r.Name, r.Type)]}
		m.Symbol, m.Method, m.Note = matchRow(m, in, overrides, bySymbol)
		out[i] = m
	}
	// Resolve symbol collisions.
	best := map[string]int{}
	for i, m := range out {
		if m.Symbol == "" {
			continue
		}
		j, ok := best[m.Symbol]
		if !ok || methodRank[m.Method] < methodRank[out[j].Method] {
			best[m.Symbol] = i
		}
	}
	for i := range out {
		if out[i].Symbol != "" && best[out[i].Symbol] != i {
			out[i].Note = "symbol " + out[i].Symbol + " (" + out[i].Method + ") already taken by " + out[best[out[i].Symbol]].Key
			out[i].Symbol, out[i].Method = "", ""
		}
	}
	return out
}

func matchRow(m Match, in MapInput, overrides map[string]string, bySymbol map[string]Security) (sym, method, note string) {
	if s := overrides[m.Key]; s != "" {
		return strings.ToUpper(s), MethodOverride, ""
	}
	// 1. Same-day turnover (and close) against stored candles for the date the
	// security last traded.
	var hits []Candle
	for _, c := range in.Candles[m.LastTradedDate] {
		if cse.ParseShareClass(c.Symbol).Code != m.Type || c.Turnover <= 0 || m.Turnover <= 0 {
			continue
		}
		if math.Abs(c.Turnover-m.Turnover) <= 0.5+1e-7*m.Turnover {
			hits = append(hits, c)
		}
	}
	if len(hits) > 1 {
		var same []Candle
		for _, c := range hits {
			if math.Abs(c.Close-m.Close) < 0.006 {
				same = append(same, c)
			}
		}
		if len(same) > 0 {
			hits = same
		}
	}
	if len(hits) > 1 {
		hits = bestByName(hits, m.Name, bySymbol)
	}
	if len(hits) == 1 {
		return strings.ToUpper(hits[0].Symbol), MethodTurnover, ""
	}
	// 2. The same name was mapped on an earlier report.
	if s := in.Prior[m.Key]; s != "" {
		return s, MethodPrior, ""
	}
	// 3-5. Name and listed shares against the security master.
	type cand struct {
		s     Security
		score float64
	}
	var named, byListed []cand
	for _, s := range in.Securities {
		if s.ShareClass != m.Type || !s.Active {
			continue
		}
		sc := NameScore(m.Name, s.CompanyName, s.CompanyCode)
		if sc >= 0.8 {
			named = append(named, cand{s, sc})
		}
		if m.ListedShares > 0 && s.SharesInIssue == m.ListedShares {
			byListed = append(byListed, cand{s, sc})
		}
	}
	for _, c := range named {
		if m.ListedShares > 0 && c.s.SharesInIssue == m.ListedShares {
			n := 0
			for _, d := range named {
				if d.s.SharesInIssue == m.ListedShares {
					n++
				}
			}
			if n == 1 {
				return c.s.Symbol, MethodNameListed, ""
			}
		}
	}
	// Listed shares alone are accepted when they single out one security and
	// either the name is plausible or the close agrees with that security's
	// candle (turnover differs on days with crossings, which the report counts).
	if len(byListed) == 1 && (byListed[0].score >= 0.3 || closeAgrees(in.Candles[m.LastTradedDate], byListed[0].s.Symbol, m.Close)) {
		return byListed[0].s.Symbol, MethodListed, ""
	}
	// The report name is sometimes the ticker itself ("JKH", "HNB"); that is
	// decisive even when another company has the same initials.
	var byCode []cand
	for _, c := range named {
		if c.s.CompanyCode != "" && NormalizeName(m.Name) == c.s.CompanyCode {
			byCode = append(byCode, c)
		}
	}
	if len(byCode) == 1 {
		return byCode[0].s.Symbol, MethodName, ""
	}
	sort.Slice(named, func(i, j int) bool { return named[i].score > named[j].score })
	if len(named) == 1 || (len(named) > 1 && named[0].score-named[1].score >= 0.1-1e-9) {
		if named[0].score >= 0.85 {
			return named[0].s.Symbol, MethodName, ""
		}
	}
	switch {
	case len(named) > 1:
		syms := make([]string, 0, len(named))
		for _, c := range named {
			syms = append(syms, c.s.Symbol)
		}
		note = "ambiguous name: " + strings.Join(syms, ", ")
	case len(hits) == 0 && len(in.Candles[m.LastTradedDate]) == 0:
		note = "no stored candles for " + m.LastTradedDate + " and no name match"
	default:
		note = "no turnover, name or listed-shares match"
	}
	return "", "", note
}

func closeAgrees(candles []Candle, symbol string, close float64) bool {
	for _, c := range candles {
		if strings.EqualFold(c.Symbol, symbol) {
			return close > 0 && math.Abs(c.Close-close) < 0.006
		}
	}
	return false
}

func bestByName(hits []Candle, name string, bySymbol map[string]Security) []Candle {
	best, bestScore, tie := -1, 0.0, false
	for i, c := range hits {
		s := bySymbol[strings.ToUpper(c.Symbol)]
		sc := NameScore(name, s.CompanyName, s.CompanyCode)
		switch {
		case sc > bestScore:
			best, bestScore, tie = i, sc, false
		case sc == bestScore:
			tie = true
		}
	}
	if best < 0 || tie || bestScore < 0.5 {
		return hits
	}
	return []Candle{hits[best]}
}

var (
	nameStop = map[string]bool{"PLC": true, "LIMITED": true, "LTD": true, "COMPANY": true, "CO": true, "THE": true, "OF": true, "AND": true}
	namePunc = regexp.MustCompile(`[^A-Z0-9 ]+`)
)

// nameTokens normalizes a name: punctuation dropped, stop words removed and
// runs of single letters joined ("L O L C HOLDINGS" -> LOLC HOLDINGS).
func nameTokens(s string) []string {
	s = strings.ToUpper(s)
	s = strings.ReplaceAll(s, "'", "")
	s = strings.ReplaceAll(s, ".", " ")
	s = namePunc.ReplaceAllString(s, " ")
	var out []string
	var letters strings.Builder
	flush := func() {
		if letters.Len() > 0 {
			out = append(out, letters.String())
			letters.Reset()
		}
	}
	for _, w := range strings.Fields(s) {
		if nameStop[w] {
			flush()
			continue
		}
		if len(w) == 1 {
			letters.WriteString(w)
			continue
		}
		flush()
		out = append(out, w)
	}
	flush()
	return out
}

// NameScore rates how well a report short name fits a company name (0..1).
// Report names are truncated to about 16 characters, so a report word may be
// a prefix of the company word ("NAT. DEV. BANK", "CEYLINCO HOLD").
func NameScore(report, company, code string) float64 {
	r := nameTokens(report)
	c := nameTokens(company)
	if len(r) == 0 || len(c) == 0 {
		return 0
	}
	if len(r) == 1 && code != "" && r[0] == strings.ToUpper(code) {
		return 1
	}
	if len(r) == 1 && len(c) > 1 {
		var ini strings.Builder
		for _, w := range c {
			ini.WriteByte(w[0])
		}
		if r[0] == ini.String() {
			return 0.9
		}
	}
	// Every report word must match a company word, in order. A word matches
	// exactly, as a prefix ("HOLD" for HOLDINGS) or as an abbreviation with the
	// same first letter ("BRKRS" for BROKERS). A name that skips company words
	// ("DOCKYARD" for COLOMBO DOCKYARD, "BANSEI RESORTS" for BANSEI ROYAL
	// RESORTS) scores lower.
	j, full, skipped := 0, 0, 0
	for i, w := range r {
		found := false
		for j < len(c) {
			cw := c[j]
			j++
			if exact, ok := wordMatch(w, cw); ok {
				if exact {
					full++
				}
				found = true
				break
			}
			skipped++
		}
		if !found {
			if i == 0 {
				return 0.2 * shared(r, c)
			}
			return 0.5 * float64(i) / float64(len(r))
		}
	}
	if skipped > 0 {
		return 0.8
	}
	if full == len(r) {
		if len(r) == len(c) {
			return 1
		}
		return 0.95
	}
	return 0.85 + 0.1*float64(full)/float64(len(r))
}

// wordMatch reports whether report word w stands for company word cw.
func wordMatch(w, cw string) (exact, ok bool) {
	switch {
	case w == cw:
		return true, true
	case len(w) >= 2 && strings.HasPrefix(cw, w):
		return false, true
	case len(w) >= 4 && w[0] == cw[0] && subsequence(w, cw):
		return false, true
	}
	return false, false
}

func subsequence(w, cw string) bool {
	k := 0
	for i := 0; i < len(cw) && k < len(w); i++ {
		if cw[i] == w[k] {
			k++
		}
	}
	return k == len(w)
}

func shared(a, b []string) float64 {
	set := map[string]bool{}
	for _, w := range b {
		set[w] = true
	}
	n := 0
	for _, w := range a {
		if set[w] {
			n++
		}
	}
	return float64(n) / float64(len(a))
}
