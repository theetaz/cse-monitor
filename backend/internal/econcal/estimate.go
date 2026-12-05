package econcal

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Inputs are the stored official events and the published rules.
type Inputs struct {
	Official []Event
	MPCSlots []MPCSlot
	Rules    DCSRules
	// RulesURL is where the DCS rules were read.
	RulesURL string
}

// Build returns the calendar for [from, to]: official events plus rule-based
// and estimated events where no official date exists.
func Build(in Inputs, from, to time.Time, wd WorkingDay) []Event {
	if wd == nil {
		wd = Weekdays
	}
	all := append([]Event(nil), in.Official...)
	all = append(all, ruleEvents(in, from, to, wd)...)
	all = append(all, estimateMPC(in, to, wd)...)
	all = append(all, estimateTBills(in.Official, to, wd)...)
	all = append(all, estimateGDP(in.Official, to, wd)...)
	f, t := ymd(from), ymd(to)
	var out []Event
	for _, e := range Dedupe(all) {
		if e.Date >= f && e.Date <= t {
			out = append(out, e)
		}
	}
	return out
}

func lastDate(ev []Event, kind string) string {
	last := ""
	for _, e := range ev {
		if e.Kind == kind && e.Date > last {
			last = e.Date
		}
	}
	return last
}

func hasRef(ev []Event, kind, ref string) bool {
	for _, e := range ev {
		if e.Kind == kind && strings.EqualFold(e.RefPeriod, ref) {
			return true
		}
	}
	return false
}

// ruleEvents applies the DCS release rules: NCPI on the given day of the
// following month and CCPI on the last working day of the month, both rolled
// to a working day. Months with an official CCPI date keep it.
func ruleEvents(in Inputs, from, to time.Time, wd WorkingDay) []Event {
	var out []Event
	start := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	end := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	for m := start; !m.After(end); m = m.AddDate(0, 1, 0) {
		if in.Rules.NCPIDay > 0 {
			// Release in month m covers month m−1.
			d := nextWorking(time.Date(m.Year(), m.Month(), in.Rules.NCPIDay, 0, 0, 0, 0, time.UTC), wd)
			ref := monthLabel(m.AddDate(0, -1, 0))
			out = append(out, finish(Event{Kind: KindNCPI, Date: ymd(d), RefPeriod: ref, Title: "NCPI inflation for " + ref,
				Status: StatusRule, Agency: "DCS", Source: SourceDCS, SourceURL: in.RulesURL,
				Basis:  fmt.Sprintf("DCS release rule: %q, rolled to the next working day", in.Rules.NCPIText),
				Detail: "National Consumer Price Index (2021=100)"}))
		}
		if in.Rules.CCPILastWorkingDay {
			ref := monthLabel(m)
			if hasRef(in.Official, KindCCPI, ref) {
				continue
			}
			d := prevWorking(m.AddDate(0, 1, -1), wd)
			out = append(out, finish(Event{Kind: KindCCPI, Date: ymd(d), RefPeriod: ref, Title: "CCPI inflation for " + ref,
				Status: StatusRule, Agency: "DCS", Source: SourceDCS, SourceURL: in.RulesURL,
				Basis:  fmt.Sprintf("DCS release rule: %q (CBSL has not published dates for this month)", in.Rules.CCPIText),
				Detail: "Colombo Consumer Price Index, released by DCS and CBSL"}))
		}
	}
	return out
}

// estimateMPC projects monetary policy announcements beyond the last
// published date onto the slots of the latest published year (52 weeks later,
// so the weekday is kept), until CBSL publishes the new schedule.
func estimateMPC(in Inputs, to time.Time, wd WorkingDay) []Event {
	last := lastDate(in.Official, KindMPC)
	if last == "" {
		return nil
	}
	lastYear := last[:4]
	var base []Event
	for _, e := range in.Official {
		if e.Kind == KindMPC && e.Date[:4] == lastYear {
			base = append(base, e)
		}
	}
	sort.Slice(base, func(i, j int) bool { return base[i].Date < base[j].Date })
	tba := map[string]bool{}
	for _, s := range in.MPCSlots {
		if s.TBA {
			tba[s.No] = true
		}
	}
	var out []Event
	for year := 1; year <= 2; year++ {
		for i, b := range base {
			d := nextWorking(mustDate(b.Date).AddDate(0, 0, 364*year), wd)
			if ymd(d) <= last || d.After(to) {
				continue
			}
			y := d.Year()
			no := fmt.Sprintf("%d/%02d", y, i+1)
			basis := fmt.Sprintf("Estimated: CBSL has not published the %d schedule; projected from the %s slot (%s), 52 weeks later", y, lastYear, b.Date)
			if tba[no] {
				basis += fmt.Sprintf("; CBSL lists %s as \"To be announced\"", no)
			}
			out = append(out, finish(Event{Kind: KindMPC, Date: ymd(d), RefPeriod: fmt.Sprintf("No. %d of %d", i+1, y),
				Title:  fmt.Sprintf("CBSL monetary policy decision (Review No. %d of %d, estimated)", i+1, y),
				Status: StatusEstimated, Agency: "CBSL", Source: SourceEstimate, Basis: basis}))
		}
	}
	return out
}

// estimateTBills continues the weekly Wednesday Treasury bill auctions after
// the last published auction (a holiday moves the auction to the previous
// working day, as in the published calendars).
func estimateTBills(official []Event, to time.Time, wd WorkingDay) []Event {
	last := lastDate(official, KindTBill)
	if last == "" {
		return nil
	}
	l := mustDate(last)
	// Next Wednesday strictly after the week of the last auction.
	d := l.AddDate(0, 0, 1)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, 1)
	}
	if d.Sub(l) < 4*24*time.Hour {
		d = d.AddDate(0, 0, 7)
	}
	var out []Event
	for ; !d.After(to); d = d.AddDate(0, 0, 7) {
		a := prevWorking(d, wd)
		out = append(out, finish(Event{Kind: KindTBill, Date: ymd(a), Title: "Treasury bill auction (estimated)",
			Status: StatusEstimated, Agency: "PDMO", Source: SourceEstimate,
			Basis:  "Estimated: weekly Wednesday auction pattern of the published PDMO calendars (previous working day when Wednesday is a holiday); after " + last + " no calendar is published yet",
			Detail: "91, 182 and 364 days; amounts are set in the weekly auction notice"}))
	}
	return out
}

// estimateGDP projects the next quarterly GDP releases from the release a
// year earlier for the same quarter.
func estimateGDP(official []Event, to time.Time, wd WorkingDay) []Event {
	byRef := map[string]Event{}
	lastQ := ""
	for _, e := range official {
		if e.Kind != KindGDP || !strings.HasPrefix(e.RefPeriod, "Q") || len(e.RefPeriod) != 7 {
			continue
		}
		byRef[e.RefPeriod] = e
		key := e.RefPeriod[3:] + e.RefPeriod[:2]
		if key > lastQ {
			lastQ = key
		}
	}
	if lastQ == "" {
		return nil
	}
	year, q := 0, 0
	fmt.Sscanf(lastQ, "%4dQ%d", &year, &q)
	var out []Event
	for i := 0; i < 4; i++ {
		q++
		if q > 4 {
			q, year = 1, year+1
		}
		ref := fmt.Sprintf("Q%d %d", q, year)
		prev, ok := byRef[fmt.Sprintf("Q%d %d", q, year-1)]
		if !ok {
			continue
		}
		d := nextWorking(mustDate(prev.Date).AddDate(1, 0, 0), wd)
		if d.After(to) {
			break
		}
		out = append(out, finish(Event{Kind: KindGDP, Date: ymd(d), RefPeriod: ref, Title: "GDP estimates for " + ref + " (estimated)",
			Status: StatusEstimated, Agency: "DCS", Source: SourceEstimate,
			Basis:  fmt.Sprintf("Estimated: DCS has not scheduled this release; same date as the %s release a year earlier (%s)", prev.RefPeriod, prev.Date),
			Detail: "Production approach, base year 2015"}))
	}
	return out
}

// Summary counts events by status.
func Summary(ev []Event) map[string]int {
	out := map[string]int{StatusOfficial: 0, StatusRule: 0, StatusEstimated: 0}
	for _, e := range ev {
		out[e.Status]++
	}
	return out
}

// Describe explains the calendar's coverage.
func Describe(ev []Event) string {
	s := Summary(ev)
	return fmt.Sprintf("%s from published schedules, %s from published release rules, %s from past patterns",
		plural(s[StatusOfficial], "date"), plural(s[StatusRule], "date"), plural(s[StatusEstimated], "estimate"))
}
