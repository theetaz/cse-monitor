// Package econcal builds the Sri Lanka economic calendar (roadmap 3.14, MA13)
// from the schedules the agencies publish:
//
//   - CBSL Advance Release Calendar (cbsl.gov.lk/en/advance-release-calendar-YYYY):
//     Monetary Policy Board announcements, CCPI press releases, external
//     sector, remittances and PMI releases, Monetary Policy Reports.
//   - CBSL monetary policy page (cbsl.gov.lk/en/monetary-policy-YYYY): the
//     meeting and announcement dates, including "To be announced" slots.
//   - DCS Advance Release Calendar (statistics.gov.lk/qlink/ADRCalender):
//     quarterly and annual GDP release dates and the published release rules
//     for NCPI and CCPI.
//   - PDMO tentative Treasury bill and bond issuance calendar (treasury.gov.lk,
//     a PDF republished every month or two).
//
// Every event carries a status: "official" (a date printed in a published
// schedule), "rule" (a date produced by a release rule the agency publishes,
// such as "21st day of the following month"), or "estimated" (a date derived
// from the pattern of past published dates because no schedule is out yet).
package econcal

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Event kinds.
const (
	KindMPC            = "mpc"
	KindMPR            = "mpr_report"
	KindCCPI           = "ccpi"
	KindNCPI           = "ncpi"
	KindGDP            = "gdp"
	KindTBill          = "tbill_auction"
	KindTBond          = "tbond_auction"
	KindExternalSector = "external_sector"
	KindRemittances    = "remittances"
	KindPMI            = "pmi"
)

// Statuses.
const (
	StatusOfficial  = "official"
	StatusRule      = "rule"
	StatusEstimated = "estimated"
)

// Source identifiers (one per fetched document family).
const (
	SourceCBSLARC  = "cbsl_arc"
	SourceCBSLMP   = "cbsl_mp"
	SourceDCS      = "dcs_arc"
	SourcePDMO     = "pdmo"
	SourceEstimate = "estimate"
)

// Event is one dated release or auction.
type Event struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Date       string `json:"date"` // YYYY-MM-DD (Asia/Colombo)
	RefPeriod  string `json:"refPeriod,omitempty"`
	Status     string `json:"status"`
	Basis      string `json:"basis"`
	Detail     string `json:"detail,omitempty"`
	Importance string `json:"importance"` // high | medium | low
	Agency     string `json:"agency"`     // CBSL | DCS | PDMO
	Source     string `json:"source"`
	SourceURL  string `json:"sourceUrl,omitempty"`
}

// KindLabels names each kind for filters and the .ics categories.
var KindLabels = map[string]string{
	KindMPC:            "Monetary policy decision",
	KindMPR:            "Monetary Policy Report",
	KindCCPI:           "CCPI inflation",
	KindNCPI:           "NCPI inflation",
	KindGDP:            "GDP release",
	KindTBill:          "Treasury bill auction",
	KindTBond:          "Treasury bond auction",
	KindExternalSector: "External sector performance",
	KindRemittances:    "Workers' remittances",
	KindPMI:            "Purchasing Managers' Index",
}

var importance = map[string]string{
	KindMPC: "high", KindCCPI: "high", KindNCPI: "high", KindGDP: "high", KindTBond: "high",
	KindTBill: "medium", KindExternalSector: "medium", KindRemittances: "low", KindPMI: "low", KindMPR: "low",
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// finish fills the ID and importance.
func finish(e Event) Event {
	if e.Importance == "" {
		e.Importance = importance[e.Kind]
		if e.Importance == "" {
			e.Importance = "low"
		}
	}
	e.ID = e.Kind + "-" + e.Date
	if e.RefPeriod != "" {
		e.ID += "-" + slug(e.RefPeriod)
	}
	return e
}

// Dedupe keeps one event per (kind, date), preferring official over rule
// over estimated, and sorts by date then importance.
func Dedupe(events []Event) []Event {
	rank := map[string]int{StatusOfficial: 0, StatusRule: 1, StatusEstimated: 2}
	best := map[string]Event{}
	for _, e := range events {
		k := e.Kind + "|" + e.Date
		if cur, ok := best[k]; !ok || rank[e.Status] < rank[cur.Status] ||
			(rank[e.Status] == rank[cur.Status] && len(e.Detail) > len(cur.Detail)) {
			best[k] = e
		}
	}
	out := make([]Event, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	SortEvents(out)
	return out
}

// SortEvents orders by date, then importance, then kind.
func SortEvents(ev []Event) {
	imp := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(ev, func(i, j int) bool {
		if ev[i].Date != ev[j].Date {
			return ev[i].Date < ev[j].Date
		}
		if imp[ev[i].Importance] != imp[ev[j].Importance] {
			return imp[ev[i].Importance] < imp[ev[j].Importance]
		}
		return ev[i].Kind < ev[j].Kind
	})
}

// ---------------------------------------------------------------- dates

var (
	ordinalRe = regexp.MustCompile(`(?i)\b(\d{1,2})(st|nd|rd|th)\b`)
	longDate  = regexp.MustCompile(`(?i)\b(\d{1,2})\s+(January|February|March|April|May|June|July|August|September|October|November|December)\s*,?\s+(\d{4})\b`)
	dmyDash   = regexp.MustCompile(`(?i)\b(\d{1,2})\s*-\s*(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)[a-z]*\s*-\s*(\d{4})\b`)
)

// ParseLongDate parses "Wednesday, 28th January 2026" or "13 February 2026".
func ParseLongDate(s string) (string, bool) {
	s = ordinalRe.ReplaceAllString(s, "$1")
	m := longDate.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	t, err := time.Parse("2 January 2006", m[1]+" "+titleCase(m[2])+" "+m[3])
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

// ParseDashDate parses "15-Dec-2026".
func ParseDashDate(s string) (string, bool) {
	m := dmyDash.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	mon := titleCase(m[2][:3])
	t, err := time.Parse("2-Jan-2006", m[1]+"-"+mon+"-"+m[3])
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func titleCase(s string) string {
	s = strings.ToLower(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func ymd(t time.Time) string { return t.Format("2006-01-02") }

// WorkingDay reports whether a date is a working day (weekday, not a holiday).
type WorkingDay func(time.Time) bool

// Weekdays is a WorkingDay that knows no holidays.
func Weekdays(t time.Time) bool {
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
}

func nextWorking(t time.Time, ok WorkingDay) time.Time {
	for i := 0; i < 10 && !ok(t); i++ {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func prevWorking(t time.Time, ok WorkingDay) time.Time {
	for i := 0; i < 10 && !ok(t); i++ {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func monthLabel(t time.Time) string { return t.Format("January 2006") }

func plural(n int, s string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, s)
	}
	return fmt.Sprintf("%d %ss", n, s)
}
