package filings

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

var today = d(2026, 12, 5)

func ff(url, uploaded, field, entity string, months int, end time.Time, v float64) db.FilingFact {
	return db.FilingFact{PDFURL: url, UploadedDate: uploaded, Field: field, Entity: entity, Months: months, PeriodEnd: end, Value: v, Status: pdf.StatusOK}
}

// toDB converts parsed facts the same way the sync job stores them.
func toDB(url, uploaded string, facts []pdf.Fact) []db.FilingFact {
	var out []db.FilingFact
	for _, f := range facts {
		out = append(out, db.FilingFact{PDFURL: url, UploadedDate: uploaded, Field: f.Field, Entity: f.Entity, Months: f.Months,
			PeriodEnd: f.PeriodEnd, Comparative: f.Comparative, Value: f.Value, Unit: f.Unit, Status: f.Status})
	}
	return out
}

func approx(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %.2f", name, want)
	}
	if math.Abs(*got-want) > 0.011 {
		t.Fatalf("%s = %.4f, want %.2f", name, *got, want)
	}
}

func TestDeriveSingleQuarterIsNotTTM(t *testing.T) {
	// One JKH half-year filing has no full-year figures: EPS TTM must stay unavailable rather
	// than reuse the quarter's EPS (the old bug: EPS 0.29, P/E 64).
	st := pdf.ParseStatements(titleQ, fixture(t, "jkh_q2.txt"))
	v := Derive("JKH.N0000", toDB("u1", "2026-11-10", st.Facts), 17_736_116_000, today)
	if v.EPSTTM != nil {
		t.Fatalf("EPS TTM from one half-year filing = %v (%s), want nil", *v.EPSTTM, v.EPSBasis)
	}
	if pe, why := v.PE(18.6); pe != nil || why == "" {
		t.Fatalf("P/E must be unavailable with a reason, got %v %q", pe, why)
	}
	if len(v.Reasons) == 0 {
		t.Fatal("expected reasons for the missing TTM EPS")
	}
	// NAV per share is a point-in-time value and is available.
	approx(t, "NAVPS", v.NAVPS, 23.60)
	if v.Entity != pdf.EntityGroup || !strings.Contains(v.NAVBasis, "30 Sep 2026") {
		t.Fatalf("entity %s basis %q", v.Entity, v.NAVBasis)
	}
	// ROE falls back to annualising the half-year profit: 5,232,529k * 2 / avg equity.
	if v.ROE == nil || !strings.Contains(v.ROEBasis, "annualised") {
		t.Fatalf("ROE %v basis %q", v.ROE, v.ROEBasis)
	}
	approx(t, "ROE", v.ROE, 5_232_529_000.0*2/418_629_778_000*100)
}

func TestDeriveYTDPlusLastFY(t *testing.T) {
	// KVAL Q2 prints the audited year to 31 Mar 2026 beside the half-years:
	// TTM = 6M to Sep 2026 + FY to Mar 2026 - 6M to Sep 2025 = 5.04 + 12.18 - 5.50.
	st := pdf.ParseStatements(titleQ, fixture(t, "kval_q2.txt"))
	v := Derive("KVAL.N0000", toDB("u1", "2026-11-03", st.Facts), 68_000_000, today)
	approx(t, "EPS TTM", v.EPSTTM, 11.72)
	if !strings.Contains(v.EPSBasis, "6M to 30 Sep 2026 + FY to Mar 2026") {
		t.Fatalf("basis %q", v.EPSBasis)
	}
	approx(t, "NAVPS", v.NAVPS, 140.42)
	pe, basis := v.PE(95)
	approx(t, "P/E", pe, 95/11.72)
	if !strings.Contains(basis, "TTM EPS") {
		t.Fatalf("P/E basis %q", basis)
	}
	// ROE = TTM profit to owners / average equity (Sep 2026 and Sep 2025).
	profit := 342_943_000.0 + 828_442_000 - 373_901_000
	approx(t, "ROE", v.ROE, profit/((9_548_510_000+8_912_372_000)/2)*100)
	if !strings.Contains(v.ROEBasis, "average") {
		t.Fatalf("ROE basis %q", v.ROEBasis)
	}
}

func TestDeriveInsurerDecemberYearEnd(t *testing.T) {
	st := pdf.ParseStatements(titleQ, fixture(t, "hasu_q3.txt"))
	v := Derive("HASU.N0000", toDB("u1", "2026-11-12", st.Facts), 150_000_000, today)
	approx(t, "EPS TTM", v.EPSTTM, 5.14+15.90-5.31)
}

func TestDeriveFourQuartersAndDerivedQuarter(t *testing.T) {
	g := pdf.EntityGroup
	facts := []db.FilingFact{
		// Q2 FY27 filing: quarter + half year to Sep 2026
		ff("q2", "2026-11-10", pdf.FieldEPSBasic, g, 3, d(2026, 9, 30), 1.0),
		ff("q2", "2026-11-10", pdf.FieldEPSBasic, g, 6, d(2026, 9, 30), 1.8),
		// Q1 FY27: quarter to Jun 2026 only in a different doc (not needed: derived 6M - 3M)
		// Q4 FY26: 3 months to Mar 2026
		ff("q4", "2026-05-30", pdf.FieldEPSBasic, g, 3, d(2026, 3, 31), 0.5),
		// Q3 FY26: 9 months and 6 months give the Dec quarter
		ff("q3", "2026-02-12", pdf.FieldEPSBasic, g, 9, d(2025, 12, 31), 2.0),
		ff("q3", "2026-02-12", pdf.FieldEPSBasic, g, 6, d(2025, 9, 30), 1.3),
	}
	v := Derive("X.N0000", facts, 0, today)
	// Sep 26 (1.0) + Jun 26 (1.8-1.0) + Mar 26 (0.5) + Dec 25 (2.0-1.3)
	approx(t, "EPS TTM", v.EPSTTM, 1.0+0.8+0.5+0.7)
	if !strings.HasPrefix(v.EPSBasis, "basic EPS, sum of 4 quarters to 30 Sep 2026") {
		t.Fatalf("basis %q", v.EPSBasis)
	}
	if len(v.Sources) < 3 {
		t.Fatalf("sources %v", v.Sources)
	}
}

func TestDeriveReportedTwelveMonths(t *testing.T) {
	g := pdf.EntityGroup
	facts := []db.FilingFact{
		ff("q4", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 4.2),
		ff("q4", "2026-05-30", pdf.FieldEPSBasic, g, 3, d(2026, 3, 31), 1.1),
	}
	v := Derive("X.N0000", facts, 0, today)
	approx(t, "EPS TTM", v.EPSTTM, 4.2)
	if !strings.Contains(v.EPSBasis, "reported 12 months to 31 Mar 2026") {
		t.Fatalf("basis %q", v.EPSBasis)
	}
	// Older than 9 months by today: flagged as stale.
	stale := false
	for _, r := range v.Reasons {
		stale = stale || strings.Contains(r, "more than 9 months ago")
	}
	if stale {
		t.Fatal("Mar 2026 is less than 9 months before 5 Dec 2026; must not be flagged stale")
	}
}

func TestDerivePrefersVerifiedAndMarksUnverified(t *testing.T) {
	g := pdf.EntityGroup
	review := ff("a", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 4.2)
	review.Status = pdf.StatusNeedsReview
	rejected := ff("a", "2026-05-30", pdf.FieldNAVPS, g, 0, d(2026, 3, 31), 9999)
	rejected.Status = pdf.StatusRejected
	v := Derive("X.N0000", []db.FilingFact{review, rejected}, 0, today)
	approx(t, "EPS TTM", v.EPSTTM, 4.2)
	if !v.Unverified || !strings.Contains(v.EPSBasis, "flagged for review") {
		t.Fatalf("unverified=%v basis %q", v.Unverified, v.EPSBasis)
	}
	if v.NAVPS != nil {
		t.Fatalf("a rejected NAV must never be used, got %v", *v.NAVPS)
	}
}

func TestDeriveProfitFallbackAndNegativeEPS(t *testing.T) {
	c := pdf.EntityCompany
	facts := []db.FilingFact{
		ff("a", "2026-05-30", pdf.FieldProfit, c, 12, d(2026, 3, 31), -50_000_000),
		ff("a", "2026-05-30", pdf.FieldTotalEquity, c, 0, d(2026, 3, 31), 400_000_000),
	}
	v := Derive("Y.N0000", facts, 20_000_000, today)
	approx(t, "EPS TTM", v.EPSTTM, -2.5)
	if !strings.Contains(v.EPSBasis, "÷ issued shares") || !strings.Contains(v.EPSBasis, "company figures") {
		t.Fatalf("basis %q", v.EPSBasis)
	}
	if pe, why := v.PE(30); pe != nil || !strings.Contains(why, "negative") {
		t.Fatalf("P/E with negative EPS = %v %q", pe, why)
	}
	approx(t, "NAVPS", v.NAVPS, 20) // total equity / shares
	approx(t, "ROE", v.ROE, -12.5)
}

func TestDeriveNoFacts(t *testing.T) {
	v := Derive("Z.N0000", nil, 0, today)
	if v.EPSTTM != nil || v.NAVPS != nil || len(v.Reasons) == 0 {
		t.Fatalf("%+v", v)
	}
	if pb, why := v.PB(10); pb != nil || why == "" {
		t.Fatalf("P/B %v %q", pb, why)
	}
}
