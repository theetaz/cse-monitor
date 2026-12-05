package filings

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// quarterly facts: FY to Mar 2026 and 6M to Sep 2025 / Sep 2026 for one field.
func ytdFacts(field string, fy, h1Prev, h1 float64, status string) []db.FilingFact {
	f := func(months int, y, m, day int, v float64) db.FilingFact {
		x := ff("u", "2026-11-10", field, pdf.EntityGroup, months, d(y, m, day), v)
		x.Status = status
		return x
	}
	return []db.FilingFact{f(12, 2026, 3, 31, fy), f(6, 2025, 9, 30, h1Prev), f(6, 2026, 9, 30, h1)}
}

func TestDeriveProfitFallbackRejectedByReportedEPS(t *testing.T) {
	// The old failure: profit stored in rupees while really Rs '000, reported EPS rejected, so the
	// fallback gave TTM EPS 0.01 (BUKI P/E 83,100). The reported EPS of the same period (here
	// needs_review, so not usable for TTM) shows the fallback is 1,000x off.
	facts := ytdFacts(pdf.FieldProfitParent, 9_000_000, 4_000_000, 5_000_000, pdf.StatusNeedsReview)
	eps := ff("u", "2026-11-10", pdf.FieldEPSBasic, pdf.EntityGroup, 6, d(2026, 9, 30), 49.0)
	eps.Status = pdf.StatusNeedsReview
	facts = append(facts, eps)
	v := Derive("BUKI.N0000", facts, 102_000_000, today)
	if v.EPSTTM != nil {
		t.Fatalf("EPS %v (%s) should be withheld", *v.EPSTTM, v.EPSBasis)
	}
	if !strings.Contains(strings.Join(v.Reasons, "; "), "trailing EPS from profit withheld") {
		t.Fatalf("reasons %v", v.Reasons)
	}
}

func TestDeriveNeverRoundsToZero(t *testing.T) {
	// TTM profit 300,000 over 1bn shares = 0.0003: kept at 4 dp, not shown as 0.
	v := Derive("X.N0000", ytdFacts(pdf.FieldProfitParent, 300_000, 100_000, 100_000, pdf.StatusOK), 1_000_000_000, today)
	if v.EPSTTM == nil || *v.EPSTTM != 0.0003 {
		t.Fatalf("EPS %v", v.EPSTTM)
	}
	// TTM profit 30 over 1bn shares rounds to zero even at 4 dp: unavailable with a reason.
	v = Derive("X.N0000", ytdFacts(pdf.FieldProfitParent, 30, 10, 10, pdf.StatusOK), 1_000_000_000, today)
	if v.EPSTTM != nil || !strings.Contains(strings.Join(v.Reasons, "; "), "rounds to zero") {
		t.Fatalf("EPS %v reasons %v", v.EPSTTM, v.Reasons)
	}
	// Reported EPS of 0.00 for every period: unavailable, never 0.
	v = Derive("X.N0000", ytdFacts(pdf.FieldEPSBasic, 0, 0, 0, pdf.StatusOK), 0, today)
	if v.EPSTTM != nil {
		t.Fatalf("EPS %v", *v.EPSTTM)
	}
}

func TestDeriveNAVFromEquityCrossChecked(t *testing.T) {
	end := d(2026, 9, 30)
	nav := ff("u", "2026-11-10", pdf.FieldNAVPS, pdf.EntityGroup, 0, d(2026, 3, 31), 45.0)
	eqOld := ff("u", "2026-11-10", pdf.FieldEquityParent, pdf.EntityGroup, 0, d(2026, 3, 31), 8_100_000)
	eqNew := ff("u", "2026-11-10", pdf.FieldEquityParent, pdf.EntityGroup, 0, end, 8_200_000)
	profit := ff("u", "2026-11-10", pdf.FieldProfitParent, pdf.EntityGroup, 6, end, 1) // makes the group the reporting entity
	// Equity is two quarters newer than the reported NAV, but equity / shares at the NAV's date
	// (0.045) is 1,000x off the reported 45: withheld rather than shown as 0.05.
	v := Derive("X.N0000", []db.FilingFact{nav, eqOld, eqNew, profit}, 180_000_000, today)
	if v.NAVPS != nil || !strings.Contains(strings.Join(v.Reasons, "; "), "NAV per share from equity withheld") {
		t.Fatalf("NAV %v reasons %v", v.NAVPS, v.Reasons)
	}
	// Consistent figures: the newer equity-based value is used.
	eqOld.Value, eqNew.Value = 8_100_000_000, 8_200_000_000
	v = Derive("X.N0000", []db.FilingFact{nav, eqOld, eqNew, profit}, 180_000_000, today)
	approx(t, "NAVPS", v.NAVPS, 45.56)
	// A reported NAV one quarter older than equity gives way to the newer equity / shares
	// (HAYL: 148.27 at June against 153.11 printed for September).
	nav.PeriodEnd = d(2026, 6, 30)
	v = Derive("X.N0000", []db.FilingFact{nav, eqOld, eqNew, profit}, 180_000_000, today)
	approx(t, "NAVPS", v.NAVPS, 45.56)
	// A reported NAV at the latest balance date wins over equity / shares.
	nav.PeriodEnd = end
	v = Derive("X.N0000", []db.FilingFact{nav, eqOld, eqNew, profit}, 180_000_000, today)
	approx(t, "NAVPS", v.NAVPS, 45)
}

func TestForQuotePlausibility(t *testing.T) {
	eps, nav := 0.01, 813.94
	v := &Valuation{Symbol: "BUKI.N0000", EPSTTM: &eps, EPSBasis: "TTM profit ÷ issued shares", NAVPS: &nav, NAVBasis: "reported"}
	c := v.ForQuote("BUKI.N0000", "N", 831)
	if c.EPSTTM != nil || c.NAVPS == nil || v.EPSTTM == nil {
		t.Fatalf("copy %+v original %+v", c, v)
	}
	if pe, why := c.PE(831); pe != nil || why == "" {
		t.Fatalf("P/E %v %q", pe, why)
	}
	if !strings.Contains(strings.Join(c.Reasons, "; "), "implies a P/E of 8.31e+04") {
		t.Fatalf("reasons %v", c.Reasons)
	}
	// P/B outside 0.02-100 (PARA: NAV 1.06 at price 625).
	small := 1.06
	c = (&Valuation{NAVPS: &small}).ForQuote("PARA.N0000", "N", 625)
	if c.NAVPS != nil {
		t.Fatal("NAV implying P/B 590 must be withheld")
	}
	// Plausible values pass and PE/PB still guard on their own.
	e, n := 2.0, 40.0
	ok := (&Valuation{EPSTTM: &e, NAVPS: &n}).ForQuote("A.N0000", "", 30)
	if pe, _ := ok.PE(30); pe == nil || *pe != 15 {
		t.Fatalf("P/E %v", pe)
	}
	if pe, why := ok.PE(2500); pe != nil || !strings.Contains(why, "outside") {
		t.Fatalf("P/E bound %v %q", pe, why)
	}
	if pb, why := ok.PB(0.5); pb != nil || !strings.Contains(why, "outside") {
		t.Fatalf("P/B bound %v %q", pb, why)
	}
}

func TestForQuoteNonOrdinaryLines(t *testing.T) {
	eps, nav, roe := 57.76, 295.38, 20.0
	v := &Valuation{EPSTTM: &eps, NAVPS: &nav, ROE: &roe}
	for _, c := range []struct{ sym, class string }{{"NTB.R0000", "R"}, {"CARE.R0000", ""}, {"X.W0000", "W"}, {"AAF.P0000", "P"}, {"CALC.U0000", "U"}} {
		q := v.ForQuote(c.sym, c.class, 1.6)
		if q.EPSTTM != nil || q.NAVPS != nil || q.ROE != nil {
			t.Errorf("%s: %+v", c.sym, q)
		}
		if pe, _ := q.PE(1.6); pe != nil {
			t.Errorf("%s P/E %v", c.sym, *pe)
		}
	}
	for _, c := range []struct{ sym, class string }{{"NTB.N0000", "N"}, {"NTB.X0000", "X"}, {"NTB.N0000", ""}, {"NTB", ""}} {
		if q := v.ForQuote(c.sym, c.class, 305); q.EPSTTM == nil {
			t.Errorf("%s/%s lost EPS", c.sym, c.class)
		}
	}
}
