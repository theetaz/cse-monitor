package filings

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Financial series (work items F1, F2, F12): discrete quarters, trailing twelve months and fiscal
// years built from stored filing facts. Values flagged for review are included and listed in
// Flagged; values computed from cumulative figures (6M − 3M and so on) are listed in Derived.
// A metric absent from Values is unavailable (shown as n/a).

// Metric keys used in PeriodRow maps.
const (
	MRevenue          = "revenue"
	MGrossProfit      = "grossProfit"
	MOperatingProfit  = "operatingProfit"
	MPBT              = "pbt"
	MPAT              = "pat"       // profit for the period (incl. non-controlling interest)
	MPATOwners        = "patOwners" // attributable to owners of the parent
	MEPS              = "eps"
	MNAVPS            = "navps"
	MROE              = "roe" // percent, TTM profit to owners ÷ average owners' equity
	MROA              = "roa" // percent, TTM profit ÷ average total assets
	MGrossMargin      = "grossMargin"
	MOperatingMargin  = "operatingMargin"
	MNetMargin        = "netMargin"
	MCFO              = "cfo"
	MCFI              = "cfi"
	MCFF              = "cff"
	MCapex            = "capex" // purchases of PPE and intangibles, as a positive outflow
	MFCF              = "fcf"   // CFO − capex
	MTotalAssets      = "totalAssets"
	MEquity           = "equity" // owners' equity (total equity when owners' is not printed)
	MTotalLiabilities = "totalLiabilities"
	MCurrentAssets    = "currentAssets"
	MCurrentLiabs     = "currentLiabilities"
	MInventories      = "inventories"
	MCash             = "cash"
	MFinanceCost      = "financeCost" // positive expense
	MNetInterest      = "netInterestIncome"
	MInterestIncome   = "interestIncome"
	MInterestExpense  = "interestExpense"
	MTotalOpIncome    = "totalOperatingIncome"
	MOpExpenses       = "operatingExpenses"
	MLoans            = "loans"
	MDeposits         = "deposits"
	MGWP              = "gwp"
	MNEP              = "netEarnedPremium"
)

// PeriodRow is one period of the financial series.
type PeriodRow struct {
	PeriodEnd  string             `json:"periodEnd"`
	Months     int                `json:"months"` // 3 = discrete quarter, 12 = year or TTM
	Label      string             `json:"label"`
	FiscalYear string             `json:"fiscalYear"`
	Values     map[string]float64 `json:"values"`
	TTM        map[string]float64 `json:"ttm,omitempty"` // trailing twelve months ending this quarter
	YoY        map[string]float64 `json:"yoy,omitempty"` // percent change vs the same period a year earlier
	QoQ        map[string]float64 `json:"qoq,omitempty"` // percent change vs the previous quarter
	Basis      map[string]string  `json:"basis,omitempty"`
	Derived    []string           `json:"derived,omitempty"`
	Flagged    []string           `json:"flagged,omitempty"`
}

// Financials is the full series of one issuer.
type Financials struct {
	Symbol       string      `json:"symbol"`
	Entity       string      `json:"entity"` // group | company
	Layout       string      `json:"layout"` // corporate | bank | insurance (from the filings)
	FYEMonth     int         `json:"fyeMonth"`
	RevenueLabel string      `json:"revenueLabel"`
	RevenueField string      `json:"revenueField"`
	Quarters     []PeriodRow `json:"quarters"` // newest first
	TTM          *PeriodRow  `json:"ttm,omitempty"`
	Annual       []PeriodRow `json:"annual"` // newest first
	Coverage     Coverage    `json:"coverage"`
	Sources      []string    `json:"sources,omitempty"`
	Notes        []string    `json:"notes,omitempty"`

	// sources of the TTM inputs, kept for the ratio library
	series map[string]series
	shares float64
}

// Coverage says which periods the series span.
type Coverage struct {
	Quarters      int      `json:"quarters"`
	Years         []string `json:"years"` // fiscal-year labels with annual figures, newest first
	FirstPeriod   string   `json:"firstPeriod,omitempty"`
	LastPeriod    string   `json:"lastPeriod,omitempty"`
	Documents     int      `json:"documents"`
	CashFlowYears int      `json:"cashFlowYears"`
}

// metricSource maps a metric to the stored fields that can supply it, in order of preference.
type metricSource struct {
	key    string
	fields []string
	label  string
}

var flowMetrics = []metricSource{
	{MGrossProfit, []string{pdf.FieldGrossProfit}, "gross profit"},
	{MOperatingProfit, []string{pdf.FieldOperatingProfit}, "operating profit"},
	{MPBT, []string{pdf.FieldPBT}, "profit before tax"},
	{MPAT, []string{pdf.FieldProfit}, "profit for the period"},
	{MPATOwners, []string{pdf.FieldProfitParent, pdf.FieldProfit}, "profit attributable to owners"},
	{MEPS, []string{pdf.FieldEPSBasic}, "basic EPS"},
	{MCFO, []string{pdf.FieldCFO}, "net cash from operating activities"},
	{MCFI, []string{pdf.FieldCFI}, "net cash from investing activities"},
	{MCFF, []string{pdf.FieldCFF}, "net cash from financing activities"},
	{MFinanceCost, []string{pdf.FieldFinanceCost}, "finance cost"},
	{MNetInterest, []string{pdf.FieldNetInterest}, "net interest income"},
	{MInterestIncome, []string{pdf.FieldInterestIncome}, "interest income"},
	{MInterestExpense, []string{pdf.FieldInterestExpense}, "interest expense"},
	{MTotalOpIncome, []string{pdf.FieldTotalOpIncome}, "total operating income"},
	{MOpExpenses, []string{pdf.FieldOperatingExpenses}, "operating expenses"},
	{MGWP, []string{pdf.FieldGWP}, "gross written premium"},
	{MNEP, []string{pdf.FieldNetEarnedPremium}, "net earned premium"},
}

var balanceMetrics = []metricSource{
	{MNAVPS, []string{pdf.FieldNAVPS}, "net assets per share"},
	{MEquity, []string{pdf.FieldEquityParent, pdf.FieldTotalEquity}, "owners' equity"},
	{MTotalAssets, []string{pdf.FieldTotalAssets}, "total assets"},
	{MTotalLiabilities, []string{pdf.FieldTotalLiabilities}, "total liabilities"},
	{MCurrentAssets, []string{pdf.FieldCurrentAssets}, "current assets"},
	{MCurrentLiabs, []string{pdf.FieldCurrentLiabilities}, "current liabilities"},
	{MInventories, []string{pdf.FieldInventories}, "inventories"},
	{MCash, []string{pdf.FieldCash}, "cash and cash equivalents"},
	{MLoans, []string{pdf.FieldLoansToCustomers}, "loans to customers"},
	{MDeposits, []string{pdf.FieldCustomerDeposits}, "customer deposits"},
}

// expenseMetric reports metrics printed with either sign that are shown as positive costs.
func expenseMetric(k string) bool {
	return k == MFinanceCost || k == MInterestExpense || k == MOpExpenses
}

// revenueFieldsFor lists the top-line fields for a filing layout, in order of preference.
func revenueFieldsFor(layout string) []struct{ field, label string } {
	switch layout {
	case "bank":
		return []struct{ field, label string }{{pdf.FieldGrossIncome, "Gross income"}, {pdf.FieldRevenue, "Revenue"}, {pdf.FieldInterestIncome, "Interest income"}}
	case "insurance":
		return []struct{ field, label string }{{pdf.FieldGWP, "Gross written premium"}, {pdf.FieldRevenue, "Insurance revenue"}, {pdf.FieldNetEarnedPremium, "Net earned premium"}}
	}
	return []struct{ field, label string }{{pdf.FieldRevenue, "Revenue"}, {pdf.FieldGrossIncome, "Gross income"}}
}

// FiscalYearEnd returns the month-end that closes the fiscal year containing t.
func FiscalYearEnd(t time.Time, fye time.Month) time.Time {
	e := time.Date(t.Year(), fye+1, 0, 0, 0, 0, 0, time.UTC)
	if e.Before(t) {
		e = time.Date(t.Year()+1, fye+1, 0, 0, 0, 0, 0, time.UTC)
	}
	return e
}

// FiscalYearLabel names the fiscal year ending at fyEnd: "FY2025/26", or "FY2025" for December.
func FiscalYearLabel(fyEnd time.Time) string {
	if fyEnd.Month() == time.December {
		return fmt.Sprintf("FY%d", fyEnd.Year())
	}
	return fmt.Sprintf("FY%d/%02d", fyEnd.Year()-1, fyEnd.Year()%100)
}

// quarterOfFY returns 1–4 for a quarter ending at t in a fiscal year ending in month fye.
func quarterOfFY(t time.Time, fye time.Month) int {
	return ((int(t.Month())-int(fye)-1+24)%12)/3 + 1
}

// InferFYEMonth picks the fiscal year end from the documents (most common non-zero), else from
// the 12-month facts, else 0.
func InferFYEMonth(docs []db.FilingDocument, facts []db.FilingFact) time.Month {
	votes := map[int]int{}
	for _, d := range docs {
		if d.FYEMonth > 0 && d.FYEMonth <= 12 {
			votes[d.FYEMonth]++
		}
	}
	if len(votes) == 0 {
		for _, f := range facts {
			if f.Months == 12 && f.PeriodEnd.Day() >= 28 {
				votes[int(f.PeriodEnd.Month())]++
			}
		}
	}
	best, n := 0, 0
	for m, c := range votes {
		if c > n || (c == n && m < best) {
			best, n = m, c
		}
	}
	return time.Month(best)
}

// LayoutOf returns the most common document layout (corporate when none is stored).
func LayoutOf(docs []db.FilingDocument) string {
	votes := map[string]int{}
	for _, d := range docs {
		if d.Layout != "" {
			votes[d.Layout]++
		}
	}
	best, n := "corporate", 0
	for l, c := range votes {
		if c > n || (c == n && l < best) {
			best, n = l, c
		}
	}
	return best
}

func pct(a, b float64) (float64, bool) {
	if b == 0 || math.IsNaN(a) || math.IsNaN(b) {
		return 0, false
	}
	return round((a-b)/math.Abs(b)*100, 2), true
}

func addUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// pointsFlagged reports whether any input was flagged for review.
func pointsFlagged(ps []point) bool {
	for _, p := range ps {
		if p.status != pdf.StatusOK {
			return true
		}
	}
	return false
}

// BuildFinancials turns stored facts into quarterly, TTM and annual series. shares is the current
// number of issued ordinary shares (used only to derive NAV per share when it is not printed).
func BuildFinancials(symbol string, docs []db.FilingDocument, facts []db.FilingFact, shares float64, today time.Time) *Financials {
	out := &Financials{Symbol: symbol, Quarters: []PeriodRow{}, Annual: []PeriodRow{}, series: map[string]series{}, shares: shares}
	out.Layout = LayoutOf(docs)
	out.Coverage.Documents = len(docs)
	fye := InferFYEMonth(docs, facts)
	out.FYEMonth = int(fye)
	if len(facts) == 0 {
		out.Notes = append(out.Notes, "no parsed filings stored")
		return out
	}
	out.Entity = chooseEntity(facts)
	if fye == 0 {
		out.Notes = append(out.Notes, "fiscal year end unknown: quarters, TTM and annual figures cannot be aligned")
		return out
	}

	srcSet := map[string]bool{}
	pick := func(fields []string) (series, string) {
		for _, f := range fields {
			s := buildSeries(facts, f, out.Entity, true)
			if len(s) > 0 {
				return s, f
			}
		}
		return series{}, ""
	}
	labels := map[string]string{}
	for _, rf := range revenueFieldsFor(out.Layout) {
		if s := buildSeries(facts, rf.field, out.Entity, true); len(s) > 0 {
			out.series[MRevenue] = s
			out.RevenueField, out.RevenueLabel = rf.field, rf.label
			labels[MRevenue] = rf.label
			break
		}
	}
	for _, m := range append(append([]metricSource{}, flowMetrics...), balanceMetrics...) {
		if s, f := pick(m.fields); f != "" {
			out.series[m.key] = s
			labels[m.key] = m.label
			if m.key == MPATOwners && f == pdf.FieldProfit {
				labels[m.key] = "profit for the period (no attributable line printed)"
			}
			if m.key == MEquity && f == pdf.FieldTotalEquity {
				labels[m.key] = "total equity (no owners' line printed)"
			}
		}
	}
	capexPPE := buildSeries(facts, pdf.FieldCapexPPE, out.Entity, true)
	capexInt := buildSeries(facts, pdf.FieldCapexIntangible, out.Entity, true)

	// Quarter ends: every flow period end aligned with the fiscal quarters.
	endSet := map[string]time.Time{}
	for key, s := range out.series {
		flow := true
		for _, b := range balanceMetrics {
			if b.key == key {
				flow = false
			}
		}
		for _, e := range s.ends(flow) {
			if (int(e.Month())-int(fye)+12)%3 == 0 && e.Day() >= 28 {
				endSet[e.Format("2006-01-02")] = e
			}
		}
	}
	var ends []time.Time
	for _, e := range endSet {
		ends = append(ends, e)
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i].After(ends[j]) })

	// value of a flow metric over the discrete quarter ending at t
	quarterVal := func(key string, t time.Time) (float64, []point, bool) {
		switch key {
		case MCapex:
			return capexAt(capexPPE, capexInt, func(s series) (float64, []point, bool) { return s.quarter(t) })
		case MFCF:
			cfo, ps1, ok1 := out.series[MCFO].quarter(t)
			cx, ps2, ok2 := capexAt(capexPPE, capexInt, func(s series) (float64, []point, bool) { return s.quarter(t) })
			if !ok1 || !ok2 {
				return 0, nil, false
			}
			return cfo - cx, append(ps1, ps2...), true
		}
		s, ok := out.series[key]
		if !ok {
			return 0, nil, false
		}
		v, ps, ok := s.quarter(t)
		if ok && expenseMetric(key) {
			v = math.Abs(v)
		}
		return v, ps, ok
	}
	ttmVal := func(key string, t time.Time) (ttmResult, bool) {
		switch key {
		case MCapex:
			return capexTTM(capexPPE, capexInt, t)
		case MFCF:
			cfo, ok1 := out.series[MCFO].ttmAt(t)
			cx, ok2 := capexTTM(capexPPE, capexInt, t)
			if !ok1 || !ok2 {
				return ttmResult{}, false
			}
			r := ttmResult{value: cfo.value - cx.value, end: t, basis: "CFO (" + cfo.basis + ") − capex (" + cx.basis + ")",
				srcs: append(cfo.srcs, cx.srcs...), review: cfo.review || cx.review}
			return r, true
		}
		s, ok := out.series[key]
		if !ok {
			return ttmResult{}, false
		}
		r, ok := s.ttmAt(t)
		if ok && expenseMetric(key) {
			r.value = math.Abs(r.value)
		}
		return r, ok
	}
	balanceVal := func(key string, t time.Time) (point, bool) {
		s, ok := out.series[key]
		if !ok {
			return point{}, false
		}
		return s.get(0, t)
	}
	flowKeys := []string{MRevenue}
	for _, m := range flowMetrics {
		flowKeys = append(flowKeys, m.key)
	}
	flowKeys = append(flowKeys, MCapex, MFCF)
	balanceKeys := []string{}
	for _, m := range balanceMetrics {
		balanceKeys = append(balanceKeys, m.key)
	}

	// ratiosAt fills margins and TTM returns on a row.
	fillDerived := func(r *PeriodRow, flows map[string]float64, t time.Time, ttm map[string]float64) {
		if rev, ok := flows[MRevenue]; ok && rev > 0 {
			if gp, ok := flows[MGrossProfit]; ok {
				r.Values[MGrossMargin] = round(gp/rev*100, 2)
			}
			if op, ok := flows[MOperatingProfit]; ok {
				r.Values[MOperatingMargin] = round(op/rev*100, 2)
			}
			if np, ok := flows[MPAT]; ok {
				r.Values[MNetMargin] = round(np/rev*100, 2)
			}
		}
		// Returns on a trailing basis: TTM profit over average balance (opening = a year earlier).
		if p, ok := ttm[MPATOwners]; ok {
			if e1, ok := balanceVal(MEquity, t); ok {
				avg := e1.value
				if e0, ok := balanceVal(MEquity, pdf.AddMonthsEnd(t, -12)); ok && e0.value > 0 && e1.value > 0 && e0.value/e1.value > 0.5 && e0.value/e1.value < 2 {
					avg = (e0.value + e1.value) / 2
				}
				if avg > 0 {
					r.Values[MROE] = round(p/avg*100, 2)
				}
			}
		}
		if p, ok := ttm[MPAT]; ok {
			if a1, ok := balanceVal(MTotalAssets, t); ok {
				avg := a1.value
				if a0, ok := balanceVal(MTotalAssets, pdf.AddMonthsEnd(t, -12)); ok && a0.value > 0 && a0.value/a1.value > 0.5 && a0.value/a1.value < 2 {
					avg = (a0.value + a1.value) / 2
				}
				if avg > 0 {
					r.Values[MROA] = round(p/avg*100, 2)
				}
			}
		}
	}
	addBalances := func(r *PeriodRow, t time.Time) {
		for _, k := range balanceKeys {
			if p, ok := balanceVal(k, t); ok {
				r.Values[k] = p.value
				if p.status != pdf.StatusOK {
					r.Flagged = addUnique(r.Flagged, k)
				}
				srcSet[p.src] = true
			}
		}
		if _, ok := r.Values[MNAVPS]; !ok && shares > 0 {
			if e, ok := r.Values[MEquity]; ok {
				if v, nonzero := roundPerShare(e / shares); nonzero {
					r.Values[MNAVPS] = v
					r.Derived = addUnique(r.Derived, MNAVPS)
					if r.Basis == nil {
						r.Basis = map[string]string{}
					}
					r.Basis[MNAVPS] = labels[MEquity] + " ÷ current issued shares (no NAV per share printed)"
				}
			}
		}
	}

	// ---- quarters ----
	for _, t := range ends {
		fyEnd := FiscalYearEnd(t, fye)
		r := PeriodRow{
			PeriodEnd: t.Format("2006-01-02"), Months: 3,
			Label:      fmt.Sprintf("Q%d %s", quarterOfFY(t, fye), FiscalYearLabel(fyEnd)),
			FiscalYear: FiscalYearLabel(fyEnd),
			Values:     map[string]float64{}, TTM: map[string]float64{},
		}
		flows := map[string]float64{}
		for _, k := range flowKeys {
			v, ps, ok := quarterVal(k, t)
			if !ok {
				continue
			}
			if k == MEPS {
				v, _ = roundPerShare(v)
			}
			r.Values[k], flows[k] = v, v
			if len(ps) > 1 {
				r.Derived = addUnique(r.Derived, k)
			}
			if pointsFlagged(ps) {
				r.Flagged = addUnique(r.Flagged, k)
			}
			for _, p := range ps {
				srcSet[p.src] = true
			}
		}
		for _, k := range flowKeys {
			if tr, ok := ttmVal(k, t); ok {
				v := tr.value
				if k == MEPS {
					v, _ = roundPerShare(v)
				}
				r.TTM[k] = v
			}
		}
		addBalances(&r, t)
		fillDerived(&r, flows, t, r.TTM)
		if len(r.Values) == 0 {
			continue
		}
		out.Quarters = append(out.Quarters, r)
	}
	// YoY and QoQ on discrete quarters (and balances a year / a quarter earlier).
	byEnd := map[string]*PeriodRow{}
	for i := range out.Quarters {
		byEnd[out.Quarters[i].PeriodEnd] = &out.Quarters[i]
	}
	for i := range out.Quarters {
		r := &out.Quarters[i]
		t, _ := time.Parse("2006-01-02", r.PeriodEnd)
		r.YoY, r.QoQ = map[string]float64{}, map[string]float64{}
		if p := byEnd[pdf.AddMonthsEnd(t, -12).Format("2006-01-02")]; p != nil {
			for k, v := range r.Values {
				if pv, ok := p.Values[k]; ok && !ratioMetric(k) {
					if c, ok := pct(v, pv); ok {
						r.YoY[k] = c
					}
				}
			}
		}
		if p := byEnd[pdf.AddMonthsEnd(t, -3).Format("2006-01-02")]; p != nil {
			for k, v := range r.Values {
				if pv, ok := p.Values[k]; ok && !ratioMetric(k) {
					if c, ok := pct(v, pv); ok {
						r.QoQ[k] = c
					}
				}
			}
		}
	}
	// Keep at most 12 quarters.
	if len(out.Quarters) > 12 {
		out.Quarters = out.Quarters[:12]
	}

	// ---- TTM at the latest quarter with trailing profit or revenue ----
	cutoff := pdf.AddMonthsEnd(today, -18)
	for _, t := range ends {
		if t.Before(cutoff) {
			break
		}
		r := PeriodRow{PeriodEnd: t.Format("2006-01-02"), Months: 12, Label: "TTM to " + t.Format("Jan 2006"),
			FiscalYear: FiscalYearLabel(FiscalYearEnd(t, fye)), Values: map[string]float64{}, Basis: map[string]string{}}
		for _, k := range flowKeys {
			tr, ok := ttmVal(k, t)
			if !ok {
				continue
			}
			v := tr.value
			if k == MEPS {
				v, _ = roundPerShare(v)
			}
			r.Values[k] = v
			r.Basis[k] = labels[k] + ": " + tr.basis
			if k == MCapex || k == MFCF {
				r.Basis[k] = tr.basis
			}
			if tr.review {
				r.Flagged = addUnique(r.Flagged, k)
			}
			for _, s := range tr.srcs {
				srcSet[s] = true
			}
		}
		if _, ok := r.Values[MPATOwners]; !ok {
			if _, ok := r.Values[MRevenue]; !ok {
				continue
			}
		}
		addBalances(&r, t)
		ttmCopy := map[string]float64{}
		for k, v := range r.Values {
			ttmCopy[k] = v
		}
		fillDerived(&r, ttmCopy, t, ttmCopy)
		out.TTM = &r
		break
	}
	if out.TTM == nil {
		out.Notes = append(out.Notes, "no trailing twelve-month figures: not enough consecutive periods parsed in the last 18 months")
	}

	// ---- fiscal years ----
	var fyEnds []time.Time
	seenFY := map[string]bool{}
	for _, e := range ends {
		if e.Month() == fye && !seenFY[e.Format("2006-01-02")] {
			seenFY[e.Format("2006-01-02")] = true
			fyEnds = append(fyEnds, e)
		}
	}
	for _, t := range fyEnds {
		r := PeriodRow{PeriodEnd: t.Format("2006-01-02"), Months: 12, Label: FiscalYearLabel(t), FiscalYear: FiscalYearLabel(t),
			Values: map[string]float64{}, Basis: map[string]string{}}
		flows := map[string]float64{}
		for _, k := range flowKeys {
			tr, ok := ttmVal(k, t)
			if !ok {
				continue
			}
			v := tr.value
			if k == MEPS {
				v, _ = roundPerShare(v)
			}
			r.Values[k], flows[k] = v, v
			if len(tr.srcs) > 1 {
				r.Derived = addUnique(r.Derived, k)
				r.Basis[k] = tr.basis
			}
			if tr.review {
				r.Flagged = addUnique(r.Flagged, k)
			}
			for _, s := range tr.srcs {
				srcSet[s] = true
			}
		}
		if len(flows) == 0 {
			continue
		}
		addBalances(&r, t)
		fillDerived(&r, flows, t, flows)
		if len(r.Basis) == 0 {
			r.Basis = nil
		}
		out.Annual = append(out.Annual, r)
		out.Coverage.Years = append(out.Coverage.Years, r.Label)
		if _, ok := r.Values[MCFO]; ok {
			out.Coverage.CashFlowYears++
		}
	}
	for i := range out.Annual {
		r := &out.Annual[i]
		if i+1 < len(out.Annual) {
			p := out.Annual[i+1]
			t, _ := time.Parse("2006-01-02", r.PeriodEnd)
			if p.PeriodEnd != pdf.AddMonthsEnd(t, -12).Format("2006-01-02") {
				continue
			}
			r.YoY = map[string]float64{}
			for k, v := range r.Values {
				if pv, ok := p.Values[k]; ok && !ratioMetric(k) {
					if c, ok := pct(v, pv); ok {
						r.YoY[k] = c
					}
				}
			}
		}
	}

	out.Coverage.Quarters = len(out.Quarters)
	if len(out.Quarters) > 0 {
		out.Coverage.LastPeriod = out.Quarters[0].PeriodEnd
		out.Coverage.FirstPeriod = out.Quarters[len(out.Quarters)-1].PeriodEnd
	}
	for s := range srcSet {
		if s != "" {
			out.Sources = append(out.Sources, s)
		}
	}
	sort.Strings(out.Sources)
	if out.Entity == pdf.EntityCompany {
		out.Notes = append(out.Notes, "company (not consolidated group) figures: no group statements parsed")
	}
	if _, ok := out.series[MCFO]; !ok {
		out.Notes = append(out.Notes, "no cash flow statement parsed yet (filings parsed before parser version 6 are re-read by the next filings sync)")
	}
	return out
}

// ratioMetric reports metrics that are themselves percentages (change in a ratio is not a % change).
func ratioMetric(k string) bool {
	switch k {
	case MROE, MROA, MGrossMargin, MOperatingMargin, MNetMargin:
		return true
	}
	return false
}

// capexAt adds PPE and intangible purchases (printed negative) as a positive outflow. PPE is
// required; intangibles are added when printed for the same period.
func capexAt(ppe, intang series, f func(series) (float64, []point, bool)) (float64, []point, bool) {
	a, ps, ok := f(ppe)
	if !ok {
		return 0, nil, false
	}
	v := math.Abs(a)
	if b, ps2, ok := f(intang); ok {
		v += math.Abs(b)
		ps = append(ps, ps2...)
	}
	return v, ps, true
}

func capexTTM(ppe, intang series, t time.Time) (ttmResult, bool) {
	a, ok := ppe.ttmAt(t)
	if !ok {
		return ttmResult{}, false
	}
	r := ttmResult{value: math.Abs(a.value), end: t, basis: "PPE purchases " + a.basis, srcs: a.srcs, review: a.review}
	if b, ok := intang.ttmAt(t); ok {
		r.value += math.Abs(b.value)
		r.basis += " + intangible purchases"
		r.srcs = append(r.srcs, b.srcs...)
		r.review = r.review || b.review
	}
	return r, true
}
