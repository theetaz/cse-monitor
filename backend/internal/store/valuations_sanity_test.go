package store

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
)

// Rights lines trade at a fraction of the ordinary share price, so the issuer's EPS and NAV
// gave NTB.R0000 a P/E of 0.03 and a P/B of 0.01. Mis-scaled inputs (an EPS read in rupees
// from a statement in Rs '000) gave P/E in the thousands. Neither may reach a quote.
func TestApplyValuationsWithholdsNonOrdinaryAndImplausible(t *testing.T) {
	s := &MarketStore{}
	eps, nav := 30.0, 295.0
	tiny := 0.01
	s.filings.vals = map[string]*filings.Valuation{
		"NTB.N0000": {EPSTTM: &eps, EPSBasis: "reported", NAVPS: &nav, NAVBasis: "reported"},
		"NTB.R0000": {EPSTTM: &eps, EPSBasis: "reported", NAVPS: &nav, NAVBasis: "reported"},
		"ACL.N0000": {EPSTTM: &tiny, EPSBasis: "basic EPS", NAVPS: &nav, NAVBasis: "reported"},
	}
	out := []cse.StockQuote{
		{Symbol: "NTB.N0000", ShareClass: "N", Price: 304},
		{Symbol: "NTB.R0000", ShareClass: "R", Price: 1},
		{Symbol: "ACL.N0000", ShareClass: "N", Price: 97.5},
	}
	s.applyValuations(out)
	if out[0].PE == nil || *out[0].PE != 10.13 || out[0].PB == nil || *out[0].PB != 1.03 {
		t.Fatalf("NTB.N0000 %+v", out[0])
	}
	if r := out[1]; r.PE != nil || r.PB != nil || r.EPSTTM != nil || r.NAVPerShare != nil {
		t.Fatalf("rights line valued: %+v", r)
	}
	// P/E 9,750 is outside the plausible range: EPS and P/E withheld, NAV and P/B kept.
	if a := out[2]; a.PE != nil || a.EPSTTM != nil || a.PB == nil {
		t.Fatalf("ACL %+v", a)
	}
}
