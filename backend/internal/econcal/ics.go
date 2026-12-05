package econcal

import (
	"strings"
	"time"
)

// ICS renders events as an iCalendar (RFC 5545) feed of all-day events.
// Estimated and rule-based dates say so in the summary.
func ICS(events []Event, stamp time.Time, host string) string {
	if host == "" {
		host = "cse-monitor"
	}
	var b strings.Builder
	w := func(line string) {
		b.WriteString(fold(line))
		b.WriteString("\r\n")
	}
	w("BEGIN:VCALENDAR")
	w("VERSION:2.0")
	w("PRODID:-//CSE Monitor//Sri Lanka economic calendar//EN")
	w("CALSCALE:GREGORIAN")
	w("METHOD:PUBLISH")
	w("X-WR-CALNAME:Sri Lanka economic calendar (CSE Monitor)")
	w("X-WR-TIMEZONE:Asia/Colombo")
	w("X-WR-CALDESC:" + escape("CBSL monetary policy, CCPI/NCPI, GDP and Treasury auction dates from CBSL, DCS and PDMO schedules. Estimated dates are marked."))
	ts := stamp.UTC().Format("20060102T150405Z")
	for _, e := range events {
		d, err := time.Parse("2006-01-02", e.Date)
		if err != nil {
			continue
		}
		summary := e.Title
		switch e.Status {
		case StatusEstimated:
			if !strings.Contains(strings.ToLower(summary), "estimated") {
				summary += " (estimated)"
			}
		case StatusRule:
			summary += " (per release rule)"
		}
		desc := e.Basis
		if e.Detail != "" {
			desc = e.Detail + "\n" + desc
		}
		if e.SourceURL != "" {
			desc += "\nSource: " + e.SourceURL
		}
		w("BEGIN:VEVENT")
		w("UID:" + e.ID + "@" + host)
		w("DTSTAMP:" + ts)
		w("DTSTART;VALUE=DATE:" + d.Format("20060102"))
		w("DTEND;VALUE=DATE:" + d.AddDate(0, 0, 1).Format("20060102"))
		w("SUMMARY:" + escape(summary))
		w("DESCRIPTION:" + escape(desc))
		if label := KindLabels[e.Kind]; label != "" {
			w("CATEGORIES:" + escape(label))
		}
		if e.SourceURL != "" {
			w("URL:" + e.SourceURL)
		}
		w("TRANSP:TRANSPARENT")
		if e.Status != StatusOfficial {
			w("STATUS:TENTATIVE")
		} else {
			w("STATUS:CONFIRMED")
		}
		w("END:VEVENT")
	}
	w("END:VCALENDAR")
	return b.String()
}

func escape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`)
	return r.Replace(s)
}

// fold splits a content line into 75-octet pieces without breaking UTF-8.
func fold(line string) string {
	if len(line) <= 75 {
		return line
	}
	var b strings.Builder
	n := 0
	limit := 75
	for _, r := range line {
		size := len(string(r))
		if n+size > limit {
			b.WriteString("\r\n ")
			n = 1
			limit = 75
		}
		b.WriteRune(r)
		n += size
	}
	return b.String()
}
