package events

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Filing is one past interim filing: the period it covers and the day it was uploaded to CSE.
type Filing struct {
	PeriodEnd string // YYYY-MM-DD
	Uploaded  string // YYYY-MM-DD
	FYEMonth  int    // fiscal year-end month, 0 = unknown
}

// CSE Listing Rule 7.4: interim financial statements are due within 45 days of the end of each
// of the first three quarters and within two months of the end of the fourth quarter.
const (
	interimDeadlineDays = 45
	q4DeadlineMonths    = 2
)

// ResultsEstimate is the estimated filing date of a company's next interim results.
type ResultsEstimate struct {
	PeriodEnd string   `json:"periodEnd"` // the quarter the next filing covers
	Date      string   `json:"date"`      // estimated filing date
	Deadline  string   `json:"deadline"`  // Listing Rule 7.4 deadline
	LagDays   int      `json:"lagDays"`   // median lag used (days after period end)
	Samples   int      `json:"samples"`   // past filings the median came from
	Q4        bool     `json:"q4"`
	Overdue   bool     `json:"overdue"` // the usual lag has passed without a filing
	Basis     string   `json:"basis"`
	History   []string `json:"history,omitempty"` // "2026-09-30 filed after 34 days"
}

func parseDay(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s[:10], Colombo)
	return t, err == nil
}

// monthEnd returns the last day of the month that is n months after t's month.
func monthEnd(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, Colombo).AddDate(0, n+1, 0)
	return first.AddDate(0, 0, -1)
}

func median(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2] + 1) / 2
}

// EstimateResults estimates when the next interim results will be filed. It takes the quarter
// after the latest filed period, then adds the median filing lag of the company's past filings
// for the same kind of quarter (fourth-quarter filings are usually later), falling back to all
// quarters and finally to the Listing Rule deadline. ok is false when there is no filing history
// or the estimate is far past the deadline (the filing was probably made but not yet parsed).
func EstimateResults(filings []Filing, now time.Time) (ResultsEstimate, bool) {
	type obs struct {
		end    time.Time
		lag    int
		q4     bool
		endStr string
	}
	byEnd := map[string]obs{}
	fye := 0
	for _, f := range filings {
		end, ok1 := parseDay(f.PeriodEnd)
		up, ok2 := parseDay(f.Uploaded)
		if !ok1 || !ok2 || up.Before(end) {
			continue
		}
		if f.FYEMonth > 0 {
			fye = f.FYEMonth
		}
		lag := int(up.Sub(end).Hours() / 24)
		if lag > 400 { // a much later upload (restatement, re-filing): not a filing lag
			continue
		}
		key := end.Format("2006-01-02")
		if prev, ok := byEnd[key]; !ok || lag < prev.lag {
			byEnd[key] = obs{end: end, lag: lag, endStr: key}
		}
	}
	if len(byEnd) == 0 {
		return ResultsEstimate{}, false
	}
	list := make([]obs, 0, len(byEnd))
	for _, o := range byEnd {
		o.q4 = fye > 0 && int(o.end.Month()) == fye
		list = append(list, o)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].end.After(list[j].end) })

	latest := list[0]
	next := monthEnd(latest.end, 3)
	isQ4 := fye > 0 && int(next.Month()) == fye
	var deadline time.Time
	if isQ4 {
		deadline = monthEnd(next, q4DeadlineMonths)
	} else {
		deadline = next.AddDate(0, 0, interimDeadlineDays)
	}

	var same, all []int
	var history []string
	for i, o := range list {
		if i < 8 {
			history = append(history, fmt.Sprintf("%s filed after %d days", o.endStr, o.lag))
		}
		if len(all) < 8 {
			all = append(all, o.lag)
		}
		if fye > 0 && o.q4 == isQ4 && len(same) < 4 {
			same = append(same, o.lag)
		}
	}
	est := ResultsEstimate{PeriodEnd: next.Format("2006-01-02"), Deadline: deadline.Format("2006-01-02"), Q4: isQ4, History: history}
	kind := "quarter"
	if isQ4 {
		kind = "fourth-quarter"
	}
	var basis string
	switch {
	case len(same) >= 2:
		est.LagDays, est.Samples = median(same), len(same)
		basis = fmt.Sprintf("median lag of the last %d %s filings (%d days after period end)", len(same), kind, est.LagDays)
	case len(all) >= 2:
		est.LagDays, est.Samples = median(all), len(all)
		basis = fmt.Sprintf("median lag of the last %d filings (%d days after period end)", len(all), est.LagDays)
	default:
		est.LagDays = int(deadline.Sub(next).Hours() / 24)
		basis = "the Listing Rule 7.4 deadline (too little filing history for a median)"
	}
	date := next.AddDate(0, 0, est.LagDays)
	if date.After(deadline) {
		// Past filings ran late; keep the company's own pattern but say so.
		basis += "; later than the Listing Rule 7.4 deadline, as this company's past filings were"
	}
	today, _ := parseDay(Today(now))
	if date.Before(today) {
		if today.After(deadline.AddDate(0, 0, 14)) {
			return est, false
		}
		est.Overdue = true
		basis += fmt.Sprintf("; the usual date (%s) has passed with no filing seen, so it is shown as due today", date.Format("2006-01-02"))
		date = today
	}
	est.Date = date.Format("2006-01-02")
	est.Basis = fmt.Sprintf("Estimate, not a company announcement: period ending %s plus %s. Deadline %s.", est.PeriodEnd, basis, est.Deadline)
	return est, true
}

// ResultsEvent turns an estimate into a calendar event.
func ResultsEvent(c Company, est ResultsEstimate) Event {
	title := "Quarterly results due (estimated)"
	if est.Q4 {
		title = "Fourth-quarter results due (estimated)"
	}
	facts := map[string]string{
		"Period end":            est.PeriodEnd,
		"Listing Rule deadline": est.Deadline,
		"Median lag (days)":     fmt.Sprint(est.LagDays),
	}
	if est.Samples > 0 {
		facts["Filings in median"] = fmt.Sprint(est.Samples)
	}
	if len(est.History) > 0 {
		facts["Recent filings"] = strings.Join(est.History[:min(4, len(est.History))], "; ")
	}
	return Event{
		ID:          fmt.Sprintf("est:%s:%s", c.Code, est.PeriodEnd),
		Type:        TypeResults,
		DateKind:    "results",
		DateLabel:   "Results due (estimate)",
		Date:        est.Date,
		Symbol:      c.Symbol,
		CompanyCode: c.Code,
		Company:     c.Name,
		Title:       title,
		Detail:      "Interim financial statements for the period ending " + est.PeriodEnd,
		Facts:       facts,
		Estimated:   true,
		Basis:       est.Basis,
		Source:      "Estimated from the company's CSE filing history",
	}
}
