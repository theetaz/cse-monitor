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

func TestOCIHeadingInsideIncomeStatement(t *testing.T) {
	// WATA Q2 2026/27 prints "Consolidated Statement of other Comprehensive Income" between
	// "Profit for the period" and the attributable profit and EPS rows, under the same columns.
	res := ParseStatements(q2026Sep, loadFixture(t, "wata_q2_oci_heading.txt"))
	checkFacts(t, res, []wantFact{
		{FieldProfit, EntityGroup, 3, d(2026, 9, 30), 867_178_000},
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), 868_292_000},
		{FieldProfitParent, EntityGroup, 6, d(2026, 9, 30), 1_758_899_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 0.85},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 1.73},
		{FieldEPSBasic, EntityGroup, 6, d(2025, 9, 30), 1.71},
	})
}

func TestLenderWithInsuranceArmIsBankLayout(t *testing.T) {
	// PLC (a leasing company) prints its insurance subsidiary's net earned premium in the group
	// income statement; interest income is ten times larger, so it is not an insurer.
	res := ParseStatements(q2026Sep, loadFixture(t, "plc_q2_insurance_arm.txt"))
	if res.Layout != "bank" {
		t.Fatalf("layout %s", res.Layout)
	}
	checkFacts(t, res, []wantFact{
		{FieldInterestIncome, EntityGroup, 3, d(2026, 9, 30), 16_006_000_000},
		{FieldNetEarnedPremium, EntityGroup, 3, d(2026, 9, 30), 1_594_000_000},
	})
}

func TestRevenuePreferredOverGrossTurnover(t *testing.T) {
	// CTC prints "Turnover" (with excise duty and levies) above "Revenue": revenue is the
	// IFRS line below it.
	res := ParseStatements("Interim Financial Statements for the nine months ended 30th September 2026", loadFixture(t, "ctc_q3_turnover.txt"))
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 17_546_000_000},
		{FieldRevenue, EntityCompany, 9, d(2026, 9, 30), 50_181_000_000},
	})
}

func TestUndatedYearEndedColumnIsFiscalYear(t *testing.T) {
	// MGT Q2 2026/27 prints the audited year to 31 March 2026 left of the labels, its header
	// split over "Year ended 31st" / "March" / "2026". Version 7 dated it at the interim's own
	// period end (12 months to 30 September 2026).
	res := ParseStatements(q2026Sep, loadFixture(t, "mgt_q2_year_ended_left.txt"))
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 12, d(2026, 3, 31), 38_265_146_000},
		{FieldEPSBasic, EntityGroup, 12, d(2026, 3, 31), 1.54},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 23_101_603_000},
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 12_206_512_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 0.84},
	})
	for _, f := range res.Facts {
		if f.Months == 12 && f.PeriodEnd.Equal(d(2026, 9, 30)) {
			t.Fatalf("12-month %s dated at the interim period end: %v", f.Field, f.Value)
		}
	}
}

func TestLigatureLabels(t *testing.T) {
	// SUN Q2 2026/27 sets "Proﬁt" with the U+FB01 ligature, so no profit row matched and the
	// filing was reported as having no income statement.
	res := ParseStatements(q2026Sep, loadFixture(t, "sun_q2_ligature.txt"))
	checkFacts(t, res, []wantFact{
		{FieldPBT, EntityGroup, 3, d(2026, 9, 30), 3_562_233_000},
		{FieldProfit, EntityGroup, 3, d(2026, 9, 30), 2_330_872_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 0.74},
	})
	if got := normLabel("Proﬁt Before lncome Taxes"); got != "profit before income taxes" {
		t.Fatalf("normLabel = %q", got)
	}
}

func TestSideBySideLabelStraddlesCut(t *testing.T) {
	// RENU Q4 2025/26 prints the balance sheet, income statement and cash flow side by side; the
	// income-statement labels start five columns left of the heading the page is cut at. Version 7
	// split "Profit before taxation" across two bands and found no income statement.
	res := ParseStatements("Interim Financial Statements for the Quarter ended 31st March 2026", loadFixture(t, "renu_q4_side_by_side.txt"))
	checkFacts(t, res, []wantFact{
		{FieldPBT, EntityCompany, 3, d(2026, 3, 31), 402_816_000},
		{FieldPBT, EntityCompany, 12, d(2026, 3, 31), 1_367_854_000},
		{FieldProfit, EntityCompany, 12, d(2026, 3, 31), 1_357_854_000},
		{FieldProfit, EntityCompany, 12, d(2025, 3, 31), 689_830_000},
		{FieldEPSBasic, EntityCompany, 12, d(2026, 3, 31), 193.98},
		{FieldRevenue, EntityCompany, 3, d(2026, 3, 31), 88_491_000},
	})
}
