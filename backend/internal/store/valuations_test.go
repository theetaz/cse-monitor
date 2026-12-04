package store

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

func dt(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

func TestBuildFinancialRows(t *testing.T) {
	end := dt(2026, 9, 30)
	docs := []db.FilingDocument{
		{Symbol: "X.N0000", PDFURL: "a", Title: "Q2", UploadedDate: "2026-11-10", PeriodEnd: &end, Status: "needs_review", Layout: "corporate"},
		{Symbol: "X.N0000", PDFURL: "b", Title: "scan", UploadedDate: "2026-08-10", Status: "no_text", StatusReason: "no text layer"},
	}
	f := func(field string, months int, e time.Time, v float64, status string) db.FilingFact {
		return db.FilingFact{PDFURL: "a", Field: field, Entity: pdf.EntityGroup, Months: months, PeriodEnd: e, Value: v, Status: status, CheckNotes: "n"}
	}
	prior := dt(2025, 9, 30)
	facts := []db.FilingFact{
		f(pdf.FieldRevenue, 3, end, 200, "ok"),
		f(pdf.FieldRevenue, 3, prior, 160, "ok"),
		f(pdf.FieldRevenue, 6, end, 380, "ok"),
		f(pdf.FieldGrossProfit, 3, end, 50, "ok"),
		f(pdf.FieldProfitParent, 3, end, 20, "needs_review"),
		f(pdf.FieldProfitParent, 3, prior, -10, "ok"),
		f(pdf.FieldEPSBasic, 3, end, 9999, "rejected"),
		f(pdf.FieldNAVPS, 0, end, 12.5, "ok"),
	}
	rows := BuildFinancialRows(docs, facts, pdf.EntityGroup)
	if len(rows) != 2 || rows[0].PDFURL != "a" || rows[1].Status != "no_text" {
		t.Fatalf("%+v", rows)
	}
	r := rows[0]
	if r.Months != 3 || r.Entity != "group" || *r.RevenueLKR != 200 || r.RevenueLabel != "Revenue" || *r.RevYoYPct != 25 {
		t.Fatalf("%+v", r)
	}
	if *r.GPMarginPct != 25 || *r.NPMarginPct != 10 || *r.NPYoYPct != 300 || *r.NAV != 12.5 {
		t.Fatalf("%+v", r)
	}
	if r.EPS != nil {
		t.Fatal("rejected EPS must not be shown")
	}
	if len(r.Flags) != 1 {
		t.Fatalf("flags %v", r.Flags)
	}
}

func TestApplyValuations(t *testing.T) {
	s := &MarketStore{}
	eps, nav := 2.0, 40.0
	s.filings.vals = map[string]*filings.Valuation{
		"A.N0000": {EPSTTM: &eps, EPSBasis: "basic EPS, reported 12 months", NAVPS: &nav, NAVBasis: "reported", Unverified: true},
	}
	stale := 99.0
	out := []cse.StockQuote{{Symbol: "A.N0000", Price: 30}, {Symbol: "B.N0000", Price: 10, PE: &stale, EPSTTM: &stale}}
	s.applyValuations(out)
	if out[0].PE == nil || *out[0].PE != 15 || *out[0].PB != 0.75 || out[0].PEBasis == "" || !out[0].FundamentalsUnverified {
		t.Fatalf("%+v", out[0])
	}
	if out[1].PE != nil || out[1].EPSTTM != nil {
		t.Fatal("a symbol without a valuation must not keep stale EPS / P/E")
	}
}

func TestIssuedSharesAcrossClasses(t *testing.T) {
	stocks := []cse.StockQuote{
		{Symbol: "COMB.N0000", Price: 150, MarketCap: 150 * 1_500_000_000},
		{Symbol: "COMB.X0000", Price: 120, MarketCap: 120 * 100_000_000},
		{Symbol: "JKH.N0000", Price: 20, MarketCap: 20 * 17_000_000_000},
	}
	if n := filings.IssuedShares(stocks, "COMB.X0000"); n != 1_600_000_000 {
		t.Fatalf("shares %v", n)
	}
	q := filings.QuoteRefFrom(stocks, "COMB.X0000")
	if q.Price != 120 || q.MarketCap != 150*1_500_000_000+120*100_000_000 {
		t.Fatalf("%+v", q)
	}
}
