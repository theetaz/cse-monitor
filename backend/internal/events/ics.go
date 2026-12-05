package events

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// ICSOptions tunes RenderICS.
type ICSOptions struct {
	Name    string    // calendar display name (X-WR-CALNAME)
	Now     time.Time // DTSTAMP
	BaseURL string    // optional link target, e.g. https://host/?symbol=
	// RefreshHours is the suggested polling interval for subscribed feeds (0 = omit).
	RefreshHours int
}

var timeRe = regexp.MustCompile(`(?i)^\s*(\d{1,2})(?:[.:](\d{2}))?\s*(a\.?m\.?|p\.?m\.?)?\s*$`)

// parseClock turns "11:00 am", "2.30 pm" or "15:00" into hours and minutes.
func parseClock(s string) (int, int, bool) {
	m := timeRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	h, mm := atoi(m[1]), 0
	if m[2] != "" {
		mm = atoi(m[2])
	}
	ampm := strings.ToLower(strings.ReplaceAll(m[3], ".", ""))
	switch ampm {
	case "pm":
		if h < 12 {
			h += 12
		}
	case "am":
		if h == 12 {
			h = 0
		}
	}
	if h > 23 || mm > 59 {
		return 0, 0, false
	}
	return h, mm, true
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// escapeText escapes a TEXT value (RFC 5545 section 3.3.11).
func escapeText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}

// foldLine writes one content line folded at 75 octets without splitting UTF-8 sequences.
func foldLine(buf *bytes.Buffer, line string) {
	const limit = 75
	first := true
	for len(line) > 0 {
		max := limit
		if !first {
			max = limit - 1 // the leading space counts
		}
		if len(line) <= max {
			if !first {
				buf.WriteByte(' ')
			}
			buf.WriteString(line)
			break
		}
		cut := max
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		if !first {
			buf.WriteByte(' ')
		}
		buf.WriteString(line[:cut])
		buf.WriteString("\r\n")
		line = line[cut:]
		first = false
	}
	buf.WriteString("\r\n")
}

// Description renders an event's text body: detail, facts, estimate basis and source.
func Description(e Event) string {
	var parts []string
	if e.Detail != "" {
		parts = append(parts, e.Detail)
	}
	if e.Estimated {
		parts = append(parts, "ESTIMATE: "+e.Basis)
	}
	keys := make([]string, 0, len(e.Facts))
	for k := range e.Facts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+": "+e.Facts[k])
	}
	src := "Source: " + e.Source
	if e.AnnouncedOn != "" {
		src += " (announced " + e.AnnouncedOn + ")"
	}
	parts = append(parts, src, "Informational only, not investment advice. Confirm dates with the CSE announcement.")
	return strings.Join(parts, "\n")
}

// Summary is the one-line calendar title of an event.
func Summary(e Event) string {
	who := e.Symbol
	if who == "" {
		who = e.Company
	}
	s := who + ": " + e.Title
	if e.Estimated && !strings.Contains(strings.ToLower(e.Title), "estimate") {
		s += " (estimate)"
	}
	return s
}

// RenderICS renders events as an iCalendar (RFC 5545) document. Events with a meeting time are
// timed in Asia/Colombo; all others are all-day events.
func RenderICS(evs []Event, opt ICSOptions) []byte {
	now := opt.Now
	if now.IsZero() {
		now = time.Now()
	}
	stamp := now.UTC().Format("20060102T150405Z")
	var buf bytes.Buffer
	line := func(s string) { foldLine(&buf, s) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//CSE Monitor//Corporate events calendar//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	if opt.Name != "" {
		line("X-WR-CALNAME:" + escapeText(opt.Name))
	}
	line("X-WR-TIMEZONE:Asia/Colombo")
	if opt.RefreshHours > 0 {
		line("REFRESH-INTERVAL;VALUE=DURATION:PT" + itoa(opt.RefreshHours) + "H")
		line("X-PUBLISHED-TTL:PT" + itoa(opt.RefreshHours) + "H")
	}
	line("BEGIN:VTIMEZONE")
	line("TZID:Asia/Colombo")
	line("BEGIN:STANDARD")
	line("DTSTART:19700101T000000")
	line("TZOFFSETFROM:+0530")
	line("TZOFFSETTO:+0530")
	line("TZNAME:+0530")
	line("END:STANDARD")
	line("END:VTIMEZONE")
	for _, e := range evs {
		day, ok := parseDay(e.Date)
		if !ok {
			continue
		}
		line("BEGIN:VEVENT")
		line("UID:" + escapeText(e.ID) + "@cse-monitor")
		line("DTSTAMP:" + stamp)
		if h, m, ok := parseClock(e.Time); ok && e.Time != "" {
			start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, Colombo)
			line("DTSTART;TZID=Asia/Colombo:" + start.Format("20060102T150405"))
			line("DTEND;TZID=Asia/Colombo:" + start.Add(2*time.Hour).Format("20060102T150405"))
		} else {
			line("DTSTART;VALUE=DATE:" + day.Format("20060102"))
			line("DTEND;VALUE=DATE:" + day.AddDate(0, 0, 1).Format("20060102"))
		}
		line("SUMMARY:" + escapeText(Summary(e)))
		line("DESCRIPTION:" + escapeText(Description(e)))
		if loc := e.Facts["Venue"]; loc != "" {
			line("LOCATION:" + escapeText(loc))
		}
		line("CATEGORIES:" + escapeText(TypeLabel(e.Type)))
		if e.Estimated {
			line("STATUS:TENTATIVE")
		} else {
			line("STATUS:CONFIRMED")
		}
		line("TRANSP:TRANSPARENT")
		if opt.BaseURL != "" && e.Symbol != "" {
			line("URL:" + opt.BaseURL + e.Symbol)
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return buf.Bytes()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
