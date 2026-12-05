package pdf

import "testing"

// Layout fixes from the Phase 2 data spot check (parser version 7).

func TestWrappedSixMonthHeader(t *testing.T) {
	// BFL Q2 2026/27: "for the six / months ended" is split over two header lines. Version 6
	// matched only "for the quarter" and read the six-month columns as quarters, so the
	// quarter's EPS (2.49) sat beside the half year's profit (463 million).
	res := ParseStatements(q2026Sep, loadFixture(t, "bfl_q2_wrapped.txt"))
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 2.49},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 5.27},
		{FieldEPSBasic, EntityGroup, 6, d(2025, 9, 30), 4.63},
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), 219_010_792},
		{FieldProfitParent, EntityGroup, 6, d(2026, 9, 30), 463_412_612},
		{FieldProfit, EntityGroup, 3, d(2025, 9, 30), 424_556_805},
		// "2 Net Asset Value per Share (Rs.)" on the date line, its figures on the next line.
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 82.48}, // the excerpt lacks the "CONSOLIDATED" pages
		{FieldNAVPS, EntityCompany, 0, d(2025, 9, 30), 354.96},
	})
}

func TestAnnualisedEPSIsNotEPS(t *testing.T) {
	// JXG Q2 2026/27 prints only "Annualised EPS" (the quarter × 4): no basic EPS is read, so the
	// valuation falls back to profit ÷ shares instead of a four-times-too-large EPS.
	res := ParseStatements(q2026Sep, loadFixture(t, "jxg_q2_annualised.txt"))
	for _, f := range res.Facts {
		if f.Field == FieldEPSBasic || f.Field == FieldEPSDiluted {
			t.Fatalf("read %s %v from %q", f.Field, f.Value, f.Label)
		}
	}
	checkFacts(t, res, []wantFact{
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), -662_278_000},
		{FieldProfitParent, EntityCompany, 3, d(2026, 9, 30), -634_664_000},
	})
}

func TestItemNumberIsPartOfLabel(t *testing.T) {
	rc := splitRow("2 Net Asset Value per Share (Rs.)                   72.73      65.51")
	if len(rc.Values) != 2 || rc.Values[0].Value != 72.73 {
		t.Fatalf("values %+v", rc.Values)
	}
	if got := normLabel(rc.Label); got != "net asset value per share" {
		t.Fatalf("label %q", got)
	}
	// A real first column is still a value.
	if rc := splitRow("12   Revenue"); len(rc.Values) != 0 || rc.Label != "12 Revenue" {
		t.Fatalf("%+v", rc)
	}
}

func TestWrappedMonthPhrases(t *testing.T) {
	ps := wrappedMonthPhrases("            for the six        for the quarter", "           months ended            ended")
	if len(ps) != 1 || ps[0].Months != 6 {
		t.Fatalf("%+v", ps)
	}
	if ps := wrappedMonthPhrases("    Revenue 12", "    sales"); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
}
