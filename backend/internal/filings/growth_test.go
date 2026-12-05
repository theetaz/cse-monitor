package filings

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

func TestDeriveGrowthTTMEPSAndNAV(t *testing.T) {
	g := pdf.EntityGroup
	facts := []db.FilingFact{
		// TTM to Sep 2026 = 6M Sep 2026 (7) + FY Mar 2026 (12) − 6M Sep 2025 (5) = 14.
		ff("q2-26", "2026-11-10", pdf.FieldEPSBasic, g, 6, d(2026, 9, 30), 7),
		ff("fy-26", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 12),
		ff("q2-26", "2026-11-10", pdf.FieldEPSBasic, g, 6, d(2025, 9, 30), 5),
		// TTM to Sep 2025 = 5 + FY Mar 2025 (10) − 6M Sep 2024 (4) = 11.
		ff("fy-25", "2025-05-30", pdf.FieldEPSBasic, g, 12, d(2025, 3, 31), 10),
		ff("q2-25", "2025-11-10", pdf.FieldEPSBasic, g, 6, d(2024, 9, 30), 4),
		// NAV per share 120 vs 100 a year earlier.
		ff("q2-26", "2026-11-10", pdf.FieldNAVPS, g, 0, d(2026, 9, 30), 120),
		ff("q2-25", "2025-11-10", pdf.FieldNAVPS, g, 0, d(2025, 9, 30), 100),
	}
	gr := DeriveGrowth("ABC.N0000", facts, today)
	approx(t, "EPS TTM", gr.EPSTTM, 14)
	approx(t, "EPS TTM prior", gr.EPSTTMPrior, 11)
	approx(t, "EPS YoY", gr.EPSYoY, 27.27) // (14 − 11) / 11
	approx(t, "NAV YoY", gr.NAVYoY, 20)
	if !strings.Contains(gr.EPSBasis, "Sep 2026") || !strings.Contains(gr.NAVBasis, "30 Sep 2025") {
		t.Fatalf("bases %q / %q", gr.EPSBasis, gr.NAVBasis)
	}
	if gr.Unverified {
		t.Fatal("all inputs verified")
	}
}

func TestDeriveGrowthLossToProfitUsesAbsolutePrior(t *testing.T) {
	g := pdf.EntityGroup
	facts := []db.FilingFact{
		ff("fy-26", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 2),
		ff("fy-25", "2025-05-30", pdf.FieldEPSBasic, g, 12, d(2025, 3, 31), -4),
	}
	gr := DeriveGrowth("ABC.N0000", facts, today)
	approx(t, "EPS YoY", gr.EPSYoY, 150) // (2 − (−4)) / 4
}

func TestDeriveGrowthMissingComparative(t *testing.T) {
	g := pdf.EntityGroup
	facts := []db.FilingFact{
		ff("fy-26", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 2),
		ff("fy-26", "2026-05-30", pdf.FieldNAVPS, g, 0, d(2026, 3, 31), 30),
	}
	gr := DeriveGrowth("ABC.N0000", facts, today)
	if gr.EPSYoY != nil || gr.NAVYoY != nil {
		t.Fatalf("no comparatives: got %v %v", gr.EPSYoY, gr.NAVYoY)
	}
	if len(gr.Reasons) < 2 {
		t.Fatalf("reasons %v", gr.Reasons)
	}
}

func TestDeriveGrowthFlaggedValuesAreMarked(t *testing.T) {
	g := pdf.EntityGroup
	a := ff("fy-26", "2026-05-30", pdf.FieldEPSBasic, g, 12, d(2026, 3, 31), 3)
	b := ff("fy-25", "2025-05-30", pdf.FieldEPSBasic, g, 12, d(2025, 3, 31), 2)
	b.Status = pdf.StatusNeedsReview
	gr := DeriveGrowth("ABC.N0000", []db.FilingFact{a, b}, today)
	approx(t, "EPS YoY", gr.EPSYoY, 50)
	if !gr.Unverified || !strings.Contains(gr.EPSBasis, "flagged") {
		t.Fatalf("unverified %v basis %q", gr.Unverified, gr.EPSBasis)
	}
}
