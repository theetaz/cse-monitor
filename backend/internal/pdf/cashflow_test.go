package pdf

import (
	"testing"
	"time"
)

// Statement-of-cash-flows and ratio-library lines (parser version 6). Each fixture is an excerpt
// of the statement pages of a real CSE filing; expected values were checked by hand against the
// printed statements.

const q2026Mar = "Interim Financial Statements for the Quarter ended 31st March 2026"

func TestCashFlowCorporateHalfYear(t *testing.T) {
	// JKH Q2 2026/27: "For the six months ended 30 September" over "2026 2025" year columns,
	// the unit only in the footer ("All values are in Rs '000s").
	res := ParseStatements(q2026Sep, loadFixture(t, "jkh_q2_cashflow.txt"))
	if res.FYEMonth != time.March {
		t.Fatalf("fye %v", res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityGroup, 6, d(2026, 9, 30), 18_826_897_000},
		{FieldCFO, EntityGroup, 6, d(2025, 9, 30), 2_849_256_000},
		{FieldCFI, EntityGroup, 6, d(2026, 9, 30), -22_679_343_000},
		{FieldCFF, EntityGroup, 6, d(2026, 9, 30), -19_840_862_000},
		{FieldCapexPPE, EntityGroup, 6, d(2026, 9, 30), -6_286_500_000},
		{FieldCapexPPE, EntityGroup, 6, d(2025, 9, 30), -6_089_805_000},
		{FieldCapexIntangible, EntityGroup, 6, d(2026, 9, 30), -732_600_000},
		{FieldInventories, EntityGroup, 0, d(2026, 9, 30), 56_507_500_000},
		{FieldCash, EntityGroup, 0, d(2026, 3, 31), 20_436_001_000},
	})
	// "Profit before working capital changes" and the cash-flow "Finance costs paid" are not
	// income-statement lines.
	for _, f := range res.Facts {
		if f.Page == 2 && !CashFlowField(f.Field) {
			t.Errorf("non-cash-flow fact %s read from the cash flow statement (label %q)", f.Field, f.Label)
		}
	}
}

func TestCashFlowCorporateFullYear(t *testing.T) {
	// JKH Q4 2025/26: "For the year ended 31 March" with a Note column; the note to the cash flow
	// statement on the next page (no heading) must not yield income or balance lines.
	res := ParseStatements(q2026Mar, loadFixture(t, "jkh_q4_cashflow.txt"))
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityGroup, 12, d(2026, 3, 31), 25_856_623_000},
		{FieldCFO, EntityGroup, 12, d(2025, 3, 31), 41_462_315_000},
		{FieldCFI, EntityGroup, 12, d(2026, 3, 31), -23_477_943_000},
		{FieldCFF, EntityGroup, 12, d(2025, 3, 31), 28_487_825_000},
		{FieldCapexPPE, EntityGroup, 12, d(2026, 3, 31), -17_606_777_000},
		{FieldCapexIntangible, EntityGroup, 12, d(2025, 3, 31), -7_723_511_000},
	})
	for _, f := range res.Facts {
		if f.Field == FieldFinanceCost || f.Field == FieldInventories && f.Page == 3 {
			t.Errorf("ratio-library line %s read from a note (page %d, label %q)", f.Field, f.Page, f.Label)
		}
	}
}

func TestCashFlowBankAndBankLines(t *testing.T) {
	// COMB Q3 (December year end): "For the nine months ended September 30," with Group and Bank
	// column groups; the income statement and statement of financial position give the bank lines.
	res := ParseStatements(q2026Sep, loadFixture(t, "comb_q3_cashflow.txt"))
	if res.Layout != "bank" || res.FYEMonth != time.December {
		t.Fatalf("layout %s fye %v", res.Layout, res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityGroup, 9, d(2026, 9, 30), 5_039_823_000},
		{FieldCFO, EntityCompany, 9, d(2026, 9, 30), 5_673_758_000},
		{FieldCFI, EntityGroup, 9, d(2025, 9, 30), -3_113_261_000},
		{FieldCFF, EntityCompany, 9, d(2026, 9, 30), -8_601_159_000},
		{FieldCapexPPE, EntityGroup, 9, d(2026, 9, 30), -2_978_728_000},
		{FieldInterestIncome, EntityGroup, 9, d(2026, 9, 30), 266_980_584_000},
		{FieldInterestExpense, EntityGroup, 9, d(2026, 9, 30), 145_923_319_000},
		{FieldTotalOpIncome, EntityGroup, 9, d(2026, 9, 30), 160_329_561_000},
		{FieldOperatingExpenses, EntityGroup, 3, d(2026, 9, 30), 16_663_004_000},
		{FieldLoansToCustomers, EntityGroup, 0, d(2026, 9, 30), 2_287_416_633_000},
		{FieldCustomerDeposits, EntityGroup, 0, d(2026, 9, 30), 3_119_003_813_000},
		{FieldTotalLiabilities, EntityGroup, 0, d(2025, 12, 31), 3_041_278_574_000},
		{FieldCash, EntityGroup, 0, d(2026, 9, 30), 86_682_549_000},
	})
}

func TestCashFlowInsurerPeriodEnded(t *testing.T) {
	// HASU Q3: "For the Period Ended 30th September," (cumulative from the December year end),
	// a "Cash Flows from Operating Activities" subtotal above the net figure.
	res := ParseStatements(q2026Sep, loadFixture(t, "hasu_q3_cashflow.txt"))
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityGroup, 9, d(2026, 9, 30), 3_146_962_000},
		{FieldCFO, EntityCompany, 9, d(2025, 9, 30), 3_847_387_000},
		{FieldCFI, EntityGroup, 9, d(2026, 9, 30), -2_513_716_000},
		{FieldCFF, EntityGroup, 9, d(2026, 9, 30), -943_601_000},
		{FieldCapexPPE, EntityGroup, 9, d(2026, 9, 30), -366_104_000},
		{FieldCapexIntangible, EntityCompany, 9, d(2026, 9, 30), -150_150_000},
		{FieldTotalLiabilities, EntityGroup, 0, d(2026, 9, 30), 76_261_502_000},
	})
	for _, f := range res.Facts {
		if BankOnlyField(f.Field) {
			t.Errorf("bank-only line %s kept for an insurer", f.Field)
		}
	}
}

func TestCashFlowSideBySide(t *testing.T) {
	// CABO Q2: the statement of cash flows printed to the right of the statement of financial
	// position on one landscape page, "FOR THE 06 MONTHS ENDED".
	res := ParseStatements(q2026Sep, loadFixture(t, "cabo_q2.txt"))
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityCompany, 6, d(2026, 9, 30), -4_776_000},
		{FieldCFO, EntityCompany, 6, d(2025, 9, 30), 10_678_000},
		{FieldCFI, EntityCompany, 6, d(2026, 9, 30), -12_914_000},
		{FieldCFF, EntityCompany, 6, d(2026, 9, 30), -27_048_000},
	})
}

func TestCashFlowLabels(t *testing.T) {
	cases := map[string]string{
		"Net cash flows from operating activities":               FieldCFO,
		"Net cash (used in)/generated from operating activities": FieldCFO,
		"Net Cash Inflow / (Outflow) from Operating Activities":  FieldCFO,
		"Net cash generated from operations":                     FieldCFO,
		"Net cash flow used in investing activities":             FieldCFI,
		"Net cash from/(used in) financing activities":           FieldCFF,
		"Acquisition of Property Plant & Equipment":              FieldCapexPPE,
		"Purchase of property, plant and equipment (Note 12)":    FieldCapexPPE,
		"Additions to property, plant and equipment":             FieldCapexPPE,
		"Purchase of intangible assets":                          FieldCapexIntangible,
		"Cash generated from operations":                         "",
		"Cash Flows from Operating Activities":                   "",
		"Proceeds from sale of property, plant and equipment":    "",
	}
	for label, want := range cases {
		got, _, _ := matchStatementField(normLabel(label), "cashflow")
		if got != want {
			t.Errorf("%q -> %q, want %q", label, got, want)
		}
	}
}

func TestCashFlowBankYearEndWrappedLabel(t *testing.T) {
	// COMB Q4 2025: the audited year-end cash flow statement wraps a row label onto
	// "Statements of foreign operations", which must not end the statement; the income statement
	// prints operating expenses as "Less: Expenses".
	res := ParseStatements("Interim Financial Statements for the Quarter ended 31st December 2025", loadFixture(t, "comb_q4_cashflow.txt"))
	if res.Layout != "bank" {
		t.Fatalf("layout %s", res.Layout)
	}
	checkFacts(t, res, []wantFact{
		{FieldCFO, EntityGroup, 12, d(2025, 12, 31), 12_105_540_000},
		{FieldCFO, EntityGroup, 12, d(2024, 12, 31), -92_347_097_000},
		{FieldCFI, EntityCompany, 12, d(2025, 12, 31), -6_716_223_000},
		{FieldCFF, EntityGroup, 12, d(2025, 12, 31), -6_607_006_000},
		{FieldCapexPPE, EntityGroup, 12, d(2025, 12, 31), -3_186_791_000},
		{FieldOperatingExpenses, EntityGroup, 12, d(2025, 12, 31), 57_502_998_000},
		{FieldOperatingExpenses, EntityGroup, 3, d(2025, 12, 31), 18_091_177_000},
		{FieldTotalOpIncome, EntityGroup, 12, d(2025, 12, 31), 191_158_269_000},
	})
}
