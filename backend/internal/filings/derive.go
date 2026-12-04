package filings

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Valuation is the per-share picture derived from stored filing facts. Every number carries
// a basis string that says how it was computed; nil means "not available" with Reasons saying why.
type Valuation struct {
	Symbol       string     `json:"symbol"`
	Entity       string     `json:"entity,omitempty"` // group | company figures used
	EPSTTM       *float64   `json:"epsTtm,omitempty"`
	EPSBasis     string     `json:"epsBasis,omitempty"`
	EPSPeriodEnd *time.Time `json:"epsPeriodEnd,omitempty"`
	ProfitTTM    *float64   `json:"profitTtm,omitempty"` // attributable to owners, LKR
	NAVPS        *float64   `json:"navps,omitempty"`
	NAVBasis     string     `json:"navBasis,omitempty"`
	NAVAsOf      *time.Time `json:"navAsOf,omitempty"`
	ROE          *float64   `json:"roe,omitempty"` // percent
	ROEBasis     string     `json:"roeBasis,omitempty"`
	Unverified   bool       `json:"unverified,omitempty"` // some inputs are flagged needs_review
	Sources      []string   `json:"sources,omitempty"`    // source PDF URLs
	Reasons      []string   `json:"reasons,omitempty"`
	ComputedAt   time.Time  `json:"computedAt"`
}

// PE returns price / TTM EPS with its basis, or nil and the reason it is not meaningful.
func (v *Valuation) PE(price float64) (*float64, string) {
	if v == nil || v.EPSTTM == nil {
		return nil, "no trailing EPS from parsed filings"
	}
	if price <= 0 {
		return nil, "no price"
	}
	if *v.EPSTTM <= 0 {
		return nil, "negative trailing earnings (P/E not meaningful)"
	}
	pe := round(price/(*v.EPSTTM), 2)
	return &pe, "price ÷ TTM EPS (" + v.EPSBasis + ")"
}

// PB returns price / NAV per share with its basis, or nil and the reason.
func (v *Valuation) PB(price float64) (*float64, string) {
	if v == nil || v.NAVPS == nil {
		return nil, "no net asset value per share from parsed filings"
	}
	if price <= 0 {
		return nil, "no price"
	}
	if *v.NAVPS <= 0 {
		return nil, "non-positive net assets (P/B not meaningful)"
	}
	pb := round(price/(*v.NAVPS), 2)
	return &pb, "price ÷ NAV per share (" + v.NAVBasis + ")"
}

func round(v float64, dp int) float64 {
	p := math.Pow(10, float64(dp))
	return math.Round(v*p) / p
}

type point struct {
	value  float64
	src    string
	status string
}

// series is one field/entity: months -> period end (YYYY-MM-DD) -> value.
type series map[int]map[string]point

func (s series) get(months int, end time.Time) (point, bool) {
	m, ok := s[months]
	if !ok {
		return point{}, false
	}
	p, ok := m[end.Format("2006-01-02")]
	return p, ok
}

func (s series) ends(flowOnly bool) []time.Time {
	seen := map[string]time.Time{}
	for months, m := range s {
		if flowOnly && months == 0 {
			continue
		}
		for k := range m {
			t, _ := time.Parse("2006-01-02", k)
			seen[k] = t
		}
	}
	out := make([]time.Time, 0, len(seen))
	for _, t := range seen {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].After(out[j]) })
	return out
}

func statusRank(s string) int {
	switch s {
	case pdf.StatusRejected:
		return 2
	case pdf.StatusNeedsReview:
		return 1
	}
	return 0
}

// buildSeries picks, for every (months, period end), the best stored fact: verified first, then
// the most recently uploaded document (later filings carry restated comparatives), then the
// document in which the period is the current one.
func buildSeries(facts []db.FilingFact, field, entity string, lenient bool) series {
	type cand struct {
		f db.FilingFact
	}
	best := map[string]db.FilingFact{}
	for _, f := range facts {
		if f.Field != field || f.Entity != entity {
			continue
		}
		if f.Status == pdf.StatusRejected || (!lenient && f.Status != pdf.StatusOK) {
			continue
		}
		k := fmt.Sprintf("%d|%s", f.Months, f.PeriodEnd.Format("2006-01-02"))
		cur, ok := best[k]
		if !ok || better(f, cur) {
			best[k] = f
		}
	}
	out := series{}
	for _, f := range best {
		if out[f.Months] == nil {
			out[f.Months] = map[string]point{}
		}
		out[f.Months][f.PeriodEnd.Format("2006-01-02")] = point{value: f.Value, src: f.PDFURL, status: f.Status}
	}
	return out
}

func better(a, b db.FilingFact) bool {
	if ra, rb := statusRank(a.Status), statusRank(b.Status); ra != rb {
		return ra < rb
	}
	if a.UploadedDate != b.UploadedDate {
		return a.UploadedDate > b.UploadedDate
	}
	return !a.Comparative && b.Comparative
}

type ttmResult struct {
	value  float64
	end    time.Time
	basis  string
	srcs   []string
	review bool
}

func (r *ttmResult) add(ps ...point) {
	for _, p := range ps {
		r.srcs = append(r.srcs, p.src)
		if p.status != pdf.StatusOK {
			r.review = true
		}
	}
}

// cum returns the m-month figure ending at t: reported, or the (m+3)-month figure ending three
// months later minus that later quarter (e.g. 3M to Jun = 6M to Sep − 3M to Sep).
func (s series) cum(m int, t time.Time) (float64, []point, bool) {
	if p, ok := s.get(m, t); ok {
		return p.value, []point{p}, true
	}
	if m+3 > 12 {
		return 0, nil, false
	}
	next := pdf.AddMonthsEnd(t, 3)
	a, ok1 := s.get(m+3, next)
	q, ok2 := s.get(3, next)
	if ok1 && ok2 {
		return a.value - q.value, []point{a, q}, true
	}
	return 0, nil, false
}

// quarter returns the discrete three months ending at t (reported, or derived from cumulative figures).
func (s series) quarter(t time.Time) (float64, []point, bool) {
	if v, ps, ok := s.cum(3, t); ok {
		return v, ps, true
	}
	for _, m := range []int{6, 9, 12} {
		a, ok1 := s.get(m, t)
		if !ok1 {
			continue
		}
		if b, ps, ok2 := s.cum(m-3, pdf.AddMonthsEnd(t, -3)); ok2 {
			return a.value - b, append([]point{a}, ps...), true
		}
	}
	return 0, nil, false
}

// ttmAt computes trailing twelve months ending at end, trying (C) a reported 12-month figure,
// (B) YTD + last full year − prior-year YTD, then (A) the sum of four discrete quarters.
func (s series) ttmAt(end time.Time) (ttmResult, bool) {
	d := end.Format("2 Jan 2006")
	if p, ok := s.get(12, end); ok {
		r := ttmResult{value: p.value, end: end, basis: "reported 12 months to " + d}
		r.add(p)
		return r, true
	}
	for _, m := range []int{9, 6, 3} {
		ytd, ok1 := s.get(m, end)
		fy, ok2 := s.get(12, pdf.AddMonthsEnd(end, -m))
		prior, ok3 := s.get(m, pdf.AddMonthsEnd(end, -12))
		if ok1 && ok2 && ok3 {
			r := ttmResult{value: ytd.value + fy.value - prior.value, end: end,
				basis: fmt.Sprintf("%dM to %s + FY to %s − %dM to %s", m, d,
					pdf.AddMonthsEnd(end, -m).Format("Jan 2006"), m, pdf.AddMonthsEnd(end, -12).Format("Jan 2006"))}
			r.add(ytd, fy, prior)
			return r, true
		}
	}
	var sum float64
	r := ttmResult{end: end}
	for i := 0; i < 4; i++ {
		v, ps, ok := s.quarter(pdf.AddMonthsEnd(end, -3*i))
		if !ok {
			return ttmResult{}, false
		}
		sum += v
		r.add(ps...)
	}
	r.value = sum
	r.basis = "sum of 4 quarters to " + d
	return r, true
}

// ttm finds the most recent period end (within 18 months of today) with a computable TTM.
func (s series) ttm(today time.Time) (ttmResult, []string, bool) {
	ends := s.ends(true)
	if len(ends) == 0 {
		return ttmResult{}, nil, false
	}
	cutoff := pdf.AddMonthsEnd(today, -18)
	var notes []string
	for i, e := range ends {
		if e.Before(cutoff) {
			break
		}
		if r, ok := s.ttmAt(e); ok {
			if i > 0 {
				notes = append(notes, fmt.Sprintf("latest period %s lacks the comparatives for a TTM figure; using %s",
					ends[0].Format("2 Jan 2006"), e.Format("2 Jan 2006")))
			}
			return r, notes, true
		}
	}
	if ends[0].Before(cutoff) {
		return ttmResult{}, []string{"latest parsed period ends " + ends[0].Format("2 Jan 2006") + " (older than 18 months)"}, false
	}
	return ttmResult{}, []string{"not enough consecutive periods parsed for a trailing 12-month figure"}, false
}

// latestBalance returns the newest point-in-time value.
func (s series) latestBalance() (point, time.Time, bool) {
	m := s[0]
	var best time.Time
	var bp point
	found := false
	for k, p := range m {
		t, _ := time.Parse("2006-01-02", k)
		if !found || t.After(best) {
			best, bp, found = t, p, true
		}
	}
	return bp, best, found
}

func chooseEntity(facts []db.FilingFact) string {
	for _, f := range facts {
		if f.Entity == pdf.EntityGroup && (f.Field == pdf.FieldEPSBasic || f.Field == pdf.FieldProfitParent || f.Field == pdf.FieldProfit) &&
			f.Status != pdf.StatusRejected {
			return pdf.EntityGroup
		}
	}
	return pdf.EntityCompany
}

// Derive computes trailing valuations from a symbol's stored facts. shares is the total number of
// issued shares across share classes (0 disables the profit- and equity-based fallbacks).
func Derive(symbol string, facts []db.FilingFact, shares float64, today time.Time) *Valuation {
	v := &Valuation{Symbol: symbol, ComputedAt: time.Now().UTC()}
	if len(facts) == 0 {
		v.Reasons = append(v.Reasons, "no parsed filings stored")
		return v
	}
	v.Entity = chooseEntity(facts)
	srcSet := map[string]bool{}
	addSrc := func(ss ...string) {
		for _, s := range ss {
			if s != "" && !srcSet[s] {
				srcSet[s] = true
				v.Sources = append(v.Sources, s)
			}
		}
	}
	entityNote := ""
	if v.Entity == pdf.EntityCompany {
		entityNote = " (company figures)"
	}

	for _, lenient := range []bool{false, true} {
		suffix := ""
		if lenient {
			suffix = "; includes values flagged for review"
		}
		// ---- EPS ----
		if v.EPSTTM == nil {
			if r, notes, ok := buildSeries(facts, pdf.FieldEPSBasic, v.Entity, lenient).ttm(today); ok {
				val := round(r.value, 2)
				end := r.end
				v.EPSTTM, v.EPSPeriodEnd = &val, &end
				v.EPSBasis = "basic EPS, " + r.basis + entityNote + suffix
				v.Unverified = v.Unverified || r.review
				addSrc(r.srcs...)
				v.Reasons = append(v.Reasons, notes...)
			} else if shares > 0 {
				ps := buildSeries(facts, pdf.FieldProfitParent, v.Entity, lenient)
				label := "profit attributable to owners"
				if len(ps) == 0 {
					ps, label = buildSeries(facts, pdf.FieldProfit, v.Entity, lenient), "profit for the period"
				}
				if pr, _, ok := ps.ttm(today); ok {
					val := round(pr.value/shares, 2)
					end := pr.end
					v.EPSTTM, v.EPSPeriodEnd = &val, &end
					v.EPSBasis = "TTM " + label + " ÷ issued shares, " + pr.basis + entityNote + suffix
					v.Unverified = v.Unverified || pr.review
					addSrc(pr.srcs...)
				} else if lenient {
					v.Reasons = append(v.Reasons, notes...)
				}
			} else if lenient {
				v.Reasons = append(v.Reasons, notes...)
			}
		}

		// ---- Profit TTM and ROE ----
		if v.ROE == nil {
			ps := buildSeries(facts, pdf.FieldProfitParent, v.Entity, lenient)
			plabel := "profit attributable to owners"
			if len(ps) == 0 {
				ps, plabel = buildSeries(facts, pdf.FieldProfit, v.Entity, lenient), "profit for the period"
			}
			eq := buildSeries(facts, pdf.FieldEquityParent, v.Entity, lenient)
			elabel := "equity attributable to owners"
			if len(eq[0]) == 0 {
				eq, elabel = buildSeries(facts, pdf.FieldTotalEquity, v.Entity, lenient), "total equity"
			}
			var profit float64
			var pbasis string
			var pend time.Time
			var psrcs []string
			review := false
			have := false
			if pr, _, ok := ps.ttm(today); ok {
				profit, pbasis, pend, psrcs, review, have = pr.value, "TTM "+plabel+" ("+pr.basis+")", pr.end, pr.srcs, pr.review, true
				if v.ProfitTTM == nil {
					p := round(pr.value, 0)
					v.ProfitTTM = &p
				}
			} else if ends := ps.ends(true); len(ends) > 0 && !ends[0].Before(pdf.AddMonthsEnd(today, -18)) {
				// Annualise the latest cumulative period.
				for _, m := range []int{12, 9, 6, 3} {
					if p, ok := ps.get(m, ends[0]); ok {
						profit = annualise(p.value, m)
						pbasis = fmt.Sprintf("%s for %dM to %s, annualised", plabel, m, ends[0].Format("2 Jan 2006"))
						pend, psrcs, review, have = ends[0], []string{p.src}, p.status != pdf.StatusOK, true
						break
					}
				}
			}
			if have {
				e1, ok1 := eq.get(0, pend)
				if !ok1 {
					// Fall back to the newest balance on or before the profit period end.
					var bestT time.Time
					for k, p := range eq[0] {
						t, _ := time.Parse("2006-01-02", k)
						if !t.After(pend) && (bestT.IsZero() || t.After(bestT)) {
							bestT, e1, ok1 = t, p, true
						}
					}
				}
				if ok1 {
					avg := e1.value
					ebasis := elabel + " at period end"
					// Opening equity is averaged in only when it is plausibly the same quantity
					// (a stray comparative from a note would otherwise distort ROE).
					if e0, ok := eq.get(0, pdf.AddMonthsEnd(pend, -12)); ok && e0.value > 0 && e1.value > 0 &&
						e0.value/e1.value > 0.5 && e0.value/e1.value < 2 {
						avg = (e1.value + e0.value) / 2
						ebasis = "average " + elabel + " (opening and closing)"
						psrcs = append(psrcs, e0.src)
					}
					if avg > 0 {
						roe := round(profit/avg*100, 2)
						v.ROE = &roe
						v.ROEBasis = pbasis + " ÷ " + ebasis + entityNote + suffix
						v.Unverified = v.Unverified || review || e1.status != pdf.StatusOK
						addSrc(append(psrcs, e1.src)...)
					} else if lenient {
						v.Reasons = append(v.Reasons, "non-positive equity; ROE not meaningful")
					}
				}
			}
		}

		// ---- NAV per share ----
		if v.NAVPS == nil {
			nav := buildSeries(facts, pdf.FieldNAVPS, v.Entity, lenient)
			np, nt, nok := nav.latestBalance()
			eq := buildSeries(facts, pdf.FieldEquityParent, v.Entity, lenient)
			elabel := "equity attributable to owners"
			if len(eq[0]) == 0 {
				eq, elabel = buildSeries(facts, pdf.FieldTotalEquity, v.Entity, lenient), "total equity"
			}
			ep, et, eok := eq.latestBalance()
			switch {
			case nok && (!eok || shares <= 0 || !et.After(nt)):
				val := round(np.value, 2)
				v.NAVPS, v.NAVAsOf = &val, &nt
				v.NAVBasis = "reported net assets per share at " + nt.Format("2 Jan 2006") + entityNote + suffix
				v.Unverified = v.Unverified || np.status != pdf.StatusOK
				addSrc(np.src)
			case eok && shares > 0:
				val := round(ep.value/shares, 2)
				v.NAVPS, v.NAVAsOf = &val, &et
				v.NAVBasis = elabel + " at " + et.Format("2 Jan 2006") + " ÷ current issued shares" + entityNote + suffix
				v.Unverified = v.Unverified || ep.status != pdf.StatusOK
				addSrc(ep.src)
			}
		}
	}

	if v.EPSTTM == nil {
		v.Reasons = append(v.Reasons, "trailing EPS unavailable")
	}
	if v.NAVPS == nil {
		v.Reasons = append(v.Reasons, "NAV per share unavailable")
	}
	if v.EPSPeriodEnd != nil && today.Sub(*v.EPSPeriodEnd) > 270*24*time.Hour {
		v.Reasons = append(v.Reasons, "latest earnings period ends "+v.EPSPeriodEnd.Format("2 Jan 2006")+" (more than 9 months ago)")
	}
	return v
}
