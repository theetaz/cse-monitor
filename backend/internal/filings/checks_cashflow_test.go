package filings

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

func TestCheckFactsCashFlowRealFilings(t *testing.T) {
	// The cash-flow excerpts parse clean against a realistic quote: no cash-flow value is flagged.
	facts := pdf.ParseStatements(titleQ, fixture(t, "jkh_q2_cashflow.txt")).Facts
	CheckFacts(facts, jkhQuote, nil)
	for _, f := range facts {
		if pdf.CashFlowField(f.Field) && f.Status != pdf.StatusOK {
			t.Errorf("%s %s %dM %s flagged: %v", f.Field, f.Entity, f.Months, f.PeriodEnd.Format("2006-01-02"), f.Notes)
		}
	}
}

func TestCheckFactsCashFlowScale(t *testing.T) {
	// A cash flow 1,000× too large (unit error) against a LKR 10bn market cap is rejected, a large
	// but possible one is flagged, and a flagged cash-flow line leaves the document status alone.
	q := QuoteRef{Price: 100, MarketCap: 10e9, Shares: 1e8}
	facts := []pdf.Fact{
		fact(pdf.FieldProfit, pdf.EntityGroup, 6, d(2026, 9, 30), 500e6),
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 6, d(2026, 9, 30), 5),
		fact(pdf.FieldCFO, pdf.EntityGroup, 6, d(2026, 9, 30), 30e15),
		fact(pdf.FieldCFI, pdf.EntityGroup, 6, d(2026, 9, 30), -1.5e12),
		fact(pdf.FieldCFF, pdf.EntityGroup, 6, d(2026, 9, 30), -2e9),
	}
	st, _ := CheckFacts(facts, q, nil)
	if got := findFact(facts, pdf.FieldCFO, pdf.EntityGroup, 6, d(2026, 9, 30)).Status; got != pdf.StatusRejected {
		t.Errorf("CFO status %s, want rejected", got)
	}
	if got := findFact(facts, pdf.FieldCFI, pdf.EntityGroup, 6, d(2026, 9, 30)).Status; got != pdf.StatusNeedsReview {
		t.Errorf("CFI status %s, want needs_review", got)
	}
	if got := findFact(facts, pdf.FieldCFF, pdf.EntityGroup, 6, d(2026, 9, 30)).Status; got != pdf.StatusOK {
		t.Errorf("CFF status %s, want ok", got)
	}
	if st != DocOK {
		t.Errorf("document status %s, want ok (cash-flow flags do not change it)", st)
	}
}

func TestCheckFactsBalanceParts(t *testing.T) {
	end := d(2026, 9, 30)
	facts := []pdf.Fact{
		fact(pdf.FieldTotalAssets, pdf.EntityGroup, 0, end, 1000e6),
		fact(pdf.FieldTotalLiabilities, pdf.EntityGroup, 0, end, 600e6),
		fact(pdf.FieldInventories, pdf.EntityGroup, 0, end, 1200e6), // a column mix-up
		fact(pdf.FieldCustomerDeposits, pdf.EntityGroup, 0, end, 700e6),
	}
	CheckFacts(facts, QuoteRef{}, nil)
	if f := findFact(facts, pdf.FieldTotalLiabilities, pdf.EntityGroup, 0, end); f.Status != pdf.StatusOK {
		t.Errorf("total liabilities flagged: %v", f.Notes)
	}
	if f := findFact(facts, pdf.FieldInventories, pdf.EntityGroup, 0, end); f.Status != pdf.StatusNeedsReview {
		t.Errorf("inventories above total assets not flagged")
	}
	if f := findFact(facts, pdf.FieldCustomerDeposits, pdf.EntityGroup, 0, end); f.Status != pdf.StatusNeedsReview {
		t.Errorf("deposits above total liabilities not flagged")
	}
}
