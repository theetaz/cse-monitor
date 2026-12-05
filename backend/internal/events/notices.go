package events

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Category rules, checked in order. Dividend notices are excluded: dividends come from the parsed
// dividend history, which already holds their XD, record and payment dates.
var (
	skipCategoryRe = regexp.MustCompile(`(?i)dividend|employee\s+share|\besos\b|\besop\b|warrant`)
	categoryRules  = []struct {
		typ string
		re  *regexp.Regexp
	}{
		{TypeRights, regexp.MustCompile(`(?i)\brights?\b`)},
		{TypeSplit, regexp.MustCompile(`(?i)sub[\s-]?division|share\s+split|consolidation\s+of\s+(?:ordinary\s+)?shares`)},
		{TypeBonus, regexp.MustCompile(`(?i)bonus|capitali[sz]ation\s+of\s+reserves|scrip\s+issue`)},
		{TypeEGM, regexp.MustCompile(`(?i)extra[\s-]?ordinary\s+general\s+meeting|\begm\b`)},
		{TypeAGM, regexp.MustCompile(`(?i)annual\s+general\s+meeting|\bagm\b`)},
		{TypeIPO, regexp.MustCompile(`(?i)initial\s+public\s+offer|\bipo\b|introduction|prospectus|new\s+listing|listing\s+of\s+(?:a\s+)?new|offer\s+for\s+subscription`)},
		{TypeDebenture, regexp.MustCompile(`(?i)debenture`)},
	}
)

// ClassifyCategory maps a CSE announcement category to a calendar event type. ok is false for
// categories that do not announce calendar events (and for dividends, handled elsewhere).
func ClassifyCategory(category string) (string, bool) {
	c := strings.TrimSpace(category)
	if c == "" || skipCategoryRe.MatchString(c) {
		return "", false
	}
	for _, r := range categoryRules {
		if r.re.MatchString(c) {
			return r.typ, true
		}
	}
	return "", false
}

// TypeLabel is the display name of an event type.
func TypeLabel(t string) string {
	switch t {
	case TypeDividend:
		return "Dividend"
	case TypeRights:
		return "Rights issue"
	case TypeSplit:
		return "Sub-division"
	case TypeBonus:
		return "Bonus issue"
	case TypeAGM:
		return "AGM"
	case TypeEGM:
		return "EGM"
	case TypeIPO:
		return "IPO / listing"
	case TypeDebenture:
		return "Debenture issue"
	case TypeResults:
		return "Results due"
	}
	return t
}

// NoticeDate is one date named in an announcement.
type NoticeDate struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Date  string `json:"date"` // YYYY-MM-DD
}

// dateKeys maps known CSE payload keys (lower case) to a date kind and label.
var dateKeys = map[string][2]string{
	"dateofegm":                 {"egm", "EGM"},
	"egmdate":                   {"egm", "EGM"},
	"dateofagm":                 {"agm", "AGM"},
	"agmdate":                   {"agm", "AGM"},
	"agm":                       {"agm", "AGM"},
	"dateofagminitial":          {"agm", "AGM"},
	"xr":                        {"xr", "XR (ex-rights) date"},
	"xrdate":                    {"xr", "XR (ex-rights) date"},
	"xd":                        {"xd", "XD date"},
	"xc":                        {"xc", "XC (ex-capitalisation) date"},
	"recorddate":                {"record", "Record date"},
	"allotment":                 {"allotment", "Allotment date"},
	"dateofallotment":           {"allotment", "Allotment date"},
	"tradingcommencement":       {"trading", "Trading commences"},
	"commencementoftrading":     {"trading", "Trading commences"},
	"datetradingcommences":      {"trading", "Trading commences"},
	"listingdate":               {"listing", "Listing date"},
	"dateoflisting":             {"listing", "Listing date"},
	"paymentdate":               {"payment", "Payment date"},
	"payment":                   {"payment", "Payment date"},
	"dateofdispatch":            {"dispatch", "Provisional allotment letters dispatched"},
	"lastdateofsplitting":       {"splitting", "Last day of splitting"},
	"lastdateofrenunciation":    {"renunciation", "Last day of renunciation"},
	"renunciation":              {"renunciation", "Last day of renunciation"},
	"lastdateofacceptance":      {"acceptance", "Last day of acceptance and payment"},
	"acceptanceandpayment":      {"acceptance", "Last day of acceptance and payment"},
	"issueopeningdate":          {"opening", "Subscription opens"},
	"openingdate":               {"opening", "Subscription opens"},
	"subscriptionopeningdate":   {"opening", "Subscription opens"},
	"issueclosingdate":          {"closing", "Subscription closes"},
	"closingdate":               {"closing", "Subscription closes"},
	"subscriptionclosingdate":   {"closing", "Subscription closes"},
	"dateofissue":               {"issue", "Issue date"},
	"issuedate":                 {"issue", "Issue date"},
	"maturitydate":              {"maturity", "Maturity date"},
	"tradingsuspended":          {"suspended", "Trading suspended"},
	"datetradingsuspended":      {"suspended", "Trading suspended"},
	"lastdateoftradingwithxr":   {"xr", "XR (ex-rights) date"},
	"lastdateoftradingcumright": {"cum", "Last day of trading with rights"},
}

// ignoredDateKeys are dates that do not describe an event (announcement bookkeeping).
var ignoredDateKeys = map[string]bool{
	"dateofannouncement": true, "createddate": true, "date": true, "approveddate": true,
	"uploadeddate": true, "authorizeddate": true, "modifieddate": true, "updateddate": true,
}

// detailKeys are non-date fields copied into an event's facts.
var detailKeys = map[string]string{
	"time":                        "Time",
	"venue":                       "Venue",
	"restobepassed":               "Resolutions",
	"resolutionapproved":          "Resolution approved",
	"votingshrsproptobeissued":    "Proportion (voting)",
	"nonvotingshrsproptobeissued": "Proportion (non-voting)",
	"votingshareconsideration":    "Price per voting share (LKR)",
	"nonvotingshareconsideration": "Price per non-voting share (LKR)",
	"numofvotingshrsissued":       "Voting shares to be issued",
	"perposeoftheissue":           "Purpose",
	"purposeoftheissue":           "Purpose",
	"votingproportion":            "Proportion (voting)",
	"nonvotingproportion":         "Proportion (non-voting)",
	"remarks":                     "Remarks",
	"issueprice":                  "Issue price (LKR)",
	"numberofshares":              "Number of shares",
}

// ParseDate parses the date formats CSE uses ("21 Dec 2026", "2026-12-21", "21/12/2026",
// "21-Dec-2026", "21st December 2026", epoch milliseconds) into YYYY-MM-DD in Colombo time.
func ParseDate(v any) (string, bool) {
	switch x := v.(type) {
	case float64:
		return epochDate(int64(x))
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return epochDate(n)
		}
		return "", false
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return "", false
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return epochDate(n)
		}
		s = ordinalRe.ReplaceAllString(s, "$1")
		s = strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ")
		for _, l := range []string{"02 Jan 2006", "2 Jan 2006", "2006-01-02", "02/01/2006", "2/1/2006", "02-Jan-2006",
			"2-Jan-2006", "2 January 2006", "02 January 2006", "January 2 2006", "Jan 2 2006", "2006-01-02T15:04:05Z07:00",
			"2006-01-02T15:04:05", "2006-01-02 15:04:05", "02.01.2006"} {
			if t, err := time.ParseInLocation(l, s, Colombo); err == nil {
				if t.Year() < 1990 || t.Year() > 2100 {
					return "", false
				}
				return t.Format("2006-01-02"), true
			}
		}
	}
	return "", false
}

var ordinalRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)\b`)

func epochDate(ms int64) (string, bool) {
	if ms < 631152000000 { // before 1990: not an epoch-millisecond date
		return "", false
	}
	return time.UnixMilli(ms).In(Colombo).Format("2006-01-02"), true
}

func normKey(k string) string {
	var b strings.Builder
	for _, r := range k {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// humanKey turns "lastDateOfAcceptance" into "Last date of acceptance".
func humanKey(k string) string {
	var words []string
	cur := []rune{}
	for i, r := range k {
		if i > 0 && unicode.IsUpper(r) && len(cur) > 0 {
			words = append(words, string(cur))
			cur = cur[:0]
		}
		if r == '_' || r == ' ' {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = cur[:0]
			}
			continue
		}
		cur = append(cur, unicode.ToLower(r))
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	s := strings.Join(words, " ")
	if s == "" {
		return k
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// genericDateKey reports whether an unknown key looks like it names an event date.
func genericDateKey(nk string) bool {
	return strings.HasPrefix(nk, "dateof") || strings.HasPrefix(nk, "lastdate") || strings.HasSuffix(nk, "date") ||
		strings.HasPrefix(nk, "lastday")
}

// ExtractNotice reads the dates and details out of an announcement payload (the
// getAnnouncementById object, or a wire row). Known keys get fixed kinds and labels; any other
// key that names a date (dateOf…, lastDate…, …Date) with a parseable value is kept with a label
// derived from the key, so new CSE notice layouts still surface their dates.
func ExtractNotice(payload map[string]any) ([]NoticeDate, map[string]string) {
	var dates []NoticeDate
	facts := map[string]string{}
	seenKind := map[string]bool{}
	keys := make([]string, 0, len(payload))
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := payload[k]
		nk := normKey(k)
		if ignoredDateKeys[nk] {
			continue
		}
		if spec, ok := dateKeys[nk]; ok {
			if d, ok := ParseDate(v); ok && !seenKind[spec[0]] {
				seenKind[spec[0]] = true
				dates = append(dates, NoticeDate{Kind: spec[0], Label: spec[1], Date: d})
			}
			continue
		}
		if label, ok := detailKeys[nk]; ok {
			if s := factString(v); s != "" {
				facts[label] = s
			}
			continue
		}
		if genericDateKey(nk) {
			if d, ok := ParseDate(v); ok && !seenKind[nk] {
				seenKind[nk] = true
				dates = append(dates, NoticeDate{Kind: nk, Label: humanKey(k), Date: d})
			}
		}
	}
	sort.SliceStable(dates, func(i, j int) bool { return dates[i].Date < dates[j].Date })
	return dates, facts
}

func factString(v any) string {
	switch x := v.(type) {
	case string:
		s := strings.Join(strings.Fields(x), " ")
		switch s {
		case "Y", "y":
			return "Yes"
		case "N", "n":
			return "No"
		}
		if len(s) > 400 {
			s = s[:397] + "..."
		}
		return s
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return fmtLKR(x)
	case bool, nil:
		return ""
	}
	return ""
}

// NoticeEvents builds calendar events from one announcement's extracted dates.
func NoticeEvents(c Company, announcementID int64, category, eventType, announcedOn string, dates []NoticeDate, facts map[string]string) []Event {
	out := make([]Event, 0, len(dates))
	t := facts["Time"]
	for _, d := range dates {
		e := Event{
			ID:             fmt.Sprintf("ann:%d:%s", announcementID, d.Kind),
			Type:           eventType,
			DateKind:       d.Kind,
			DateLabel:      d.Label,
			Date:           d.Date,
			Symbol:         c.Symbol,
			CompanyCode:    c.Code,
			Company:        c.Name,
			Title:          noticeTitle(eventType, d),
			Detail:         strings.TrimSpace(category),
			Facts:          facts,
			Source:         "CSE announcement " + strconv.FormatInt(announcementID, 10),
			AnnouncementID: announcementID,
			AnnouncedOn:    announcedOn,
		}
		if (d.Kind == "egm" || d.Kind == "agm") && t != "" {
			e.Time = t
		}
		out = append(out, e)
	}
	return out
}

func noticeTitle(eventType string, d NoticeDate) string {
	label := TypeLabel(eventType)
	switch {
	case d.Kind == eventType: // "egm" on an EGM notice
		return label
	case d.Kind == "egm" || d.Kind == "agm":
		return fmt.Sprintf("%s (%s)", strings.ToUpper(d.Kind), strings.ToLower(label))
	}
	return fmt.Sprintf("%s: %s", label, lowerFirst(d.Label))
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	// Keep acronyms such as "XR" and "AGM" intact.
	if len(s) > 1 && unicode.IsUpper(rune(s[1])) {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
