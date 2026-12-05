package filings

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Valuation models (work items F9, F10, F11). These are textbook heuristics computed from parsed
// filings and live market data; they are not signals or advice. Every model returns its formula
// and inputs, and nil values with reasons when an input is missing.

// RiskFree is the CBSL rate used as the risk-free rate.
type RiskFree struct {
	Pct   *float64 `json:"pct"`
	Label string   `json:"label,omitempty"` // e.g. "12-month Treasury bill"
	Basis string   `json:"basis,omitempty"`
	AsOf  string   `json:"asOf,omitempty"`
}

// GrowthEstimate is a historical growth rate used as a default model input.
type GrowthEstimate struct {
	Pct   float64  `json:"pct"`
	Basis string   `json:"basis"`
	Raw   *float64 `json:"raw,omitempty"` // before clamping
}

// Clamp bounds for default growth inputs (percent a year). Historical growth from one or two
// years of filings is noisy; the defaults stay in a range a reader can sensibly edit from.
const (
	minDefaultGrowth = 0.0
	maxDefaultGrowth = 15.0
)

// HistoricalGrowth estimates EPS growth from the annual series (CAGR between the oldest and newest
// positive fiscal-year EPS), else TTM EPS a year apart, clamped to 0–15 %.
func (f *Financials) HistoricalGrowth() GrowthEstimate {
	var pts []struct {
		label string
		eps   float64
		end   time.Time
	}
	for _, r := range f.Annual {
		if v, ok := r.Values[MEPS]; ok {
			t, _ := time.Parse("2006-01-02", r.PeriodEnd)
			pts = append(pts, struct {
				label string
				eps   float64
				end   time.Time
			}{r.Label, v, t})
		}
	}
	clamp := func(g float64, basis string) GrowthEstimate {
		raw := round(g, 2)
		c := math.Max(minDefaultGrowth, math.Min(maxDefaultGrowth, raw))
		if c != raw {
			basis += fmt.Sprintf("; %.1f%% clamped to %.0f–%.0f%%", raw, minDefaultGrowth, maxDefaultGrowth)
		}
		return GrowthEstimate{Pct: round(c, 2), Basis: basis, Raw: &raw}
	}
	if len(pts) >= 2 {
		newest, oldest := pts[0], pts[len(pts)-1]
		years := float64(pdf.MonthsBetween(oldest.end, newest.end)) / 12
		if newest.eps > 0 && oldest.eps > 0 && years >= 1 {
			g := (math.Pow(newest.eps/oldest.eps, 1/years) - 1) * 100
			return clamp(g, fmt.Sprintf("EPS CAGR %s → %s (%.2f → %.2f)", oldest.label, newest.label, oldest.eps, newest.eps))
		}
	}
	if f.TTM != nil {
		if cur, ok := f.TTM.Values[MEPS]; ok {
			end, _ := time.Parse("2006-01-02", f.TTM.PeriodEnd)
			if s, ok := f.series[MEPS]; ok {
				if prev, ok := s.ttmAt(pdf.AddMonthsEnd(end, -12)); ok && prev.value > 0 && cur > 0 {
					return clamp((cur/prev.value-1)*100, fmt.Sprintf("TTM EPS growth over one year (%.2f → %.2f)", prev.value, cur))
				}
			}
		}
	}
	return GrowthEstimate{Pct: 0, Basis: "no positive EPS history a year or more apart; zero growth assumed"}
}

// ---- Graham (F9) ----

// GrahamView holds the Graham number and the revised Graham formula.
type GrahamView struct {
	EPS                 *float64       `json:"eps"`
	NAVPS               *float64       `json:"navps"`
	Price               *float64       `json:"price"`
	GrahamNumber        *float64       `json:"grahamNumber"`
	GrahamNumberFormula string         `json:"grahamNumberFormula"`
	GrahamNumberMOS     *float64       `json:"grahamNumberMarginOfSafety"` // % (value − price) ÷ value
	IntrinsicValue      *float64       `json:"intrinsicValue"`
	IntrinsicFormula    string         `json:"intrinsicFormula"`
	Growth              GrowthEstimate `json:"growth"`
	YieldPct            *float64       `json:"yieldPct"` // Y in the formula: the CBSL rate
	YieldBasis          string         `json:"yieldBasis,omitempty"`
	IntrinsicMOS        *float64       `json:"intrinsicMarginOfSafety"`
	Reasons             []string       `json:"reasons,omitempty"`
	Label               string         `json:"label"`
}

// GrahamNumber returns √(22.5 × EPS × BVPS), defined only for positive EPS and book value.
func GrahamNumber(eps, bvps float64) (float64, bool) {
	if eps <= 0 || bvps <= 0 {
		return 0, false
	}
	return math.Sqrt(22.5 * eps * bvps), true
}

// GrahamIntrinsic is the revised Graham formula V = EPS × (8.5 + 2g) × 4.4 ÷ Y, with g the
// expected growth (% a year) and Y the current high-grade bond yield (%). 4.4 was the AAA yield
// when Graham wrote it; here Y is the CBSL rate, so the 4.4 / Y term scales the multiple to
// today's Sri Lankan rates.
func GrahamIntrinsic(eps, growthPct, yieldPct float64) (float64, bool) {
	if eps <= 0 || yieldPct <= 0 {
		return 0, false
	}
	return eps * (8.5 + 2*growthPct) * 4.4 / yieldPct, true
}

// MarginOfSafety is (value − price) ÷ value in percent.
func MarginOfSafety(value, price float64) (float64, bool) {
	if value <= 0 || price <= 0 {
		return 0, false
	}
	return round((value-price)/value*100, 2), true
}

// Graham computes both Graham values at the given price.
func (f *Financials) Graham(price float64, rf RiskFree) GrahamView {
	g := GrahamView{
		GrahamNumberFormula: "√(22.5 × EPS × NAV per share) — Graham's ceiling: P/E 15 × P/B 1.5",
		IntrinsicFormula:    "EPS × (8.5 + 2g) × 4.4 ÷ Y — g: expected growth % a year, Y: current bond yield % (CBSL rate here)",
		Label:               "heuristic (Graham), not a price target",
		Growth:              f.HistoricalGrowth(),
	}
	if price > 0 {
		p := price
		g.Price = &p
	}
	if f.TTM != nil {
		if v, ok := f.TTM.Values[MEPS]; ok {
			g.EPS = &v
		}
		if v, ok := f.TTM.Values[MNAVPS]; ok {
			g.NAVPS = &v
		}
	}
	if g.EPS == nil {
		g.Reasons = append(g.Reasons, "no trailing EPS from parsed filings")
	}
	if g.NAVPS == nil {
		g.Reasons = append(g.Reasons, "no NAV per share from parsed filings")
	}
	if g.EPS != nil && g.NAVPS != nil {
		if v, ok := GrahamNumber(*g.EPS, *g.NAVPS); ok {
			v = round(v, 2)
			g.GrahamNumber = &v
			if m, ok := MarginOfSafety(v, price); ok {
				g.GrahamNumberMOS = &m
			}
		} else {
			g.Reasons = append(g.Reasons, "Graham number needs positive EPS and NAV per share")
		}
	}
	g.YieldPct, g.YieldBasis = rf.Pct, rf.Basis
	if rf.Pct == nil {
		g.Reasons = append(g.Reasons, "CBSL rate not available for Y")
	}
	if g.EPS != nil && rf.Pct != nil {
		if v, ok := GrahamIntrinsic(*g.EPS, g.Growth.Pct, *rf.Pct); ok {
			v = round(v, 2)
			g.IntrinsicValue = &v
			if m, ok := MarginOfSafety(v, price); ok {
				g.IntrinsicMOS = &m
			}
		} else {
			g.Reasons = append(g.Reasons, "Graham formula needs positive EPS")
		}
	}
	return g
}

// ---- DCF (F10) ----

// DCFScenario is one set of assumptions and its value.
type DCFScenario struct {
	Name              string   `json:"name"`              // bear | base | bull
	GrowthPct         float64  `json:"growthPct"`         // years 1–N
	TerminalGrowthPct float64  `json:"terminalGrowthPct"` // after year N
	DiscountPct       float64  `json:"discountPct"`
	Years             int      `json:"years"`
	ValuePerShare     *float64 `json:"valuePerShare"`
	PVExplicit        *float64 `json:"pvExplicit"` // LKR
	PVTerminal        *float64 `json:"pvTerminal"` // LKR
	UpsidePct         *float64 `json:"upsidePct"`  // (value − price) ÷ price
	Reason            string   `json:"reason,omitempty"`
}

// DCFView is the scenario calculator's starting point. The UI recomputes when the reader edits
// assumptions, with the same formula.
type DCFView struct {
	BaseKind             string         `json:"baseKind"` // "fcf" | "earnings" | ""
	BaseLabel            string         `json:"baseLabel"`
	BaseCashFlow         *float64       `json:"baseCashFlow"` // LKR, TTM
	BaseBasis            string         `json:"baseBasis,omitempty"`
	FallbackReason       string         `json:"fallbackReason,omitempty"`
	FCF                  *float64       `json:"fcf"`      // TTM FCF when parsed (even if not used)
	Earnings             *float64       `json:"earnings"` // TTM profit to owners
	Shares               float64        `json:"shares"`
	Price                float64        `json:"price"`
	RiskFree             RiskFree       `json:"riskFree"`
	EquityRiskPremiumPct float64        `json:"equityRiskPremiumPct"`
	ERPBasis             string         `json:"erpBasis"`
	Growth               GrowthEstimate `json:"growth"`
	Scenarios            []DCFScenario  `json:"scenarios"`
	Formula              string         `json:"formula"`
	Label                string         `json:"label"`
	Reasons              []string       `json:"reasons,omitempty"`
}

// DefaultEquityRiskPremium is a model assumption (not market data): the extra return over the
// risk-free rate demanded for holding equities. The reader can change it.
const DefaultEquityRiskPremium = 6.0

// DCFValue discounts a base annual cash flow growing at growthPct for years years, plus a
// Gordon terminal value growing at terminalPct, at discountPct. It returns the value per share
// and the present values of both parts (LKR).
func DCFValue(base, shares, growthPct, terminalPct, discountPct float64, years int) (perShare, pvExplicit, pvTerminal float64, err error) {
	if shares <= 0 {
		return 0, 0, 0, fmt.Errorf("issued shares unknown")
	}
	if years < 1 || years > 30 {
		return 0, 0, 0, fmt.Errorf("years must be 1–30")
	}
	r, g, gt := discountPct/100, growthPct/100, terminalPct/100
	if r <= gt {
		return 0, 0, 0, fmt.Errorf("discount rate must exceed terminal growth")
	}
	if r <= -1 || g <= -1 {
		return 0, 0, 0, fmt.Errorf("rates out of range")
	}
	cf := base
	for t := 1; t <= years; t++ {
		cf *= 1 + g
		pvExplicit += cf / math.Pow(1+r, float64(t))
	}
	tv := cf * (1 + gt) / (r - gt)
	pvTerminal = tv / math.Pow(1+r, float64(years))
	return (pvExplicit + pvTerminal) / shares, pvExplicit, pvTerminal, nil
}

// DCF builds bear, base and bull scenarios. The base cash flow is TTM free cash flow (operating
// cash flow − purchases of PPE and intangibles); when that is missing or not positive it falls
// back to TTM profit attributable to owners, clearly labelled. Banks and insurers (set) always
// discount earnings: their operating cash flow mostly moves with deposits, loans and policyholder
// funds rather than with what the owners can take out.
func (f *Financials) DCF(price, shares float64, rf RiskFree, set string) DCFView {
	v := DCFView{
		Shares: shares, Price: price, RiskFree: rf,
		EquityRiskPremiumPct: DefaultEquityRiskPremium,
		ERPBasis:             "assumption (not market data); edit to taste",
		Growth:               f.HistoricalGrowth(),
		Formula: "value = Σ CF₀(1+g)ᵗ ÷ (1+r)ᵗ for t = 1…N + CF_N(1+g_T) ÷ (r − g_T) ÷ (1+r)ᴺ; per share = value ÷ issued shares. " +
			"r = risk-free (CBSL) + equity risk premium ± scenario spread.",
		Label:     "heuristic scenario model, not a price target",
		Scenarios: []DCFScenario{},
	}
	if f.TTM != nil {
		if x, ok := f.TTM.Values[MFCF]; ok {
			v.FCF = &x
		}
		if x, ok := f.TTM.Values[MPATOwners]; ok {
			v.Earnings = &x
		}
	}
	financial := set == SetBank || set == SetInsurer
	switch {
	case financial && v.Earnings != nil && *v.Earnings > 0:
		v.BaseKind, v.BaseLabel, v.BaseCashFlow = "earnings", "TTM profit to owners (earnings-based)", v.Earnings
		v.BaseBasis = f.TTM.Basis[MPATOwners]
		v.FallbackReason = "banks and insurers: operating cash flow mostly reflects deposit, loan and policyholder-fund movements, so earnings are discounted instead of free cash flow"
	case !financial && v.FCF != nil && *v.FCF > 0:
		v.BaseKind, v.BaseLabel, v.BaseCashFlow = "fcf", "TTM free cash flow", v.FCF
		v.BaseBasis = f.TTM.Basis[MFCF]
	case v.Earnings != nil && *v.Earnings > 0:
		v.BaseKind, v.BaseLabel, v.BaseCashFlow = "earnings", "TTM profit to owners (earnings-based fallback)", v.Earnings
		v.BaseBasis = f.TTM.Basis[MPATOwners]
		if v.FCF == nil {
			v.FallbackReason = "no cash flow statement parsed: earnings stand in for free cash flow"
		} else {
			v.FallbackReason = fmt.Sprintf("TTM free cash flow is not positive (LKR %.0f): earnings stand in for it", *v.FCF)
		}
	default:
		v.Reasons = append(v.Reasons, "no positive TTM free cash flow or earnings to discount")
	}
	if rf.Pct == nil {
		v.Reasons = append(v.Reasons, "CBSL risk-free rate not available; enter a discount rate")
	}
	if shares <= 0 {
		v.Reasons = append(v.Reasons, "issued shares unknown")
	}
	g := v.Growth.Pct
	disc := 0.0
	if rf.Pct != nil {
		disc = *rf.Pct + v.EquityRiskPremiumPct
	}
	for _, sc := range []DCFScenario{
		{Name: "bear", GrowthPct: math.Max(g-5, -5), TerminalGrowthPct: 2, DiscountPct: disc + 2, Years: 5},
		{Name: "base", GrowthPct: g, TerminalGrowthPct: 4, DiscountPct: disc, Years: 5},
		{Name: "bull", GrowthPct: g + 5, TerminalGrowthPct: 5, DiscountPct: disc - 1, Years: 5},
	} {
		sc.GrowthPct, sc.DiscountPct = round(sc.GrowthPct, 2), round(sc.DiscountPct, 2)
		if sc.TerminalGrowthPct >= sc.DiscountPct-1 {
			sc.TerminalGrowthPct = round(sc.DiscountPct-1, 2)
		}
		if v.BaseCashFlow != nil && rf.Pct != nil && shares > 0 {
			ps, pe, pt, err := DCFValue(*v.BaseCashFlow, shares, sc.GrowthPct, sc.TerminalGrowthPct, sc.DiscountPct, sc.Years)
			if err != nil {
				sc.Reason = err.Error()
			} else {
				ps, pe, pt = round(ps, 2), round(pe, 0), round(pt, 0)
				sc.ValuePerShare, sc.PVExplicit, sc.PVTerminal = &ps, &pe, &pt
				if price > 0 {
					u := round((ps-price)/price*100, 2)
					sc.UpsidePct = &u
				}
			}
		}
		v.Scenarios = append(v.Scenarios, sc)
	}
	return v
}

// ---- Safety and consistency (F11) ----

// SafetyMetric is one heuristic consistency measure.
type SafetyMetric struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Value  *float64 `json:"value"`
	Unit   string   `json:"unit"` // "%", "LKR", "pp", "years", "count"
	Detail string   `json:"detail,omitempty"`
	Sample int      `json:"sample"` // periods used
	Reason string   `json:"reason,omitempty"`
}

// SafetyView groups the metrics; all are heuristics over the history parsed so far.
type SafetyView struct {
	Label   string         `json:"label"`
	Metrics []SafetyMetric `json:"metrics"`
}

// Safety computes earnings power, hit rates, ROE stability and dividend consistency.
// dividendYears maps fiscal-year labels to total DPS (zero for a year with no dividend) over the
// span the dividend history covers; costOfEquityPct may be nil.
func (f *Financials) Safety(dividendYears []DividendYear, costOfEquityPct *float64) SafetyView {
	sv := SafetyView{Label: "heuristics over the filings and dividends parsed so far, not signals or advice"}

	// Earnings power: average fiscal-year EPS (Graham used 5–10 years).
	ep := SafetyMetric{Key: "earningsPower", Label: "Earnings power (average annual EPS)", Unit: "LKR"}
	var sum float64
	var labels []string
	for _, r := range f.Annual {
		if v, ok := r.Values[MEPS]; ok {
			sum += v
			ep.Sample++
			labels = append(labels, r.Label)
		}
	}
	if ep.Sample > 0 {
		a, _ := roundPerShare(sum / float64(ep.Sample))
		ep.Value = &a
		ep.Detail = fmt.Sprintf("mean basic EPS over %d fiscal year(s): %v", ep.Sample, labels)
		if ep.Sample < 3 {
			ep.Detail += "; fewer than 3 years parsed, so this is close to current earnings"
		}
	} else {
		ep.Reason = "no fiscal-year EPS parsed"
	}
	sv.Metrics = append(sv.Metrics, ep)
	epv := SafetyMetric{Key: "earningsPowerValue", Label: "Earnings power value per share", Unit: "LKR", Sample: ep.Sample}
	switch {
	case ep.Value == nil:
		epv.Reason = "needs earnings power"
	case costOfEquityPct == nil || *costOfEquityPct <= 0:
		epv.Reason = "needs a cost of equity (CBSL rate + equity risk premium)"
	case *ep.Value <= 0:
		epv.Reason = "average EPS is not positive"
	default:
		x := round(*ep.Value/(*costOfEquityPct/100), 2)
		epv.Value = &x
		epv.Detail = fmt.Sprintf("average EPS ÷ cost of equity %.2f%% (no growth assumed)", *costOfEquityPct)
	}
	sv.Metrics = append(sv.Metrics, epv)

	hit := func(key, label, metric string) SafetyMetric {
		m := SafetyMetric{Key: key, Label: label, Unit: "%"}
		up := 0
		for _, r := range f.Quarters {
			if c, ok := r.YoY[metric]; ok {
				m.Sample++
				if c > 0 {
					up++
				}
			}
		}
		if m.Sample < 2 {
			m.Reason = "needs at least 2 quarters with a year-earlier comparison"
			return m
		}
		v := round(float64(up)/float64(m.Sample)*100, 1)
		m.Value = &v
		m.Detail = fmt.Sprintf("%d of %d quarters up on the same quarter a year earlier", up, m.Sample)
		return m
	}
	sv.Metrics = append(sv.Metrics,
		hit("epsHitRate", "EPS growth hit rate", MEPS),
		hit("navHitRate", "NAV per share growth hit rate", MNAVPS),
	)

	// ROE stability: spread of trailing ROE across quarters.
	rs := SafetyMetric{Key: "roeStability", Label: "ROE stability (std. dev. of trailing ROE)", Unit: "pp"}
	var roes []float64
	for _, r := range f.Quarters {
		if v, ok := r.Values[MROE]; ok {
			roes = append(roes, v)
		}
	}
	rs.Sample = len(roes)
	if len(roes) >= 3 {
		mean, sd := meanStd(roes)
		sd = round(sd, 2)
		rs.Value = &sd
		sorted := append([]float64(nil), roes...)
		sort.Float64s(sorted)
		rs.Detail = fmt.Sprintf("mean %.1f%%, range %.1f%% to %.1f%% over %d quarter ends; lower is steadier", mean, sorted[0], sorted[len(sorted)-1], len(roes))
	} else {
		rs.Reason = "needs trailing ROE at 3 or more quarter ends"
	}
	sv.Metrics = append(sv.Metrics, rs)

	// Loss quarters.
	lq := SafetyMetric{Key: "lossQuarters", Label: "Loss-making quarters", Unit: "count"}
	losses := 0
	for _, r := range f.Quarters {
		if v, ok := r.Values[MPATOwners]; ok {
			lq.Sample++
			if v < 0 {
				losses++
			}
		}
	}
	if lq.Sample > 0 {
		x := float64(losses)
		lq.Value = &x
		lq.Detail = fmt.Sprintf("%d of %d quarters with a loss attributable to owners", losses, lq.Sample)
	} else {
		lq.Reason = "no quarterly profit parsed"
	}
	sv.Metrics = append(sv.Metrics, lq)

	// Dividend consistency.
	dc := SafetyMetric{Key: "dividendConsistency", Label: "Dividend consistency", Unit: "%"}
	streak := SafetyMetric{Key: "dividendStreak", Label: "Consecutive years with a dividend", Unit: "years"}
	paid := 0
	for _, y := range dividendYears {
		if y.Partial {
			continue // the current, unfinished year
		}
		dc.Sample++
		if y.DPS > 0 {
			paid++
		}
	}
	if dc.Sample > 0 {
		v := round(float64(paid)/float64(dc.Sample)*100, 1)
		dc.Value = &v
		dc.Detail = fmt.Sprintf("dividend declared for %d of %d completed financial years in the CSE announcement history", paid, dc.Sample)
		n := 0
		for _, y := range dividendYears {
			if y.Partial {
				continue
			}
			if y.DPS <= 0 {
				break
			}
			n++
		}
		x := float64(n)
		streak.Value, streak.Sample = &x, dc.Sample
		streak.Detail = "counting back from the latest completed financial year"
	} else {
		dc.Reason = "no dividend history synced"
		streak.Reason = dc.Reason
	}
	sv.Metrics = append(sv.Metrics, dc, streak)
	return sv
}

func meanStd(xs []float64) (float64, float64) {
	var s float64
	for _, x := range xs {
		s += x
	}
	m := s / float64(len(xs))
	var v float64
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return m, math.Sqrt(v / float64(len(xs)))
}
