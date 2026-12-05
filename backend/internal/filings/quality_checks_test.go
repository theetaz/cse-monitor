package filings

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// RENU's June 2026 interim printed last year's EPS (99.00) under the FY 2025/26 column, beside a
// profit of Rs 1,323.8m on 7m shares (189 per share); the March filing had reported 193.98.
func TestComparativeEPSMisprintFlagged(t *testing.T) {
	fy := d(2026, 3, 31)
	q := QuoteRef{Price: 744.5, Shares: 7_000_000}
	history := []db.FilingFact{{Field: pdf.FieldEPSBasic, Entity: pdf.EntityCompany, Months: 12, PeriodEnd: fy, Value: 193.98, Status: pdf.StatusOK}}
	mk := func(eps float64) []pdf.Fact {
		p := fact(pdf.FieldProfit, pdf.EntityCompany, 12, fy, 1_323_763_000)
		e := fact(pdf.FieldEPSBasic, pdf.EntityCompany, 12, fy, eps)
		p.Comparative, e.Comparative = true, true
		return []pdf.Fact{p, e}
	}
	facts := mk(99)
	CheckFacts(facts, q, history)
	f := findFact(facts, pdf.FieldEPSBasic, pdf.EntityCompany, 12, fy)
	if f.Status != pdf.StatusNeedsReview || !strings.Contains(strings.Join(f.Notes, " "), "first reported") {
		t.Fatalf("misprinted comparative EPS: %s %q", f.Status, f.Notes)
	}
	// A comparative restated for a bonus issue agrees with profit ÷ today's shares: kept.
	facts = mk(189)
	CheckFacts(facts, q, history)
	if f := findFact(facts, pdf.FieldEPSBasic, pdf.EntityCompany, 12, fy); f.Status != pdf.StatusOK {
		t.Fatalf("consistent comparative EPS flagged: %q", f.Notes)
	}
	// Without a verified first report there is nothing to prefer: only the wide band applies.
	facts = mk(99)
	CheckFacts(facts, q, nil)
	if f := findFact(facts, pdf.FieldEPSBasic, pdf.EntityCompany, 12, fy); f.Status != pdf.StatusOK {
		t.Fatalf("no first report: %q", f.Notes)
	}
}

func TestPENotMeaningfulAboveCap(t *testing.T) {
	eps := 0.27
	v := &Valuation{EPSTTM: &eps, EPSBasis: "test"}
	pe, why := v.PE(200.25)
	if pe != nil || !strings.Contains(why, "not meaningful") {
		t.Fatalf("P/E 742 must be withheld with a reason, got %v %q", pe, why)
	}
	if pe, _ := v.PE(50); pe == nil || *pe != 185.19 {
		t.Fatalf("P/E 185 must be shown, got %v", pe)
	}
}
