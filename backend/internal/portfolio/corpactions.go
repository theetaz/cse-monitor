package portfolio

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// CompanyCode returns the symbol root ("JKH" for "JKH.N0000").
func CompanyCode(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if i := strings.IndexByte(s, '.'); i > 0 {
		return s[:i]
	}
	return s
}

// ShareClass returns the share class letter of a CSE symbol ("N" voting,
// "X" non-voting), defaulting to "N".
func ShareClass(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if i := strings.IndexByte(s, '.'); i > 0 && i+1 < len(s) {
		return s[i+1 : i+2]
	}
	return "N"
}

// ScripTerms returns the scrip ratio (shares held per new share) and the
// consideration price for a share class. When CSE gives the dividend per
// share and the issue price but no ratio, the ratio is price / DPS.
func ScripTerms(ev cse.DividendEvent, class string) (ratio, price *float64) {
	if class == "X" {
		ratio, price = ev.ScripNonVotingRatio, ev.ScripNonVotingPrice
	} else {
		ratio, price = ev.ScripVotingRatio, ev.ScripVotingPrice
	}
	if (ratio == nil || *ratio <= 0) && price != nil && *price > 0 {
		if dps := ev.DPSFor(class); dps != nil && *dps > 0 {
			r := *price / *dps
			ratio = &r
		}
	}
	return ratio, price
}

// DividendActions turns a company's dividend history into corporate action
// terms for one held symbol. Only events with an ex date on or before today
// are returned: later ones are upcoming, not applied.
func DividendActions(symbol string, events []cse.DividendEvent, today string) []Action {
	class := ShareClass(symbol)
	code := CompanyCode(symbol)
	var out []Action
	for _, ev := range events {
		if ev.XDDate == "" || ev.XDDate > today {
			continue
		}
		a := Action{
			Symbol:    strings.ToUpper(symbol),
			ExDate:    ev.XDDate,
			PayDate:   ev.PaymentDate,
			Status:    StatusApplied,
			Auto:      true,
			SourceKey: fmt.Sprintf("div:%s:%s:%s", code, ev.EventKey, class),
		}
		switch ev.Kind {
		case "cash":
			dps := ev.DPSFor(class)
			if dps == nil || *dps <= 0 {
				continue
			}
			a.Kind = KindCashDividend
			a.DPS = dps
			if ev.WHTPct != nil {
				w := *ev.WHTPct
				a.WHTPct = &w
			}
			a.Note = dividendNote(ev)
		case "scrip":
			ratio, price := ScripTerms(ev, class)
			if ratio == nil || *ratio <= 0 {
				continue
			}
			a.Kind = KindScripDividend
			a.RatioHeld = ratio
			a.Price = price
			a.Note = dividendNote(ev)
		default:
			continue
		}
		out = append(out, a)
	}
	return out
}

func dividendNote(ev cse.DividendEvent) string {
	label := strings.ReplaceAll(ev.PeriodType, "_", " ")
	if ev.FinancialYear != "" {
		label += " " + ev.FinancialYear
	}
	return strings.TrimSpace(label) + " (CSE announcement)"
}

// Bar is one daily close.
type Bar struct {
	Date  string
	Close float64
}

// SplitEffectiveDate finds the first session after the announcement whose
// close fell by about the split factor (previous close / close within 25%
// of the factor), which is when trading resumed on the new basis. CSE split
// notices rarely carry the date, and stored closes are as traded (not
// adjusted), so the break in the price series is the reliable marker.
// found is false when no such break exists within 180 days; covered reports
// whether closes exist after the announcement at all.
func SplitEffectiveDate(bars []Bar, announced string, factor float64) (date string, found, covered bool) {
	if factor <= 0 || factor == 1 {
		return "", false, false
	}
	limit := announced
	if t, err := time.Parse("2006-01-02", announced); err == nil {
		limit = t.AddDate(0, 0, 180).Format("2006-01-02")
	}
	prev := 0.0
	for _, b := range bars {
		if b.Close <= 0 {
			continue
		}
		if b.Date > announced {
			covered = true
			if b.Date > limit {
				break
			}
			if prev > 0 {
				r := prev / b.Close
				if r >= factor*0.75 && r <= factor*1.33 {
					return b.Date, true, true
				}
			}
		}
		prev = b.Close
	}
	return "", false, covered
}

// SplitActions turns share sub-divisions into split actions for one held
// symbol. The effective date is CSE's when given; otherwise it is inferred
// from the price break in the stored closes (see SplitEffectiveDate). A
// split with closes after its announcement but no break yet is not applied
// (it has not taken effect); with no closes at all the announcement date is
// used and the note says so.
func SplitActions(symbol string, splits []cse.ShareSplit, today string, bars []Bar) []Action {
	class := ShareClass(symbol)
	var out []Action
	for _, sp := range splits {
		f := sp.FactorFor(class)
		if f <= 0 || f == 1 {
			continue
		}
		date := sp.EffectiveOn
		note := "Sub-division " + sp.Proportion + " (CSE announcement)"
		if date == "" {
			d, found, covered := SplitEffectiveDate(bars, sp.AnnouncedOn, f)
			switch {
			case found:
				date = d
				note += "; effective date taken from the price break on " + d
			case covered:
				continue
			default:
				date = sp.AnnouncedOn
				note += "; effective date not published and no prices stored, announcement date used"
			}
		}
		if date == "" || date > today {
			continue
		}
		factor := f
		out = append(out, Action{
			Symbol:    strings.ToUpper(symbol),
			Kind:      KindSplit,
			ExDate:    date,
			Factor:    &factor,
			Status:    StatusApplied,
			Auto:      true,
			SourceKey: fmt.Sprintf("split:%d:%s", sp.AnnouncementID, class),
			Note:      note,
		})
	}
	return out
}

// NewEntitledActions returns the candidates the portfolio is entitled to and
// that are not already recorded (matched by source key, whatever their
// status, so a reversed action is never re-applied). Entitlement is decided
// by replaying the ledger with every existing action and candidate, so a
// split before a dividend is taken into account.
func NewEntitledActions(trades []Trade, existing []Action, candidates []Action) []Action {
	known := map[string]bool{}
	for _, a := range existing {
		if a.SourceKey != "" {
			known[a.SourceKey] = true
		}
	}
	var fresh []Action
	seen := map[string]bool{}
	for _, c := range candidates {
		if known[c.SourceKey] || seen[c.SourceKey] {
			continue
		}
		seen[c.SourceKey] = true
		fresh = append(fresh, c)
	}
	if len(fresh) == 0 {
		return nil
	}
	all := make([]Action, 0, len(existing)+len(fresh))
	all = append(all, existing...)
	for i := range fresh {
		c := fresh[i]
		c.ID = -int64(i + 1)
		all = append(all, c)
	}
	res := Replay(trades, all, "", 0)
	var out []Action
	for _, e := range res.Entries {
		if e.ActionID < 0 && e.Entitled {
			out = append(out, fresh[-e.ActionID-1])
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ExDate < out[j].ExDate })
	return out
}
