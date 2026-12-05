package pdf

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// StatementParserVersion identifies the column-aware statement parser. Documents parsed by an
// older version are re-parsed by the filings sync job. Version 1 was the legacy regex parser;
// version 3 skips segment notes, reads Q4 fiscal year ends and ".00" share counts; version 4 reads
// "Rupees '000s" / "Rupees Thousands" unit notes and no longer reads "Mrs. M" as Rs million;
// version 5 reads two-digit-year, ISO and month-first column dates, "2Q"/"6M"/"YTD" and month-range
// period labels, side-by-side statements, day-month lines above year columns and separate EPS and
// continuing-operations blocks, and adds the OCR fallback for scanned filings; version 6 reads the
// statement of cash flows (net cash from operating, investing and financing activities, purchases
// of property, plant and equipment and of intangible assets) and the balance-sheet and income lines
// used by the ratio library (current assets and liabilities, total liabilities, inventories, cash,
// finance cost, and the bank lines: interest income and expense, total operating income, operating
// expenses, loans to customers and deposits); version 7 reads period headers wrapped over two
// lines ("for the six" / "months ended"), skips "Annualised EPS" rows, treats a leading item
// number as part of the row label, reads a net-assets-per-share label whose figures sit on
// the next line, keeps an "other comprehensive income" heading printed under the income
// statement's columns inside that statement, prefers the IFRS revenue line over gross turnover
// that includes excise duty and levies, reads lenders with an insurance arm as banks, dates an
// undated "Year ended" column of an interim at the fiscal year end, reads labels set with "ﬁ"
// ligatures, and keeps a side-by-side row label that starts left of its statement's heading.
const StatementParserVersion = 7

// Entity values for facts.
const (
	EntityGroup   = "group"
	EntityCompany = "company"
)

// Fact statuses.
const (
	StatusOK          = "ok"
	StatusNeedsReview = "needs_review"
	StatusRejected    = "rejected"
)

// Fact is one number read from one column of one statement row.
type Fact struct {
	Field       string    `json:"field"`
	Entity      string    `json:"entity"`
	Months      int       `json:"months"` // 3, 6, 9, 12 for flows; 0 for point-in-time balances
	PeriodEnd   time.Time `json:"periodEnd"`
	Comparative bool      `json:"comparative"` // a prior-period comparison column in this document
	Value       float64   `json:"value"`
	Unit        string    `json:"unit"` // "LKR" or "LKR/share"
	Scale       float64   `json:"scale"`
	Label       string    `json:"label"`
	Page        int       `json:"page"`
	Priority    int       `json:"-"`
	Status      string    `json:"status"`
	Notes       []string  `json:"notes,omitempty"`
}

// Key identifies the same economic quantity across documents.
func (f Fact) Key() string {
	return fmt.Sprintf("%s|%s|%d|%s", f.Field, f.Entity, f.Months, f.PeriodEnd.Format("2006-01-02"))
}

// AddNote appends a check note and escalates the status (ok < needs_review < rejected).
func (f *Fact) AddNote(status, note string) {
	f.Notes = append(f.Notes, note)
	if statusRank(status) > statusRank(f.Status) {
		f.Status = status
	}
}

func statusRank(s string) int {
	switch s {
	case StatusRejected:
		return 2
	case StatusNeedsReview:
		return 1
	}
	return 0
}

// StatementParse is the outcome of reading the primary financial statements of one filing.
type StatementParse struct {
	PeriodEnd time.Time  `json:"periodEnd"`
	FYEMonth  time.Month `json:"fyeMonth"`
	Layout    string     `json:"layout"` // corporate | bank | insurance
	Facts     []Fact     `json:"facts"`
	Warnings  []string   `json:"warnings,omitempty"`
	Supported bool       `json:"supported"`
	Reason    string     `json:"reason,omitempty"`
	Pages     int        `json:"pages"`
}

// ---- segmentation ----

var headingKeywordRe = regexp.MustCompile(`(?i)statement|income|profit|loss|position|balance sheet|cash flow|equity|comprehensive|operations`)
var mixedHeadingRe = regexp.MustCompile(`(?i)^(?:condensed\s+)?(?:consolidated\s+|company\s+|group\s+|bank\s+)?(?:interim\s+)?(?:statements?\s+of|income statement|balance sheet)`)

// isStatementHeading is a heading that starts a new primary statement (and so ends the previous one).
func isStatementHeading(line string) bool {
	if !isHeadingLine(line) {
		return false
	}
	l := strings.ToLower(line)
	if m := statementsOfRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil && !statementNameWords[m[1]] {
		// The wrapped end of a row label ("… translating the Financial / Statements of foreign
		// operations"), not a statement title.
		return false
	}
	return strings.Contains(l, "statement") || strings.Contains(l, "balance sheet")
}

var statementsOfRe = regexp.MustCompile(`^statements?\s+of\s+(?:the\s+)?([a-z]+)`)

// statementNameWords start the name of a primary statement after "Statement of".
var statementNameWords = map[string]bool{
	"financial": true, "profit": true, "comprehensive": true, "income": true, "cash": true,
	"changes": true, "other": true, "operations": true, "affairs": true, "assets": true,
}

func isHeadingLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || len(t) > 140 {
		return false
	}
	letters, upper := 0, 0
	for _, r := range t {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	if letters < 6 || !headingKeywordRe.MatchString(t) {
		return false
	}
	for _, f := range splitFields(t) {
		if nv, ok := parseNumericField(f); ok && !nv.Nil && strings.Contains(f.Text, ",") {
			return false
		}
	}
	if float64(upper)/float64(letters) >= 0.7 {
		return true
	}
	// Mixed-case headings start with a capital ("Statement of Financial Position"); a lower-case
	// line is a wrapped row label ("statement of comprehensive income").
	first, _ := utf8.DecodeRuneInString(t)
	return unicode.IsUpper(first) && mixedHeadingRe.MatchString(t) && len(t) < 90
}

var headerNoiseWords = map[string]bool{
	"as": true, "at": true, "for": true, "the": true, "period": true, "periods": true, "ended": true, "ending": true,
	"months": true, "month": true, "quarter": true, "year": true, "to": true, "unaudited": true, "audited": true,
	"(audited)": true, "(unaudited)": true, "restated": true, "(restated)": true, "rs": true, "rs.": true, "note": true,
	"group": true, "company": true, "bank": true, "change": true, "variance": true, "three": true, "six": true,
	"nine": true, "twelve": true, "half": true, "and": true, "of": true, "on": true, "(un-audited)": true,
	"un-audited": true, "consolidated": true, "cumulative": true, "%": true,
}

// isYearHeaderLine is true for column-header lines carrying at least two dates/years and no amounts.
func isYearHeaderLine(line string) bool {
	ds := findDates(line)
	if len(ds) < 2 {
		return false
	}
	fs := splitFields(line)
	words := 0
	for _, f := range fs {
		inDate := false
		for _, d := range ds {
			if f.Start >= d.Start && f.End <= d.End {
				inDate = true
				break
			}
		}
		if nv, ok := parseNumericField(f); ok && !nv.Nil && !inDate && (strings.Contains(f.Text, ",") || strings.Contains(f.Text, ".")) {
			return false // an amount or price: a data row that happens to carry dates
		}
		if !hasLetter(f.Text) {
			continue
		}
		if inDate || headerNoiseWords[strings.ToLower(strings.Trim(f.Text, ",:;"))] {
			continue
		}
		words++
	}
	return words <= 10
}

func isDataRow(rc rowCells) bool {
	n := 0
	for _, v := range rc.Values {
		if !v.Nil || rc.Label != "" {
			n++
		}
	}
	if rc.Label == "" {
		return n >= 1 && len(rc.Values) >= 1 && hasRealValue(rc)
	}
	return n >= 1
}

func hasRealValue(rc rowCells) bool {
	for _, v := range rc.Values {
		if !v.Nil {
			return true
		}
	}
	return false
}

type segment struct {
	page       int
	lines      []string
	headStart  int // first line of the header region
	yearLine   int // first column-header line with dates
	firstData  int
	end        int // exclusive
	heading    string
	headingEnd int // first line after the heading block (phrases/entities are read from here on)
}

func findSegments(page int, lines []string) []segment {
	var segs []segment
	cur := -1
	dataRows := 0
	prevEnd := 0
	for i, line := range lines {
		if isYearHeaderLine(line) {
			if cur >= 0 && dataRows == 0 {
				continue // multi-line header of the same segment
			}
			if cur >= 0 {
				segs[cur].end = i
				prevEnd = lastDataLine(lines, segs[cur]) + 1
			}
			start := i - 10
			if start < prevEnd {
				start = prevEnd
			}
			if start < 0 {
				start = 0
			}
			segs = append(segs, segment{page: page, lines: lines, headStart: start, yearLine: i, firstData: -1, end: len(lines)})
			cur = len(segs) - 1
			dataRows = 0
			continue
		}
		if cur < 0 {
			continue
		}
		rc := splitRow(line)
		if len(rc.Values) > 0 && isDataRow(rc) {
			if segs[cur].firstData < 0 {
				// A heading below the year line but above data (rare) still belongs to the header.
				segs[cur].firstData = i
			}
			dataRows++
		} else if isStatementHeading(line) && dataRows > 0 && !continuesWithOCI(lines, i) {
			// A new statement heading ends the current segment even before the next year header.
			segs[cur].end = i
			prevEnd = i
			cur = -1
			dataRows = 0
		}
	}
	out := segs[:0]
	for _, s := range segs {
		if s.firstData >= 0 {
			out = append(out, s)
		}
	}
	return out
}

// lendingDominates reports whether a filing that prints premium lines is a lender with an
// insurance arm (PLC: net earned premium 1,594 million against interest income 16,006 million):
// its interest lines are larger than its premiums, so it is read as a bank or finance company.
func lendingDominates(facts []Fact) bool {
	var lend, prem float64
	for _, f := range facts {
		if f.Comparative {
			continue
		}
		v := math.Abs(f.Value)
		switch f.Field {
		case FieldGrossIncome, FieldNetInterest, FieldInterestIncome:
			if v > lend {
				lend = v
			}
		case FieldGWP, FieldNetEarnedPremium:
			if v > prem {
				prem = v
			}
		}
	}
	return lend > 0 && (has(facts, FieldNetInterest) || has(facts, FieldGrossIncome)) && lend > 2*prem
}

func has(facts []Fact, field string) bool {
	for _, f := range facts {
		if f.Field == field {
			return true
		}
	}
	return false
}

// ociHeadingRe is a statement of other comprehensive income heading.
var ociHeadingRe = regexp.MustCompile(`(?i)\bcomprehensive\s+income\b`)

// continuesWithOCI reports whether the heading at line i is an "other comprehensive income"
// statement printed under the income statement's own columns (WATA: "Consolidated Statement of
// other Comprehensive Income" between "Profit for the period" and the attributable profit and
// EPS rows, with no column header of its own). Its rows then belong to the same table.
func continuesWithOCI(lines []string, i int) bool {
	if !ociHeadingRe.MatchString(lines[i]) || strings.Contains(strings.ToLower(lines[i]), "financial position") {
		return false
	}
	for j := i + 1; j < len(lines) && j <= i+4; j++ {
		if isYearHeaderLine(lines[j]) {
			return false
		}
		if rc := splitRow(lines[j]); len(rc.Values) > 0 && isDataRow(rc) {
			return true
		}
	}
	return false
}

func lastDataLine(lines []string, s segment) int {
	last := s.firstData
	if last < 0 {
		return s.yearLine
	}
	for i := s.firstData; i < s.end && i < len(lines); i++ {
		rc := splitRow(lines[i])
		if len(rc.Values) > 0 && isDataRow(rc) {
			last = i
		}
	}
	return last
}

// ---- header analysis ----

type anchor struct {
	dateSpan
	line int
}

type otherAnchor struct {
	field
	kind string // "pct" | "note"
}

type phrase struct {
	Start, End int
	Months     int  // 3, 6, 9, 12; -1 = cumulative from fiscal year start; 0 unknown
	DayMonth   bool // phrase text carried a day and month
	Month      time.Month
	Day        int
}

func (p phrase) center() float64 { return float64(p.Start+p.End) / 2 }

// dist is zero for a column inside the header cell, otherwise the distance to the cell centre
// (header cells are usually centred over the columns they describe).
func (p phrase) dist(x float64) float64 {
	if x >= float64(p.Start) && x <= float64(p.End) {
		return 0
	}
	return math.Abs(x - p.center())
}

var gapRe = regexp.MustCompile(`\s{3,}`)

var (
	segmentTitleRe = regexp.MustCompile(`(?i)\b(?:operating|business|reportable|geographical)\s+segments?\b|\bsegment(?:al)?\s+(?:information|reporting|analysis|results|report)\b`)
	segmentRowRe   = regexp.MustCompile(`(?i)^segment(?:al)?\s+(?:result|results|assets|liabilities|revenue|profit)\b`)
)

// cellBounds returns the rune span of the header "cell" (text between runs of 3+ spaces)
// containing the byte range [b0, b1).
func cellBounds(line string, b0, b1 int) (int, int) {
	start := 0
	for _, g := range gapRe.FindAllStringIndex(line[:b0], -1) {
		start = g[1]
	}
	end := len(line)
	if g := gapRe.FindStringIndex(line[b1:]); g != nil {
		end = b1 + g[0]
	}
	return runeOffset(line, start), runeOffset(line, end)
}

// partition assigns sorted columns to sorted header labels in equal consecutive groups when the
// counts divide evenly and every group sits under its label; otherwise it returns nil.
func partition(colCenters []float64, labelCenters []float64) []int {
	n, k := len(colCenters), len(labelCenters)
	if k < 2 || n < k || n%k != 0 {
		return nil
	}
	per := n / k
	out := make([]int, n)
	for g := 0; g < k; g++ {
		sum := 0.0
		for i := g * per; i < (g+1)*per; i++ {
			out[i] = g
			sum += colCenters[i]
		}
		if math.Abs(sum/float64(per)-labelCenters[g]) > 30 {
			return nil
		}
	}
	return out
}

var monthRangeRe = regexp.MustCompile(`(?i)^(` + monthAlt + `)[a-z]*\.?\s*(?:-|to)\s*(` + monthAlt + `)`)

var phraseRe = regexp.MustCompile(`(?i)\b(?:(?:` + monthAlt + `)[a-z]*\.?\s*(?:-|to)\s*(?:` + monthAlt + `)[a-z]*\b|[1-4]Q|Q[1-4]|(?:3|6|9|12)M|YTD|(?:three|3|03)\s*months?|quarter|(?:six|6|06)\s*months?|half[\s-]*year|(?:nine|9|09)\s*months?|(?:twelve|12)\s*months?|year\s+ended|year\s+ending|financial\s+year|for\s+the\s+year|year\s+to\s+date|for\s+the\s+period|period\s+ended|cumulative|period)\b`)

var shortQuarterRe = regexp.MustCompile(`^(?:[1-4]q|q[1-4])$`)

func phraseMonths(s string) int {
	l := strings.ToLower(s)
	if m := monthRangeRe.FindStringSubmatch(l); m != nil {
		// "July - September", "Apr- Sep": the months from the first to the last, inclusive.
		a, ok1 := lookupMonth(m[1])
		b, ok2 := lookupMonth(m[2])
		if ok1 && ok2 {
			return (int(b)-int(a)+12)%12 + 1
		}
	}
	if shortQuarterRe.MatchString(l) {
		return 3 // "2Q", "Q2": the quarter alone
	}
	if l == "ytd" {
		return -1
	}
	switch {
	case strings.Contains(l, "three") || strings.HasPrefix(l, "3") || strings.HasPrefix(l, "03") || strings.Contains(l, "quarter"):
		return 3
	case strings.Contains(l, "six") || strings.HasPrefix(l, "6") || strings.HasPrefix(l, "06") || strings.Contains(l, "half"):
		return 6
	case strings.Contains(l, "nine") || strings.HasPrefix(l, "9") || strings.HasPrefix(l, "09"):
		return 9
	case strings.Contains(l, "twelve") || strings.HasPrefix(l, "12") || strings.Contains(l, "year ended") ||
		strings.Contains(l, "year ending") || strings.Contains(l, "financial year") || strings.Contains(l, "for the year"):
		return 12
	case strings.Contains(l, "year to date") || strings.Contains(l, "period") || strings.Contains(l, "cumulative"):
		return -1
	}
	return 0
}

func findPhrases(line string) []phrase {
	var out []phrase
	for _, m := range phraseRe.FindAllStringIndex(line, -1) {
		// The phrase covers its whole header cell, e.g. "For the quarter ended 30 September".
		start, end := cellBounds(line, m[0], m[1])
		endByte := len(string([]rune(line)[:end]))
		text := line[m[0]:endByte]
		p := phrase{Start: start, End: end, Months: phraseMonths(line[m[0]:m[1]])}
		if mo, d, ok := parseDayMonth(text); ok {
			p.DayMonth, p.Month, p.Day = true, mo, d
		}
		// "quarter" in "for the quarter ended" etc. is fine; drop duplicates nested in a previous phrase.
		if len(out) > 0 && p.Start < out[len(out)-1].End {
			prev := &out[len(out)-1]
			if prev.Months == -1 && p.Months > 0 {
				prev.Months = p.Months
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

var (
	trailingCountRe = regexp.MustCompile(`(?i)\b(three|six|nine|twelve|3|6|9|12)$`)
	leadingMonthsRe = regexp.MustCompile(`(?i)^months?\b`)
)

// wrappedMonthPhrases finds period phrases split over two header lines, "for the six" above
// "months ended": a cell ending in a month count over a cell starting with "months". Each
// becomes one phrase spanning both cells (findPhrases sees neither half as a phrase).
func wrappedMonthPhrases(line, next string) []phrase {
	var out []phrase
	upper := cellsOf(line)
	lower := cellsOf(next)
	for _, u := range upper {
		m := trailingCountRe.FindStringSubmatch(strings.TrimSpace(u.Text))
		if m == nil {
			continue
		}
		for _, l := range lower {
			if l.End <= u.Start || l.Start >= u.End || !leadingMonthsRe.MatchString(strings.TrimSpace(l.Text)) {
				continue
			}
			p := phrase{Start: min(u.Start, l.Start), End: max(u.End, l.End), Months: phraseMonths(m[1] + " months")}
			if mo, d, ok := parseDayMonth(l.Text); ok {
				p.DayMonth, p.Month, p.Day = true, mo, d
			}
			out = append(out, p)
			break
		}
	}
	return out
}

// cellsOf splits a header line into cells separated by runs of three or more spaces.
func cellsOf(line string) []field {
	var out []field
	prev := 0
	add := func(b0, b1 int) {
		if t := strings.TrimSpace(line[b0:b1]); t != "" {
			out = append(out, field{Text: t, Start: runeOffset(line, b0), End: runeOffset(line, b1)})
		}
	}
	for _, g := range gapRe.FindAllStringIndex(line, -1) {
		add(prev, g[0])
		prev = g[1]
	}
	add(prev, len(line))
	return out
}

var entityWordRe = regexp.MustCompile(`(?i)^(group|company|bank|consolidated)$`)

type entityTok struct {
	field
	entity string
}

func findEntityTokens(line string) []entityTok {
	var out []entityTok
	for _, f := range splitFields(line) {
		w := strings.Trim(f.Text, ",:;()-")
		if m := entityWordRe.FindStringSubmatch(w); m != nil {
			e := EntityCompany
			if l := strings.ToLower(m[1]); l == "group" || l == "consolidated" {
				e = EntityGroup
			}
			out = append(out, entityTok{field: f, entity: e})
		}
	}
	return out
}

var otherAnchorRe = regexp.MustCompile(`(?i)^(?:%|change|changes|variance|var|var\.|growth|movement|increase|increase/|\(decrease\)|inc/\(dec\)|inc/dec|note|notes|yoy|%change|change%)$`)

// ---- scale ----

// Check notes the parser attaches to monetary facts whose statement states no unit. The filings
// package may later replace NoteUnitAssumed with a unit inferred from per-share cross-checks.
const (
	NoteUnitAssumed       = "unit not stated; assumed rupees"
	NoteUnitFromElsewhere = "unit not stated on this statement; using the unit stated elsewhere in the document"
)

var (
	// "Rs '000", "Rs.000'", "LKR '000", "Rupees '000s", "Sri Lankan Rupees Thousands", "in thousands".
	scaleThousandsRe = regexp.MustCompile(`(?i)\b(?:rs|lkr)\.?\s*['’‘` + "`" + `]?\s*000|\brupees\s*(?:in\s*)?['’‘` + "`" + `]?\s*000|in\s+thousands|\b(?:rs|lkr|rupees)\.?\s*thousands?|\(\s*'000\s*\)`)
	// Word boundaries keep "Mrs. M.L." in a shareholder list from reading as "Rs. M".
	scaleMillionsRe = regexp.MustCompile(`(?i)\b(?:rs|lkr|rupees)\.?\s*(?:mn|millions?|mio)\b|in\s+millions|\blkr\s*m\b|\brs\.?\s*m\b`)
	scaleRupeesRe   = regexp.MustCompile(`(?im)(?:^|\s)(?:rs|lkr)\.?(?:\s|$)|amounts?\s+in\s+(?:sri\s+lanka(?:n)?\s+)?rupees\s*\)?\s*$`)
)

// detectScale returns the unit multiplier stated in a block of text (0 when not stated).
func detectScale(text string) float64 {
	if scaleThousandsRe.MatchString(text) {
		return 1000
	}
	if scaleMillionsRe.MatchString(text) {
		return 1_000_000
	}
	return 0
}

// ---- parsing ----

type colMeta struct {
	anchor
	dmMonth   time.Month // day and month printed above a year-only column ("31 March" over "2026")
	dmDay     int
	entity    string
	months    int // resolved later; -1 cumulative, 0 unknown
	phrase    *phrase
	periodEnd time.Time
}

type rawFact struct {
	Fact
	col     int
	segKind string
}

type parsedSegment struct {
	page   int
	kind   string // income | balance | cashflow
	cols   []colMeta
	facts  []rawFact
	scale  float64
	scaleS string // how the scale was determined
}

// ParseStatements reads income statements, statements of financial position and statements of cash
// flows from pdftotext -layout output. Every value is tied to a column whose entity (group/company), period length and
// period end come from the column headers; values that cannot be tied to a column are dropped.
func ParseStatements(title string, text string) *StatementParse {
	res := &StatementParse{}
	text = dashReplacer.Replace(text)
	pages := strings.Split(text, "\f")
	res.Pages = len(pages)
	if len(strings.TrimSpace(text)) < 200 {
		res.Reason = "no extractable text (scanned PDF)"
		return res
	}
	docEnd, hasDocEnd := PeriodEndFromTitle(title)
	docHasGroup := regexp.MustCompile(`(?m)\bCONSOLIDATED\b|\bGROUP\b|(?i)consolidated (?:income|statement)`).MatchString(text)

	var segs []parsedSegment
	var fyeVotes = map[time.Month]int{}
	yearEndVotes := map[time.Month]int{}
	// wrappedYearEndVotes guess the year end from "Twelve months ended" columns whose date is on
	// another line; weaker than the narrative "year ended 31.03.2026" (MGT prints an undated
	// "Year ended 31st / March" column beside its September interim columns).
	wrappedYearEndVotes := map[time.Month]int{}
	docScaleVotes := map[float64]int{}

	for pi, pageText := range pages {
		for _, lines := range pageBands(pageText) {
			for _, s := range findSegments(pi+1, lines) {
				ps, ok := analyseSegment(s, docHasGroup)
				if !ok {
					continue
				}
				if ps.kind == "cashflow" {
					// Cash flow statements take the document's unit and year end but do not vote
					// on them, so the income and balance-sheet reading is the same as before v6.
					segs = append(segs, ps)
					continue
				}
				if ps.scale > 0 {
					docScaleVotes[ps.scale]++
				}
				// Fiscal-year-end votes: balance-sheet comparison dates and "year ended" columns.
				for _, c := range ps.cols {
					// "For the year ended 31 March" over a 12-month column names the fiscal year end even
					// in a fourth-quarter filing, where it equals the document period end.
					if ps.kind == "income" && c.phrase != nil && c.phrase.Months == 12 {
						switch {
						case c.phrase.DayMonth && c.phrase.Day >= 28:
							yearEndVotes[c.phrase.Month]++
						case !c.phrase.DayMonth && !c.HasDay && hasDocEnd && docEnd.Day() >= 28:
							// "Twelve months ended" with the date wrapped onto another line: the column
							// ends on the document period end.
							wrappedYearEndVotes[docEnd.Month()]++
						}
					}
					date := c.Date
					if !c.HasDay {
						if c.dmMonth == 0 {
							continue
						}
						date = time.Date(c.Year, c.dmMonth, c.dmDay, 0, 0, 0, 0, time.UTC)
					}
					if hasDocEnd && date.Equal(docEnd) {
						continue
					}
					if ps.kind == "balance" && hasDocEnd && date.Month() == docEnd.Month() {
						continue
					}
					if ps.kind == "balance" || (c.phrase != nil && c.phrase.Months == 12) {
						if date.Day() >= 28 {
							fyeVotes[date.Month()]++
						}
					}
				}
				segs = append(segs, ps)
			}
		}
	}

	if !hasDocEnd {
		// Fall back to the most common full date in income-statement column headers.
		counts := map[time.Time]int{}
		for _, ps := range segs {
			for _, c := range ps.cols {
				if c.HasDay {
					counts[c.Date]++
				}
			}
		}
		for d, n := range counts {
			if n > counts[docEnd] || (n == counts[docEnd] && d.After(docEnd)) {
				docEnd = d
			}
		}
		hasDocEnd = !docEnd.IsZero()
		if hasDocEnd {
			res.Warnings = append(res.Warnings, "period end not in title; inferred from column headers")
		}
	}
	res.PeriodEnd = docEnd

	var fye time.Month
	best := 0
	for m, n := range fyeVotes {
		if n > best {
			fye, best = m, n
		}
	}
	if fye == 0 {
		for m, n := range yearEndVotes {
			if n > best {
				fye, best = m, n
			}
		}
	}
	if fye == 0 && hasDocEnd && strings.Contains(strings.ToLower(title), "annual") {
		fye = docEnd.Month()
	}
	if fye == 0 {
		fye = fyeFromText(text)
	}
	if fye == 0 {
		for m, n := range wrappedYearEndVotes {
			if n > best {
				fye, best = m, n
			}
		}
	}
	res.FYEMonth = fye

	docScale := 0.0
	bestScale := 0
	for s, n := range docScaleVotes {
		if n > bestScale {
			docScale, bestScale = s, n
		}
	}

	facts := map[string]Fact{}
	order := []string{}
	for _, ps := range segs {
		scale := ps.scale
		scaleNote := ""
		if scale == 0 {
			if docScale > 0 {
				scale = docScale
				scaleNote = NoteUnitFromElsewhere
			} else {
				scale = 1
				scaleNote = NoteUnitAssumed
			}
		}
		for i := range ps.cols {
			resolveColumn(&ps.cols[i], ps.kind, docEnd, hasDocEnd, fye)
		}
		for _, rf := range ps.facts {
			c := ps.cols[rf.col]
			if c.months == 0 && ps.kind != "balance" {
				continue // period length unknown
			}
			if c.periodEnd.IsZero() {
				continue
			}
			f := rf.Fact
			f.Entity = c.entity
			f.Months = c.months
			if ps.kind == "balance" || IsBalanceField(f.Field) {
				f.Months = 0
			}
			f.PeriodEnd = c.periodEnd
			f.Comparative = !(hasDocEnd && c.periodEnd.Equal(docEnd))
			f.Page = ps.page
			f.Status = StatusOK
			if PerShareField(f.Field) {
				f.Unit = "LKR/share"
				f.Scale = 1
			} else {
				f.Unit = "LKR"
				f.Scale = scale
				f.Value = math.Round(f.Value*scale*100) / 100
				if scaleNote != "" {
					f.AddNote(StatusNeedsReview, scaleNote)
				}
			}
			k := f.Key()
			if prev, ok := facts[k]; ok {
				if f.Priority < prev.Priority {
					facts[k] = f
				}
				continue
			}
			facts[k] = f
			order = append(order, k)
		}
	}
	for _, k := range order {
		res.Facts = append(res.Facts, facts[k])
	}
	sort.SliceStable(res.Facts, func(i, j int) bool {
		a, b := res.Facts[i], res.Facts[j]
		if a.Field != b.Field {
			return a.Field < b.Field
		}
		if a.Entity != b.Entity {
			return a.Entity < b.Entity
		}
		if !a.PeriodEnd.Equal(b.PeriodEnd) {
			return a.PeriodEnd.After(b.PeriodEnd)
		}
		return a.Months < b.Months
	})

	res.Layout = "corporate"
	has := map[string]bool{}
	for _, f := range res.Facts {
		has[f.Field] = true
	}
	switch {
	case (has[FieldGWP] || has[FieldNetEarnedPremium]) && !lendingDominates(res.Facts):
		res.Layout = "insurance"
	case has[FieldGrossIncome] || has[FieldNetInterest]:
		res.Layout = "bank"
	}
	if res.Layout != "bank" {
		// Bank lines read from a corporate filing come from notes (a finance-income note's
		// "Interest income"), where columns are least reliable; the ratios that use them are bank-only.
		kept := res.Facts[:0]
		for _, f := range res.Facts {
			if !BankOnlyField(f.Field) {
				kept = append(kept, f)
			}
		}
		res.Facts = kept
	}
	if has[FieldProfit] || has[FieldPBT] || has[FieldProfitParent] {
		res.Supported = true
	} else {
		res.Reason = fmt.Sprintf("no income statement recognised (layout: %s)", res.Layout)
	}
	if fye == 0 {
		res.Warnings = append(res.Warnings, "fiscal year end not found; cumulative 'for the period' columns skipped")
	}
	return res
}

// dashReplacer maps Unicode hyphens, dashes and the minus sign to ASCII "-" (one rune each, so
// column positions are unchanged): "30‐Sep‐2026" then reads as a date and "–" as a nil cell.
var dashReplacer = strings.NewReplacer("\u2010", "-", "\u2011", "-", "\u2012", "-", "\u2013", "-", "\u2014", "-", "\u2212", "-")

var sideHeadingRe = regexp.MustCompile(`(?i)\bstatements? {1,2}of {1,2}[a-z]|\bincome {1,2}statement\b|\bbalance {1,2}sheet\b`)

// pageBands splits a landscape page that prints statements side by side (income statement,
// statement of financial position and cash flow statement next to each other) into vertical
// bands, one per statement, cut where the headings start. Other pages come back whole.
func pageBands(pageText string) [][]string {
	lines := strings.Split(pageText, "\n")
	var cuts []int
	for _, line := range lines {
		ms := sideHeadingRe.FindAllStringIndex(line, -1)
		if len(ms) < 2 || !isHeadingLine(strings.TrimSpace(line[:ms[1][0]])) {
			continue
		}
		var cs []int
		prevEnd := -1
		ok := true
		for i, m := range ms {
			start := runeOffset(line, m[0])
			if i > 0 {
				// A side-by-side heading is separated from the previous one by a wide gap.
				if start-prevEnd < 6 || !strings.HasSuffix(line[:m[0]], "      ") {
					ok = false
					break
				}
				cs = append(cs, start)
			}
			prevEnd = runeOffset(line, m[1])
		}
		if ok && len(cs) > 0 {
			cuts = cs
			break
		}
	}
	if len(cuts) == 0 {
		return [][]string{lines}
	}
	bands := make([][]string, len(cuts)+1)
	for _, line := range lines {
		rs := []rune(line)
		segs := make([][]rune, len(cuts)+1)
		from := 0
		for i := 0; i <= len(cuts); i++ {
			to := len(rs)
			if i < len(cuts) && cuts[i] < to {
				to = cuts[i]
			}
			if from < to {
				segs[i] = append([]rune(nil), rs[from:to]...)
			}
			if i < len(cuts) {
				from = min(cuts[i], len(rs))
			}
		}
		for i, c := range cuts {
			lo := 0
			if i > 0 {
				lo = cuts[i-1]
			}
			moveLabel(rs, c, lo, &segs[i], &segs[i+1])
		}
		for i := range segs {
			bands[i] = append(bands[i], string(segs[i]))
		}
	}
	return bands
}

// moveLabel handles a band cut that falls inside a row label: RENU's income-statement rows
// start a few columns left of the heading ("Profit before taxation" at column 88 under a heading
// at 93). The label's head moves from the left band to the right one, and as many spaces after
// the label are dropped, so every value keeps its column position. The label must start with a
// letter after a gap of at least two spaces, within 12 columns of the cut, and be followed by
// enough spaces; otherwise the line is left as cut.
func moveLabel(rs []rune, cut, lo int, left, right *[]rune) {
	if cut <= 0 || cut >= len(rs) || rs[cut] == ' ' || rs[cut-1] == ' ' {
		return
	}
	j := cut
	for j > lo && !(j >= 2 && rs[j-1] == ' ' && rs[j-2] == ' ') {
		j--
		if cut-j > 12 {
			return
		}
	}
	if j <= lo || !unicode.IsLetter(rs[j]) {
		return
	}
	n := cut - j
	r := *right
	k := 0
	for k+1 < len(r) && !(r[k] == ' ' && r[k+1] == ' ') {
		k++
	}
	if k+n+2 > len(r) {
		return
	}
	for _, c := range r[k : k+n+2] {
		if c != ' ' {
			return
		}
	}
	moved := append(append(append([]rune(nil), rs[j:cut]...), r[:k]...), r[k+n:]...)
	*right = moved
	*left = (*left)[:len(*left)-n]
}

var yearEndedRe = regexp.MustCompile(`(?i)\b(?:financial\s+)?year\s+end(?:ed|ing)\s+(?:on\s+)?([^\n]{4,30})`)

// fyeFromText reads the fiscal year end from narrative text ("the year ended 31 March 2026",
// "financial year ending 31st December 2025") when no column header names it. Only month ends
// count, and the most frequent month wins.
func fyeFromText(text string) time.Month {
	votes := map[time.Month]int{}
	for _, m := range yearEndedRe.FindAllStringSubmatch(text, 200) {
		t, ok := parseAnyDate(m[1])
		if !ok || t.Day() < 28 {
			continue
		}
		votes[t.Month()]++
	}
	var best time.Month
	n := 0
	for m, c := range votes {
		if c > n || (c == n && m < best) {
			best, n = m, c
		}
	}
	return best
}

// analyseSegment reads the header region and the data rows of one statement segment.
func analyseSegment(s segment, docHasGroup bool) (parsedSegment, bool) {
	ps := parsedSegment{page: s.page}
	lines := s.lines

	// Heading block: the last run of heading-like lines above the year header.
	hEnd, hStart := -1, -1
	for i := s.yearLine - 1; i >= s.headStart; i-- {
		if isHeadingLine(lines[i]) {
			if hEnd < 0 {
				hEnd = i
			}
			hStart = i
			continue
		}
		if hEnd >= 0 && strings.TrimSpace(lines[i]) != "" {
			break
		}
	}
	// A bare entity line just above the heading ("CONSOLIDATED" / "STATEMENT OF FINANCIAL
	// POSITION") belongs to it.
	if hStart >= 0 {
		for i, seen := hStart-1, 0; i >= 0 && seen < 2; i-- {
			t := strings.TrimSpace(lines[i])
			if t == "" {
				continue
			}
			seen++
			if entityWordRe.MatchString(strings.Trim(t, ",:;()-")) {
				hStart = i
			}
			break
		}
	}
	headerFrom := s.headStart
	heading := ""
	if hStart >= 0 {
		var parts []string
		for i := hStart; i <= hEnd; i++ {
			parts = append(parts, strings.TrimSpace(lines[i]))
		}
		heading = strings.Join(parts, " ")
		headerFrom = hEnd + 1
	}
	hl := strings.ToLower(heading)
	region := strings.ToLower(strings.Join(lines[headerFrom:s.firstData], "\n"))
	if strings.Contains(hl, "changes in equity") || strings.Contains(region, "segment") || strings.Contains(region, "changes in equity") {
		return ps, false
	}
	cashFlow := strings.Contains(hl, "cash flow") || strings.Contains(region, "cash flow")
	// Convenience translations ("All amounts in United States Dollars") repeat the statements in
	// another currency; only rupee statements are read.
	if hdr := strings.Join(lines[s.headStart:s.firstData], "\n"); foreignCurrencyRe.MatchString(hdr) && !rupeeRe.MatchString(hdr) {
		return ps, false
	}
	// Segment notes repeat "Total assets" / "Profit before tax" per segment and for the group;
	// they are recognised by a segment title above the table or segment rows inside it.
	if segmentTitleRe.MatchString(strings.Join(lines[:s.firstData], "\n")) {
		return ps, false
	}
	for i := s.firstData; i < s.end && i < len(lines); i++ {
		if segmentRowRe.MatchString(strings.TrimSpace(lines[i])) {
			return ps, false
		}
	}
	switch {
	case cashFlow:
		ps.kind = "cashflow"
	case strings.Contains(hl, "financial position") || strings.Contains(hl, "balance sheet"):
		ps.kind = "balance"
	case strings.Contains(hl, "income") || strings.Contains(hl, "profit") || strings.Contains(hl, "loss") ||
		strings.Contains(hl, "comprehensive") || strings.Contains(hl, "operations"):
		ps.kind = "income"
	}

	headingEntity := ""
	switch {
	case regexp.MustCompile(`\b(group|consolidated)\b`).MatchString(hl):
		headingEntity = EntityGroup
	case regexp.MustCompile(`\b(company|bank)\b`).MatchString(hl):
		headingEntity = EntityCompany
	case hStart >= 0 && docHasGroup:
		headingEntity = EntityCompany
	case !docHasGroup:
		headingEntity = EntityCompany
	default:
		headingEntity = EntityGroup
	}

	// Column anchors: dates/years, preferring the header line with the most of them.
	type lineDates struct {
		idx int
		ds  []dateSpan
	}
	var dl []lineDates
	bestIdx, bestN := -1, 0
	for i := headerFrom; i < s.firstData; i++ {
		ds := findDates(lines[i])
		if len(ds) == 0 {
			continue
		}
		dl = append(dl, lineDates{i, ds})
		if len(ds) >= bestN {
			bestIdx, bestN = i, len(ds)
		}
	}
	if bestIdx < 0 {
		return ps, false
	}
	var anchors []anchor
	for _, l := range dl {
		if l.idx == bestIdx {
			for _, d := range l.ds {
				anchors = append(anchors, anchor{dateSpan: d, line: l.idx})
			}
		}
	}
	for _, l := range dl {
		if l.idx == bestIdx {
			continue
		}
		for _, d := range l.ds {
			overlap := false
			for _, a := range anchors {
				if d.Start < a.End+2 && d.End > a.Start-2 {
					overlap = true
					break
				}
			}
			if !overlap {
				anchors = append(anchors, anchor{dateSpan: d, line: l.idx})
			}
		}
	}
	sort.Slice(anchors, func(i, j int) bool { return anchors[i].Start < anchors[j].Start })

	var others []otherAnchor
	var phrases []phrase
	var entityLine []entityTok
	for i := headerFrom; i < s.firstData; i++ {
		for _, f := range splitFields(lines[i]) {
			if otherAnchorRe.MatchString(strings.TrimSpace(f.Text)) {
				kind := "pct"
				if strings.HasPrefix(strings.ToLower(f.Text), "note") {
					kind = "note"
				}
				others = append(others, otherAnchor{field: f, kind: kind})
			}
		}
		if i+1 < s.firstData {
			phrases = append(phrases, wrappedMonthPhrases(lines[i], lines[i+1])...)
		}
		for _, p := range findPhrases(lines[i]) {
			if !p.DayMonth {
				// "Year ended" with "31 March" on the header line below it.
				for j := i + 1; j < s.firstData && j <= i+2; j++ {
					if mo, d, ok := dayMonthUnder(lines[j], p); ok {
						p.DayMonth, p.Month, p.Day = true, mo, d
						break
					}
				}
			}
			phrases = append(phrases, p)
		}
		if entityLine == nil {
			if et := findEntityTokens(lines[i]); len(et) > 0 {
				entityLine = et
			}
		}
	}

	phrases = columnPhrases(phrases, anchors)

	colCenters := make([]float64, len(anchors))
	for i, a := range anchors {
		colCenters[i] = a.center()
	}
	var entCenters, phCenters []float64
	for _, et := range entityLine {
		entCenters = append(entCenters, et.center())
	}
	sort.Slice(phrases, func(i, j int) bool { return phrases[i].Start < phrases[j].Start })
	for _, p := range phrases {
		phCenters = append(phCenters, p.center())
	}
	entPart := partition(colCenters, entCenters)
	phPart := partition(colCenters, phCenters)

	ps.cols = make([]colMeta, len(anchors))
	for i, a := range anchors {
		c := colMeta{anchor: a, entity: headingEntity}
		switch {
		case entPart != nil:
			c.entity = entityLine[entPart[i]].entity
		case len(entityLine) > 0:
			bestD := math.MaxFloat64
			for _, et := range entityLine {
				d := spanDist(a.Start, a.End, et.Start, et.End)
				if d < bestD {
					bestD, c.entity = d, et.entity
				}
			}
		}
		switch {
		case phPart != nil:
			p := phrases[phPart[i]]
			c.phrase = &p
		case len(phrases) > 0:
			bestD := math.MaxFloat64
			for j := range phrases {
				d := phrases[j].dist(a.center())
				if d < bestD {
					bestD = d
					p := phrases[j]
					c.phrase = &p
				}
			}
		}
		if !a.HasDay {
			c.dmMonth, c.dmDay = dayMonthAbove(lines[headerFrom:s.firstData], a)
		}
		ps.cols[i] = c
	}

	// Scale: header region, then the page footer.
	ps.scale = detectScale(strings.Join(lines[s.headStart:s.firstData], "\n"))
	if ps.scale == 0 {
		tail := s.end + 4
		if tail > len(lines) {
			tail = len(lines)
		}
		ps.scale = detectScale(strings.Join(lines[s.firstData:tail], "\n"))
	}
	if ps.scale == 0 {
		ps.scale = detectScale(strings.Join(lines, "\n"))
	}
	if ps.scale == 0 && scaleRupeesRe.MatchString(strings.Join(lines[s.headStart:s.firstData], "\n")) {
		ps.scale = 1 // column headers say "Rs." without '000: values are in rupees
	}

	// Data rows.
	attribCtx := ""
	attribPrio := 0
	tciSeen := false
	epsUntil := -1
	equityParentUntil := -1
	navUntil, navPrio, navLabel := -1, 0, ""
	matchedKinds := map[string]int{}
	seen := map[string]int{}
	// A net-assets-per-share label on the year line or just below it, with its figures on the
	// first data line ("2 Net Asset Value per Share (Rs.)   30.09.2026   30.09.2025").
	for i := s.yearLine; i < s.firstData; i++ {
		if fn, p, ok := matchStatementField(normLabel(splitRow(lines[i]).Label), "balance"); ok && fn == FieldNAVPS && s.firstData-i <= 2 {
			navUntil, navPrio, navLabel = s.firstData, p, strings.TrimSpace(splitRow(lines[i]).Label)
		}
	}
	for i := s.firstData; i < s.end; i++ {
		rc := splitRow(lines[i])
		norm := normLabel(rc.Label)
		if norm != "" && attributableRe.MatchString(norm) {
			switch {
			case comprehensiveRe.MatchString(norm):
				attribCtx = "tci"
			case strings.Contains(norm, "profit") || strings.Contains(norm, "earnings"):
				attribCtx = "profit"
			case strings.Contains(norm, "equity") || ps.kind == "balance":
				attribCtx = "equity" // "Equity attributable to equity / holders of the company"
			case tciSeen:
				attribCtx = "tci"
			default:
				attribCtx = "profit"
			}
			// "Profit attributable to: (Continuing operations)" splits the total; the total block wins.
			attribPrio = 0
			if strings.Contains(norm, "discontinued") {
				attribCtx = "discontinued"
			} else if strings.Contains(norm, "continuing") {
				attribPrio = 1
			}
		} else if norm != "" && comprehensiveRe.MatchString(norm) {
			attribCtx = "" // entering other comprehensive income
			if strings.Contains(norm, "total comprehensive") {
				tciSeen = true
			}
		}
		var fieldName string
		prio := 0
		if ps.kind == "cashflow" {
			// Only cash-flow lines: "Profit before tax" and "Dividend paid to equity holders of the
			// parent" in a cash flow statement are not income-statement or attributable figures.
			if fn, p, ok := matchStatementField(norm, "cashflow"); ok {
				fieldName, prio = fn, p
			}
		} else if fn, p, ok := matchEPS(norm, i <= epsUntil); ok {
			fieldName, prio = fn, p
			if !hasRealValue(rc) {
				epsUntil = i + 4
				continue
			}
		} else if attribCtx == "profit" && ps.kind != "balance" && ownersRowRe.MatchString(norm) {
			fieldName, prio = FieldProfitParent, attribPrio
		} else if attribCtx == "equity" && ownersRowRe.MatchString(norm) {
			fieldName, prio = FieldEquityParent, 1
		} else if kind := ps.kind; kind != "" {
			if fn, p, ok := matchStatementField(norm, kind); ok {
				fieldName, prio = fn, p
			}
		} else {
			// A table without a statement heading (a note, a continuation page) is classified by
			// the core fields only: ratio-library lines such as "Inventories" or "Finance costs" are
			// read only under a statement heading, so they neither come from notes nor change how
			// a note is classified.
			if fn, p, ok := matchStatementField(norm, "income"); ok && !RatioLibraryField(fn) {
				fieldName, prio = fn, p
				matchedKinds["income"]++
			} else if fn, p, ok := matchStatementField(norm, "balance"); ok && !RatioLibraryField(fn) {
				fieldName, prio = fn, p
				matchedKinds["balance"]++
			}
		}
		if fieldName == FieldEquityParent && !hasRealValue(rc) {
			equityParentUntil = i + 12
			continue
		}
		if fieldName == FieldNAVPS && !hasRealValue(rc) {
			// "Net Asset Value per Share (Rs.)" with its figures on the next line.
			navUntil, navPrio, navLabel = i+2, prio, strings.TrimSpace(rc.Label)
			continue
		}
		if fieldName == "" && norm == "" && i <= equityParentUntil && hasRealValue(rc) {
			fieldName = FieldEquityParent
			prio = 0
			equityParentUntil = -1
		}
		if fieldName == "" && norm == "" && i <= navUntil && hasRealValue(rc) {
			fieldName, prio = FieldNAVPS, navPrio
			rc.Label = navLabel
			navUntil = -1
			if ps.kind == "" {
				matchedKinds["balance"]++
			}
		}
		if fieldName == "" || !hasRealValue(rc) {
			continue
		}
		if fieldName == FieldEquityParent {
			equityParentUntil = -1
		}
		assigned := assignValues(rc.Values, ps.cols, others)
		for col, v := range assigned {
			key := fmt.Sprintf("%s|%d", fieldName, col)
			rf := rawFact{
				Fact: Fact{Field: fieldName, Value: v.Value, Label: strings.TrimSpace(rc.Label), Priority: prio},
				col:  col,
			}
			if idx, ok := seen[key]; ok {
				if prio < ps.facts[idx].Priority {
					ps.facts[idx] = rf
				}
				continue
			}
			seen[key] = len(ps.facts)
			ps.facts = append(ps.facts, rf)
		}
	}
	if ps.kind == "" {
		switch {
		case matchedKinds["income"] > matchedKinds["balance"]:
			ps.kind = "income"
		case matchedKinds["balance"] > 0:
			ps.kind = "balance"
		default:
			return ps, false
		}
	}
	if len(ps.facts) == 0 {
		return ps, false
	}
	return ps, true
}

var (
	foreignCurrencyRe = regexp.MustCompile(`(?i)united\s+states\s+dollars?|\bus\s?dollars?\b|\bus\$|\busd\b`)
	rupeeRe           = regexp.MustCompile(`(?i)\brupees?\b|\blkr\b|\brs\.?(?:\s|'|’|$)`)
)

// dayMonthUnder returns a day and month ("31 March") printed on a header line inside the span of
// a period phrase from the line above, i.e. the second line of a two-line header cell.
func dayMonthUnder(line string, p phrase) (time.Month, int, bool) {
	for _, m := range dmDateRe.FindAllStringSubmatchIndex(line, -1) {
		a, b := runeOffset(line, m[0]), runeOffset(line, m[1])
		c := float64(a+b) / 2
		if c < float64(p.Start)-3 || c > float64(p.End)+3 {
			continue
		}
		d, _ := strconv.Atoi(line[m[2]:m[3]])
		if mo, ok := lookupMonth(line[m[4]:m[5]]); ok && d >= 1 && d <= 31 {
			return mo, d, true
		}
	}
	for _, m := range mdDateRe.FindAllStringSubmatchIndex(line, -1) {
		a, b := runeOffset(line, m[0]), runeOffset(line, m[1])
		c := float64(a+b) / 2
		if c < float64(p.Start)-3 || c > float64(p.End)+3 {
			continue
		}
		d, _ := strconv.Atoi(line[m[4]:m[5]])
		if mo, ok := lookupMonth(line[m[2]:m[3]]); ok && d >= 1 && d <= 31 {
			return mo, d, true
		}
	}
	return 0, 0, false
}

// dayMonthAbove finds a day and month without a year ("30 September") centred over a year-only
// column anchor on another header line: two-line headers print "30 September | 31 March" above
// "2026 | 2026". Several distinct dates in one cell are ambiguous and ignored.
func dayMonthAbove(header []string, a anchor) (time.Month, int) {
	type hit struct {
		mo   time.Month
		day  int
		dist float64
	}
	var best *hit
	for _, line := range header {
		if findDates(line) != nil && len(allDates(line, make([]bool, len(line)+1))) > 0 {
			continue // full dates on this line are column anchors themselves
		}
		for _, m := range dmDateRe.FindAllStringSubmatchIndex(line, -1) {
			if m[1] < len(line) && unicode.IsDigit(rune(line[m[1]])) {
				continue
			}
			c := float64(runeOffset(line, m[0])+runeOffset(line, m[1])) / 2
			dist := math.Abs(c - a.center())
			if dist > 8 {
				continue
			}
			d, _ := strconv.Atoi(line[m[2]:m[3]])
			mo, ok := lookupMonth(line[m[4]:m[5]])
			if !ok || d < 1 || d > 31 {
				continue
			}
			if best == nil || dist < best.dist {
				best = &hit{mo, d, dist}
			}
		}
	}
	if best == nil {
		return 0, 0
	}
	return best.mo, best.day
}

// columnPhrases drops period phrases that start in the label area (a title line such as
// "Financial statements for the six months ended ...") when other phrases sit over the columns
// themselves ("2Q", "6M", "Quarter ended"); a lone left-hand phrase ("FOR THE SIX MONTHS ENDED"
// beside the dates) still applies to every column.
func columnPhrases(phrases []phrase, anchors []anchor) []phrase {
	if len(anchors) == 0 || len(phrases) < 2 {
		return phrases
	}
	left := anchors[0].Start
	for _, a := range anchors {
		if a.Start < left {
			left = a.Start
		}
	}
	var inCols []phrase
	for _, p := range phrases {
		if p.Start >= left-15 {
			inCols = append(inCols, p)
		}
	}
	if len(inCols) == 0 {
		return phrases
	}
	return inCols
}

func spanDist(a0, a1, b0, b1 int) float64 {
	if a0 < b1 && b0 < a1 {
		return 0
	}
	ca := float64(a0+a1) / 2
	cb := float64(b0+b1) / 2
	return math.Abs(ca - cb)
}

// assignValues maps numeric cells to date columns by horizontal position. Cells nearer to a
// percentage-change or note column than to any date column are discarded.
func assignValues(vals []numValue, cols []colMeta, others []otherAnchor) map[int]numValue {
	type cand struct {
		v    numValue
		dist float64
	}
	best := map[int]cand{}
	for _, v := range vals {
		if v.Nil || v.Pct {
			continue
		}
		bestCol, bestD := -1, math.MaxFloat64
		for ci, c := range cols {
			d := math.Min(math.Abs(float64(v.End-c.End)), math.Abs(v.center()-c.center()))
			if d < bestD {
				bestCol, bestD = ci, d
			}
		}
		otherD := math.MaxFloat64
		for _, o := range others {
			d := math.Min(math.Abs(float64(v.End-o.End)), math.Abs(v.center()-o.center()))
			if d < otherD {
				otherD = d
			}
		}
		if bestCol < 0 || bestD > 12 || otherD < bestD {
			continue
		}
		if prev, ok := best[bestCol]; !ok || bestD < prev.dist {
			best[bestCol] = cand{v, bestD}
		}
	}
	out := make(map[int]numValue, len(best))
	for c, cd := range best {
		out[c] = cd.v
	}
	// pdftotext sometimes shifts a whole row (often the per-share rows) by several characters, so
	// nearest-column matching drops or misplaces values. When the row has exactly one value per
	// column and matching by distance lost some of them, read the values in column order instead.
	if len(cols) >= 2 {
		var kept []numValue
		for _, v := range vals {
			if v.Nil || v.Pct {
				continue
			}
			nearOther := false
			for _, o := range others {
				d := math.Min(math.Abs(float64(v.End-o.End)), math.Abs(v.center()-o.center()))
				if d <= 3 {
					nearOther = true
					break
				}
			}
			if !nearOther {
				kept = append(kept, v)
			}
		}
		nonNil := 0
		for _, v := range vals {
			if !v.Nil && !v.Pct {
				nonNil++
			}
		}
		allCells := 0
		for _, v := range vals {
			if !v.Pct {
				allCells++
			}
		}
		if len(kept) == len(cols) && len(out) < len(kept) && allCells-(nonNil-len(kept)) == len(cols) && inColumnOrder(kept, cols) {
			out = make(map[int]numValue, len(kept))
			for i, v := range kept {
				out[i] = v
			}
		}
	}
	return out
}

// inColumnOrder reports whether values line up with the columns under one common shift: each
// value lies after the previous column and within half a column gap of its own column.
func inColumnOrder(vals []numValue, cols []colMeta) bool {
	for i, v := range vals {
		shift := v.center() - cols[i].center()
		if i > 0 {
			prevShift := vals[i-1].center() - cols[i-1].center()
			gap := cols[i].center() - cols[i-1].center()
			if math.Abs(shift-prevShift) > gap/2 {
				return false
			}
		}
		if math.Abs(shift) > 30 {
			return false
		}
	}
	return true
}

// resolveColumn fixes the period end date and period length of a column.
func resolveColumn(c *colMeta, kind string, docEnd time.Time, hasDocEnd bool, fye time.Month) {
	// Period end.
	switch {
	case c.HasDay:
		c.periodEnd = c.Date
	default:
		var mo time.Month
		var day int
		if c.dmMonth != 0 {
			mo, day = c.dmMonth, c.dmDay
		} else if c.phrase != nil && c.phrase.DayMonth {
			mo, day = c.phrase.Month, c.phrase.Day
		} else if hasDocEnd && c.phrase != nil && c.phrase.Months == 12 && fye != 0 && fye != docEnd.Month() {
			// "Year ended 31st / March / 2026" with the day and month on separate lines: an
			// undated full-year column in an interim filing is the fiscal year (MGT), not twelve
			// months to the interim's own period end.
			mo, day = fye, 0
		} else if hasDocEnd {
			mo, day = docEnd.Month(), docEnd.Day()
		}
		if mo == 0 {
			return
		}
		y := c.Year
		if c.FYLabel && fye != 0 {
			for _, cand := range []int{c.Year, c.Year + 1} {
				d, ok := mkDate(cand, mo, day)
				if !ok {
					continue
				}
				fyStart := monthEnd(c.Year, fye)
				fyEnd := monthEnd(c.Year+1, fye)
				if d.After(fyStart) && !d.After(fyEnd) {
					y = cand
					break
				}
			}
		}
		d, ok := mkDate(y, mo, day)
		if !ok {
			d = monthEnd(y, mo)
		}
		c.periodEnd = d
	}
	if kind == "balance" {
		c.months = 0
		return
	}
	// Period length.
	cumulative := func() int {
		if fye == 0 || c.periodEnd.IsZero() {
			return 0
		}
		m := MonthsBetween(monthEnd(c.periodEnd.Year()-1, fye), c.periodEnd) % 12
		if m == 0 {
			m = 12
		}
		return m
	}
	// Statements of cash flows are always cumulative from the start of the financial year; with a
	// known year end the period length follows from the column date, which is more reliable than
	// the nearest header phrase. A prior fiscal-year-end column is the audited full year.
	if kind == "cashflow" {
		if isPriorFYEnd(c.periodEnd, fye, docEnd, hasDocEnd) {
			c.months = 12
			return
		}
		if cm := cumulative(); cm != 0 {
			c.months = cm
			return
		}
	}
	// A column dated at the fiscal year end that is not under its (nearest) period phrase is the
	// audited prior-year column printed beside the interim columns ("Audited 31/03/26").
	if c.phrase != nil && c.phrase.Months != 12 && c.HasDay && c.phrase.dist(c.center()) > 0 && isPriorFYEnd(c.periodEnd, fye, docEnd, hasDocEnd) {
		c.months = 12
		return
	}
	if c.phrase != nil {
		switch c.phrase.Months {
		case -1:
			c.months = cumulative()
		default:
			c.months = c.phrase.Months
		}
		return
	}
	cm := cumulative()
	switch {
	case isPriorFYEnd(c.periodEnd, fye, docEnd, hasDocEnd):
		c.months = 12 // stand-alone audited prior-year column
	case cm == 3:
		c.months = 3
	default:
		c.months = 0
	}
}

// isPriorFYEnd reports whether a column date is a fiscal year end other than the document's own
// period end month (the audited prior-year comparative of an interim filing).
func isPriorFYEnd(end time.Time, fye time.Month, docEnd time.Time, hasDocEnd bool) bool {
	return fye != 0 && end.Month() == fye && end.Day() >= 28 && hasDocEnd && !end.Equal(docEnd) && end.Month() != docEnd.Month()
}
