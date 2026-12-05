package filings

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Cross-period unit check.
//
// A filing whose figures are 1,000 (or 1,000,000) times the same quantities in the company's
// other filings has a unit error on one side: a statement headed "Rs." whose figures are in
// Rs '000 (KGAL, DOCK), or an "Rs '000" heading over rupee figures. Each group of facts that
// share a unit (one parser scale) is compared with the same field,
// entity and period in other stored filings (their comparative columns), else with the nearest
// periods of the same length. When the median ratio sits at 10^±3 or 10^±6, the market
// capitalisation decides which side is wrong where it can; otherwise a unit the filing did not
// state is corrected, and a stated one is corrected only when at least two other filings report
// the very same periods. A unit established by the per-share cross-checks (InferScale) is never
// overridden without the market cap. Anything else is flagged for review.

const (
	crossWasAssumed  = " [the filing states no unit]"
	crossWasBorrowed = " [unit stated elsewhere in the filing]"
	noteCrossPrefix  = "unit corrected by cross-period check: "
	noteCrossFlag    = "about %s× the same figures in the company's other filings (unit doubtful)"
)

// CrossPeriodResult reports what CheckCrossPeriod did to one group of facts.
type CrossPeriodResult struct {
	FromScale float64 // the group's unit before the check
	Factor    float64 // multiplier applied (1e-3, 1e3, …); 0 when nothing was corrected
	Flagged   bool    // flagged for review instead of corrected
	Ratio     float64 // median ratio to the other filings
	Samples   int
	Exact     int // samples compared with the very same period in another filing
}

// Note is the check note on corrected facts.
func (r CrossPeriodResult) Note() string {
	to := unitNames[r.FromScale*r.Factor]
	from := unitNames[r.FromScale]
	if to == "" || from == "" {
		to, from = fmt.Sprintf("×%g", r.Factor), "as read"
	}
	return fmt.Sprintf("%s%s instead of %s (figures were %.4g× the same quantities in other filings, median over %d values, %d of the same period)",
		noteCrossPrefix, to, from, r.Ratio, r.Samples, r.Exact)
}

func crossEligible(f *pdf.Fact) bool {
	return !pdf.PerShareField(f.Field) && f.Value != 0 && !math.IsNaN(f.Value) && !math.IsInf(f.Value, 0) && f.Status != pdf.StatusRejected
}

// crossSample reports a field steady enough between periods to measure a unit offset: revenue
// lines and balance-sheet totals (profits swing and change sign, cash flows more so).
func crossSample(field string) bool {
	switch field {
	case pdf.FieldTotalAssets, pdf.FieldTotalEquity, pdf.FieldEquityParent, pdf.FieldTotalLiabilities,
		pdf.FieldCurrentAssets, pdf.FieldCurrentLiabilities, pdf.FieldLoansToCustomers, pdf.FieldCustomerDeposits:
		return true
	}
	return revenueLike(field)
}

// CheckCrossPeriod compares the document's monetary facts with history (the symbol's facts from
// other documents) and corrects or flags groups that are a power of 1,000 off. q supplies the
// market capitalisation used to decide which side is wrong.
func CheckCrossPeriod(facts []pdf.Fact, q QuoteRef, history []db.FilingFact) []CrossPeriodResult {
	type hkey struct {
		field, entity string
		months        int
	}
	type hval struct {
		end    time.Time
		value  float64
		docEnd time.Time // the reporting filing's own period end (duplicates of a filing count once)
		ok     bool      // passed its own filing's checks
	}
	docEnd := map[string]time.Time{}
	for _, h := range history {
		if !h.Comparative && h.PeriodEnd.After(docEnd[h.PDFURL]) {
			docEnd[h.PDFURL] = h.PeriodEnd
		}
	}
	// Another upload of the same filing (same period) is not independent evidence.
	thisEnd := time.Time{}
	for _, f := range facts {
		if !f.Comparative && f.PeriodEnd.After(thisEnd) {
			thisEnd = f.PeriodEnd
		}
	}
	byKey := map[hkey][]hval{}
	for _, h := range history {
		if docEnd[h.PDFURL].Equal(thisEnd) {
			continue
		}
		if h.Status == pdf.StatusRejected || pdf.PerShareField(h.Field) || h.Value == 0 {
			continue
		}
		k := hkey{h.Field, h.Entity, h.Months}
		byKey[k] = append(byKey[k], hval{h.PeriodEnd, h.Value, docEnd[h.PDFURL], h.Status == pdf.StatusOK})
	}

	type group struct {
		scale    float64
		idx      []int
		logs     []float64
		exact    int
		stated   bool // no fact's unit was assumed or borrowed
		evidence bool // the unit was inferred or confirmed by per-share cross-checks
	}
	groups := map[string]*group{}
	var order []string
	for i := range facts {
		f := &facts[i]
		if !crossEligible(f) {
			continue
		}
		gk := fmt.Sprintf("%g", f.Scale)
		g, ok := groups[gk]
		if !ok {
			g = &group{scale: f.Scale, stated: true}
			groups[gk] = g
			order = append(order, gk)
		}
		g.idx = append(g.idx, i)
		if unitAssumed(f) {
			g.stated = false
		}
		if notes := strings.Join(f.Notes, "; "); strings.Contains(notes, noteInferredPrefix) || strings.Contains(notes, noteConfirmedMarker) {
			g.evidence = true
		}
		if !crossSample(f.Field) {
			continue // corrected with its group, but not used to measure the offset
		}
		cands := byKey[hkey{f.Field, f.Entity, f.Months}]
		var exact, near []float64
		var nearD []float64
		docs := map[time.Time]bool{}
		for _, h := range cands {
			if h.end.Equal(f.PeriodEnd) {
				exact = append(exact, math.Abs(h.value))
				docs[h.docEnd] = true
				continue
			}
			dd := math.Abs(h.end.Sub(f.PeriodEnd).Hours()) / 24
			if dd <= 215 {
				near = append(near, math.Abs(h.value))
				nearD = append(nearD, dd)
			}
		}
		var ref float64
		switch {
		case len(exact) > 0:
			ref = median(exact)
			if len(docs) >= 2 {
				g.exact++
			}
		case len(near) > 0:
			// The two nearest periods.
			idx := make([]int, len(near))
			for j := range idx {
				idx[j] = j
			}
			sort.Slice(idx, func(a, b int) bool { return nearD[idx[a]] < nearD[idx[b]] })
			var pick []float64
			for _, j := range idx {
				if len(pick) == 2 {
					break
				}
				pick = append(pick, near[j])
			}
			ref = median(pick)
		default:
			continue
		}
		if ref == 0 {
			continue
		}
		g.logs = append(g.logs, math.Log10(math.Abs(f.Value)/ref))
	}

	var out []CrossPeriodResult
	for _, gk := range order {
		g := groups[gk]
		if len(g.logs) < 3 {
			continue
		}
		m := median(g.logs)
		k := 0.0
		for _, c := range []float64{-6, -3, 3, 6} {
			if math.Abs(m-c) <= 0.35 {
				k = c
			}
		}
		if k == 0 {
			continue
		}
		near := 0
		for _, l := range g.logs {
			if math.Abs(l-k) <= 0.6 {
				near++
			}
		}
		if float64(near) < 0.7*float64(len(g.logs)) {
			continue
		}
		res := CrossPeriodResult{FromScale: g.scale, Ratio: math.Pow(10, m), Samples: len(g.logs), Exact: g.exact}
		factor := math.Pow(10, -k)
		correct := false
		switch crossArbiter(facts, g.idx, q, factor) {
		case 1: // the corrected figures are plausible against market cap, the current ones are not
			correct = true
		case -1: // the current figures are plausible, the corrected ones are not: the others are wrong
			continue
		default:
			correct = !g.evidence && (!g.stated || g.exact >= 2)
		}
		if correct && validScale(g.scale*factor) {
			res.Factor = factor
			for _, i := range g.idx {
				f := &facts[i]
				// The note records the parser's own unit doubt so a recheck can restore it.
				note := res.Note()
				switch {
				case hasNote(f, pdf.NoteUnitAssumed):
					note += crossWasAssumed
				case hasNote(f, pdf.NoteUnitFromElsewhere):
					note += crossWasBorrowed
				}
				f.Value = math.Round(f.Value*factor*100) / 100
				f.Scale = g.scale * factor
				// The corrected unit replaces the parser's "unit not stated" doubt.
				kept := f.Notes[:0]
				for _, n := range f.Notes {
					if n != pdf.NoteUnitAssumed && n != pdf.NoteUnitFromElsewhere {
						kept = append(kept, n)
					}
				}
				f.Notes = kept
				if len(kept) == 0 {
					f.Status = pdf.StatusOK
				}
				f.AddNote(pdf.StatusOK, note)
			}
		} else {
			res.Flagged = true
			note := fmt.Sprintf(noteCrossFlag, fmt.Sprintf("%.3g", res.Ratio))
			for _, i := range g.idx {
				if !facts[i].Comparative {
					facts[i].AddNote(pdf.StatusNeedsReview, note)
				}
			}
		}
		out = append(out, res)
	}
	// Single values far from the same quantity in the other filings, in a filing whose unit is
	// otherwise consistent: a column or row misread (COOP's 12-month profit of 36,191 between
	// 233.5 and 124.9 million). Flag them so the derived figures skip them.
	corrected := map[float64]bool{}
	for _, r := range out {
		if r.Factor != 0 {
			corrected[r.FromScale*r.Factor] = true
		}
	}
	for i := range facts {
		f := &facts[i]
		if !crossEligible(f) || corrected[f.Scale] || f.Status != pdf.StatusOK {
			continue
		}
		cands := byKey[hkey{f.Field, f.Entity, f.Months}]
		var exact, before, after []hval
		for _, h := range cands {
			if !h.ok {
				continue
			}
			switch {
			case h.end.Equal(f.PeriodEnd):
				exact = append(exact, h)
			case h.end.Before(f.PeriodEnd) && f.PeriodEnd.Sub(h.end) <= 200*24*time.Hour:
				before = append(before, h)
			case h.end.After(f.PeriodEnd) && h.end.Sub(f.PeriodEnd) <= 200*24*time.Hour:
				after = append(after, h)
			}
		}
		// The same period in other filings: a comparative is checked against the filing that
		// first reported it; a current figure needs two later filings that restate it.
		var originals, docs []float64
		for _, h := range exact {
			docs = append(docs, math.Abs(h.value))
			if h.end.Equal(h.docEnd) {
				originals = append(originals, math.Abs(h.value))
			}
		}
		var refs []float64
		switch {
		case f.Comparative && len(originals) > 0:
			refs = originals
		case !f.Comparative && len(docs) >= 2:
			refs = docs
		case len(exact) > 0 || !crossSample(f.Field):
			// Profit lines swing too much between quarters to judge from neighbours.
			continue
		case len(before) > 0 && len(after) > 0:
			// The nearest period on each side, which must agree with each other.
			nb, na := before[0], after[0]
			for _, h := range before {
				if h.end.After(nb.end) {
					nb = h
				}
			}
			for _, h := range after {
				if h.end.Before(na.end) {
					na = h
				}
			}
			refs = []float64{math.Abs(nb.value), math.Abs(na.value)}
			if r := refs[0] / refs[1]; r > 10 || r < 0.1 {
				continue
			}
		default:
			continue
		}
		off := true
		var logs []float64
		for _, r := range refs {
			l := math.Log10(math.Abs(f.Value) / r)
			logs = append(logs, l)
			if math.Abs(l) < 2.5 {
				off = false
			}
		}
		if off {
			f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("%.3g× the same quantity in the company's other filings (column, row or unit misread)", math.Pow(10, median(logs))))
		}
	}
	return out
}

// crossArbiter checks the group's current-period equity (P/B) or revenue (annualised revenue /
// market cap) against market capitalisation at the current and the corrected unit. It returns
// 1 when only the corrected unit is plausible, -1 when only the current one is, 0 otherwise.
func crossArbiter(facts []pdf.Fact, idx []int, q QuoteRef, factor float64) int {
	if q.MarketCap <= 0 {
		return 0
	}
	plausible := func(f *pdf.Fact, v float64) (bool, bool) {
		switch {
		case f.Field == pdf.FieldEquityParent || f.Field == pdf.FieldTotalEquity:
			if v <= 0 {
				return false, false
			}
			pb := q.MarketCap / v
			return pb >= 0.02 && pb <= 50, true
		case f.Field == pdf.FieldRevenue || f.Field == pdf.FieldGrossIncome:
			if v <= 0 {
				return false, false
			}
			r := annualise(v, f.Months) / q.MarketCap
			return r >= 1e-4 && r <= 100, true
		}
		return false, false
	}
	for _, i := range idx {
		f := &facts[i]
		if f.Comparative {
			continue
		}
		now, ok := plausible(f, f.Value)
		if !ok {
			continue
		}
		after, _ := plausible(f, f.Value*factor)
		switch {
		case after && !now:
			return 1
		case now && !after:
			return -1
		}
	}
	return 0
}

// restoreCrossPeriod undoes a cross-period correction recorded in checkNotes: it returns the
// value and scale the parser (or unit inference) had produced and the parser's unit note, if any.
func restoreCrossPeriod(value, scale float64, checkNotes string) (float64, float64, string, bool) {
	i := strings.Index(checkNotes, noteCrossPrefix)
	if i < 0 {
		return value, scale, "", false
	}
	rest := checkNotes[i+len(noteCrossPrefix):]
	parserNote := ""
	switch {
	case strings.Contains(rest, crossWasAssumed):
		parserNote = pdf.NoteUnitAssumed
	case strings.Contains(rest, crossWasBorrowed):
		parserNote = pdf.NoteUnitFromElsewhere
	}
	j := strings.Index(rest, " instead of ")
	if j < 0 {
		return value, scale, "", false
	}
	rest = rest[j+len(" instead of "):]
	for s, name := range unitNames {
		if strings.HasPrefix(rest, name+" (") {
			if scale > 0 && scale != s {
				value = math.Round(value/scale*s*100) / 100
			}
			return value, s, parserNote, true
		}
	}
	return value, scale, "", false
}
