package filings

import (
	"math"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// UML: 1,009,006,260 shares after the 1:10 sub-division announced 21 Nov 2025.
var umlSplit = []SplitEvent{{Factor: 10, Announced: d(2025, 11, 21), Label: "1:10"}}

func umlQuote() QuoteRef {
	return QuoteRef{Price: 22.2, Shares: 1_009_006_260, MarketCap: 22.2 * 1_009_006_260, Splits: umlSplit}
}

// umlSepHistory is the post-split September 2026 filing: EPS 0.30 on profit 301.89 million.
func umlSepHistory() []db.FilingFact {
	url := "https://cdn.cse.lk/uml-sep-2026.pdf"
	return []db.FilingFact{
		{PDFURL: url, Field: pdf.FieldEPSBasic, Entity: "group", Months: 3, PeriodEnd: d(2026, 9, 30), Value: 0.30, Status: "ok"},
		{PDFURL: url, Field: pdf.FieldProfit, Entity: "group", Months: 3, PeriodEnd: d(2026, 9, 30), Value: 301_890_000, Status: "ok"},
	}
}

func TestAdjustPreSplitFromRatios(t *testing.T) {
	// December 2025 filing, published after the notice but before the split took effect:
	// EPS 10.16 against 1,025.068 million ÷ 1,009.006 million shares = 1.016, ratio 10.0.
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, "group", 3, d(2025, 12, 31), 10.16),
		fact(pdf.FieldEPSBasic, "group", 9, d(2025, 12, 31), 24.14),
		fact(pdf.FieldProfit, "group", 3, d(2025, 12, 31), 1_025_068_000),
		fact(pdf.FieldProfit, "group", 9, d(2025, 12, 31), 2_435_411_000),
		fact(pdf.FieldNAVPS, "group", 0, d(2025, 12, 31), 172.5),
	}
	facts[0].Comparative, facts[1].Comparative = false, false
	q := umlQuote()
	q.DocUploaded = "2026-02-12"
	adj := AdjustPreSplit(facts, q, umlSepHistory())
	if adj.Factor != 10 || adj.Affected != 3 {
		t.Fatalf("adjustment %+v", adj)
	}
	if got := findFact(facts, pdf.FieldEPSBasic, "group", 3, d(2025, 12, 31)).Value; got != 1.016 {
		t.Fatalf("EPS %v, want 1.016", got)
	}
	if got := findFact(facts, pdf.FieldNAVPS, "group", 0, d(2025, 12, 31)).Value; got != 17.25 {
		t.Fatalf("NAVPS %v, want 17.25", got)
	}
	// Monetary facts are untouched.
	if got := findFact(facts, pdf.FieldProfit, "group", 3, d(2025, 12, 31)).Value; got != 1_025_068_000 {
		t.Fatalf("profit %v", got)
	}
	note := strings.Join(findFact(facts, pdf.FieldEPSBasic, "group", 3, d(2025, 12, 31)).Notes, "; ")
	if !strings.Contains(note, "1:10 share sub-division announced 2025-11-21") || PrintedPerShare(1.016, note) != 10.16 {
		t.Fatalf("note %q", note)
	}
}

func TestCheckFactsSplitThenEPSCheckPasses(t *testing.T) {
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, "group", 3, d(2025, 12, 31), 10.16),
		fact(pdf.FieldProfit, "group", 3, d(2025, 12, 31), 1_025_068_000),
	}
	q := umlQuote()
	q.DocUploaded = "2026-02-12"
	st, reason := CheckFacts(facts, q, umlSepHistory())
	if st != DocOK || !strings.Contains(reason, "restated for the 1:10 share sub-division") {
		t.Fatalf("status %s reason %q", st, reason)
	}
	if facts[0].Status != pdf.StatusOK {
		t.Fatalf("EPS flagged: %v", facts[0].Notes)
	}
}

func TestAdjustPreSplitLeavesPostSplitFiling(t *testing.T) {
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, "group", 3, d(2026, 6, 30), 0.81),
		fact(pdf.FieldProfit, "group", 3, d(2026, 6, 30), 815_946_000),
	}
	q := umlQuote()
	q.DocUploaded = "2026-08-11"
	if adj := AdjustPreSplit(facts, q, umlSepHistory()); adj.Factor != 0 || facts[0].Value != 0.81 {
		t.Fatalf("adjusted a post-split filing: %+v %v", adj, facts[0].Value)
	}
	// Without split notices nothing happens either.
	q.Splits = nil
	facts[0].Value = 8.1
	if adj := AdjustPreSplit(facts, q, nil); adj.Factor != 0 {
		t.Fatalf("%+v", adj)
	}
}

func TestAdjustPreSplitPublishedBeforeNotice(t *testing.T) {
	// PEG FY 2025/26 (published 29 May 2026; 1:2 split announced 21 Jul 2026) prints EPS only.
	facts := []pdf.Fact{fact(pdf.FieldEPSBasic, "company", 12, d(2026, 3, 31), -0.78)}
	q := QuoteRef{Price: 16, Shares: 84_420_940, Splits: []SplitEvent{{Factor: 2, Announced: d(2026, 7, 21), Label: "1:2"}}}
	q.DocUploaded = "2026-05-29"
	if adj := AdjustPreSplit(facts, q, nil); adj.Factor != 2 || facts[0].Value != -0.39 {
		t.Fatalf("%+v %v", adj, facts[0].Value)
	}
	// Published after the notice with nothing to compare: left as printed.
	facts = []pdf.Fact{fact(pdf.FieldEPSBasic, "company", 3, d(2026, 6, 30), -0.39)}
	q.DocUploaded = "2026-08-14"
	if adj := AdjustPreSplit(facts, q, nil); adj.Factor != 0 || facts[0].Value != -0.39 {
		t.Fatalf("%+v %v", adj, facts[0].Value)
	}
}

func TestAdjustPreSplitComparativeOnly(t *testing.T) {
	// BFL Q2 2026/27 (after the 1:5 split, 88 million shares) prints its September 2025 net
	// assets per share as before the split: 354.96 against equity 6,254.6 million ÷ 88 million
	// = 71.07, while its own 82.48 matches 7,298.3 million ÷ 88 million = 82.94.
	facts := []pdf.Fact{
		fact(pdf.FieldNAVPS, "group", 0, d(2026, 9, 30), 82.48),
		fact(pdf.FieldNAVPS, "group", 0, d(2025, 9, 30), 354.96),
		fact(pdf.FieldEquityParent, "group", 0, d(2026, 9, 30), 7_298_298_548),
	}
	facts[1].Comparative = true
	history := []db.FilingFact{{PDFURL: "sep-2025", Field: pdf.FieldEquityParent, Entity: "group", PeriodEnd: d(2025, 9, 30), Value: 6_254_562_793, Status: "ok"}}
	q := QuoteRef{Price: 83, Shares: 88_000_000, Splits: []SplitEvent{{Factor: 5, Announced: d(2025, 10, 23), Label: "1:5"}}, DocUploaded: "2026-10-29"}
	adj := AdjustPreSplit(facts, q, history)
	if adj.Factor != 0 || adj.Affected != 1 {
		t.Fatalf("%+v", adj)
	}
	if facts[0].Value != 82.48 || math.Abs(facts[1].Value-70.992) > 1e-9 {
		t.Fatalf("values %v %v", facts[0].Value, facts[1].Value)
	}
}

func TestRecheckRestoresPrintedPerShare(t *testing.T) {
	// A second recheck starts from the printed value, so the restatement is not applied twice.
	doc := db.FilingDocument{Symbol: "UML.N0000", PDFURL: "dec-2025", Status: DocOK, UploadedDate: "2026-02-12"}
	stored := []db.FilingFact{
		{PDFURL: "dec-2025", Field: pdf.FieldEPSBasic, Entity: "group", Months: 3, PeriodEnd: d(2025, 12, 31), Value: 10.16, Unit: "LKR/share", Scale: 1, Status: "ok"},
		{PDFURL: "dec-2025", Field: pdf.FieldProfit, Entity: "group", Months: 3, PeriodEnd: d(2025, 12, 31), Value: 1_025_068_000, Unit: "LKR", Scale: 1000, Status: "ok"},
	}
	for i := 0; i < 2; i++ {
		_, out, _ := RecheckDocument(doc, stored, umlQuote(), umlSepHistory())
		if out[0].Value != 1.016 {
			t.Fatalf("pass %d: EPS %v (%s)", i, out[0].Value, out[0].CheckNotes)
		}
		stored = out
	}
}

func TestSplitEventsFor(t *testing.T) {
	got := SplitEventsFor([]cse.ShareSplit{
		{AnnouncedOn: "2025-03-12", VotingFactor: 5},
		{AnnouncedOn: "2025-02-17", VotingFactor: 5},   // the same split, notified twice
		{AnnouncedOn: "2024-01-01", VotingFactor: 0.5}, // a consolidation
		{AnnouncedOn: "bad", VotingFactor: 2},
	}, "N")
	if len(got) != 1 || got[0].Factor != 5 || !got[0].Announced.Equal(d(2025, 2, 17)) {
		t.Fatalf("%+v", got)
	}
}
