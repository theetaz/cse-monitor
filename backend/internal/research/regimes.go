package research

import (
	"fmt"
	"math"
	"sort"
)

// Regime labels (heuristic).
const (
	RegimeGARP      = "Growth at reasonable price"
	RegimeValue     = "Value"
	RegimeExpensive = "Expensive"
	RegimeDecline   = "Earnings decline"
	RegimeInLine    = "In line with market"
	RegimeNoData    = "Insufficient data"
)

// Thresholds of the regime rule.
const (
	RegimeGARPMinGrowth  = 10.0 // per cent TTM earnings growth
	RegimeGARPMaxPEG     = 1.0  // P/E ÷ growth (per cent)
	RegimeValueRelPE     = 0.8  // sector P/E below 80% of the market P/E
	RegimeExpensiveRelPE = 1.2  // sector P/E above 120% of the market P/E
	RegimeMinCoverage    = 50.0 // per cent of sector market cap with both TTM EPS values
)

// RegimePEMax is the largest aggregate P/E treated as meaningful in the rule
// text (callers pass the same limit to ClassifyRegimes).
const RegimePEMax = 100.0

// RegimeRule is shown with the labels.
var RegimeRule = fmt.Sprintf("Heuristic, not advice. Earnings growth = combined trailing-twelve-month earnings of the sector's "+
	"ordinary lines against the TTM ending twelve months earlier (same shares in issue), over issuers with both values. "+
	"Rule, applied in order: (1) growth below 0%% → %s; (2) growth ≥ %.0f%% and P/E ÷ growth ≤ %.1f → %s; "+
	"(3) P/E below %.0f%% of the market P/E → %s; (4) P/E above %.0f%% of the market P/E → %s; otherwise %s. "+
	"Sectors whose growth covers less than %.0f%% of their market cap are %s; so are sectors that pass (1) without a "+
	"meaningful aggregate P/E (positive and at most %.0f). The market P/E combines the sectors with a meaningful P/E. "+
	"Growth above 100%% usually reflects a low base a year earlier.",
	RegimeDecline, RegimeGARPMinGrowth, RegimeGARPMaxPEG, RegimeGARP, RegimeValueRelPE*100, RegimeValue,
	RegimeExpensiveRelPE*100, RegimeExpensive, RegimeInLine, RegimeMinCoverage, RegimeNoData, RegimePEMax)

// EarningsLine is one share line's trailing earnings now and a year earlier.
type EarningsLine struct {
	Sector    string
	Issuer    string
	MarketCap float64
	Price     float64
	EPSTTM    *float64
	EPSPrior  *float64
}

// SectorGrowth is the combined TTM earnings change of a sector.
type SectorGrowth struct {
	Earnings      float64  `json:"earnings"`      // combined TTM earnings, LKR
	PriorEarnings float64  `json:"priorEarnings"` // combined TTM earnings a year earlier, LKR
	GrowthPct     *float64 `json:"growthPct"`
	CoveragePct   *float64 `json:"coveragePct"` // share of sector market cap with both values
	Issuers       int      `json:"issuers"`     // issuers with both values
}

// AggregateGrowth sums earnings per sector. Shares in issue are market cap ÷
// price, so a share issue during the year is not adjusted for (noted in the rule).
func AggregateGrowth(lines []EarningsLine) map[string]SectorGrowth {
	type acc struct {
		g       SectorGrowth
		capAll  float64
		capBoth float64
		issuers map[string]bool
	}
	by := map[string]*acc{}
	for _, l := range lines {
		if l.Sector == "" || l.MarketCap <= 0 {
			continue
		}
		a := by[l.Sector]
		if a == nil {
			a = &acc{issuers: map[string]bool{}}
			by[l.Sector] = a
		}
		a.capAll += l.MarketCap
		if l.EPSTTM == nil || l.EPSPrior == nil || l.Price <= 0 {
			continue
		}
		shares := l.MarketCap / l.Price
		a.g.Earnings += *l.EPSTTM * shares
		a.g.PriorEarnings += *l.EPSPrior * shares
		a.capBoth += l.MarketCap
		a.issuers[l.Issuer] = true
	}
	out := make(map[string]SectorGrowth, len(by))
	for sec, a := range by {
		g := a.g
		g.Issuers = len(a.issuers)
		if a.capAll > 0 {
			g.CoveragePct = ptr(round(a.capBoth/a.capAll*100, 1))
		}
		if g.PriorEarnings != 0 && a.capBoth > 0 {
			g.GrowthPct = ptr(round((g.Earnings-g.PriorEarnings)/math.Abs(g.PriorEarnings)*100, 1))
		}
		g.Earnings, g.PriorEarnings = math.Round(g.Earnings), math.Round(g.PriorEarnings)
		out[sec] = g
	}
	return out
}

// SectorRegime is one point of the P/E vs earnings growth scatter.
type SectorRegime struct {
	Sector     string       `json:"sector"`
	IndexCode  string       `json:"indexCode,omitempty"`
	MarketCap  float64      `json:"marketCap"`
	PE         *float64     `json:"pe"`
	PEMedian   *float64     `json:"peMedian"`
	PECoverage *float64     `json:"peCoveragePct"`
	RelPE      *float64     `json:"relPe"` // sector P/E ÷ market P/E
	Growth     SectorGrowth `json:"growth"`
	PEG        *float64     `json:"peg"` // P/E ÷ growth per cent, when growth > 0
	Return1Y   *float64     `json:"return1Y"`
	Regime     string       `json:"regime"`
	Reason     string       `json:"reason"`
}

// SectorInput carries the sector fundamentals the regime needs.
type SectorInput struct {
	Sector     string
	IndexCode  string
	MarketCap  float64
	PE         *float64
	PEMedian   *float64
	PECoverage *float64
	PENote     string
	Return1Y   *float64
	// Earnings is the combined TTM earnings used for the market P/E.
	Earnings float64
}

// ClassifyRegimes applies the regime rule. marketPE is the combined market
// cap ÷ combined TTM earnings over all sectors.
func ClassifyRegimes(in []SectorInput, growth map[string]SectorGrowth, peMeaningfulMax float64) (out []SectorRegime, marketPE *float64) {
	var cap, earn float64
	for _, s := range in {
		if s.PE != nil && *s.PE > 0 && *s.PE <= peMeaningfulMax {
			cap += s.MarketCap
			earn += s.MarketCap / *s.PE
		}
	}
	if earn > 0 {
		marketPE = ptr(round(cap/earn, 2))
	}
	for _, s := range in {
		g := growth[s.Sector]
		r := SectorRegime{Sector: s.Sector, IndexCode: s.IndexCode, MarketCap: s.MarketCap, PE: s.PE, PEMedian: s.PEMedian,
			PECoverage: s.PECoverage, Growth: g, Return1Y: s.Return1Y}
		if s.PE != nil && marketPE != nil && *s.PE > 0 {
			r.RelPE = ptr(round(*s.PE / *marketPE, 2))
		}
		if s.PE != nil && *s.PE > 0 && g.GrowthPct != nil && *g.GrowthPct > 0 {
			r.PEG = ptr(round(*s.PE / *g.GrowthPct, 2))
		}
		r.Regime, r.Reason = classify(s, g, marketPE, peMeaningfulMax)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MarketCap > out[j].MarketCap })
	return out, marketPE
}

func classify(s SectorInput, g SectorGrowth, marketPE *float64, peMax float64) (string, string) {
	if g.GrowthPct == nil || g.CoveragePct == nil || *g.CoveragePct < RegimeMinCoverage {
		cov := "n/a"
		if g.CoveragePct != nil {
			cov = fmt.Sprintf("%.0f%%", *g.CoveragePct)
		}
		return RegimeNoData, "earnings growth covers " + cov + " of sector market cap"
	}
	growth := *g.GrowthPct
	if growth < 0 {
		return RegimeDecline, fmt.Sprintf("TTM earnings %+.1f%% year on year", growth)
	}
	if s.PE == nil || *s.PE <= 0 || *s.PE > peMax || marketPE == nil {
		note := "no meaningful aggregate P/E"
		if s.PENote != "" {
			note = s.PENote
		}
		return RegimeNoData, note
	}
	pe := *s.PE
	rel := pe / *marketPE
	if growth >= RegimeGARPMinGrowth && pe/growth <= RegimeGARPMaxPEG {
		why := fmt.Sprintf("growth %.1f%% with P/E %.1f (P/E ÷ growth %.2f)", growth, pe, pe/growth)
		if growth > 100 {
			why += "; growth above 100% is likely a low-base effect"
		}
		return RegimeGARP, why
	}
	if rel < RegimeValueRelPE {
		return RegimeValue, fmt.Sprintf("P/E %.1f is %.0f%% of the market P/E", pe, rel*100)
	}
	if rel > RegimeExpensiveRelPE {
		return RegimeExpensive, fmt.Sprintf("P/E %.1f is %.0f%% of the market P/E with growth %.1f%%", pe, rel*100, growth)
	}
	return RegimeInLine, fmt.Sprintf("P/E %.1f is %.0f%% of the market P/E with growth %.1f%%", pe, rel*100, growth)
}
