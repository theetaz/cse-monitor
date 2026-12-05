package cse

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DividendDetail is the getAnnouncementById payload for dividend
// announcements ("new" announcements, 2019 onwards). Field names follow CSE,
// including its spelling ("Propotion").
type DividendDetail struct {
	ID                     int64    `json:"id"`
	DType                  string   `json:"dType"`
	DateOfAnnouncement     string   `json:"dateOfAnnouncement"`
	Remarks                string   `json:"remarks"`
	OtherRemark            string   `json:"otherRemark"`
	Symbol                 string   `json:"symbol"`
	CompanyName            string   `json:"companyName"`
	VotingShare            *bool    `json:"votingShare"`
	NoneVotingShare        *bool    `json:"noneVotingShare"`
	DivPerShare            *float64 `json:"divPerShare"`
	VotingDivPerShare      *float64 `json:"votingDivPerShare"`
	NonVotingDivPerShare   *float64 `json:"nonVotingDivPerShare"`
	TypeFirstInt           bool     `json:"typeFirstInt"`
	TypeSecondInt          bool     `json:"typeSecondInt"`
	TypeThirdInt           bool     `json:"typeThirdInt"`
	TypeFourthInt          bool     `json:"typeFourthInt"`
	TypeFinalInt           bool     `json:"typeFinalInt"`
	FirstAndFinal          bool     `json:"firstAndFinal"`
	FinalDividend          bool     `json:"finalDividend"`
	TypeOther              bool     `json:"typeOther"`
	FinancialYear          string   `json:"financialYear"`
	AGM                    string   `json:"agm"`
	XD                     string   `json:"xd"`
	Payment                string   `json:"payment"`
	PaymentDate            string   `json:"paymentDate"`
	RecordDate             *int64   `json:"recordDate"`
	VotingPropotion        string   `json:"votingPropotion"`
	NonVotingPropotion     string   `json:"nonVotingPropotion"`
	VotingConsideration    *float64 `json:"votingConsideration"`
	NonVotingConsideration *float64 `json:"nonVotingConsideration"`
}

// LegacyAnnouncement is the announcementById payload used for "old"
// (pre-2019) announcements, whose details are free text in Body.
type LegacyAnnouncement struct {
	AnnouncementID int64  `json:"announcementId"`
	SecurityID     int64  `json:"securityId"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	ManualDate     int64  `json:"manualDate"`
	AddedDate      int64  `json:"addedDate"`
}

// AnnouncementRef is an entry of a company's announcement list
// (getAnnouncementByCompany), including whether it lives in the new or the
// legacy announcement store.
type AnnouncementRef struct {
	AnnouncementID int64  `json:"announcementId"`
	Category       string `json:"category"`
	Company        string `json:"company"`
	Date           string `json:"date"`
	DateISO        string `json:"dateIso"`
	Legacy         bool   `json:"legacy"`
}

// IsDividendCategory reports whether an announcement category concerns a
// dividend declaration (cash or scrip), including CSE's "(DATES)" follow-ups.
func IsDividendCategory(category string) bool {
	c := strings.ToUpper(category)
	if !strings.Contains(c, "DIVIDEND") {
		return false
	}
	// Policy statements and reinvestment plans are not declarations.
	for _, skip := range []string{"DIVIDEND POLICY", "REINVESTMENT"} {
		if strings.Contains(c, skip) {
			return false
		}
	}
	return true
}

var (
	whtPctRe  = regexp.MustCompile(`(?i)(?:WHT|withholding\s+tax)[^0-9%]{0,40}([0-9]+(?:\.[0-9]+)?)\s*%`)
	whtPctRe2 = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*%\s*(?:WHT|withholding\s+tax)`)
	whtAnyRe  = regexp.MustCompile(`(?i)\b(WHT|withholding\s+tax)\b`)
)

// ParseDividendDetail converts a getAnnouncementById dividend payload into a
// DividendRecord. It reads CSE's structured fields (per-share amounts by
// share class, period flags, XD and payment dates) rather than remark text;
// remarks are used only to refine the period type and to find WHT notes.
func ParseDividendDetail(d DividendDetail) (DividendRecord, error) {
	kind := dividendKind(d.DType)
	if kind == "" {
		kind = dividendKindFromText(d.Remarks)
	}
	if kind == "" {
		return DividendRecord{}, fmt.Errorf("announcement %d: dType %q is not a cash or scrip dividend", d.ID, d.DType)
	}
	rec := DividendRecord{
		AnnouncementID: d.ID,
		CompanyCode:    strings.ToUpper(strings.TrimSpace(d.Symbol)),
		CompanyName:    strings.TrimSpace(d.CompanyName),
		DType:          d.DType,
		Kind:           kind,
		FinancialYear:  strings.TrimSpace(d.FinancialYear),
		FYKey:          NormalizeFinancialYear(d.FinancialYear),
		AnnouncedOn:    parseCSEDateToISO(d.DateOfAnnouncement),
		XDDate:         parseDividendDate(d.XD),
		AGMDate:        parseDividendDate(d.AGM),
		Remarks:        strings.TrimSpace(d.Remarks),
		Method:         "cse_detail_structured",
	}
	rec.PaymentDate = parseDividendDate(d.Payment)
	if rec.PaymentDate == "" {
		rec.PaymentDate = parseDividendDate(d.PaymentDate)
	}
	if d.RecordDate != nil && *d.RecordDate > 0 {
		rec.RecordDate = msToColomboISO(*d.RecordDate)
	}

	voting := d.VotingShare == nil || *d.VotingShare
	nonVoting := d.NoneVotingShare != nil && *d.NoneVotingShare
	if v := positive(d.VotingDivPerShare); v != nil && voting {
		rec.VotingDPS = v
	}
	if v := positive(d.NonVotingDivPerShare); v != nil && nonVoting {
		rec.NonVotingDPS = v
	}
	if v := positive(d.DivPerShare); v != nil {
		if rec.VotingDPS == nil && voting {
			rec.VotingDPS = v
		}
		if rec.NonVotingDPS == nil && nonVoting {
			rec.NonVotingDPS = v
		}
	}

	rec.PeriodType = periodFromFlags(d)
	if rec.PeriodType == PeriodUnknown || rec.PeriodType == PeriodOther {
		if p := PeriodFromText(d.Remarks + " " + d.OtherRemark); p != PeriodUnknown {
			rec.PeriodType = p
		}
	}

	if kind == "scrip" {
		rec.ScripVotingRatio = parsePositive(d.VotingPropotion)
		rec.ScripNonVotingRatio = parsePositive(d.NonVotingPropotion)
		rec.ScripVotingPrice = positive(d.VotingConsideration)
		rec.ScripNonVotingPrice = positive(d.NonVotingConsideration)
	}
	rec.WHTPct, rec.WHTNote = parseWHT(d.Remarks + " " + d.OtherRemark)
	return rec, nil
}

func dividendKind(dType string) string {
	t := strings.ToLower(dType)
	switch {
	case strings.Contains(t, "scrip"):
		return "scrip"
	case strings.Contains(t, "cashdividend") || strings.Contains(t, "cash_dividend") || t == "dividend":
		return "cash"
	}
	return ""
}

func dividendKindFromText(s string) string {
	u := strings.ToUpper(s)
	switch {
	case strings.Contains(u, "SCRIP"):
		return "scrip"
	case strings.Contains(u, "DIVIDEND"):
		return "cash"
	}
	return ""
}

func periodFromFlags(d DividendDetail) string {
	switch {
	case d.FirstAndFinal:
		return PeriodFirstAndFinal
	case d.FinalDividend || d.TypeFinalInt:
		return PeriodFinal
	case d.TypeFirstInt:
		return PeriodFirstInterim
	case d.TypeSecondInt:
		return PeriodSecondInterim
	case d.TypeThirdInt:
		return PeriodThirdInterim
	case d.TypeFourthInt:
		return PeriodFourthInterim
	case d.TypeOther:
		return PeriodOther
	}
	return PeriodUnknown
}

var (
	firstAndFinalRe = regexp.MustCompile(`(?i)\bfirst\s+(?:&|and)\s+final\b`)
	finalRe         = regexp.MustCompile(`(?i)\bfinal\b`)
	specialRe       = regexp.MustCompile(`(?i)\bspecial\b`)
	interimNthRe    = regexp.MustCompile(`(?i)\b(1st|first|2nd|second|3rd|third|4th|fourth)\s+interim\b`)
	interimRe       = regexp.MustCompile(`(?i)\binterim\b`)
)

// PeriodFromText infers the dividend period type from free text such as
// "Second Interim" or "First and Final Dividend".
func PeriodFromText(s string) string {
	switch {
	case firstAndFinalRe.MatchString(s):
		return PeriodFirstAndFinal
	}
	if m := interimNthRe.FindStringSubmatch(s); m != nil {
		switch strings.ToLower(m[1]) {
		case "1st", "first":
			return PeriodFirstInterim
		case "2nd", "second":
			return PeriodSecondInterim
		case "3rd", "third":
			return PeriodThirdInterim
		case "4th", "fourth":
			return PeriodFourthInterim
		}
	}
	switch {
	case finalRe.MatchString(s):
		return PeriodFinal
	case interimRe.MatchString(s):
		return PeriodInterim
	case specialRe.MatchString(s):
		return PeriodSpecial
	}
	return PeriodUnknown
}

var (
	fyRangeRe = regexp.MustCompile(`((?:19|20)\d{2})\s*[/-]\s*((?:19|20)?\d{2})\b`)
	fyYearRe  = regexp.MustCompile(`(?:19|20)\d{2}`)
)

// NormalizeFinancialYear maps CSE's many spellings of a financial year
// ("2026-2027", "2025/26", "31/12/2025", "December 31, 2025") to a key:
// "2026/27" for split years and "2025" for calendar years.
func NormalizeFinancialYear(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if m := fyRangeRe.FindStringSubmatch(s); m != nil {
		start, _ := strconv.Atoi(m[1])
		end := m[2]
		if len(end) == 4 {
			e, _ := strconv.Atoi(end)
			if e == start+1 {
				return fmt.Sprintf("%d/%02d", start, e%100)
			}
		} else if len(end) == 2 {
			e, _ := strconv.Atoi(end)
			if e == (start+1)%100 {
				return fmt.Sprintf("%d/%02d", start, e)
			}
		}
	}
	years := fyYearRe.FindAllString(s, -1)
	if len(years) > 0 {
		y := years[len(years)-1]
		// A year ending in a month other than December ("year ending 31st
		// March 2027", "31/03/2026") is a split financial year.
		if m := yearEndMonth(s); m >= 1 && m <= 11 {
			end, _ := strconv.Atoi(y)
			return fmt.Sprintf("%d/%02d", end-1, end%100)
		}
		return y
	}
	return strings.ToUpper(s)
}

var (
	monthNameRe = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\b`)
	dmyRe       = regexp.MustCompile(`\b\d{1,2}[/.-](\d{1,2})[/.-](?:19|20)\d{2}\b`)
)

// yearEndMonth returns the month (1-12) named in a financial-year label, or 0.
func yearEndMonth(s string) int {
	if m := monthNameRe.FindStringSubmatch(s); m != nil {
		months := []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
		for i, name := range months {
			if strings.EqualFold(m[1], name) {
				return i + 1
			}
		}
	}
	if m := dmyRe.FindStringSubmatch(s); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v
	}
	return 0
}

// parseDividendDate accepts the date spellings seen on CSE dividend notices.
func parseDividendDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if iso := parseCSEDateToISO(s); iso != "" {
		return iso
	}
	norm := strings.NewReplacer(".", " ", "-", " ", ",", " ").Replace(s)
	norm = strings.Join(strings.Fields(norm), " ")
	for _, layout := range []string{"02 Jan 2006", "2 Jan 2006", "02 January 2006", "2 January 2006", "January 2 2006", "Jan 2 2006"} {
		if t, err := time.Parse(layout, norm); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

func positive(v *float64) *float64 {
	if v == nil || *v <= 0 || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	x := *v
	return &x
}

func parsePositive(s string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return positive(&v)
}

func parseWHT(text string) (*float64, string) {
	if !whtAnyRe.MatchString(text) {
		return nil, ""
	}
	note := strings.TrimSpace(text)
	if len(note) > 240 {
		note = note[:240]
	}
	for _, re := range []*regexp.Regexp{whtPctRe, whtPctRe2} {
		if m := re.FindStringSubmatch(text); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 && v <= 100 {
				return &v, note
			}
		}
	}
	return nil, note
}

var (
	legacyRateRe    = regexp.MustCompile(`(?i)Rate\s+of\s+Dividend\s*:?\s*-?\s*(?:Rs\.?|LKR)\s*([0-9]+(?:\.[0-9]+)?)\s*(?:per\s+(?:ordinary\s+)?share)?\s*/?\s*([^\r\n<]*)`)
	legacyFYRe      = regexp.MustCompile(`(?i)Financial\s+Year\s*:?\s*-?\s*([^\r\n<]+)`)
	legacyXDRe      = regexp.MustCompile(`(?i)\bXD\s*:?\s*-?\s*([0-9]{1,2}[.\s-][A-Za-z]{3,9}[.\s-][0-9]{4})`)
	legacyPaymentRe = regexp.MustCompile(`(?i)\bPayment\s*:?\s*-?\s*([0-9]{1,2}[.\s-][A-Za-z]{3,9}[.\s-][0-9]{4})`)
	legacyAGMRe     = regexp.MustCompile(`(?i)\bAGM\s*:?\s*-?\s*([0-9]{1,2}[.\s-][A-Za-z]{3,9}[.\s-][0-9]{4})`)
	legacyNonVotRe  = regexp.MustCompile(`(?i)non[\s-]*voting`)
)

// ParseLegacyDividend parses the semi-structured body of a pre-2019
// dividend announcement:
//
//	Rate of Dividend: - Rs. 2.00 per share / Second Interim
//	Financial Year: - 2018/2019
//	XD: - 12.Feb.2019
//	Payment: - 22.Feb.2019
//
// Bodies that quote separate voting and non-voting rates are rejected rather
// than guessed.
func ParseLegacyDividend(a LegacyAnnouncement, companyCode string) (DividendRecord, error) {
	body := strings.ReplaceAll(a.Body, "<br>", "\n")
	m := legacyRateRe.FindStringSubmatch(body)
	if m == nil {
		return DividendRecord{}, fmt.Errorf("legacy announcement %d: no 'Rate of Dividend' line", a.AnnouncementID)
	}
	if legacyNonVotRe.MatchString(body) {
		return DividendRecord{}, fmt.Errorf("legacy announcement %d: separate voting/non-voting rates not parsed", a.AnnouncementID)
	}
	dps := parsePositive(m[1])
	if dps == nil {
		return DividendRecord{}, fmt.Errorf("legacy announcement %d: unparseable rate %q", a.AnnouncementID, m[1])
	}
	kind := "cash"
	if strings.Contains(strings.ToUpper(a.Title+" "+body), "SCRIP") {
		kind = "scrip"
	}
	rec := DividendRecord{
		AnnouncementID: a.AnnouncementID,
		Legacy:         true,
		CompanyCode:    strings.ToUpper(companyCode),
		DType:          "legacy:" + strings.TrimSpace(a.Title),
		Kind:           kind,
		VotingDPS:      dps,
		PeriodType:     PeriodFromText(m[2] + " " + a.Title),
		Remarks:        strings.TrimSpace(strings.ReplaceAll(body, "\r", "")),
		Method:         "cse_legacy_body",
	}
	if fy := legacyFYRe.FindStringSubmatch(body); fy != nil {
		rec.FinancialYear = strings.TrimSpace(fy[1])
		rec.FYKey = NormalizeFinancialYear(fy[1])
	}
	if x := legacyXDRe.FindStringSubmatch(body); x != nil {
		rec.XDDate = parseDividendDate(x[1])
	}
	if p := legacyPaymentRe.FindStringSubmatch(body); p != nil {
		rec.PaymentDate = parseDividendDate(p[1])
	}
	if g := legacyAGMRe.FindStringSubmatch(body); g != nil {
		rec.AGMDate = parseDividendDate(g[1])
	}
	if a.ManualDate > 0 {
		rec.AnnouncedOn = msToColomboISO(a.ManualDate)
	} else if a.AddedDate > 0 {
		rec.AnnouncedOn = msToColomboISO(a.AddedDate)
	}
	rec.WHTPct, rec.WHTNote = parseWHT(body)
	return rec, nil
}

// eventKey identifies one dividend across the several announcements CSE
// publishes for it (initial notice, "(DATES)" notice, scrip allotment notice).
func eventKey(r DividendRecord) string {
	fy := r.FYKey
	if fy == "" {
		fy = "fy?"
	}
	key := r.Kind + "|" + fy + "|" + r.PeriodType
	if r.PeriodType == PeriodUnknown || r.PeriodType == PeriodOther || r.PeriodType == PeriodSpecial || r.FYKey == "" {
		// Without a period type the per-share amount (or the XD date) has to
		// disambiguate dividends within one financial year.
		switch {
		case r.VotingDPS != nil:
			key += "|" + strconv.FormatFloat(*r.VotingDPS, 'f', 4, 64)
		case r.NonVotingDPS != nil:
			key += "|nv" + strconv.FormatFloat(*r.NonVotingDPS, 'f', 4, 64)
		case r.XDDate != "":
			key += "|xd" + r.XDDate
		default:
			key += "|a" + strconv.FormatInt(r.AnnouncementID, 10)
		}
	}
	return key
}

// MergeDividendRecords folds per-announcement records into dividend events,
// newest first. Later announcements fill gaps (for example XD and payment
// dates from a "(DATES)" notice) and override earlier amounts.
// PublicationDate is the date a dividend notice was announced: the announcement list's date,
// unless the notice's own detail gives an earlier one. CSE's detail payload can carry the date
// the notice was last edited (COMB's 2021 final dividend, published 25 Feb 2022, reads
// 3 Dec 2026 there), which would place the announcement after its XD date.
func PublicationDate(detail, listed string) string {
	if listed != "" && (detail == "" || detail > listed) {
		return listed
	}
	return detail
}

func MergeDividendRecords(recs []DividendRecord) []DividendEvent {
	sorted := append([]DividendRecord(nil), recs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].AnnouncedOn != sorted[j].AnnouncedOn {
			return sorted[i].AnnouncedOn < sorted[j].AnnouncedOn
		}
		return sorted[i].AnnouncementID < sorted[j].AnnouncementID
	})
	byKey := make(map[string]*DividendEvent)
	var order []string
	for _, r := range sorted {
		if r.Kind == KindSplit {
			continue // share splits adjust dividends; they are not dividends
		}
		if r.FinancialYear != "" {
			// Re-derive so stored records pick up normaliser changes.
			r.FYKey = NormalizeFinancialYear(r.FinancialYear)
		}
		k := eventKey(r)
		ev, ok := byKey[k]
		if !ok {
			ev = &DividendEvent{
				CompanyCode:   r.CompanyCode,
				EventKey:      k,
				Kind:          r.Kind,
				PeriodType:    r.PeriodType,
				FinancialYear: r.FYKey,
				AnnouncedOn:   r.AnnouncedOn,
				Method:        r.Method,
			}
			byKey[k] = ev
			order = append(order, k)
		}
		ev.SourceIDs = append(ev.SourceIDs, r.AnnouncementID)
		if r.VotingDPS != nil {
			ev.VotingDPS = r.VotingDPS
		}
		if r.NonVotingDPS != nil {
			ev.NonVotingDPS = r.NonVotingDPS
		}
		setIf(&ev.XDDate, r.XDDate)
		setIf(&ev.PaymentDate, r.PaymentDate)
		setIf(&ev.RecordDate, r.RecordDate)
		setIf(&ev.AGMDate, r.AGMDate)
		setIf(&ev.Remarks, r.Remarks)
		if r.WHTPct != nil {
			ev.WHTPct = r.WHTPct
		}
		setIf(&ev.WHTNote, r.WHTNote)
		if r.ScripVotingRatio != nil {
			ev.ScripVotingRatio = r.ScripVotingRatio
		}
		if r.ScripNonVotingRatio != nil {
			ev.ScripNonVotingRatio = r.ScripNonVotingRatio
		}
		if r.ScripVotingPrice != nil {
			ev.ScripVotingPrice = r.ScripVotingPrice
		}
		if r.ScripNonVotingPrice != nil {
			ev.ScripNonVotingPrice = r.ScripNonVotingPrice
		}
	}
	out := make([]DividendEvent, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	out = absorbIncomplete(out)
	for i := range out {
		impliedScripWHT(&out[i])
	}
	sort.SliceStable(out, func(i, j int) bool {
		return eventDate(out[i]) > eventDate(out[j])
	})
	return out
}

// incomplete reports an event missing either every per-share amount or
// every date, typically one notice of a multi-notice scrip dividend whose
// financial year or period CSE spelled differently.
func incomplete(e DividendEvent) bool {
	return (e.VotingDPS == nil && e.NonVotingDPS == nil) || (e.XDDate == "" && e.PaymentDate == "")
}

// absorbIncomplete folds each incomplete event into the single compatible
// event of the same kind announced within 60 days. Events with more than
// one candidate are left alone rather than guessed.
func absorbIncomplete(events []DividendEvent) []DividendEvent {
	for changed := true; changed; {
		changed = false
		for i := range events {
			if !incomplete(events[i]) {
				continue
			}
			cand, n := -1, 0
			for j := range events {
				if i != j && compatibleEvents(events[i], events[j]) {
					cand, n = j, n+1
				}
			}
			if n != 1 {
				continue
			}
			events[cand] = mergeEvents(events[cand], events[i])
			events = append(events[:i], events[i+1:]...)
			changed = true
			break
		}
	}
	return events
}

func compatibleEvents(a, b DividendEvent) bool {
	if a.Kind != b.Kind || !withinDays(a.AnnouncedOn, b.AnnouncedOn, 60) {
		return false
	}
	if a.FinancialYear != "" && b.FinancialYear != "" && a.FinancialYear != b.FinancialYear {
		return false
	}
	vague := func(p string) bool { return p == PeriodUnknown || p == PeriodOther || p == "" }
	if !vague(a.PeriodType) && !vague(b.PeriodType) && a.PeriodType != b.PeriodType {
		return false
	}
	sameF := func(x, y *float64) bool { return x == nil || y == nil || math.Abs(*x-*y) < 1e-9 }
	sameS := func(x, y string) bool { return x == "" || y == "" || x == y }
	return sameF(a.VotingDPS, b.VotingDPS) && sameF(a.NonVotingDPS, b.NonVotingDPS) &&
		sameS(a.XDDate, b.XDDate) && sameS(a.PaymentDate, b.PaymentDate)
}

func withinDays(a, b string, days int) bool {
	ta, errA := time.Parse("2006-01-02", a)
	tb, errB := time.Parse("2006-01-02", b)
	if errA != nil || errB != nil {
		return false
	}
	d := ta.Sub(tb)
	if d < 0 {
		d = -d
	}
	return d <= time.Duration(days)*24*time.Hour
}

// mergeEvents fills gaps in dst from src and unions their source notices.
func mergeEvents(dst, src DividendEvent) DividendEvent {
	if dst.PeriodType == PeriodUnknown || dst.PeriodType == "" {
		dst.PeriodType = src.PeriodType
	}
	setIf2 := func(d *string, v string) {
		if *d == "" {
			*d = v
		}
	}
	setIf2(&dst.FinancialYear, src.FinancialYear)
	setIf2(&dst.XDDate, src.XDDate)
	setIf2(&dst.PaymentDate, src.PaymentDate)
	setIf2(&dst.RecordDate, src.RecordDate)
	setIf2(&dst.AGMDate, src.AGMDate)
	setIf2(&dst.WHTNote, src.WHTNote)
	setIf2(&dst.Remarks, src.Remarks)
	if src.AnnouncedOn != "" && (dst.AnnouncedOn == "" || src.AnnouncedOn < dst.AnnouncedOn) {
		dst.AnnouncedOn = src.AnnouncedOn
	}
	for _, p := range []struct{ d, s **float64 }{
		{&dst.VotingDPS, &src.VotingDPS}, {&dst.NonVotingDPS, &src.NonVotingDPS}, {&dst.WHTPct, &src.WHTPct},
		{&dst.ScripVotingRatio, &src.ScripVotingRatio}, {&dst.ScripNonVotingRatio, &src.ScripNonVotingRatio},
		{&dst.ScripVotingPrice, &src.ScripVotingPrice}, {&dst.ScripNonVotingPrice, &src.ScripNonVotingPrice},
	} {
		if *p.d == nil {
			*p.d = *p.s
		}
	}
	dst.SourceIDs = append(dst.SourceIDs, src.SourceIDs...)
	sort.Slice(dst.SourceIDs, func(i, j int) bool { return dst.SourceIDs[i] < dst.SourceIDs[j] })
	return dst
}

// impliedScripWHT records the withholding tax implied by scrip terms when no
// rate is stated: scrip shares are allotted for the net dividend, so
// consideration / ratio = DPS x (1 - WHT). The value is labelled as implied.
func impliedScripWHT(e *DividendEvent) {
	if e.Kind != "scrip" || e.WHTPct != nil || e.VotingDPS == nil || e.ScripVotingPrice == nil || e.ScripVotingRatio == nil {
		return
	}
	net := *e.ScripVotingPrice / *e.ScripVotingRatio
	wht := 1 - net / *e.VotingDPS
	if wht < -0.005 || wht > 0.3 {
		return
	}
	if wht < 0 {
		wht = 0
	}
	pct := math.Round(wht*10000) / 100
	e.WHTPct = &pct
	e.WHTNote = fmt.Sprintf("implied by scrip terms: consideration %.2f / ratio %.4f = net %.4f per share vs DPS %.4f", *e.ScripVotingPrice, *e.ScripVotingRatio, net, *e.VotingDPS)
}

func setIf(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}

// eventDate is the date an event counts on for trailing windows: the XD
// date, else the payment date, else the announcement date.
func eventDate(e DividendEvent) string {
	switch {
	case e.XDDate != "":
		return e.XDDate
	case e.PaymentDate != "":
		return e.PaymentDate
	default:
		return e.AnnouncedOn
	}
}

// ComputeDividendMetrics sums the dividends per share of one share line
// whose XD date (or payment date when CSE gives no XD date) falls in the 365
// days ending on asOf. Events dated after asOf (declared but not yet ex) are
// excluded. Events with no usable date are ignored.
func ComputeDividendMetrics(symbol string, events []DividendEvent, asOf time.Time) DividendMetrics {
	return ComputeDividendMetricsAdjusted(symbol, events, nil, 0, asOf)
}

// ComputeDividendMetricsAdjusted is ComputeDividendMetrics with dividends declared before a share
// sub-division (or consolidation) restated per current share: a pre-split DPS is divided by the
// split factor of the line's class. sharesInIssue (0 if unknown) tells whether a split without a
// published effective date has happened yet. A dividend whose XD date falls too close after a
// split notice to tell which basis it was declared on is counted as declared and the metrics
// are flagged partial. Special dividends in the window are named in the basis.
func ComputeDividendMetricsAdjusted(symbol string, events []DividendEvent, splits []ShareSplit, sharesInIssue int64, asOf time.Time) DividendMetrics {
	_, suffix := SplitSymbol(symbol)
	class := ParseShareClass(symbol).Code
	if suffix == "" {
		class = "N"
	}
	end := asOf.In(colomboLoc).Format("2006-01-02")
	start := asOf.In(colomboLoc).AddDate(0, 0, -365).Format("2006-01-02")
	m := DividendMetrics{Symbol: symbol, AsOf: end, Basis: DividendYieldBasis}
	var active []ShareSplit
	for _, sp := range splits {
		if f := sp.FactorFor(class); f > 0 && SplitInEffect(sp, class, sharesInIssue, asOf) {
			active = append(active, sp)
		}
	}
	var notes []string
	noted := map[string]bool{}
	note := func(n string) {
		if !noted[n] {
			noted[n] = true
			notes = append(notes, n)
		}
	}
	for _, e := range events {
		d := e.XDDate
		if d == "" {
			d = e.PaymentDate
		}
		if d == "" || d <= start || d > end {
			continue
		}
		dps := e.DPSFor(class)
		if dps == nil {
			// The event applies to the other share class only, or CSE gave
			// no amount. Flag partial data only when the class was in scope.
			if class == "N" && e.NonVotingDPS == nil || class == "X" && e.VotingDPS == nil {
				m.Partial = true
			}
			continue
		}
		amount := *dps
		for _, sp := range active {
			f := sp.FactorFor(class)
			switch splitTiming(d, sp) {
			case "before":
				amount /= f
				note(fmt.Sprintf("DPS with XD before the %s share sub-division (notice %s) divided by %s",
					sp.ratioText(class), sp.AnnouncedOn, trimFloat(math.Round(f*10000)/10000)))
			case "ambiguous":
				m.Partial = true
				note(fmt.Sprintf("dividend with XD %s is close to the share sub-division of %s; counted as declared", d, sp.AnnouncedOn))
			}
		}
		if e.PeriodType == PeriodSpecial {
			note(fmt.Sprintf("includes a special (one-off) dividend of %s with XD %s", trimFloat(round4(amount)), d))
		}
		m.EventsTTM++
		m.DPSTTM += amount
		if e.Kind == "scrip" {
			m.ScripDPSTTM += amount
		} else {
			m.CashDPSTTM += amount
		}
		if d > m.LastXDDate {
			m.LastXDDate = d
		}
	}
	m.DPSTTM = round4(m.DPSTTM)
	m.CashDPSTTM = round4(m.CashDPSTTM)
	m.ScripDPSTTM = round4(m.ScripDPSTTM)
	if len(notes) > 0 {
		m.Basis += "; " + strings.Join(notes, "; ")
	}
	return m
}

func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// ratioText renders the split as "1:3" (existing:new).
func (s ShareSplit) ratioText(class string) string {
	return "1:" + trimFloat(math.Round(s.FactorFor(class)*10000)/10000)
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// DividendYieldPct returns DPS / price as a percentage rounded to 2 dp, or
// nil when the price is unusable.
func DividendYieldPct(dps, price float64) *float64 {
	if price <= 0 || dps < 0 {
		return nil
	}
	v := math.Round(dps/price*10000) / 100
	return &v
}
