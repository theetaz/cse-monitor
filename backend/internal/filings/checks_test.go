package filings

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

func d(y, m, day int) time.Time { return time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC) }

const titleQ = "Interim Financial Statements for the Quarter ended 30th September 2026"

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../pdf/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// JKH: ~17.74bn shares (HWIC Asia Fund holds 4,700,070,872 = 26.5%), price about LKR 18.60.
var jkhQuote = QuoteRef{Price: 18.6, Shares: 17_736_116_000, MarketCap: 18.6 * 17_736_116_000}

func fact(field, entity string, months int, end time.Time, v float64) pdf.Fact {
	unit := "LKR"
	if pdf.PerShareField(field) {
		unit = "LKR/share"
	}
	return pdf.Fact{Field: field, Entity: entity, Months: months, PeriodEnd: end, Value: v, Unit: unit, Status: pdf.StatusOK}
}

func findFact(facts []pdf.Fact, field, entity string, months int, end time.Time) *pdf.Fact {
	for i := range facts {
		f := &facts[i]
		if f.Field == field && f.Entity == entity && f.Months == months && f.PeriodEnd.Equal(end) {
			return f
		}
	}
	return nil
}

func TestCheckFactsRealFilingsPass(t *testing.T) {
	cases := []struct {
		file  string
		quote QuoteRef
	}{
		{"jkh_q2.txt", jkhQuote},
		// COMB: ~1.65bn voting + non-voting shares at about LKR 150.
		{"comb_q3.txt", QuoteRef{Price: 150, Shares: 1_655_000_000, MarketCap: 150 * 1_655_000_000}},
		// HASU: 150m shares (HNB A/C 1 holds 89,979,000 = 59.99%).
		{"hasu_q3.txt", QuoteRef{Price: 70, Shares: 150_000_000, MarketCap: 70 * 150_000_000}},
		// KVAL: 68m shares (DPL holds 49,253,800 = 72.43%).
		{"kval_q2.txt", QuoteRef{Price: 95, Shares: 68_000_000, MarketCap: 95 * 68_000_000}},
		// RFL: 20m shares (K.L. Yeoh holds 12,938,371 = 64.69%).
		{"rfl_q2.txt", QuoteRef{Price: 40, Shares: 20_000_000, MarketCap: 40 * 20_000_000}},
	}
	for _, c := range cases {
		st := pdf.ParseStatements(titleQ, fixture(t, c.file))
		status, reason := CheckFacts(st.Facts, c.quote, nil)
		if status != DocOK {
			for _, f := range st.Facts {
				if f.Status != pdf.StatusOK {
					t.Logf("%s flagged: %s %s %dM %s = %v: %v", c.file, f.Field, f.Entity, f.Months, f.PeriodEnd.Format("2006-01-02"), f.Value, f.Notes)
				}
			}
			t.Errorf("%s: status %s (%s), want ok", c.file, status, reason)
		}
	}
}

func TestCheckFactsRejectsUnitErrors(t *testing.T) {
	end := d(2026, 9, 30)
	// The legacy parser stored JKH revenue as LKR 8,400 (a thousands-scale and column mix-up).
	facts := []pdf.Fact{
		fact(pdf.FieldRevenue, pdf.EntityGroup, 3, end, 8_400),
		fact(pdf.FieldProfitParent, pdf.EntityGroup, 3, end, 5_170_314_000),
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 3, end, 0.29),
		fact(pdf.FieldNAVPS, pdf.EntityGroup, 0, end, 23.60),
	}
	status, _ := CheckFacts(facts, jkhQuote, nil)
	if f := findFact(facts, pdf.FieldRevenue, pdf.EntityGroup, 3, end); f.Status != pdf.StatusRejected {
		t.Fatalf("revenue of LKR 8,400 for JKH must be rejected, got %s %v", f.Status, f.Notes)
	}
	if status != DocNeedsReview {
		t.Fatalf("doc status = %s, want needs_review (headline values are fine)", status)
	}
	for _, fld := range []string{pdf.FieldProfitParent, pdf.FieldEPSBasic} {
		if f := findFact(facts, fld, pdf.EntityGroup, 3, end); f.Status != pdf.StatusOK {
			t.Errorf("%s should pass, got %s %v", fld, f.Status, f.Notes)
		}
	}
}

func TestCheckFactsEPSAgainstProfit(t *testing.T) {
	end := d(2026, 9, 30)
	// EPS read from the wrong row: 100x the profit per share.
	facts := []pdf.Fact{
		fact(pdf.FieldProfitParent, pdf.EntityGroup, 3, end, 5_170_314_000),
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 3, end, 29.0),
	}
	CheckFacts(facts, jkhQuote, nil)
	if f := findFact(facts, pdf.FieldEPSBasic, pdf.EntityGroup, 3, end); f.Status == pdf.StatusOK {
		t.Fatalf("EPS 29.0 vs profit/shares 0.29 must be flagged, got ok")
	}
	// Sign disagreement.
	facts = []pdf.Fact{
		fact(pdf.FieldProfitParent, pdf.EntityGroup, 3, end, -5_170_314_000),
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 3, end, 0.29),
	}
	CheckFacts(facts, jkhQuote, nil)
	if f := findFact(facts, pdf.FieldEPSBasic, pdf.EntityGroup, 3, end); f.Status != pdf.StatusNeedsReview {
		t.Fatalf("sign mismatch must need review, got %s", f.Status)
	}
}

func TestCheckFactsColumnMixup(t *testing.T) {
	end := d(2026, 9, 30)
	facts := []pdf.Fact{
		fact(pdf.FieldRevenue, pdf.EntityGroup, 3, end, 283_736_159_000), // cumulative value in the quarter slot
		fact(pdf.FieldRevenue, pdf.EntityGroup, 6, end, 142_088_699_000),
	}
	status, reason := CheckFacts(facts, jkhQuote, nil)
	if status != DocNeedsReview || !strings.Contains(reason, "column mix-up") {
		t.Fatalf("status %s (%s), want needs_review for a quarter above its half-year", status, reason)
	}
}

func TestCheckFactsHistoryJump(t *testing.T) {
	end := d(2026, 9, 30)
	history := []db.FilingFact{{Field: pdf.FieldNAVPS, Entity: pdf.EntityGroup, Months: 0, PeriodEnd: d(2026, 6, 30), Value: 23.1, Status: pdf.StatusOK}}
	facts := []pdf.Fact{fact(pdf.FieldNAVPS, pdf.EntityGroup, 0, end, 2360)} // decimal point lost
	CheckFacts(facts, QuoteRef{}, history)
	if facts[0].Status != pdf.StatusNeedsReview {
		t.Fatalf("100x jump vs the previous quarter must need review, got %s", facts[0].Status)
	}
}

func TestCheckFactsAllHeadlineRejected(t *testing.T) {
	end := d(2026, 9, 30)
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 3, end, 2900), // 600x annualised vs price
		fact(pdf.FieldNAVPS, pdf.EntityGroup, 0, end, 0.001),
	}
	if status, _ := CheckFacts(facts, jkhQuote, nil); status != DocRejected {
		t.Fatalf("status = %s, want rejected", status)
	}
	if status, _ := CheckFacts(nil, jkhQuote, nil); status != DocUnsupported {
		t.Fatalf("no facts must be unsupported, got %s", status)
	}
}
