package pdf

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// field is one whitespace-separated run of a pdftotext -layout line, with rune positions
// so that columns line up even when the line contains multi-byte characters.
type field struct {
	Text  string
	Start int // rune offset of first rune
	End   int // rune offset one past the last rune
}

func (f field) center() float64 { return float64(f.Start+f.End) / 2 }

// splitFields splits a layout line into fields separated by whitespace, keeping rune offsets.
func splitFields(line string) []field {
	var out []field
	pos := 0
	start := -1
	var b strings.Builder
	for _, r := range line {
		if unicode.IsSpace(r) {
			if start >= 0 {
				out = append(out, field{Text: b.String(), Start: start, End: pos})
				b.Reset()
				start = -1
			}
		} else {
			if start < 0 {
				start = pos
			}
			b.WriteRune(r)
		}
		pos++
	}
	if start >= 0 {
		out = append(out, field{Text: b.String(), Start: start, End: pos})
	}
	return out
}

// numValue is a parsed numeric (or dash placeholder) cell.
type numValue struct {
	field
	Value float64
	Nil   bool // "-" placeholder: the statement explicitly reports no value
	Pct   bool // carries a % sign or a ">"/"<" prefix, i.e. a change column
}

var dashTokens = map[string]bool{"-": true, "–": true, "—": true, "-/-": true, "--": true, "Nil": true, "nil": true, "NIL": true}

// parseNumericField parses an accounting-formatted number such as "1,234", "(5,678)", "12.5%", ">(100)".
func parseNumericField(f field) (numValue, bool) {
	s := strings.TrimSpace(f.Text)
	if dashTokens[s] {
		return numValue{field: f, Nil: true}, true
	}
	nv := numValue{field: f}
	if strings.HasPrefix(s, ">") || strings.HasPrefix(s, "<") {
		nv.Pct = true
		s = s[1:]
	}
	if strings.HasSuffix(s, "%") {
		nv.Pct = true
		s = strings.TrimSuffix(s, "%")
	}
	s = strings.TrimSuffix(s, ".") // "5.64." trailing full stop
	s = strings.TrimSuffix(s, "*")
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") && len(s) > 2 {
		neg = true
		s = s[1 : len(s)-1]
	} else if strings.HasPrefix(s, "(") || strings.HasSuffix(s, ")") {
		return nv, false
	}
	if strings.HasPrefix(s, "-") && len(s) > 1 {
		neg = !neg
		s = s[1:]
	}
	if s == "" {
		return nv, false
	}
	// Validate shape: digits with optional thousands separators and an optional decimal part.
	digits := 0
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ',':
			if i == 0 {
				return nv, false
			}
		case r == '.':
		default:
			return nv, false
		}
	}
	if digits == 0 || strings.Count(s, ".") > 1 {
		return nv, false
	}
	if strings.Contains(s, ",") && !thousandsRe.MatchString(s) {
		return nv, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err != nil {
		return nv, false
	}
	if neg {
		v = -v
	}
	nv.Value = v
	return nv, true
}

var thousandsRe = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// rowCells splits a data row into its text label and the numeric cells outside the label span.
// Numbers embedded inside the label (e.g. "Final dividend 2025/26 - Rs. 0.10") stay part of the label.
type rowCells struct {
	Label      string
	LabelStart int
	LabelEnd   int
	Values     []numValue
}

var itemNumberRe = regexp.MustCompile(`^\d{1,2}\.?$`)

func splitRow(line string) rowCells {
	fs := splitFields(line)
	first, last := -1, -1
	for i, f := range fs {
		if hasLetter(f.Text) {
			if _, ok := parseNumericField(f); ok {
				continue // "Nil"
			}
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	// "2 Net Asset Value per Share": a small item number just before the label is part of it.
	if first == 1 && itemNumberRe.MatchString(fs[0].Text) && fs[1].Start-fs[0].End <= 3 {
		first = 0
	}
	rc := rowCells{LabelStart: -1, LabelEnd: -1}
	if first >= 0 {
		parts := make([]string, 0, last-first+1)
		for _, f := range fs[first : last+1] {
			parts = append(parts, f.Text)
		}
		rc.Label = strings.Join(parts, " ")
		rc.LabelStart = fs[first].Start
		rc.LabelEnd = fs[last].End
	}
	for i, f := range fs {
		if first >= 0 && i >= first && i <= last {
			continue
		}
		if nv, ok := parseNumericField(f); ok {
			rc.Values = append(rc.Values, nv)
		}
	}
	return rc
}

// ---- dates ----

var monthNames = map[string]time.Month{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4,
	"may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "sept": 9,
	"september": 9, "oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12,
}

const monthAlt = `jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?`

var (
	// 30.09.2026, 30/09/2026, 30-09-2026
	numericDateRe = regexp.MustCompile(`\b(\d{1,2})[./-](\d{1,2})[./-]((?:19|20)\d{2})\b`)
	// 30/09/26, 30.09.26, 30-09-26 (two-digit year; two-digit day and month keep note numbers out)
	numericShortDateRe = regexp.MustCompile(`\b(\d{2})([./-])(\d{2})([./-])(\d{2})\b`)
	// 2026.09.30, 2026-09-30, 2026/09/30
	isoDateRe = regexp.MustCompile(`\b((?:19|20)\d{2})[./-](\d{1,2})[./-](\d{1,2})\b`)
	// 30th September 2026, 30 Sep 2026, 30th Sept, 2026, 30-Sep-2026
	dmyDateRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?(?:\s*|[-/.])(` + monthAlt + `)[a-z]*\.?,?(?:\s*|[-/.])((?:19|20)\d{2})\b`)
	// 30-Sep-26, 30 Sep 26, 30/Sep/26 (two-digit year)
	dmyShortDateRe = regexp.MustCompile(`(?i)\b(\d{1,2})[-/. ](` + monthAlt + `)[a-z]*\.?[-/. ](\d{2})\b`)
	// September 30, 2026
	mdyDateRe = regexp.MustCompile(`(?i)\b(` + monthAlt + `)[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s*((?:19|20)\d{2})\b`)
	// day + month without a year: "30 September", "30th Sept"
	dmDateRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\s*(` + monthAlt + `)[a-z]*\b`)
	// month + day without a year: "September 30"
	mdDateRe = regexp.MustCompile(`(?i)\b(` + monthAlt + `)[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b`)
	// plain year or fiscal-year label: 2026, 2026/27, 2026-27, 2026/2027
	yearRe = regexp.MustCompile(`^(?:\(?)((?:19|20)\d{2})(?:[/-]((?:\d{2})|(?:(?:19|20)\d{2})))?(?:\)?)$`)
)

func mkDate(y int, m time.Month, d int) (time.Time, bool) {
	if y < 1990 || y > 2100 || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Month() != m { // e.g. 31 June
		return time.Time{}, false
	}
	return t, true
}

func lookupMonth(s string) (time.Month, bool) {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if m, ok := monthNames[s]; ok {
		return m, true
	}
	if len(s) >= 3 {
		if m, ok := monthNames[s[:3]]; ok {
			return m, true
		}
	}
	return 0, false
}

// dateSpan is a date (or bare year) found in a header line, with rune positions.
type dateSpan struct {
	Start, End int
	Date       time.Time // zero when only a year is known
	Year       int
	FYLabel    bool // "2026/27" style label
	HasDay     bool
}

func (d dateSpan) center() float64 { return float64(d.Start+d.End) / 2 }

func runeOffset(s string, byteOff int) int { return utf8.RuneCountInString(s[:byteOff]) }

// dateMatch is one full date found in text, with its byte span.
type dateMatch struct {
	b0, b1 int
	t      time.Time
	year   int
}

// shortYear expands a two-digit year (26 -> 2026, 95 -> 1995).
func shortYear(s string) int {
	y, _ := strconv.Atoi(s)
	if len(s) == 2 {
		if y >= 70 {
			return 1900 + y
		}
		return 2000 + y
	}
	return y
}

// datePatterns lists the full-date forms in priority order; each returns the date of a submatch.
var datePatterns = []struct {
	re    *regexp.Regexp
	parse func(s string, m []int) (time.Time, int, bool)
}{
	{numericDateRe, func(s string, m []int) (time.Time, int, bool) { // 30.09.2026
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, _ := strconv.Atoi(s[m[4]:m[5]])
		y, _ := strconv.Atoi(s[m[6]:m[7]])
		if mo > 12 && d <= 12 { // US order, 9/30/2026: unambiguous only when the day exceeds 12
			d, mo = mo, d
		}
		t, ok := mkDate(y, time.Month(mo), d)
		return t, y, ok
	}},
	{isoDateRe, func(s string, m []int) (time.Time, int, bool) { // 2026.09.30
		y, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, _ := strconv.Atoi(s[m[4]:m[5]])
		d, _ := strconv.Atoi(s[m[6]:m[7]])
		t, ok := mkDate(y, time.Month(mo), d)
		return t, y, ok
	}},
	{numericShortDateRe, func(s string, m []int) (time.Time, int, bool) { // 30/09/26
		if s[m[4]:m[5]] != s[m[8]:m[9]] {
			return time.Time{}, 0, false // mixed separators: not a date
		}
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, _ := strconv.Atoi(s[m[6]:m[7]])
		y := shortYear(s[m[10]:m[11]])
		t, ok := mkDate(y, time.Month(mo), d)
		return t, y, ok
	}},
	{dmyDateRe, func(s string, m []int) (time.Time, int, bool) { // 30th September 2026
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, ok := lookupMonth(s[m[4]:m[5]])
		y, _ := strconv.Atoi(s[m[6]:m[7]])
		if !ok {
			return time.Time{}, 0, false
		}
		t, ok := mkDate(y, mo, d)
		return t, y, ok
	}},
	{dmyShortDateRe, func(s string, m []int) (time.Time, int, bool) { // 30-Sep-26
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, ok := lookupMonth(s[m[4]:m[5]])
		y := shortYear(s[m[6]:m[7]])
		if !ok {
			return time.Time{}, 0, false
		}
		t, ok := mkDate(y, mo, d)
		return t, y, ok
	}},
	{mdyDateRe, func(s string, m []int) (time.Time, int, bool) { // September 30, 2026
		mo, ok := lookupMonth(s[m[2]:m[3]])
		d, _ := strconv.Atoi(s[m[4]:m[5]])
		y, _ := strconv.Atoi(s[m[6]:m[7]])
		if !ok {
			return time.Time{}, 0, false
		}
		t, ok := mkDate(y, mo, d)
		return t, y, ok
	}},
}

// allDates returns every non-overlapping full date in s, earlier patterns winning overlaps.
func allDates(s string, taken []bool) []dateMatch {
	mark := func(a, b int) bool {
		for i := a; i < b; i++ {
			if taken[i] {
				return false
			}
		}
		for i := a; i < b; i++ {
			taken[i] = true
		}
		return true
	}
	var out []dateMatch
	for _, p := range datePatterns {
		for _, m := range p.re.FindAllStringSubmatchIndex(s, -1) {
			if t, y, ok := p.parse(s, m); ok && mark(m[0], m[1]) {
				out = append(out, dateMatch{b0: m[0], b1: m[1], t: t, year: y})
			}
		}
	}
	return out
}

// findDates returns every full date and stand-alone year in a header line.
func findDates(line string) []dateSpan {
	var out []dateSpan
	taken := make([]bool, len(line)+1)
	for _, m := range allDates(line, taken) {
		out = append(out, dateSpan{Start: runeOffset(line, m.b0), End: runeOffset(line, m.b1), Date: m.t, Year: m.year, HasDay: true})
	}
	// Stand-alone years ("2026", "2026/27") as separate fields not already inside a date.
	for _, f := range splitFields(line) {
		m := yearRe.FindStringSubmatch(f.Text)
		if m == nil {
			continue
		}
		bStart := len(string([]rune(line)[:f.Start]))
		bEnd := len(string([]rune(line)[:f.End]))
		free := true
		for i := bStart; i < bEnd; i++ {
			if taken[i] {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		for i := bStart; i < bEnd; i++ {
			taken[i] = true
		}
		y, _ := strconv.Atoi(m[1])
		out = append(out, dateSpan{Start: f.Start, End: f.End, Year: y, FYLabel: m[2] != ""})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// parseAnyDate finds the first full date in free text (titles, section headers).
func parseAnyDate(s string) (time.Time, bool) {
	ms := allDates(s, make([]bool, len(s)+1))
	if len(ms) == 0 {
		return time.Time{}, false
	}
	best := ms[0]
	for _, m := range ms[1:] {
		if m.b0 < best.b0 {
			best = m
		}
	}
	return best.t, true
}

// parseDayMonth finds "30 September" / "September 30" without a year.
func parseDayMonth(s string) (time.Month, int, bool) {
	if m := dmDateRe.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		if mo, ok := lookupMonth(m[2]); ok && d >= 1 && d <= 31 {
			return mo, d, true
		}
	}
	if m := mdDateRe.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[2])
		if mo, ok := lookupMonth(m[1]); ok && d >= 1 && d <= 31 {
			return mo, d, true
		}
	}
	return 0, 0, false
}

// PeriodEndFromTitle extracts the reporting period end date from a CSE filing title such as
// "Interim Financial Statements for the Quarter ended 30th September 2026" or "... as @ 30th June 2025".
func PeriodEndFromTitle(title string) (time.Time, bool) {
	return parseAnyDate(title)
}

// monthEnd returns the last day of the month for t's year/month.
func monthEnd(y int, m time.Month) time.Time {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
}

// AddMonthsEnd moves a month-end date by n months, landing on the month end.
func AddMonthsEnd(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	return monthEnd(first.Year(), first.Month())
}

// MonthsBetween returns whole months from a to b (b after a), using calendar months.
func MonthsBetween(a, b time.Time) int {
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}
