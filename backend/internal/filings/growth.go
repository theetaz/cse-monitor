package filings

import (
	"math"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Growth is the year-on-year change of trailing EPS and NAV per share, computed
// from the same stored filing facts as Derive. Nil values mean the comparative
// period is not available; Reasons says why.
type Growth struct {
	Symbol string `json:"symbol"`
	Entity string `json:"entity,omitempty"`

	EPSTTM      *float64   `json:"epsTtm,omitempty"`
	EPSTTMPrior *float64   `json:"epsTtmPrior,omitempty"`
	EPSYoY      *float64   `json:"epsYoyPct,omitempty"`
	EPSEnd      *time.Time `json:"epsPeriodEnd,omitempty"`
	EPSBasis    string     `json:"epsYoyBasis,omitempty"`

	NAV      *float64   `json:"navps,omitempty"`
	NAVPrior *float64   `json:"navpsPrior,omitempty"`
	NAVYoY   *float64   `json:"navYoyPct,omitempty"`
	NAVAsOf  *time.Time `json:"navAsOf,omitempty"`
	NAVBasis string     `json:"navYoyBasis,omitempty"`

	Unverified bool     `json:"unverified,omitempty"`
	Reasons    []string `json:"reasons,omitempty"`
}

// yoyPct is (cur − prior) / |prior| × 100, or nil when prior is zero.
func yoyPct(cur, prior float64) *float64 {
	if prior == 0 || math.IsNaN(cur) || math.IsNaN(prior) {
		return nil
	}
	v := round((cur-prior)/math.Abs(prior)*100, 2)
	return &v
}

// DeriveGrowth computes TTM EPS growth (latest TTM against the TTM ending twelve
// months earlier) and NAV per share growth (latest balance against the balance
// twelve months earlier). Verified facts are used first; values flagged for review
// are used only when nothing verified covers both periods, and mark the result
// Unverified.
func DeriveGrowth(symbol string, facts []db.FilingFact, today time.Time) *Growth {
	g := &Growth{Symbol: symbol}
	if len(facts) == 0 {
		g.Reasons = append(g.Reasons, "no parsed filings stored")
		return g
	}
	g.Entity = chooseEntity(facts)

	for _, lenient := range []bool{false, true} {
		if g.EPSYoY == nil {
			s := buildSeries(facts, pdf.FieldEPSBasic, g.Entity, lenient)
			label := "basic EPS"
			if len(s) == 0 {
				// Profit growth equals EPS growth while the share count is unchanged.
				s, label = buildSeries(facts, pdf.FieldProfitParent, g.Entity, lenient), "profit attributable to owners (share count assumed unchanged)"
				if len(s) == 0 {
					s, label = buildSeries(facts, pdf.FieldProfit, g.Entity, lenient), "profit for the period (share count assumed unchanged)"
				}
			}
			if cur, _, ok := s.ttm(today); ok {
				prev := pdf.AddMonthsEnd(cur.end, -12)
				if prior, ok := s.ttmAt(prev); ok {
					if y := yoyPct(cur.value, prior.value); y != nil {
						end := cur.end
						g.EPSYoY, g.EPSEnd = y, &end
						if label == "basic EPS" {
							c, p := round(cur.value, 4), round(prior.value, 4)
							g.EPSTTM, g.EPSTTMPrior = &c, &p
						}
						g.EPSBasis = "TTM " + label + " to " + cur.end.Format("Jan 2006") + " vs TTM to " + prev.Format("Jan 2006")
						if lenient {
							g.EPSBasis += "; includes values flagged for review"
						}
						g.Unverified = g.Unverified || cur.review || prior.review
					}
				} else if lenient {
					g.Reasons = append(g.Reasons, "EPS YoY: no trailing figure for the year to "+prev.Format("Jan 2006"))
				}
			} else if lenient {
				g.Reasons = append(g.Reasons, "EPS YoY: no current trailing EPS")
			}
		}

		if g.NAVYoY == nil {
			s := buildSeries(facts, pdf.FieldNAVPS, g.Entity, lenient)
			label := "reported net assets per share"
			if len(s[0]) == 0 {
				s, label = buildSeries(facts, pdf.FieldEquityParent, g.Entity, lenient), "equity attributable to owners (share count assumed unchanged)"
				if len(s[0]) == 0 {
					s, label = buildSeries(facts, pdf.FieldTotalEquity, g.Entity, lenient), "total equity (share count assumed unchanged)"
				}
			}
			if cur, at, ok := s.latestBalance(); ok && at.Before(pdf.AddMonthsEnd(today, -18)) {
				if lenient {
					g.Reasons = append(g.Reasons, "NAV YoY: latest balance sheet "+at.Format("2 Jan 2006")+" is older than 18 months")
				}
			} else if ok {
				prevAt := pdf.AddMonthsEnd(at, -12)
				if prior, ok := s.get(0, prevAt); ok {
					if y := yoyPct(cur.value, prior.value); y != nil && prior.value > 0 {
						a := at
						g.NAVYoY, g.NAVAsOf = y, &a
						if label == "reported net assets per share" {
							c, p := round(cur.value, 4), round(prior.value, 4)
							g.NAV, g.NAVPrior = &c, &p
						}
						g.NAVBasis = label + " at " + at.Format("2 Jan 2006") + " vs " + prevAt.Format("2 Jan 2006")
						if lenient {
							g.NAVBasis += "; includes values flagged for review"
						}
						g.Unverified = g.Unverified || cur.status != pdf.StatusOK || prior.status != pdf.StatusOK
					}
				} else if lenient {
					g.Reasons = append(g.Reasons, "NAV YoY: no balance sheet at "+prevAt.Format("2 Jan 2006"))
				}
			} else if lenient {
				g.Reasons = append(g.Reasons, "NAV YoY: no balance sheet parsed")
			}
		}
	}
	return g
}
