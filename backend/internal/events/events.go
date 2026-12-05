// Package events builds the forward corporate events calendar: dividend XD and payment dates,
// rights issues, sub-divisions, bonus issues, AGM/EGM, IPOs and listings, debenture issues and
// estimated quarterly results dates. Confirmed dates come from CSE announcements; results dates
// are estimates from each company's filing history and are always labelled as such.
package events

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Event types (the calendar filter keys).
const (
	TypeDividend  = "dividend"  // cash or scrip dividend: XD, record and payment dates
	TypeRights    = "rights"    // rights issue
	TypeSplit     = "split"     // sub-division or consolidation of shares
	TypeBonus     = "bonus"     // bonus issue / capitalisation of reserves
	TypeAGM       = "agm"       // annual general meeting
	TypeEGM       = "egm"       // extraordinary general meeting
	TypeIPO       = "ipo"       // initial public offering, introduction or new listing
	TypeDebenture = "debenture" // listed debenture issue
	TypeResults   = "results"   // quarterly or annual results due (estimated)
)

// Types lists every event type with its display label, in filter order.
var Types = []struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}{
	{TypeDividend, "Dividends"},
	{TypeRights, "Rights issues"},
	{TypeSplit, "Splits / sub-divisions"},
	{TypeBonus, "Bonus issues"},
	{TypeAGM, "AGMs"},
	{TypeEGM, "EGMs"},
	{TypeIPO, "IPOs and listings"},
	{TypeDebenture, "Debenture issues"},
	{TypeResults, "Results due (estimated)"},
}

// ValidType reports whether t is a known event type.
func ValidType(t string) bool {
	for _, x := range Types {
		if x.Key == t {
			return true
		}
	}
	return false
}

// Event is one dated calendar entry.
type Event struct {
	ID             string            `json:"id"`
	Type           string            `json:"type"`
	DateKind       string            `json:"dateKind"`  // xd | payment | record | egm | agm | xr | trading | results ...
	DateLabel      string            `json:"dateLabel"` // e.g. "XD date"
	Date           string            `json:"date"`      // YYYY-MM-DD (Asia/Colombo)
	Time           string            `json:"time,omitempty"`
	Symbol         string            `json:"symbol,omitempty"`
	CompanyCode    string            `json:"companyCode,omitempty"`
	Company        string            `json:"company"`
	Title          string            `json:"title"`
	Detail         string            `json:"detail,omitempty"`
	Facts          map[string]string `json:"facts,omitempty"`
	Estimated      bool              `json:"estimated"`
	Basis          string            `json:"basis,omitempty"`
	Source         string            `json:"source"`
	AnnouncementID int64             `json:"announcementId,omitempty"`
	AnnouncedOn    string            `json:"announcedOn,omitempty"`
}

// Colombo is the CSE time zone (UTC+05:30, no daylight saving).
var Colombo = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+1800)
}()

// Today returns the Colombo calendar date of t.
func Today(t time.Time) string { return t.In(Colombo).Format("2006-01-02") }

// Query filters a calendar.
type Query struct {
	From    string          // YYYY-MM-DD inclusive
	To      string          // YYYY-MM-DD inclusive
	Types   map[string]bool // empty = all
	Symbols map[string]bool // company codes; nil = all
}

// Filter applies q and returns events sorted by date, then company and type. Duplicates (same
// company, type, date kind and date from two sources) are merged, keeping the copy with the
// most detail (first seen on a tie).
func Filter(evs []Event, q Query) []Event {
	seen := map[string]int{}
	out := make([]Event, 0, len(evs))
	for _, e := range evs {
		if e.Date == "" || (q.From != "" && e.Date < q.From) || (q.To != "" && e.Date > q.To) {
			continue
		}
		if len(q.Types) > 0 && !q.Types[e.Type] {
			continue
		}
		if q.Symbols != nil {
			code := e.CompanyCode
			if code == "" {
				code = companyCode(e.Symbol)
			}
			if !q.Symbols[code] {
				continue
			}
		}
		key := strings.Join([]string{firstNonEmpty(e.CompanyCode, e.Company), e.Type, e.DateKind, e.Date}, "|")
		if i, ok := seen[key]; ok {
			// Keep the richer copy: an AGM notice with time and venue beats its "approved" follow-up.
			if richness(e) > richness(out[i]) {
				out[i] = e
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].Company != out[j].Company {
			return out[i].Company < out[j].Company
		}
		return out[i].Type < out[j].Type
	})
	return out
}

func richness(e Event) int {
	n := len(e.Facts)
	if e.Time != "" {
		n += 10
	}
	return n
}

func companyCode(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return s[:i]
	}
	return s
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func fmtLKR(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}
