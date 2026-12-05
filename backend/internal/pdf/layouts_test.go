package pdf

import (
	"testing"
	"time"
)

// Statement layouts that parser version 4 could not read (stored as "unsupported" or with mixed
// columns). Each fixture is an excerpt of the statement pages of a real CSE filing; the expected
// values were checked by hand against the printed statements.

func TestLayoutTwoDigitYearDates(t *testing.T) {
	// CALT Q2 2026/27: "30-Sep-26" column dates; the EPS row is printed several characters to
	// the right of the other rows, so it is read in column order.
	res := ParseStatements(q2026Sep, loadFixture(t, "calt_q2.txt"))
	if !res.Supported || res.FYEMonth != time.March {
		t.Fatalf("supported %v fye %v (%s)", res.Supported, res.FYEMonth, res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), -2.13},
		{FieldEPSBasic, EntityCompany, 3, d(2025, 9, 30), 1.54},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), -10.66},
		{FieldEPSBasic, EntityCompany, 6, d(2025, 9, 30), 5.81},
		{FieldProfit, EntityCompany, 6, d(2026, 9, 30), -3_511_190_150},
		{FieldNetInterest, EntityCompany, 3, d(2026, 9, 30), 233_871_456},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 23.11},
		{FieldNAVPS, EntityCompany, 0, d(2026, 3, 31), 33.76},
	})

	// CIND Q2 2026/27: "30/09/26" dates and a lone "FOR THE SIX MONTHS ENDED" phrase on the left.
	res = ParseStatements(q2026Sep, loadFixture(t, "cind_q2.txt"))
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 15.55},
		{FieldProfitParent, EntityGroup, 6, d(2026, 9, 30), 376_259_000},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 211.80},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 211.78},
	})
}

func TestLayoutOtherDateForms(t *testing.T) {
	// LMF Q2: "2026.09.30" column dates.
	res := ParseStatements(q2026Sep, loadFixture(t, "lmf_q2.txt"))
	if !res.Supported || res.FYEMonth != time.March {
		t.Fatalf("lmf: supported %v fye %v (%s)", res.Supported, res.FYEMonth, res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 6_818_067_000},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 12_665_526_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 2.43},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 3.49},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 105.14},
	})

	// HDFC Q3 (December year end): "30‐Sep‐2026" with Unicode hyphens, amounts in "Rs. Mn".
	res = ParseStatements(q2026Sep, loadFixture(t, "hdfc_q3.txt"))
	if !res.Supported || res.Layout != "bank" || res.FYEMonth != time.December {
		t.Fatalf("hdfc: supported %v layout %s fye %v (%s)", res.Supported, res.Layout, res.FYEMonth, res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 2.02},
		{FieldEPSBasic, EntityCompany, 9, d(2026, 9, 30), 3.64},
		{FieldProfit, EntityCompany, 9, d(2026, 9, 30), 235_000_000},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 120.35},
		{FieldNAVPS, EntityCompany, 0, d(2025, 12, 31), 116.71},
	})

	// SINH Q2: "30-Sep-2026", "Period Ended," and the year end only in the notes ("the year
	// ended 31 March 2026").
	res = ParseStatements(q2026Sep, loadFixture(t, "sinh_q2.txt"))
	if res.FYEMonth != time.March {
		t.Fatalf("sinh: fye %v", res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityCompany, 6, d(2026, 9, 30), 1_161_188_995},
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 608_210_671},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), 0.29},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 0.16},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 2.96},
	})
}

func TestLayoutSideBySideStatements(t *testing.T) {
	// CABO Q2: income statement, statement of financial position and cash flow statement side by
	// side on one landscape page, an "Audited 31/03/26" full-year column beside the interim ones,
	// and a wrapped "statement of comprehensive income" row label that is not a heading.
	res := ParseStatements(q2026Sep, loadFixture(t, "cabo_q2.txt"))
	if !res.Supported {
		t.Fatalf("not supported: %s", res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 38_466_000},
		{FieldRevenue, EntityCompany, 6, d(2026, 9, 30), 76_579_000},
		{FieldRevenue, EntityCompany, 12, d(2026, 3, 31), 142_881_000},
		{FieldProfit, EntityCompany, 6, d(2026, 9, 30), 173_097_000},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 0.91},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), 9.60},
		{FieldEPSBasic, EntityCompany, 12, d(2026, 3, 31), 15.06},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 320.16},
		{FieldTotalEquity, EntityCompany, 0, d(2026, 9, 30), 5_773_208_000},
	})
	for _, f := range res.Facts {
		if f.Months == 6 && f.PeriodEnd.Equal(d(2026, 3, 31)) {
			t.Errorf("full-year column read as six months: %+v", f)
		}
	}
}

func TestLayoutShortPeriodLabels(t *testing.T) {
	// BUKI Q2: "2Q" / "6M" over "2026/27" columns, under a title line "for the six months ended".
	res := ParseStatements(q2026Sep, loadFixture(t, "buki_q2.txt"))
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 103_276_153_000},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 192_822_724_000},
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), 5_866_941_000},
		{FieldProfitParent, EntityGroup, 6, d(2026, 9, 30), 10_261_868_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 56.69},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 99.78},
		{FieldEPSBasic, EntityGroup, 6, d(2025, 9, 30), 100.22},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 5.52},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), 5.58},
	})
}

func TestLayoutMonthRanges(t *testing.T) {
	// LIOC Q2: "July- Sep" / "Apr- Sep" under "Three/Six Months Ended" over "2026-27" columns.
	res := ParseStatements(q2026Sep, loadFixture(t, "lioc_q2.txt"))
	if !res.Supported {
		t.Fatalf("lioc not supported: %s", res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 97_311_908_000},
		{FieldRevenue, EntityCompany, 6, d(2025, 9, 30), 132_894_520_000},
		{FieldProfit, EntityCompany, 6, d(2026, 9, 30), 2_489_809_000},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 1.81},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), 4.68},
		{FieldEPSBasic, EntityCompany, 6, d(2025, 9, 30), 9.92},
	})

	// FCT Q2: "July - September" / "April - September" beside a left-hand "For the period", and a
	// balance sheet whose "30 September | 31 March" line sits above "2026 | 2026".
	res = ParseStatements(q2026Sep, loadFixture(t, "fct_q2.txt"))
	if res.FYEMonth != time.March {
		t.Fatalf("fct: fye %v", res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), 0.33},
		{FieldEPSBasic, EntityCompany, 6, d(2026, 9, 30), -0.87},
		{FieldProfit, EntityCompany, 6, d(2026, 9, 30), -536_902_000},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 11.55},
		{FieldNAVPS, EntityCompany, 0, d(2026, 3, 31), 12.43},
		{FieldTotalEquity, EntityCompany, 0, d(2026, 3, 31), 7_649_357_000},
	})
}

func TestLayoutTwoLineYearEndAndForeignCurrency(t *testing.T) {
	// TJL Q2 (March year end): "Period Ended" and "Year Ended" with "30 September" / "31 March"
	// on the next header line. Version 4 voted September as the year end and read the six-month
	// column as twelve months (P/E 485). The US-dollar convenience translation is skipped.
	res := ParseStatements(q2026Sep, loadFixture(t, "tjl_q2.txt"))
	if res.FYEMonth != time.March {
		t.Fatalf("fye %v, want March", res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 18_309_930_000},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 33_946_718_000},
		{FieldRevenue, EntityGroup, 12, d(2026, 3, 31), 60_044_407_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 0.56},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), -0.11},
		{FieldEPSBasic, EntityGroup, 12, d(2026, 3, 31), 0.07},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 46.88},
		{FieldNAVPS, EntityGroup, 0, d(2026, 3, 31), 44.90},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 43.31},
	})
	for _, f := range res.Facts {
		if f.Months == 12 && f.PeriodEnd.Equal(d(2026, 9, 30)) {
			t.Errorf("12-month fact at the interim period end: %+v", f)
		}
		if f.Field == FieldRevenue && f.Value > 0 && f.Value < 1e9 {
			t.Errorf("US-dollar statement read as rupees: %+v", f)
		}
	}
}

func TestLayoutFinanceCompanyRows(t *testing.T) {
	// LOLC Q2: "Basic, profit for the period attributable to ordinary equity holders of the
	// parent" EPS rows, and totals preferred over the "continuing operations" sub-totals.
	res := ParseStatements(q2026Sep, loadFixture(t, "lolc_q2.txt"))
	if !res.Supported || res.Layout != "bank" {
		t.Fatalf("supported %v layout %s", res.Supported, res.Layout)
	}
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 18.69},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 31.70},
		{FieldEPSBasic, EntityGroup, 3, d(2025, 9, 30), 16.97},
		{FieldEPSDiluted, EntityGroup, 6, d(2026, 9, 30), 31.70},
		{FieldProfit, EntityGroup, 3, d(2025, 9, 30), 9_810_944_000}, // total, not 10,267,654 continuing
		{FieldProfitParent, EntityGroup, 3, d(2025, 9, 30), 8_063_155_000},
		{FieldGrossIncome, EntityGroup, 6, d(2026, 9, 30), 250_899_856_000},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 886.62},
		{FieldNAVPS, EntityGroup, 0, d(2026, 3, 31), 824.79},
	})
}

func TestLayoutMonthFirstDates(t *testing.T) {
	// MBSL Q3 2026: "9/30/2026" and "12/31/2025" column dates (month first) and a December year
	// end that is only known from the comparative balance sheet date.
	res := ParseStatements(q2026Sep, loadFixture(t, "mbsl_q3.txt"))
	if !res.Supported || res.FYEMonth != time.December {
		t.Fatalf("supported %v fye %v (%s)", res.Supported, res.FYEMonth, res.Reason)
	}
	checkFacts(t, res, []wantFact{
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), -0.26},
		{FieldEPSBasic, EntityGroup, 9, d(2026, 9, 30), -0.39},
		{FieldEPSBasic, EntityCompany, 9, d(2025, 9, 30), 0.39},
		{FieldProfit, EntityGroup, 9, d(2026, 9, 30), -281_166_000},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 7.74},
		{FieldNAVPS, EntityCompany, 0, d(2025, 12, 31), 7.88},
	})
}

func TestDateForms(t *testing.T) {
	cases := map[string]time.Time{
		"30/09/26":           d(2026, 9, 30),
		"30-Sep-26":          d(2026, 9, 30),
		"30-Sep-2026":        d(2026, 9, 30),
		"2026.09.30":         d(2026, 9, 30),
		"31st March, 2026":   d(2026, 3, 31),
		"September 30, 2026": d(2026, 9, 30),
		"9/30/2026":          d(2026, 9, 30),
		"12/31/2025":         d(2025, 12, 31),
	}
	for in, want := range cases {
		got, ok := parseAnyDate(in)
		if !ok || !got.Equal(want) {
			t.Errorf("%q: got %v %v, want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"12.1.10", "3.1/26", "Note 4.2"} {
		if got, ok := parseAnyDate(in); ok {
			t.Errorf("%q read as a date %v", in, got)
		}
	}
	if n := len(findDates("   Lowest price recorded       79.50 (30.09.26)     81.00 (04.07.25)")); n != 2 {
		t.Errorf("findDates: %d dates", n)
	}
	if isYearHeaderLine("   Lowest price recorded       79.50 (30.09.26)     81.00 (04.07.25)") {
		t.Error("a price row with dates in brackets is not a column header")
	}
}

func TestPhraseMonths(t *testing.T) {
	cases := map[string]int{
		"2Q": 3, "Q3": 3, "6M": 6, "9M": 9, "YTD": -1, "July - September": 3, "Apr- Sep": 6,
		"January to September": 9, "Oct - Sep": 12, "Three months": 3, "Year ended": 12,
	}
	for in, want := range cases {
		ps := findPhrases("        " + in + "        ")
		if len(ps) != 1 || ps[0].Months != want {
			t.Errorf("%q: %+v, want months %d", in, ps, want)
		}
	}
}
