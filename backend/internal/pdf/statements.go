package pdf

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// StatementParserVersion identifies the column-aware statement parser. Documents parsed by an
// older version are re-parsed by the filings sync job. Version 1 was the legacy regex parser;
// version 3 skips segment notes, reads Q4 fiscal year ends and ".00" share counts; version 4 reads
// "Rupees '000s" / "Rupees Thousands" unit notes and no longer reads "Mrs. M" as Rs million.
const StatementParserVersion = 4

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
	return strings.Contains(l, "statement") || strings.Contains(l, "balance sheet")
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
	return mixedHeadingRe.MatchString(t) && len(t) < 90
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
		if nv, ok := parseNumericField(f); ok && !nv.Nil && strings.Contains(f.Text, ",") {
			return false
		}
		if !hasLetter(f.Text) {
			continue
		}
		inDate := false
		for _, d := range ds {
			if f.Start >= d.Start && f.End <= d.End {
				inDate = true
				break
			}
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
		} else if isStatementHeading(line) && dataRows > 0 {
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

var phraseRe = regexp.MustCompile(`(?i)\b(?:(?:three|3|03)\s*months?|quarter|(?:six|6|06)\s*months?|half[\s-]*year|(?:nine|9|09)\s*months?|(?:twelve|12)\s*months?|year\s+ended|year\s+ending|financial\s+year|for\s+the\s+year|year\s+to\s+date|for\s+the\s+period|period\s+ended|cumulative)\b`)

func phraseMonths(s string) int {
	l := strings.ToLower(s)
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
	scaleRupeesRe   = regexp.MustCompile(`(?i)(?:^|\s)(?:rs|lkr)\.?(?:\s|$)`)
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
	kind   string // income | balance
	cols   []colMeta
	facts  []rawFact
	scale  float64
	scaleS string // how the scale was determined
}

// ParseStatements reads income statements and statements of financial position from pdftotext
// -layout output. Every value is tied to a column whose entity (group/company), period length and
// period end come from the column headers; values that cannot be tied to a column are dropped.
func ParseStatements(title string, text string) *StatementParse {
	res := &StatementParse{}
	pages := strings.Split(text, "\f")
	res.Pages = len(pages)
	if len(strings.TrimSpace(text)) < 200 {
		res.Reason = "no extractable text (scanned PDF; OCR is not available)"
		return res
	}
	docEnd, hasDocEnd := PeriodEndFromTitle(title)
	docHasGroup := regexp.MustCompile(`(?m)\bCONSOLIDATED\b|\bGROUP\b|(?i)consolidated (?:income|statement)`).MatchString(text)

	var segs []parsedSegment
	var fyeVotes = map[time.Month]int{}
	yearEndVotes := map[time.Month]int{}
	docScaleVotes := map[float64]int{}

	for pi, pageText := range pages {
		lines := strings.Split(pageText, "\n")
		for _, s := range findSegments(pi+1, lines) {
			ps, ok := analyseSegment(s, docHasGroup)
			if !ok {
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
						yearEndVotes[docEnd.Month()]++
					}
				}
				if !c.HasDay {
					continue
				}
				if hasDocEnd && c.Date.Equal(docEnd) {
					continue
				}
				if ps.kind == "balance" && hasDocEnd && c.Date.Month() == docEnd.Month() {
					continue
				}
				if ps.kind == "balance" || (c.phrase != nil && c.phrase.Months == 12) {
					if c.Date.Day() >= 28 {
						fyeVotes[c.Date.Month()]++
					}
				}
			}
			segs = append(segs, ps)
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
			if c.months == 0 && ps.kind == "income" {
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
	case has[FieldGWP] || has[FieldNetEarnedPremium]:
		res.Layout = "insurance"
	case has[FieldGrossIncome] || has[FieldNetInterest]:
		res.Layout = "bank"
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
	if strings.Contains(hl, "cash flow") || strings.Contains(hl, "changes in equity") || strings.Contains(region, "segment") ||
		strings.Contains(region, "cash flow") || strings.Contains(region, "changes in equity") {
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
		phrases = append(phrases, findPhrases(lines[i])...)
		if entityLine == nil {
			if et := findEntityTokens(lines[i]); len(et) > 0 {
				entityLine = et
			}
		}
	}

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
	tciSeen := false
	epsUntil := -1
	equityParentUntil := -1
	matchedKinds := map[string]int{}
	seen := map[string]int{}
	for i := s.firstData; i < s.end; i++ {
		rc := splitRow(lines[i])
		norm := normLabel(rc.Label)
		if norm != "" && attributableRe.MatchString(norm) {
			switch {
			case comprehensiveRe.MatchString(norm):
				attribCtx = "tci"
			case strings.Contains(norm, "profit") || strings.Contains(norm, "earnings"):
				attribCtx = "profit"
			case tciSeen:
				attribCtx = "tci"
			default:
				attribCtx = "profit"
			}
		} else if norm != "" && comprehensiveRe.MatchString(norm) {
			attribCtx = "" // entering other comprehensive income
			if strings.Contains(norm, "total comprehensive") {
				tciSeen = true
			}
		}
		var fieldName string
		prio := 0
		if fn, p, ok := matchEPS(norm, i <= epsUntil); ok {
			fieldName, prio = fn, p
			if !hasRealValue(rc) {
				epsUntil = i + 4
				continue
			}
		} else if attribCtx == "profit" && ownersRowRe.MatchString(norm) {
			fieldName = FieldProfitParent
		} else if kind := ps.kind; kind != "" {
			if fn, p, ok := matchStatementField(norm, kind); ok {
				fieldName, prio = fn, p
			}
		} else {
			if fn, p, ok := matchStatementField(norm, "income"); ok {
				fieldName, prio = fn, p
				matchedKinds["income"]++
			} else if fn, p, ok := matchStatementField(norm, "balance"); ok {
				fieldName, prio = fn, p
				matchedKinds["balance"]++
			}
		}
		if fieldName == FieldEquityParent && !hasRealValue(rc) {
			equityParentUntil = i + 12
			continue
		}
		if fieldName == "" && norm == "" && i <= equityParentUntil && hasRealValue(rc) {
			fieldName = FieldEquityParent
			prio = 0
			equityParentUntil = -1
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
	return out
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
		if c.phrase != nil && c.phrase.DayMonth {
			mo, day = c.phrase.Month, c.phrase.Day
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
	case fye != 0 && c.periodEnd.Month() == fye && c.periodEnd.Day() >= 28 && hasDocEnd && !c.periodEnd.Equal(docEnd) &&
		c.periodEnd.Month() != docEnd.Month():
		c.months = 12 // stand-alone audited prior-year column
	case cm == 3:
		c.months = 3
	default:
		c.months = 0
	}
}
