package filings

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Share sub-divisions and per-share figures.
//
// A filing published before a share sub-division takes effect prints EPS and net assets per share
// on the old share count. Compared with profit or equity ÷ today's issued shares they are too
// large by the split factor (UML 1:10, GREG 1:4, YORK 1:200, PEG 1:2, BFL 1:5, CDB 1:10). Summed
// into a trailing figure next to post-split quarters they inflate TTM EPS several-fold. Later
// filings restate their comparatives (IAS 33), but the older filings stay as printed.
//
// A document is treated as pre-split when the median ratio of its reported per-share figures to
// the totals ÷ current issued shares, relative to the same ratio in post-split filings (or to 1
// without any), sits within splitTolerance of a split factor the company announced after the
// document's period began. Its per-share figures are then divided by that factor, and the note
// keeps the printed value so a recheck can start again from it.

// SplitEvent is one share sub-division of an issuer's ordinary shares.
type SplitEvent struct {
	Factor    float64   // resulting shares per existing share (10 for 1:10)
	Announced time.Time // the notice date (CSE seldom gives the effective date)
	Label     string    // as printed, e.g. "1:10"
}

// SplitEventsFor converts stored split notices into events for one share class (voting "N"
// unless class is "X"), oldest first. Consolidations (factor < 1) and notices without a factor
// are skipped. Duplicate notices of the same split (same factor within 60 days) count once.
func SplitEventsFor(splits []cse.ShareSplit, class string) []SplitEvent {
	var out []SplitEvent
	for _, s := range splits {
		f := s.FactorFor(class)
		if f <= 1 {
			continue
		}
		d, err := time.Parse("2006-01-02", s.AnnouncedOn)
		if err != nil {
			continue
		}
		label := fmt.Sprintf("1:%g", f)
		out = append(out, SplitEvent{Factor: f, Announced: d, Label: label})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Announced.Before(out[j].Announced) })
	dedup := out[:0]
	for _, e := range out {
		if n := len(dedup); n > 0 && dedup[n-1].Factor == e.Factor && e.Announced.Sub(dedup[n-1].Announced) < 60*24*time.Hour {
			continue
		}
		dedup = append(dedup, e)
	}
	return dedup
}

// splitTolerance is the largest |log10(ratio / factor)| accepted (about ±17%). Reported EPS uses
// weighted-average shares and the current count spans every ordinary class, so the ratio is
// never exact; the candidate factors are only the company's own announced splits.
const splitTolerance = 0.07

// splitWindow: a filing whose period ended more than this long after a split's announcement is
// on the new basis (the sub-division has taken effect by then).
const splitWindow = 9 * 31 * 24 * time.Hour

const (
	noteSplitPrefix = "per-share figure restated for the "
	notePrintedFmt  = "printed %s"
)

var printedRe = regexp.MustCompile(`\bprinted (-?[0-9.]+(?:e[-+]?[0-9]+)?)\b`)

// PrintedPerShare returns the per-share value as printed in the filing when a split restatement
// note is present (so rechecks start from the printed figure), else value unchanged.
func PrintedPerShare(value float64, checkNotes string) float64 {
	if !strings.Contains(checkNotes, noteSplitPrefix) {
		return value
	}
	if m := printedRe.FindStringSubmatch(checkNotes); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v
		}
	}
	return value
}

// SplitAdjustment describes how AdjustPreSplit treated a document.
type SplitAdjustment struct {
	Factor   float64 // divisor applied to the per-share facts (0: none)
	Event    SplitEvent
	Ratio    float64 // median per-share ratio relative to the post-split baseline
	Baseline float64 // the post-split ratio (1 when no post-split filing is stored)
	Samples  int
	Affected int
}

// perShareRatios returns, for each reported EPS and NAV-per-share fact, the log10 ratio of the
// reported value to the matching total ÷ shares. get looks a total up by field and fact.
func perShareRatios(facts []pdf.Fact, shares float64, get func(field string, f pdf.Fact) (float64, bool)) []float64 {
	var out []float64
	for _, f := range facts {
		var base float64
		var ok bool
		switch f.Field {
		case pdf.FieldEPSBasic:
			if math.Abs(f.Value) < 0.05 {
				continue
			}
			if base, ok = get(pdf.FieldProfitParent, f); !ok {
				base, ok = get(pdf.FieldProfit, f)
			}
		case pdf.FieldNAVPS:
			if f.Value <= 0 || looksLikeYear(f) {
				continue
			}
			if base, ok = get(pdf.FieldEquityParent, f); !ok {
				base, ok = get(pdf.FieldTotalEquity, f)
			}
		default:
			continue
		}
		if !ok || base == 0 {
			continue
		}
		implied := base / shares
		if (implied > 0) != (f.Value > 0) || math.Abs(implied) < 1e-9 {
			continue
		}
		out = append(out, math.Log10(f.Value/implied))
	}
	return out
}

// AdjustPreSplit divides the per-share facts (basic and diluted EPS, NAV per share) of a document
// printed on the pre-split share basis by the split factor. history holds the symbol's facts from
// other documents (for the post-split baseline). It runs after unit inference.
func AdjustPreSplit(facts []pdf.Fact, q QuoteRef, history []db.FilingFact) SplitAdjustment {
	var res SplitAdjustment
	if len(q.Splits) == 0 || q.Shares <= 0 {
		return res
	}
	docEnd := time.Time{}
	for _, f := range facts {
		if !f.Comparative && f.PeriodEnd.After(docEnd) {
			docEnd = f.PeriodEnd
		}
	}
	if docEnd.IsZero() {
		return res
	}
	idx := map[string]int{}
	for i := range facts {
		idx[facts[i].Key()] = i
	}
	// The document's basis is read from its own period's figures (comparatives are sometimes
	// restated and sometimes not).
	var current []pdf.Fact
	for _, f := range facts {
		if !f.Comparative {
			current = append(current, f)
		}
	}
	docRatios := perShareRatios(current, q.Shares, func(field string, f pdf.Fact) (float64, bool) {
		k := pdf.Fact{Field: field, Entity: f.Entity, Months: f.Months, PeriodEnd: f.PeriodEnd}.Key()
		if i, ok := idx[k]; ok && facts[i].Status != pdf.StatusRejected {
			return facts[i].Value, true
		}
		return 0, false
	})
	uploaded, _ := time.Parse("2006-01-02", q.DocUploaded)

	// Candidate splits: announced after the document's period began and not long before its end.
	for i := len(q.Splits) - 1; i >= 0; i-- {
		ev := q.Splits[i]
		if docEnd.After(ev.Announced.Add(splitWindow)) {
			continue
		}
		if len(docRatios) == 0 {
			// No totals to compare with: only a filing published before the notice is known to
			// be on the old basis.
			if !uploaded.IsZero() && uploaded.Before(ev.Announced) {
				res = SplitAdjustment{Factor: ev.Factor, Event: ev, Ratio: math.NaN(), Baseline: 1}
				break
			}
			continue
		}
		base := postSplitBaseline(history, q.Shares, ev)
		rel := math.Pow(10, median(docRatios)) / base
		if math.Abs(math.Log10(rel/ev.Factor)) > splitTolerance {
			continue
		}
		res = SplitAdjustment{Factor: ev.Factor, Event: ev, Ratio: rel, Baseline: base, Samples: len(docRatios)}
		break
	}
	if res.Factor == 0 {
		res.Affected = adjustComparatives(facts, q, history)
		return res
	}
	evidence := fmt.Sprintf("per-share ratio %.3g× post-split filings over %d values", res.Ratio, res.Samples)
	if res.Samples == 0 {
		evidence = "published " + q.DocUploaded + ", before the notice"
	}
	note := func(printed float64) string {
		return fmt.Sprintf("%s%s share sub-division announced %s (filing on the pre-split share basis: %s; "+notePrintedFmt+")",
			noteSplitPrefix, res.Event.Label, res.Event.Announced.Format("2006-01-02"), evidence, strconv.FormatFloat(printed, 'g', -1, 64))
	}
	for i := range facts {
		f := &facts[i]
		switch f.Field {
		case pdf.FieldEPSBasic, pdf.FieldEPSDiluted, pdf.FieldNAVPS:
		default:
			continue
		}
		printed := f.Value
		f.Value = round(f.Value/res.Factor, 4)
		f.AddNote(pdf.StatusOK, note(printed))
		res.Affected++
	}
	return res
}

// postSplitBaseline is the median per-share ratio of the newest stored filing whose period
// ended after the split was announced (normally on the new basis already), or 1 when there is
// none. A filing's ratio is rarely exactly 1: reported EPS uses weighted shares, and the current
// share count covers every ordinary class.
func postSplitBaseline(history []db.FilingFact, shares float64, ev SplitEvent) float64 {
	docEnd := map[string]time.Time{}
	for _, h := range history {
		if !h.Comparative && h.PeriodEnd.After(docEnd[h.PDFURL]) {
			docEnd[h.PDFURL] = h.PeriodEnd
		}
	}
	best := ""
	for url, end := range docEnd {
		if end.After(ev.Announced) && (best == "" || end.After(docEnd[best]) || (end.Equal(docEnd[best]) && url > best)) {
			best = url
		}
	}
	if best == "" {
		return 1
	}
	type key struct {
		field, entity string
		months        int
		end           time.Time
	}
	vals := map[key]float64{}
	var doc []pdf.Fact
	for _, h := range history {
		if h.PDFURL != best || h.Status == pdf.StatusRejected {
			continue
		}
		// Per-share values are taken as printed, so a restatement does not feed back into the baseline.
		v := h.Value
		if pdf.PerShareField(h.Field) {
			v = PrintedPerShare(h.Value, h.CheckNotes)
		}
		vals[key{h.Field, h.Entity, h.Months, h.PeriodEnd}] = v
		if !h.Comparative {
			doc = append(doc, pdf.Fact{Field: h.Field, Entity: h.Entity, Months: h.Months, PeriodEnd: h.PeriodEnd, Value: v})
		}
	}
	ratios := perShareRatios(doc, shares, func(field string, f pdf.Fact) (float64, bool) {
		v, ok := vals[key{field, f.Entity, f.Months, f.PeriodEnd}]
		return v, ok
	})
	if len(ratios) == 0 {
		return 1
	}
	return math.Pow(10, median(ratios))
}

// adjustComparatives handles a filing on the new share basis whose comparative columns were not
// restated (BFL prints its year-earlier net assets per share as before the 1:5 split). Each
// comparative per-share figure is compared with the same period's total (from this filing or
// another stored one) ÷ current shares, relative to this filing's own current-period ratio; one
// that sits at a split factor announced after its period is restated alone.
func adjustComparatives(facts []pdf.Fact, q QuoteRef, history []db.FilingFact) int {
	idx := map[string]int{}
	for i := range facts {
		idx[facts[i].Key()] = i
	}
	hist := map[string]float64{}
	for _, h := range history {
		if h.Status == pdf.StatusRejected || pdf.PerShareField(h.Field) {
			continue
		}
		k := pdf.Fact{Field: h.Field, Entity: h.Entity, Months: h.Months, PeriodEnd: h.PeriodEnd}.Key()
		if _, ok := hist[k]; !ok || !h.Comparative {
			hist[k] = h.Value
		}
	}
	get := func(field string, f pdf.Fact) (float64, bool) {
		k := pdf.Fact{Field: field, Entity: f.Entity, Months: f.Months, PeriodEnd: f.PeriodEnd}.Key()
		if i, ok := idx[k]; ok && facts[i].Status != pdf.StatusRejected {
			return facts[i].Value, true
		}
		v, ok := hist[k]
		return v, ok
	}
	var current []pdf.Fact
	for _, f := range facts {
		if !f.Comparative {
			current = append(current, f)
		}
	}
	base := 1.0
	if rs := perShareRatios(current, q.Shares, get); len(rs) > 0 {
		base = math.Pow(10, median(rs))
	}
	n := 0
	for i := range facts {
		f := &facts[i]
		if !f.Comparative || (f.Field != pdf.FieldEPSBasic && f.Field != pdf.FieldNAVPS) {
			continue
		}
		rs := perShareRatios([]pdf.Fact{*f}, q.Shares, get)
		if len(rs) != 1 {
			continue
		}
		rel := math.Pow(10, rs[0]) / base
		for _, ev := range q.Splits {
			if !f.PeriodEnd.Before(ev.Announced) || math.Abs(math.Log10(rel/ev.Factor)) > splitTolerance {
				continue
			}
			printed := f.Value
			f.Value = round(f.Value/ev.Factor, 4)
			f.AddNote(pdf.StatusOK, fmt.Sprintf("%s%s share sub-division announced %s (comparative printed on the pre-split share basis: ratio %.3g× this filing's own; "+notePrintedFmt+")",
				noteSplitPrefix, ev.Label, ev.Announced.Format("2006-01-02"), rel, strconv.FormatFloat(printed, 'g', -1, 64)))
			n++
			break
		}
	}
	return n
}
