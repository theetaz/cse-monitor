package pdf

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const q2026Sep = "Interim Financial Statements for the Quarter ended 30th September 2026"

func loadFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func d(y, m, day int) time.Time { return time.Date(y, time.Month(m), day, 0, 0, 0, 0, time.UTC) }

type wantFact struct {
	field  string
	entity string
	months int
	end    time.Time
	value  float64
}

func findFact(facts []Fact, w wantFact) (Fact, bool) {
	for _, f := range facts {
		if f.Field == w.field && f.Entity == w.entity && f.Months == w.months && f.PeriodEnd.Equal(w.end) {
			return f, true
		}
	}
	return Fact{}, false
}

func checkFacts(t *testing.T, res *StatementParse, wants []wantFact) {
	t.Helper()
	for _, w := range wants {
		f, ok := findFact(res.Facts, w)
		if !ok {
			t.Errorf("missing %s %s %dM %s", w.field, w.entity, w.months, w.end.Format("2006-01-02"))
			continue
		}
		if math.Abs(f.Value-w.value) > 0.5 {
			t.Errorf("%s %s %dM %s = %.2f, want %.2f (label %q)", w.field, w.entity, w.months, w.end.Format("2006-01-02"), f.Value, w.value, f.Label)
		}
	}
}

// Values below were checked by hand against the PDF text of each filing.
func TestParseStatementsConglomerateJKH(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "jkh_q2.txt"))
	if !res.Supported || res.Layout != "corporate" || res.FYEMonth != time.March || !res.PeriodEnd.Equal(d(2026, 9, 30)) {
		t.Fatalf("unexpected doc metadata: %+v", res)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 142_088_699_000}, // "Total revenue", not the sub-line
		{FieldRevenue, EntityGroup, 3, d(2025, 9, 30), 144_755_228_000},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 283_736_159_000},
		{FieldPBT, EntityGroup, 3, d(2026, 9, 30), 7_952_234_000},
		{FieldProfit, EntityGroup, 6, d(2026, 9, 30), 6_596_357_000},
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), 5_170_314_000},
		{FieldProfitParent, EntityGroup, 6, d(2025, 9, 30), 849_111_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 0.29},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 0.30},
		{FieldEPSBasic, EntityGroup, 6, d(2025, 9, 30), 0.05},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 23.60},
		{FieldNAVPS, EntityGroup, 0, d(2026, 3, 31), 23.38},
		{FieldEquityParent, EntityGroup, 0, d(2026, 9, 30), 418_629_778_000},
		// Company-only statements are kept apart from the group.
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 1_038_734_000},
		{FieldPBT, EntityCompany, 3, d(2026, 9, 30), -718_843_000},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 14.16},
	})
}

func TestParseStatementsBankCOMB(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "comb_q3.txt"))
	if res.Layout != "bank" || res.FYEMonth != time.December {
		t.Fatalf("layout=%s fye=%v", res.Layout, res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		// nine-month (cumulative) columns come first in this layout, the quarter second
		{FieldGrossIncome, EntityGroup, 9, d(2026, 9, 30), 318_790_090_000},
		{FieldGrossIncome, EntityGroup, 3, d(2026, 9, 30), 109_627_207_000},
		{FieldNetInterest, EntityGroup, 3, d(2025, 9, 30), 34_671_662_000},
		{FieldPBT, EntityGroup, 9, d(2026, 9, 30), 79_737_025_000},
		{FieldProfitParent, EntityGroup, 3, d(2026, 9, 30), 16_440_969_000},
		{FieldEPSBasic, EntityGroup, 9, d(2026, 9, 30), 31.08},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 9.95},
		{FieldEPSBasic, EntityCompany, 9, d(2026, 9, 30), 29.97},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 224.63},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 218.53},
		{FieldEquityParent, EntityGroup, 0, d(2026, 9, 30), 371_635_799_000},
		{FieldEquityParent, EntityCompany, 0, d(2026, 9, 30), 361_550_801_000},
	})
	if _, ok := findFact(res.Facts, wantFact{field: FieldPBT, entity: EntityGroup, months: 9, end: d(2026, 9, 30)}); !ok {
		t.Fatal("PBT must not be confused with operating profit before taxes on financial services")
	}
}

func TestParseStatementsInsurerHASU(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "hasu_q3.txt"))
	if res.Layout != "insurance" || res.FYEMonth != time.December {
		t.Fatalf("layout=%s fye=%v", res.Layout, res.FYEMonth)
	}
	checkFacts(t, res, []wantFact{
		{FieldGWP, EntityGroup, 9, d(2026, 9, 30), 28_475_750_000}, // "For the Period Ended" -> 9M from Dec FYE
		{FieldGWP, EntityGroup, 12, d(2025, 12, 31), 30_450_397_000},
		{FieldGWP, EntityCompany, 9, d(2026, 9, 30), 19_373_029_000},
		{FieldGWP, EntityGroup, 3, d(2026, 9, 30), 10_105_412_000},
		{FieldProfit, EntityGroup, 9, d(2026, 9, 30), 770_575_000},
		{FieldProfitParent, EntityGroup, 9, d(2026, 9, 30), 770_575_000}, // not the total comprehensive income row
		{FieldEPSBasic, EntityGroup, 9, d(2026, 9, 30), 5.14},
		{FieldEPSBasic, EntityGroup, 12, d(2025, 12, 31), 15.90},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 1.19},
		{FieldTotalEquity, EntityGroup, 0, d(2026, 9, 30), 13_230_398_000},
	})
}

func TestParseStatementsPlantationKVAL(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "kval_q2.txt"))
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 5_540_969_000},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 10_537_341_000},
		{FieldRevenue, EntityGroup, 12, d(2026, 3, 31), 19_436_430_000}, // audited year column printed left of the labels
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 1_949_523_000},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 2.21},
		{FieldEPSBasic, EntityGroup, 12, d(2026, 3, 31), 12.18},
		{FieldProfitParent, EntityGroup, 6, d(2026, 9, 30), 342_943_000},
		{FieldEquityParent, EntityGroup, 0, d(2026, 9, 30), 9_548_510_000},
		{FieldEquityParent, EntityCompany, 0, d(2026, 9, 30), 6_413_349_000},
		{FieldNAVPS, EntityGroup, 0, d(2026, 9, 30), 140.42},
	})
}

func TestParseStatementsSmallCapRupeesRFL(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "rfl_q2.txt"))
	checkFacts(t, res, []wantFact{
		// This filing reports in rupees, not Rs.'000.
		{FieldRevenue, EntityCompany, 3, d(2026, 9, 30), 37_526_899},
		{FieldRevenue, EntityCompany, 6, d(2026, 9, 30), 65_972_876},
		{FieldProfit, EntityCompany, 6, d(2026, 9, 30), -21_765_434},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 9, 30), -0.60},
		{FieldNAVPS, EntityCompany, 0, d(2026, 9, 30), 35.56},
		{FieldNAVPS, EntityCompany, 0, d(2026, 3, 31), 37.15},
	})
}

func TestParseStatementsNoText(t *testing.T) {
	res := ParseStatements(q2026Sep, "   \f  ")
	if res.Supported || res.Reason == "" {
		t.Fatalf("expected an unsupported result for an empty (scanned) PDF, got %+v", res)
	}
}

func TestParseNumericField(t *testing.T) {
	cases := map[string]struct {
		v        float64
		ok, nil_ bool
		pct      bool
	}{
		"1,234,567": {1234567, true, false, false},
		"(5,678)":   {-5678, true, false, false},
		"0.29":      {0.29, true, false, false},
		"(0.60)":    {-0.6, true, false, false},
		"-":         {0, true, true, false},
		">(100)":    {-100, true, false, true},
		"12.5%":     {12.5, true, false, true},
		"5.64.":     {5.64, true, false, false},
		"Rs.'000":   {0, false, false, false},
		"2025/26":   {0, false, false, false},
		"1,23,456":  {0, false, false, false},
	}
	for in, want := range cases {
		nv, ok := parseNumericField(field{Text: in})
		if ok != want.ok {
			t.Errorf("%q ok=%v want %v", in, ok, want.ok)
			continue
		}
		if !ok {
			continue
		}
		if nv.Nil != want.nil_ || nv.Pct != want.pct || math.Abs(nv.Value-want.v) > 1e-9 {
			t.Errorf("%q -> %+v, want %+v", in, nv, want)
		}
	}
}

func TestPeriodEndFromTitle(t *testing.T) {
	cases := map[string]time.Time{
		"Interim Financial Statements for the Quarter ended 30th September 2026": d(2026, 9, 30),
		"Interim Financial Statements as @ 30th June 2025":                       d(2025, 6, 30),
		"Interim Financial Statements as of 31st March 2025":                     d(2025, 3, 31),
		"Interim Financial Statements for the period ended 31.12.2025":           d(2025, 12, 31),
		"Interim Financial Statements - September 30, 2026":                      d(2026, 9, 30),
	}
	for title, want := range cases {
		got, ok := PeriodEndFromTitle(title)
		if !ok || !got.Equal(want) {
			t.Errorf("%q -> %v (%v), want %v", title, got, ok, want)
		}
	}
}

func TestNormLabel(t *testing.T) {
	cases := map[string]string{
		"Profit / (Loss) for the Period":           "profit for the period",
		"(Loss)/profit before tax":                 "profit before tax",
		"Earnings per share ( Rs )":                "earnings per share",
		"Less: Income tax expense":                 "income tax expense",
		"Basic earnings per ordinary share (Rs.)":  "basic earnings per ordinary share",
		"Net Asset Value per Ordinary Share (Rs.)": "net asset value per ordinary share",
	}
	for in, want := range cases {
		if got := normLabel(in); got != want {
			t.Errorf("normLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// A fourth-quarter filing: the fiscal year ends on the document period end, so the year end
// comes from the "For the year ended 31 March" column header rather than a comparison date.
func TestParseStatementsFourthQuarterJKH(t *testing.T) {
	res := ParseStatements("Interim Financial Statements for the Quarter ended 31st March 2026", loadFixture(t, "jkh_q4.txt"))
	if res.FYEMonth != time.March || len(res.Warnings) != 0 {
		t.Fatalf("fye=%v warnings=%v", res.FYEMonth, res.Warnings)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 3, 31), 144_889_127_000},
		{FieldRevenue, EntityGroup, 12, d(2026, 3, 31), 528_850_693_000},
		{FieldProfitParent, EntityGroup, 12, d(2026, 3, 31), 13_639_565_000},
		{FieldEPSBasic, EntityGroup, 12, d(2026, 3, 31), 0.77},
		{FieldEPSBasic, EntityGroup, 12, d(2025, 3, 31), 0.32},
		{FieldNAVPS, EntityGroup, 0, d(2026, 3, 31), 23.43},
	})
}

// "Twelve Months Ended 31st" with "March" wrapped onto the next header line.
func TestParseStatementsWrappedYearHeaderRFL(t *testing.T) {
	res := ParseStatements("Interim Financial Statements for the Quarter ended 31st March 2026", loadFixture(t, "rfl_q4.txt"))
	if res.FYEMonth != time.March {
		t.Fatalf("fye=%v warnings=%v", res.FYEMonth, res.Warnings)
	}
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityCompany, 12, d(2026, 3, 31), 212_748_621},
		{FieldEPSBasic, EntityCompany, 12, d(2026, 3, 31), 0.31},
		{FieldEPSBasic, EntityCompany, 3, d(2026, 3, 31), 0.08},
		{FieldNAVPS, EntityCompany, 0, d(2026, 3, 31), 25.51},
		{FieldTotalEquity, EntityCompany, 0, d(2026, 3, 31), 510_289_230},
	})
}

// Segment notes print "Total assets" per business line with a negative eliminations column;
// only the statement of financial position may supply total assets.
func TestParseStatementsSkipsSegmentNotes(t *testing.T) {
	res := ParseStatements(q2026Sep, loadFixture(t, "comb_q3_segments.txt"))
	for _, f := range res.Facts {
		if f.Page == 2 {
			t.Errorf("fact from the segment page: %s %s %v %v (%q)", f.Field, f.Entity, f.PeriodEnd.Format("2006-01-02"), f.Value, f.Label)
		}
		if f.Field == FieldTotalAssets && f.Value <= 0 {
			t.Errorf("non-positive total assets %v", f.Value)
		}
	}
	checkFacts(t, res, []wantFact{
		{FieldTotalAssets, EntityGroup, 0, d(2026, 9, 30), 3_874_945_173_000},
		{FieldTotalAssets, EntityCompany, 0, d(2025, 12, 31), 3_257_948_212_000},
	})
}
