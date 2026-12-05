package store

import (
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func TestBuildFilingPack(t *testing.T) {
	pe := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	prior := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	url := "https://cdn.cse.lk/x.pdf"
	doc := &db.FilingDocument{Symbol: "JKH.N0000", PDFURL: url, Title: "Interim Financial Statements Q2", UploadedDate: "2026-11-03",
		PeriodEnd: &pe, Status: "ok", Pages: 33, ParsedAt: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)}
	facts := []db.FilingFact{
		{PDFURL: url, Field: "revenue", Entity: "group", Months: 3, PeriodEnd: pe, Value: 142.09e9, Unit: "LKR", Page: 9, Status: "ok"},
		{PDFURL: url, Field: "revenue", Entity: "group", Months: 3, PeriodEnd: prior, Comparative: true, Value: 144.76e9, Unit: "LKR", Page: 9, Status: "ok"},
		{PDFURL: url, Field: "eps_basic", Entity: "group", Months: 3, PeriodEnd: pe, Value: 0.29, Unit: "LKR/share", Page: 9, Status: "needs_review", CheckNotes: "sign"},
		{PDFURL: url, Field: "total_assets", Entity: "group", Months: 0, PeriodEnd: pe, Value: 943.36e9, Unit: "LKR", Page: 11, Status: "ok"},
		{PDFURL: url, Field: "revenue", Entity: "company", Months: 3, PeriodEnd: pe, Value: 1, Unit: "LKR", Page: 15, Status: "rejected"},
		{PDFURL: "https://cdn.cse.lk/other.pdf", Field: "revenue", Entity: "group", Months: 3, PeriodEnd: pe, Value: 5, Unit: "LKR", Page: 2, Status: "ok"},
	}
	p := BuildFilingPack("JKH.N0000", doc, facts)
	if p.Pages != 33 || len(p.PagesRead) != 2 || p.PagesRead[0] != 9 || p.PagesRead[1] != 11 {
		t.Fatalf("pages = %d %v", p.Pages, p.PagesRead)
	}
	txt := p.Render()
	for _, want := range []string{
		"Revenue (group, 3 months to 2026-09-30): LKR 142.09bn; LKR 144.76bn vs 2025-09-30 (-1.84%) (parsed from the PDF, p.9)",
		"Basic EPS (group, 3 months to 2026-09-30): LKR 0.29 [flagged for review: sign]",
		"Total assets (group, as at 2026-09-30): LKR 943.36bn (parsed from the PDF, p.11)",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "company") || strings.Contains(txt, "LKR 5 ") {
		t.Errorf("rejected or other-document facts leaked:\n%s", txt)
	}
}

func TestBuildFilingPackWithoutFacts(t *testing.T) {
	doc := &db.FilingDocument{Symbol: "X.N0000", PDFURL: "u", Status: "no_text", StatusReason: "scanned", Pages: 12}
	p := BuildFilingPack("X.N0000", doc, nil)
	if len(p.Gaps) != 1 || len(p.PagesRead) != 0 || !strings.Contains(p.Render(), "Parse status: no_text scanned") {
		t.Fatalf("pack = %+v", p)
	}
}
