package econcal

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	tableRe = regexp.MustCompile(`(?is)<table\b.*?</table>`)
	rowRe   = regexp.MustCompile(`(?is)<tr\b.*?</tr>`)
	cellRe  = regexp.MustCompile(`(?is)<t[dh]\b.*?</t[dh]>`)
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	brRe    = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</div>|</h[1-6]>|</li>`)
	commRe  = regexp.MustCompile(`(?s)<!--.*?-->|<script\b.*?</script>|<style\b.*?</style>`)
)

// text strips tags and collapses whitespace.
func text(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// lines strips tags keeping block breaks as newlines.
func lines(s string) []string {
	s = commRe.ReplaceAllString(s, "\n")
	s = brRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "\n")
	var out []string
	for _, l := range strings.Split(html.UnescapeString(s), "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// htmlTable is one table with the heading text that precedes it.
type htmlTable struct {
	Heading string
	Rows    [][]string
}

func tables(page string) []htmlTable {
	var out []htmlTable
	prev := 0
	for _, loc := range tableRe.FindAllStringIndex(page, -1) {
		before := lines(page[prev:loc[0]])
		t := htmlTable{}
		// The heading is the last line before the table that is not a footnote.
		for i := len(before) - 1; i >= 0; i-- {
			if !strings.HasPrefix(before[i], "*") {
				t.Heading = before[i]
				break
			}
		}
		for _, r := range rowRe.FindAllString(page[loc[0]:loc[1]], -1) {
			var cells []string
			for _, c := range cellRe.FindAllString(r, -1) {
				cells = append(cells, text(c))
			}
			if len(cells) > 0 {
				t.Rows = append(t.Rows, cells)
			}
		}
		out = append(out, t)
		prev = loc[1]
	}
	return out
}

// ParseCBSLAdvanceCalendar extracts events from the CBSL Advance Release
// Calendar page.
func ParseCBSLAdvanceCalendar(page, sourceURL string) ([]Event, error) {
	var out []Event
	found := false
	for _, t := range tables(page) {
		h := strings.ToLower(t.Heading)
		var kind, agencyTitle string
		switch {
		case strings.Contains(h, "monetary policy board"):
			kind = KindMPC
		case strings.Contains(h, "monetary policy report"):
			kind = KindMPR
		case strings.Contains(h, "external sector"):
			kind, agencyTitle = KindExternalSector, "External sector performance"
		case strings.Contains(h, "remittances"):
			kind, agencyTitle = KindRemittances, "Workers' remittances"
		case strings.Contains(h, "purchasing managers") && strings.Contains(h, "manufacturing"):
			kind, agencyTitle = KindPMI, "PMI (manufacturing and services)"
		case strings.Contains(h, "ccpi"):
			kind, agencyTitle = KindCCPI, "CCPI inflation"
		default:
			continue
		}
		found = true
		for _, r := range t.Rows {
			if len(r) < 2 {
				continue
			}
			last := r[len(r)-1]
			date, ok := ParseLongDate(last)
			if !ok {
				continue
			}
			e := Event{Kind: kind, Date: date, Status: StatusOfficial, Agency: "CBSL", Source: SourceCBSLARC, SourceURL: sourceURL,
				Basis: "CBSL Advance Release Calendar"}
			switch kind {
			case KindMPC:
				if len(r) < 3 {
					continue
				}
				no := strings.TrimSpace(r[0])
				year := date[:4]
				e.RefPeriod = fmt.Sprintf("No. %s of %s", no, year)
				e.Title = fmt.Sprintf("CBSL monetary policy decision (Review No. %s of %s)", no, year)
				if md, ok := ParseLongDate(r[1]); ok {
					e.Detail = "Monetary Policy Board meets " + md + "; announcement on " + date
				}
			case KindMPR:
				e.Title, e.RefPeriod = r[0], ""
				e.Basis = "CBSL Advance Release Calendar (tentative release date)"
			default:
				e.RefPeriod = r[0]
				e.Title = agencyTitle + " (" + r[0] + ")"
				if kind == KindCCPI {
					e.Title = "CCPI inflation for " + r[0]
					e.Detail = "Colombo Consumer Price Index, released by DCS and CBSL"
				}
			}
			out = append(out, finish(e))
		}
	}
	if !found {
		return nil, fmt.Errorf("cbsl advance release calendar: no known tables found")
	}
	return out, nil
}

// MPCSlot is one row of the CBSL monetary policy table.
type MPCSlot struct {
	No           string `json:"no"` // "2027/01"
	MeetingDate  string `json:"meetingDate,omitempty"`
	AnnounceDate string `json:"announceDate,omitempty"`
	TBA          bool   `json:"tba,omitempty"`
}

var mpcNoRe = regexp.MustCompile(`^(\d{4})/(\d{1,2})$`)

// ParseCBSLMonetaryPolicy extracts the meeting table of a CBSL
// monetary-policy-YYYY page.
func ParseCBSLMonetaryPolicy(page, sourceURL string) ([]Event, []MPCSlot, error) {
	var events []Event
	var slots []MPCSlot
	for _, t := range tables(page) {
		for _, r := range t.Rows {
			if len(r) < 3 {
				continue
			}
			m := mpcNoRe.FindStringSubmatch(strings.TrimSpace(r[0]))
			if m == nil {
				continue
			}
			slot := MPCSlot{No: r[0]}
			md, mok := ParseLongDate(r[1])
			ad, aok := ParseLongDate(r[2])
			if mok {
				slot.MeetingDate = md
			}
			if !aok {
				slot.TBA = strings.Contains(strings.ToLower(r[2]), "announced")
				slots = append(slots, slot)
				continue
			}
			slot.AnnounceDate = ad
			slots = append(slots, slot)
			n, _ := strconv.Atoi(m[2])
			e := Event{Kind: KindMPC, Date: ad, Status: StatusOfficial, Agency: "CBSL", Source: SourceCBSLMP, SourceURL: sourceURL,
				RefPeriod: fmt.Sprintf("No. %d of %s", n, m[1]),
				Title:     fmt.Sprintf("CBSL monetary policy decision (Review No. %d of %s)", n, m[1]),
				Basis:     "CBSL monetary policy meeting schedule"}
			if mok {
				e.Detail = "Monetary Policy Board meets " + md + "; announcement on " + ad
			}
			events = append(events, finish(e))
		}
	}
	if len(slots) == 0 {
		return nil, nil, fmt.Errorf("cbsl monetary policy page: no meeting table found")
	}
	return events, slots, nil
}

// DCSRules are the release rules DCS prints for the monthly price indices.
type DCSRules struct {
	NCPIDay            int    `json:"ncpiDay,omitempty"` // day of the following month
	NCPIText           string `json:"ncpiText,omitempty"`
	CCPILastWorkingDay bool   `json:"ccpiLastWorkingDay,omitempty"`
	CCPIText           string `json:"ccpiText,omitempty"`
}

var (
	dayOfFollowing = regexp.MustCompile(`(?i)(\d{1,2})\s*(st|nd|rd|th)?\s*day of the following month`)
	quarterRe      = regexp.MustCompile(`(?i)(\d)\s*(st|nd|rd|th)?\s*quarter\s*(\d{4})`)
	releasedOnRe   = regexp.MustCompile(`(?i)released on\s*(\d{1,2}\s*-\s*[a-z]{3,9}\s*-\s*\d{4})`)
	revisedRe      = regexp.MustCompile(`(?i)revised date of release\s*(\d{1,2}\s*-\s*[a-z]{3,9}\s*-\s*\d{4})`)
)

// ParseDCSCalendar extracts GDP release dates and the NCPI and CCPI release
// rules from the DCS Advance Release Calendar.
func ParseDCSCalendar(page, sourceURL string) ([]Event, DCSRules, error) {
	var out []Event
	var rules DCSRules
	for _, t := range tables(page) {
		for _, r := range t.Rows {
			if len(r) < 5 {
				continue
			}
			joined := strings.ToLower(strings.Join(r, " | "))
			switch {
			case strings.Contains(joined, "national consumer price index"):
				for _, c := range r {
					if m := dayOfFollowing.FindStringSubmatch(c); m != nil {
						rules.NCPIDay, _ = strconv.Atoi(m[1])
						rules.NCPIText = c
						break
					}
				}
				continue
			case strings.Contains(joined, "colombo consumer price index"):
				for _, c := range r {
					if strings.Contains(strings.ToLower(c), "last working day of the current month") {
						rules.CCPILastWorkingDay, rules.CCPIText = true, c
						break
					}
				}
				continue
			}
			// GDP rows: production approach only (the headline release).
			var desc string
			idx := -1
			for i, c := range r {
				lc := strings.ToLower(c)
				if strings.Contains(lc, "gdp estimates by production approach") {
					desc, idx = c, i
					break
				}
			}
			if idx < 0 || idx+2 >= len(r) {
				continue
			}
			period, dateCell := r[idx+1], r[idx+2]
			date, ok := "", false
			if m := releasedOnRe.FindStringSubmatch(dateCell); m != nil {
				date, ok = ParseDashDate(m[1])
			} else if m := revisedRe.FindStringSubmatch(dateCell); m != nil {
				date, ok = ParseDashDate(m[1])
			}
			if !ok {
				date, ok = ParseDashDate(dateCell)
			}
			if !ok {
				continue
			}
			ref := period
			annual := strings.HasPrefix(strings.ToLower(desc), "annual")
			if m := quarterRe.FindStringSubmatch(period); m != nil {
				ref = "Q" + m[1] + " " + m[3]
			} else if annual {
				ref = strings.TrimSpace(period) + " (annual)"
			}
			title := "GDP estimates for " + ref
			if annual {
				title = "Annual GDP estimates for " + strings.TrimSpace(period)
			}
			basis := "DCS Advance Release Calendar"
			if strings.Contains(strings.ToLower(dateCell), "released on") {
				basis += " (actual release date)"
			}
			out = append(out, finish(Event{Kind: KindGDP, Date: date, RefPeriod: ref, Title: title, Status: StatusOfficial,
				Agency: "DCS", Source: SourceDCS, SourceURL: sourceURL, Basis: basis,
				Detail: "Production approach, base year 2015 (press and web release)"}))
		}
	}
	if len(out) == 0 && rules.NCPIDay == 0 && !rules.CCPILastWorkingDay {
		return nil, rules, fmt.Errorf("dcs advance release calendar: no GDP rows or price index rules found")
	}
	return out, rules, nil
}

// PDMOLink is the newest issuance calendar linked from the PDMO page.
type PDMOLink struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

var pdmoCardRe = regexp.MustCompile(`(?is)title_text">\s*([^<]*?(?:calendar|calender)[^<]*?)\s*</p>.*?href="([^"]*api/file/[^"]+)"`)

// ParsePDMOPage returns the issuance calendar PDFs linked from the PDMO
// primary auction calendar page, newest first as listed.
func ParsePDMOPage(page, base string) []PDMOLink {
	var out []PDMOLink
	for _, m := range pdmoCardRe.FindAllStringSubmatch(page, -1) {
		u := html.UnescapeString(m[2])
		if strings.HasPrefix(u, "/") {
			u = strings.TrimSuffix(base, "/") + u
		}
		out = append(out, PDMOLink{Title: text(m[1]), URL: u})
	}
	return out
}

var (
	pdmoRowRe       = regexp.MustCompile(`^\s*(\d{1,2}-[A-Za-z]{3}-\d{4})\s+(\d{1,2}-[A-Za-z]{3}-\d{4})\s+(.*?)\s*$`)
	pdmoAmountRe    = regexp.MustCompile(`\s{2,}((?:\d+(?:\.\d+)?\**)|(?:To be decided))\s*$`)
	pdmoPublishedRe = regexp.MustCompile(`(?i)calendar\s+no\.?\s*(\d+)\s+of\s+(\d{4}),?\s+published on\s+(\d{1,2}\s+[A-Za-z]+\s+\d{4})`)
)

// ParsePDMOCalendar extracts auctions from the text of a PDMO tentative
// issuance calendar (pdftotext -layout output).
func ParsePDMOCalendar(txt, sourceURL string) ([]Event, error) {
	var out []Event
	kind := ""
	basis := "PDMO tentative Treasury bond and Treasury bill issuance calendar"
	if m := pdmoPublishedRe.FindStringSubmatch(strings.Join(strings.Fields(txt), " ")); m != nil {
		if d, ok := ParseLongDate(m[3]); ok {
			basis = fmt.Sprintf("PDMO tentative issuance calendar No. %s of %s, published %s (subject to amendment)", m[1], m[2], d)
		}
	}
	for _, l := range strings.Split(txt, "\n") {
		ll := strings.ToLower(l)
		switch {
		case strings.Contains(ll, "instrument:") && strings.Contains(ll, "bond"):
			kind = KindTBond
			continue
		case strings.Contains(ll, "instrument:") && strings.Contains(ll, "bill"):
			kind = KindTBill
			continue
		}
		if kind == "" {
			continue
		}
		m := pdmoRowRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		auction, ok1 := ParseDashDate(m[1])
		settle, ok2 := ParseDashDate(m[2])
		if !ok1 || !ok2 {
			continue
		}
		rest := m[3]
		amount := ""
		if a := pdmoAmountRe.FindStringSubmatchIndex(rest); a != nil {
			amount = strings.TrimRight(rest[a[2]:a[3]], "*")
			rest = rest[:a[0]]
		}
		tenors := strings.Join(strings.Fields(rest), " ")
		detail := "Tenors: " + tenors + "; settlement " + settle
		switch {
		case amount == "":
		case strings.EqualFold(amount, "To be decided"):
			detail += "; amount to be decided"
		default:
			detail += "; offered Rs. " + amount + " bn"
		}
		title := "Treasury bill auction"
		if kind == KindTBond {
			title = "Treasury bond auction"
		}
		out = append(out, finish(Event{Kind: kind, Date: auction, Title: title, Status: StatusOfficial, Agency: "PDMO",
			Source: SourcePDMO, SourceURL: sourceURL, Basis: basis, Detail: detail}))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pdmo calendar: no auction rows found")
	}
	return out, nil
}
