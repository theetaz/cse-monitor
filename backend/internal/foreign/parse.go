// Package foreign collects true per-security foreign holding from CSE's daily
// "Daily Market Movements" report (section 02 "Daily Movements on Equity" and
// section 05 "Market Capitalization for the day"), maps the report's short
// company names to symbols and derives foreign % and net foreign flow.
//
// CSE lists only the latest few reports and keeps no archive, so history
// starts when collection starts.
package foreign

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Row is one security in section 02 "Daily Movements on Equity".
type Row struct {
	Industry       string  `json:"industry"`
	Board          string  `json:"board"`
	Name           string  `json:"name"` // the report's short name, wrapped lines joined
	Type           string  `json:"type"` // share type letter: N, X, ...
	Close          float64 `json:"close"`
	LastTraded     float64 `json:"lastTraded"`
	LastTradedDate string  `json:"lastTradedDate"` // YYYY-MM-DD
	High           float64 `json:"high"`
	Low            float64 `json:"low"`
	ForeignShares  int64   `json:"foreignShares"` // can be negative in CSE's data
	Turnover       float64 `json:"turnover"`
	CDSQuantity    int64   `json:"cdsQuantity"`
	Line           int     `json:"line"` // 1-based line in the text

	boardCol  int
	nameAbove int // wrapped name lines above the numeric row
	indAbove  int
}

// CapRow is one security in section 05 "Market Capitalization for the day".
type CapRow struct {
	Board        string  `json:"board"`
	Industry     string  `json:"industry"`
	Name         string  `json:"name"`
	Type         string  `json:"type"`
	IndexedPrice float64 `json:"indexedPrice"`
	ListedShares int64   `json:"listedShares"` // "Indexed Quantity"
	MarketCap    float64 `json:"marketCap"`
	Line         int     `json:"line"`
}

// Parsed is the result of parsing one report's text.
type Parsed struct {
	ReportDate string   `json:"reportDate"` // date printed in the page headers, YYYY-MM-DD
	Rows       []Row    `json:"rows"`
	Caps       []CapRow `json:"caps"`
	// Skipped lists section 02 lines that look like a security row but lack
	// the full set of numbers (e.g. a security that has never traded).
	Skipped []string `json:"skipped,omitempty"`
}

// incomplete is a section 02 row without the full set of numbers. It still
// takes its wrapped name lines so they are not given to a neighbour.
type incomplete struct {
	row  *Row
	line string
}

var (
	sectionRe = regexp.MustCompile(`^\s*(\d{2})\s*\.\s*(\S.*)$`)
	// Section 02 numeric row, anchored on the right: Type, Close, Last Traded,
	// Date Last Traded, High, Low, Foreign Holding, Turnover, Quantity in CDS.
	equityRowRe = regexp.MustCompile(`^(.*?)\s+([A-Z])\s+(-?[\d,]+\.\d+)\s+(-?[\d,]+\.\d+)\s+(\d{1,2}/\d{1,2}/\d{4})\s+` +
		`([\d,]+\.\d+)\s+([\d,]+\.\d+)\s+(-?[\d,]+)\s+([\d,]+(?:\.\d+)?)\s+([\d,]+)\s*$`)
	// A row with a type letter and some numbers but not the full set, e.g. a
	// security that has never traded.
	equityPartialRe = regexp.MustCompile(`^(.*?)\s([A-Z])\s+-?[\d,.]+(?:\s+-?[\d,./]+)*\s*$`)
	// Section 05 row: Type, Indexed Price, Indexed Quantity, Market Cap.
	capRowRe = regexp.MustCompile(`^(.*?)\s+([A-Z])\s+([\d,]+\.\d+)\s+([\d,]+)\s+([\d,]+\.\d+)\s*$`)
	// Board names are the only mixed-case words on a data row ("Main",
	// "Diri", "Emp", "Second", "Watch list", "Dirisavi", "Empower").
	boardRe   = regexp.MustCompile(`(?:^|\s)([A-Z][a-z]+(?: [A-Za-z][a-z]+)?)(?:\s|$)`)
	loneDate  = regexp.MustCompile(`^\s*(\d{1,2})/(\d{1,2})/(\d{4})\s*$`)
	runSplit  = regexp.MustCompile(`\S+(?: \S+)*`)
	lowerRe   = regexp.MustCompile(`[a-z]`)
	upperRe   = regexp.MustCompile(`[A-Z]`)
	spaceRuns = regexp.MustCompile(`\s+`)
)

// run is a group of words on one line separated by single spaces.
type run struct {
	text string
	col  int
}

func runs(line string) []run {
	var out []run
	for _, m := range runSplit.FindAllStringIndex(line, -1) {
		out = append(out, run{text: line[m[0]:m[1]], col: m[0]})
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// fragmentLine reports whether a section 02 line is a wrapped piece of a
// company or industry name: upper-case ASCII text with no lower case (page
// headers, footers and column titles all contain lower case or non-ASCII).
func fragmentLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" || !isASCII(s) || lowerRe.MatchString(s) || !upperRe.MatchString(s) {
		return false
	}
	return !equityRowRe.MatchString(line)
}

// ParseNumber parses "7,330,425,135", "-168,383" or "30,321,628.7".
func ParseNumber(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
}

func parseInt(s string) (int64, error) {
	return strconv.ParseInt(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 10, 64)
}

// ParseMDY converts the report's M/D/YYYY dates to YYYY-MM-DD.
func ParseMDY(s string) (string, error) {
	t, err := time.Parse("1/2/2006", strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	return t.Format("2006-01-02"), nil
}

// NormalizeName upper-cases a report name and collapses whitespace.
func NormalizeName(s string) string {
	return strings.TrimSpace(spaceRuns.ReplaceAllString(strings.ToUpper(s), " "))
}

type gap struct {
	names, industries []run
}

// Parse reads the pdftotext -layout output of a daily report.
func Parse(text string) (*Parsed, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := &Parsed{}
	section := ""
	capNameCol := -1

	// Section 02 state: the gap of fragment lines since the previous row.
	var cur gap
	var prev *Row
	flushGap := func(next *Row) {
		// Wrapped text is centred on the numeric row, so a row has as many
		// wrapped lines below it as above it. The previous row takes back the
		// same number of fragments it took from the gap above it; the rest
		// belong above the next row.
		assign := func(frags []run, prevAbove int, appendPrev func(string), prependNext func([]string) int) {
			k := 0
			if prev != nil {
				k = min(prevAbove, len(frags))
				for _, f := range frags[:k] {
					appendPrev(f.text)
				}
			}
			rest := make([]string, 0, len(frags)-k)
			for _, f := range frags[k:] {
				rest = append(rest, f.text)
			}
			if next != nil {
				prependNext(rest)
			}
		}
		prevNameAbove, prevIndAbove := 0, 0
		if prev != nil {
			prevNameAbove, prevIndAbove = prev.nameAbove, prev.indAbove
		}
		assign(cur.names, prevNameAbove,
			func(s string) { prev.Name = strings.TrimSpace(prev.Name + " " + s) },
			func(r []string) int {
				next.Name = strings.TrimSpace(strings.Join(append(r, next.Name), " "))
				next.nameAbove = len(r)
				return len(r)
			})
		assign(cur.industries, prevIndAbove,
			func(s string) { prev.Industry = strings.TrimSpace(prev.Industry + " " + s) },
			func(r []string) int {
				next.Industry = strings.TrimSpace(strings.Join(append(r, next.Industry), " "))
				next.indAbove = len(r)
				return len(r)
			})
		cur = gap{}
	}
	// Fragments are classified once the next row tells us where its board
	// column is; buffer them as raw lines.
	var pending []string
	var partial []incomplete

	classify := func(boardCol int) {
		for _, l := range pending {
			for _, r := range runs(l) {
				if r.col < boardCol {
					cur.industries = append(cur.industries, r)
				} else {
					cur.names = append(cur.names, r)
				}
			}
		}
		pending = nil
	}
	endEquity := func() {
		if prev != nil {
			classify(prev.boardCol)
			flushGap(nil)
		}
		pending, prev, cur = nil, nil, gap{}
	}

	for i, line := range lines {
		if out.ReportDate == "" {
			if m := loneDate.FindStringSubmatch(line); m != nil {
				if d, err := ParseMDY(m[1] + "/" + m[2] + "/" + m[3]); err == nil {
					out.ReportDate = d
				}
			}
		}
		if m := sectionRe.FindStringSubmatch(line); m != nil && !equityRowRe.MatchString(line) {
			num, title := m[1], strings.ToLower(m[2])
			next := ""
			switch {
			case num == "02" && strings.Contains(title, "movements on equity"):
				next = "02"
			case num == "05" && strings.Contains(title, "market capitali"):
				next = "05"
			}
			if section == "02" && next != "02" {
				endEquity()
			}
			section = next
			continue
		}
		switch section {
		case "02":
			if m := equityRowRe.FindStringSubmatch(line); m != nil {
				row, err := equityRow(m, i+1)
				if err != nil {
					out.Skipped = append(out.Skipped, fmt.Sprintf("line %d: %v", i+1, err))
					continue
				}
				classify(row.boardCol)
				flushGap(row)
				out.Rows = append(out.Rows, *row)
				prev = &out.Rows[len(out.Rows)-1]
				continue
			}
			if fragmentLine(line) {
				pending = append(pending, line)
				continue
			}
			if m := equityPartialRe.FindStringSubmatch(line); m != nil && isASCII(line) {
				if bm := boardRe.FindStringSubmatchIndex(m[1]); bm != nil {
					r := &Row{Board: m[1][bm[2]:bm[3]], boardCol: bm[2], Type: m[2], Line: i + 1,
						Industry: strings.TrimSpace(m[1][:bm[2]]), Name: strings.TrimSpace(m[1][bm[3]:])}
					classify(r.boardCol)
					flushGap(r)
					prev = r
					partial = append(partial, incomplete{row: r, line: strings.TrimSpace(line)})
				}
			}
		case "05":
			if idx := strings.Index(line, "Comapny Name"); idx >= 0 {
				capNameCol = idx
				continue
			}
			if idx := strings.Index(line, "Company Name"); idx >= 0 {
				capNameCol = idx
				continue
			}
			if m := capRowRe.FindStringSubmatch(line); m != nil {
				if c, ok := capRow(m, capNameCol, i+1); ok {
					out.Caps = append(out.Caps, c)
				}
			}
		}
	}
	if section == "02" {
		endEquity()
	}
	for _, p := range partial {
		out.Skipped = append(out.Skipped, fmt.Sprintf("%s %s (line %d): incomplete row: %s",
			NormalizeName(p.row.Name), p.row.Type, p.row.Line, spaceRuns.ReplaceAllString(p.line, " ")))
	}
	for i := range out.Rows {
		out.Rows[i].Name = NormalizeName(out.Rows[i].Name)
		out.Rows[i].Industry = canonicalIndustry(out.Rows[i].Industry)
	}
	if len(out.Rows) == 0 {
		return out, fmt.Errorf("no rows found in section 02 (Daily Movements on Equity)")
	}
	return out, nil
}

// industryGroups are CSE's industry groups as the report prints them. A
// wrapped industry can be split inside a word ("TELECOMMUNICA" / "TION").
var industryGroups = []string{
	"AUTOMOBILES & COMPONENTS", "BANKS", "CAPITAL GOODS", "COMMERCIAL & PROFESSIONAL SERVICES",
	"CONSUMER DURABLES & APPAREL", "CONSUMER SERVICES", "DIVERSIFIED FINANCIALS", "ENERGY",
	"FOOD & STAPLES RETAILING", "FOOD BEVERAGE & TOBACCO", "HEALTH CARE EQUIPMENT & SERVICES",
	"HOUSEHOLD & PERSONAL PRODUCTS", "INSURANCE", "MATERIALS", "MEDIA", "REAL ESTATE MANAGEMENT & DEVELOPMENT",
	"RETAILING", "SOFTWARE & SERVICES", "TELECOMMUNICATION SERVICES", "TRANSPORTATION", "UTILITIES",
}

func canonicalIndustry(s string) string {
	s = NormalizeName(s)
	compact := strings.ReplaceAll(s, " ", "")
	for _, g := range industryGroups {
		if strings.ReplaceAll(g, " ", "") == compact {
			return g
		}
	}
	return s
}

func equityRow(m []string, line int) (*Row, error) {
	head := m[1]
	r := &Row{Type: m[2], Line: line}
	bm := boardRe.FindStringSubmatchIndex(head)
	if bm == nil {
		return nil, fmt.Errorf("line %d: no board", line)
	}
	r.Board = head[bm[2]:bm[3]]
	r.boardCol = bm[2]
	r.Industry = strings.TrimSpace(head[:bm[2]])
	r.Name = strings.TrimSpace(head[bm[3]:])
	var err error
	if r.Close, err = ParseNumber(m[3]); err != nil {
		return nil, err
	}
	if r.LastTraded, err = ParseNumber(m[4]); err != nil {
		return nil, err
	}
	if r.LastTradedDate, err = ParseMDY(m[5]); err != nil {
		return nil, err
	}
	if r.High, err = ParseNumber(m[6]); err != nil {
		return nil, err
	}
	if r.Low, err = ParseNumber(m[7]); err != nil {
		return nil, err
	}
	if r.ForeignShares, err = parseInt(m[8]); err != nil {
		return nil, err
	}
	if r.Turnover, err = ParseNumber(m[9]); err != nil {
		return nil, err
	}
	if r.CDSQuantity, err = parseInt(m[10]); err != nil {
		return nil, err
	}
	return r, nil
}

func capRow(m []string, nameCol, line int) (CapRow, bool) {
	c := CapRow{Type: m[2], Line: line}
	var err error
	if c.IndexedPrice, err = ParseNumber(m[3]); err != nil {
		return c, false
	}
	if c.ListedShares, err = parseInt(m[4]); err != nil {
		return c, false
	}
	if c.MarketCap, err = ParseNumber(m[5]); err != nil {
		return c, false
	}
	head := m[1]
	if bm := boardRe.FindStringSubmatchIndex(head); bm != nil && strings.TrimSpace(head[:bm[2]]) == "" {
		c.Board = head[bm[2]:bm[3]]
		head = strings.Repeat(" ", bm[3]) + head[bm[3]:]
	}
	rs := runs(head)
	var ind, name []string
	if nameCol >= 0 {
		// Words that start at (or just before) the company-name column are the
		// name; the industry column can run up to it with a single space.
		for _, r := range rs {
			for _, w := range wordsWithCols(r) {
				if w.col >= nameCol-3 {
					name = append(name, w.text)
				} else {
					ind = append(ind, w.text)
				}
			}
		}
	}
	if len(name) == 0 && len(rs) > 0 {
		last := rs[len(rs)-1]
		name = []string{last.text}
		ind = nil
		for _, r := range rs[:len(rs)-1] {
			ind = append(ind, r.text)
		}
	}
	c.Industry = NormalizeName(strings.Join(ind, " "))
	c.Name = NormalizeName(strings.Join(name, " "))
	return c, c.Name != "" && c.ListedShares > 0
}

func wordsWithCols(r run) []run {
	var out []run
	col := r.col
	for _, w := range strings.Split(r.text, " ") {
		if w != "" {
			out = append(out, run{text: w, col: col})
		}
		col += len(w) + 1
	}
	return out
}

// RowKey identifies a report row across days: normalized name and type.
func RowKey(name, typ string) string { return NormalizeName(name) + "|" + strings.ToUpper(typ) }

// ListedShares indexes section 05 by RowKey. Duplicate keys (same short name
// and type twice) are dropped rather than guessed.
func ListedShares(caps []CapRow) map[string]int64 {
	out := map[string]int64{}
	dup := map[string]bool{}
	for _, c := range caps {
		k := RowKey(c.Name, c.Type)
		if _, ok := out[k]; ok && out[k] != c.ListedShares {
			dup[k] = true
		}
		out[k] = c.ListedShares
	}
	for k := range dup {
		delete(out, k)
	}
	return out
}
