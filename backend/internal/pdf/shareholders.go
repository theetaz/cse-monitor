package pdf

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ShareholderRow is one line of a "Twenty largest shareholders" table.
type ShareholderRow struct {
	Rank   int     `json:"rank"`   // position in the table (1-based, ties keep their own row)
	Name   string  `json:"name"`   // as printed
	Shares int64   `json:"shares"` // current period column
	Pct    float64 `json:"pct"`    // current period column, percent of the class
}

// ShareholderTable is one Top-20 table with its as-at date and share class.
type ShareholderTable struct {
	AsOf      time.Time        `json:"asOf"`
	AsOfFound bool             `json:"asOfFound"` // false when the date was taken from the filing period end
	Class     string           `json:"class"`     // "voting" | "non_voting"
	Header    string           `json:"header"`
	Rows      []ShareholderRow `json:"rows"`
	Page      int              `json:"page"`
	Warnings  []string         `json:"warnings,omitempty"`
}

var (
	shSectionRe    = regexp.MustCompile(`(?i)(?:\b(?:twenty|20|top\s*20|top\s*twenty|first\s+twenty|first\s+20)\b[^\n]{0,40}\bshare\s*holders?\b|\b(?:largest|major)\s+(?:\w+\s+){0,3}share\s*holders\b)`)
	shNotSectionRe = regexp.MustCompile(`(?i)director|public|percentage|number of share\s*holders|float`)
	shStopRe       = regexp.MustCompile(`(?i)^\s*(?:\d{1,2}\.?\s+)?(?:sub[\s-]*total|total|others?\b|other share\s*holders|balance|shares held by|public|directors?'?|percentage)`)
	shNonVotingRe  = regexp.MustCompile(`(?i)non[\s-]*voting`)
	shRankRe       = regexp.MustCompile(`^0?(\d{1,2})[.)]?$`)
)

// ParseShareholderTables finds every Top-20 shareholder table in the filing text.
func ParseShareholderTables(text string, periodEnd time.Time) []ShareholderTable {
	pages := strings.Split(text, "\f")
	var out []ShareholderTable
	for pi, page := range pages {
		lines := strings.Split(page, "\n")
		for i := 0; i < len(lines); i++ {
			line := lines[i]
			if !shSectionRe.MatchString(line) || shNotSectionRe.MatchString(line) && !strings.Contains(strings.ToLower(line), "largest") {
				continue
			}
			if len(strings.TrimSpace(line)) > 160 {
				continue // narrative paragraph, not a table title
			}
			t, next := parseShareholderTable(lines, i, periodEnd)
			if len(t.Rows) >= 5 {
				t.Page = pi + 1
				out = append(out, t)
				i = next
			}
		}
	}
	return out
}

func parseShareholderTable(lines []string, start int, periodEnd time.Time) (ShareholderTable, int) {
	t := ShareholderTable{Header: strings.TrimSpace(lines[start]), Class: "voting"}
	if shNonVotingRe.MatchString(lines[start]) {
		t.Class = "non_voting"
	}
	if d, ok := parseAnyDate(lines[start]); ok {
		t.AsOf, t.AsOfFound = d, true
	}
	rowsStarted := false
	lastRow := start
	misses := 0
	for i := start + 1; i < len(lines) && i < start+80; i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" {
			if rowsStarted {
				misses++
				if misses > 3 {
					break
				}
			}
			continue
		}
		if rowsStarted && shSectionRe.MatchString(line) {
			break // the next table (e.g. non-voting) starts
		}
		if !t.AsOfFound && !rowsStarted {
			if ds := findDates(line); len(ds) > 0 && ds[0].HasDay {
				t.AsOf, t.AsOfFound = ds[0].Date, true
				continue
			}
		}
		if shStopRe.MatchString(trim) && rowsStarted {
			lastRow = i
			break
		}
		row, ok := parseShareholderLine(line)
		if !ok {
			// A wrapped name continues on the next line; keep short text-only lines.
			if rowsStarted && !strings.ContainsAny(trim, "0123456789") && len(trim) < 60 && len(t.Rows) > 0 {
				t.Rows[len(t.Rows)-1].Name += " " + trim
			}
			continue
		}
		rowsStarted = true
		misses = 0
		lastRow = i
		row.Rank = len(t.Rows) + 1
		t.Rows = append(t.Rows, row)
		if len(t.Rows) >= 25 {
			break
		}
	}
	if !t.AsOfFound {
		t.AsOf = periodEnd
		t.Warnings = append(t.Warnings, "as-at date not printed with the table; using the filing period end")
	}
	// Keep the top 20 (some tables print a 21st "others" row we did not catch).
	if len(t.Rows) > 20 {
		t.Rows = t.Rows[:20]
	}
	sum := 0.0
	for _, r := range t.Rows {
		sum += r.Pct
	}
	if sum > 100.5 {
		t.Warnings = append(t.Warnings, "percentages add up to more than 100")
	}
	return t, lastRow
}

// parseShareholderLine reads "[rank] name shares pct [prior shares prior pct]".
func parseShareholderLine(line string) (ShareholderRow, bool) {
	fs := splitFields(line)
	if len(fs) < 3 {
		return ShareholderRow{}, false
	}
	idx := 0
	if m := shRankRe.FindStringSubmatch(fs[0].Text); m != nil {
		idx = 1
	}
	// Name runs until the first share-count field.
	var nameParts []string
	sharesIdx := -1
	for j := idx; j < len(fs); j++ {
		f := fs[j]
		if isShareCount(f.Text) && len(nameParts) > 0 {
			sharesIdx = j
			break
		}
		nameParts = append(nameParts, f.Text)
	}
	if sharesIdx < 0 || sharesIdx+1 >= len(fs) {
		return ShareholderRow{}, false
	}
	name := strings.TrimSpace(strings.Join(nameParts, " "))
	if !hasLetter(name) || len(name) < 3 {
		return ShareholderRow{}, false
	}
	shares, err := strconv.ParseInt(shareDecimalsRe.ReplaceAllString(strings.ReplaceAll(fs[sharesIdx].Text, ",", ""), ""), 10, 64)
	if err != nil || shares <= 0 {
		return ShareholderRow{}, false
	}
	pv, ok := parseNumericField(fs[sharesIdx+1])
	if !ok || pv.Nil || pv.Value < 0 || pv.Value > 100 {
		return ShareholderRow{}, false
	}
	return ShareholderRow{Name: name, Shares: shares, Pct: math.Round(pv.Value*10000) / 10000}, true
}

// Share counts are whole numbers; some filings print them with ".00".
var (
	shareCountRe    = regexp.MustCompile(`^(?:\d{1,3}(?:,\d{3})+|\d{4,})(?:\.0+)?$`)
	shareDecimalsRe = regexp.MustCompile(`\.0+$`)
)

func isShareCount(s string) bool { return shareCountRe.MatchString(s) }

// PickShareholderTable chooses the table that matches a CSE symbol's share class
// (".X" symbols are non-voting shares).
func PickShareholderTable(tables []ShareholderTable, symbol string) (ShareholderTable, bool) {
	want := "voting"
	if strings.Contains(strings.ToUpper(symbol), ".X") {
		want = "non_voting"
	}
	for _, t := range tables {
		if t.Class == want {
			return t, true
		}
	}
	return ShareholderTable{}, false
}
