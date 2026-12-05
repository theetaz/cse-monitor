package filings

import (
	"math"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// A March-year-end company with round numbers, so every figure below can be checked by hand.
// Quarters (revenue / profit to owners): Jun25 100/10, Sep25 110/11, Dec25 120/12, Mar26 130/13,
// Jun26 115/12, Sep26 125/14; 10 shares, so EPS = profit ÷ 10.
func sampleFinancialFacts() ([]db.FilingDocument, []db.FilingFact) {
	docs := []db.FilingDocument{{Symbol: "TEST.N0000", PDFURL: "u", FYEMonth: 3, Layout: "corporate"}}
	var facts []db.FilingFact
	add := func(field string, months int, end time.Time, v float64) {
		facts = append(facts, db.FilingFact{Symbol: "TEST.N0000", PDFURL: "u", Field: field, Entity: pdf.EntityGroup,
			Months: months, PeriodEnd: end, Value: v, Status: pdf.StatusOK, UploadedDate: "2026-11-01"})
	}
	flows := map[string][]struct {
		m   int
		end time.Time
		v   float64
	}{}
	q := func(field string, m int, end time.Time, v float64) {
		flows[field] = append(flows[field], struct {
			m   int
			end time.Time
			v   float64
		}{m, end, v})
	}
	for _, x := range []struct {
		m   int
		end time.Time
		rev float64
		np  float64
	}{
		{3, d(2025, 6, 30), 100, 10}, {3, d(2025, 9, 30), 110, 11}, {3, d(2025, 12, 31), 120, 12}, {3, d(2026, 3, 31), 130, 13},
		{3, d(2026, 6, 30), 115, 12}, {3, d(2026, 9, 30), 125, 14},
		{6, d(2025, 9, 30), 210, 21}, {9, d(2025, 12, 31), 330, 33}, {12, d(2026, 3, 31), 460, 46},
		{6, d(2026, 9, 30), 240, 26}, {12, d(2025, 3, 31), 400, 40},
	} {
		q(pdf.FieldRevenue, x.m, x.end, x.rev)
		q(pdf.FieldProfit, x.m, x.end, x.np)
		q(pdf.FieldProfitParent, x.m, x.end, x.np)
		q(pdf.FieldEPSBasic, x.m, x.end, x.np/10)
	}
	for _, x := range []struct {
		field         string
		s26, f26, s25 float64
	}{
		{pdf.FieldGrossProfit, 96, 184, 84},
		{pdf.FieldOperatingProfit, 40, 72, 34},
		{pdf.FieldPBT, 34, 62, 28},
		{pdf.FieldFinanceCost, -6, -10, -5},
		{pdf.FieldCFO, 30, 55, 25},
		{pdf.FieldCapexPPE, -10, -18, -8},
		{pdf.FieldCapexIntangible, -1, -2, -1},
	} {
		q(x.field, 6, d(2026, 9, 30), x.s26)
		q(x.field, 12, d(2026, 3, 31), x.f26)
		q(x.field, 6, d(2025, 9, 30), x.s25)
	}
	for f, xs := range flows {
		for _, x := range xs {
			add(f, x.m, x.end, x.v)
		}
	}
	for _, b := range []struct {
		field string
		end   time.Time
		v     float64
	}{
		{pdf.FieldEquityParent, d(2026, 9, 30), 500}, {pdf.FieldEquityParent, d(2026, 3, 31), 480},
		{pdf.FieldEquityParent, d(2025, 9, 30), 460}, {pdf.FieldEquityParent, d(2025, 3, 31), 440},
		{pdf.FieldNAVPS, d(2026, 9, 30), 50}, {pdf.FieldNAVPS, d(2026, 3, 31), 48},
		{pdf.FieldNAVPS, d(2025, 9, 30), 46}, {pdf.FieldNAVPS, d(2025, 3, 31), 44},
		{pdf.FieldTotalAssets, d(2026, 9, 30), 1000}, {pdf.FieldTotalAssets, d(2025, 9, 30), 900},
		{pdf.FieldTotalAssets, d(2026, 3, 31), 950}, {pdf.FieldTotalAssets, d(2025, 3, 31), 880},
		{pdf.FieldTotalLiabilities, d(2026, 9, 30), 500}, {pdf.FieldCash, d(2026, 9, 30), 50},
		{pdf.FieldCurrentAssets, d(2026, 9, 30), 300}, {pdf.FieldCurrentLiabilities, d(2026, 9, 30), 200},
		{pdf.FieldInventories, d(2026, 9, 30), 100}, {pdf.FieldInventories, d(2025, 9, 30), 80},
	} {
		add(b.field, 0, b.end, b.v)
	}
	return docs, facts
}

func near(t *testing.T, what string, got *float64, want float64, tol float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = n/a, want %.4f", what, want)
		return
	}
	if math.Abs(*got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f", what, *got, want)
	}
}

func val(m map[string]float64, k string) *float64 {
	v, ok := m[k]
	if !ok {
		return nil
	}
	return &v
}

func ratioByKey(groups []RatioGroup, key string) Ratio {
	for _, g := range groups {
		for _, r := range g.Ratios {
			if r.Key == key {
				return r
			}
		}
	}
	return Ratio{Key: key, Reason: "missing"}
}

var testToday = d(2026, 12, 5)

func TestBuildFinancialsSeries(t *testing.T) {
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	if f.FYEMonth != 3 || f.Entity != pdf.EntityGroup {
		t.Fatalf("fye %d entity %s", f.FYEMonth, f.Entity)
	}
	if len(f.Quarters) == 0 || f.Quarters[0].PeriodEnd != "2026-09-30" || f.Quarters[0].Label != "Q2 FY2026/27" {
		t.Fatalf("latest quarter %+v", f.Quarters)
	}
	q := f.Quarters[0]
	near(t, "Q2 revenue", val(q.Values, MRevenue), 125, 1e-9)
	near(t, "Q2 revenue YoY", val(q.YoY, MRevenue), 13.64, 0.005) // 125 vs 110
	near(t, "Q2 revenue QoQ", val(q.QoQ, MRevenue), 8.70, 0.005)  // 125 vs 115
	near(t, "Q2 EPS", val(q.Values, MEPS), 1.4, 1e-9)
	// Quarterly cash flow from cumulative figures: 6M Sep26 30 − 3M Jun26 (not printed) is not
	// derivable here, but the TTM is.
	near(t, "TTM revenue at Q2", val(q.TTM, MRevenue), 490, 1e-9) // 240 + 460 − 210
	near(t, "ROE at Q2", val(q.Values, MROE), 10.63, 0.005)       // 51 ÷ avg(500, 460)
	near(t, "ROA at Q2", val(q.Values, MROA), 5.37, 0.005)        // 51 ÷ avg(1000, 900)

	if f.TTM == nil {
		t.Fatal("no TTM")
	}
	tt := f.TTM.Values
	near(t, "TTM PAT", val(tt, MPATOwners), 51, 1e-9)
	near(t, "TTM EPS", val(tt, MEPS), 5.1, 1e-9)
	near(t, "TTM CFO", val(tt, MCFO), 60, 1e-9)     // 30 + 55 − 25
	near(t, "TTM capex", val(tt, MCapex), 22, 1e-9) // |−10 − 18 + 8| + |−1 − 2 + 1|
	near(t, "TTM FCF", val(tt, MFCF), 38, 1e-9)     // 60 − 22
	near(t, "TTM finance cost", val(tt, MFinanceCost), 11, 1e-9)
	near(t, "TTM gross margin", val(tt, MGrossMargin), 40, 0.005) // 196 ÷ 490

	if len(f.Annual) < 2 || f.Annual[0].Label != "FY2025/26" || f.Annual[1].Label != "FY2024/25" {
		t.Fatalf("annual %+v", f.Coverage.Years)
	}
	near(t, "FY25/26 revenue", val(f.Annual[0].Values, MRevenue), 460, 1e-9)
	near(t, "FY25/26 revenue YoY", val(f.Annual[0].YoY, MRevenue), 15, 1e-9)
	near(t, "FY25/26 CFO", val(f.Annual[0].Values, MCFO), 55, 1e-9)
	if f.Coverage.CashFlowYears != 1 {
		t.Errorf("cash-flow years %d, want 1", f.Coverage.CashFlowYears)
	}
}

func TestRatioLibraryHandWorked(t *testing.T) {
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	dps := 2.0
	g := f.Ratios(MarketInputs{Price: 60, MarketCap: 600, Shares: 10, DPSTTM: &dps, ShareLine: true}, SetCorporate)
	cases := []struct {
		key  string
		want float64
	}{
		{"grossMargin", 40},
		{"operatingMargin", 15.92},    // 78 ÷ 490
		{"netMargin", 10.41},          // 51 ÷ 490
		{"roe", 10.63},                // 51 ÷ 480
		{"roa", 5.37},                 // 51 ÷ 950
		{"roce", 9.75},                // 78 ÷ (1000 − 200)
		{"currentRatio", 1.5},         // 300 ÷ 200
		{"quickRatio", 1.0},           // (300 − 100) ÷ 200
		{"cashRatio", 0.25},           // 50 ÷ 200
		{"liabilitiesToEquity", 1},    // 500 ÷ 500
		{"equityToAssets", 50},        // 500 ÷ 1000
		{"interestCover", 7.0909},     // 78 ÷ 11
		{"assetTurnover", 0.5158},     // 490 ÷ 950
		{"inventoryTurnover", 3.2667}, // (490 − 196) ÷ avg(100, 80)
		{"inventoryDays", 111.7},      // 365 ÷ 3.2667
		{"cashConversion", 1.1765},    // 60 ÷ 51
		{"fcfMargin", 7.76},           // 38 ÷ 490
		{"capexToRevenue", 4.49},      // 22 ÷ 490
		{"pe", 11.76},                 // 60 ÷ 5.1
		{"pb", 1.2},                   // 60 ÷ 50
		{"ps", 1.2245},                // 600 ÷ 490
		{"dividendYield", 3.3333},     // 2 ÷ 60
		{"payout", 39.22},             // 2 ÷ 5.1
		{"fcfYield", 6.33},            // 38 ÷ 600
		{"evToEbit", 13.46},           // (600 + 500 − 50) ÷ 78
		{"evToSales", 2.1429},         // 1050 ÷ 490
		{"revenueGrowth", 22.5},       // TTM 490 vs TTM Sep25 400 (12M Mar25 + 6M Sep25 − ...) see below
	}
	for _, c := range cases {
		r := ratioByKey(g, c.key)
		if c.key == "revenueGrowth" {
			// TTM to Sep25 needs 6M Sep24, which is not parsed: n/a with a reason.
			if r.Value != nil || r.Reason == "" {
				t.Errorf("revenueGrowth = %v (%s), want n/a with a reason", r.Value, r.Reason)
			}
			continue
		}
		near(t, c.key, r.Value, c.want, 0.006)
	}
	// Missing inputs give n/a with a reason, never zero.
	if r := ratioByKey(f.Ratios(MarketInputs{ShareLine: true}, SetCorporate), "pe"); r.Value != nil || r.Reason == "" {
		t.Errorf("P/E without a price = %v (%q)", r.Value, r.Reason)
	}
	// Non-ordinary lines get no multiples.
	if r := ratioByKey(f.Ratios(MarketInputs{Price: 60, MarketCap: 600, Shares: 10}, SetCorporate), "pb"); r.Value != nil {
		t.Errorf("P/B on a non-ordinary line = %v", *r.Value)
	}
}

func TestBankRatioSet(t *testing.T) {
	end := d(2026, 9, 30)
	docs := []db.FilingDocument{{Symbol: "BANK.N0000", PDFURL: "u", FYEMonth: 12, Layout: "bank"}}
	var facts []db.FilingFact
	add := func(field string, months int, e time.Time, v float64) {
		facts = append(facts, db.FilingFact{Field: field, Entity: pdf.EntityGroup, Months: months, PeriodEnd: e, Value: v, Status: pdf.StatusOK, PDFURL: "u"})
	}
	// TTM = 9M 2026 + FY2025 − 9M 2025.
	for _, x := range []struct {
		field         string
		n26, f25, n25 float64
	}{
		{pdf.FieldGrossIncome, 300, 380, 280},
		{pdf.FieldNetInterest, 120, 150, 110},
		{pdf.FieldTotalOpIncome, 160, 200, 150},
		{pdf.FieldOperatingExpenses, 50, 64, 46},
		{pdf.FieldProfit, 52, 66, 48},
		{pdf.FieldProfitParent, 51, 65, 47},
	} {
		add(x.field, 9, end, x.n26)
		add(x.field, 12, d(2025, 12, 31), x.f25)
		add(x.field, 9, d(2025, 9, 30), x.n25)
	}
	add(pdf.FieldTotalAssets, 0, end, 4000)
	add(pdf.FieldTotalAssets, 0, d(2025, 9, 30), 3600)
	add(pdf.FieldEquityParent, 0, end, 400)
	add(pdf.FieldLoansToCustomers, 0, end, 2300)
	add(pdf.FieldCustomerDeposits, 0, end, 3100)
	f := BuildFinancials("BANK.N0000", docs, facts, 0, testToday)
	if f.RevenueLabel != "Gross income" {
		t.Errorf("revenue label %q", f.RevenueLabel)
	}
	set, _ := ChooseRatioSet("Banks", f.Layout)
	if set != SetBank {
		t.Fatalf("set %s", set)
	}
	g := f.Ratios(MarketInputs{}, set)
	near(t, "NIM proxy", ratioByKey(g, "nimProxy").Value, 4.21, 0.006)           // 160 ÷ avg(4000, 3600)
	near(t, "cost to income", ratioByKey(g, "costToIncome").Value, 32.38, 0.006) // 68 ÷ 210
	near(t, "loans to deposits", ratioByKey(g, "loansToDeposits").Value, 74.19, 0.006)
	if r := ratioByKey(g, "currentRatio"); r.Reason != "missing" {
		t.Errorf("banks get no current ratio, got %+v", r)
	}
}

func TestChooseRatioSet(t *testing.T) {
	cases := []struct{ sector, layout, want string }{
		{"Banks", "bank", SetBank},
		{"Insurance", "insurance", SetInsurer},
		{" - Property & Casualty Insurance", "insurance", SetInsurer},
		{"Banks Finance & Insurance", "insurance", SetInsurer},
		{"Banks Finance & Insurance", "bank", SetBank},
		{"Diversified Financials", "bank", SetBank},
		{"Capital Goods", "corporate", SetCorporate},
		{"", "corporate", SetCorporate},
	}
	for _, c := range cases {
		if got, _ := ChooseRatioSet(c.sector, c.layout); got != c.want {
			t.Errorf("%q/%s -> %s, want %s", c.sector, c.layout, got, c.want)
		}
	}
}

func TestDuPontHandWorked(t *testing.T) {
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	rows := f.DuPont()
	if len(rows) == 0 || rows[0].Label != "TTM to Sep 2026" {
		t.Fatalf("rows %+v", rows)
	}
	r := rows[0]
	near(t, "net margin", r.NetMargin, 10.41, 0.006)               // 51 ÷ 490
	near(t, "asset turnover", r.AssetTurnover, 0.5158, 0.0001)     // 490 ÷ 950
	near(t, "equity multiplier", r.EquityMultiplier, 1.979, 0.001) // 950 ÷ 480
	near(t, "ROE", r.ROE, 10.63, 0.006)
	near(t, "tax burden", r.TaxBurden, 0.75, 0.0001)             // 51 ÷ 68
	near(t, "interest burden", r.InterestBurden, 0.8718, 0.0001) // 68 ÷ 78
	near(t, "EBIT margin", r.EBITMargin, 15.92, 0.006)
	// The product of the five steps equals ROE.
	five := *r.TaxBurden * *r.InterestBurden * (*r.EBITMargin / 100) * *r.AssetTurnover * *r.EquityMultiplier * 100
	if math.Abs(five-*r.ROE) > 0.05 {
		t.Errorf("five-step product %.3f != ROE %.3f", five, *r.ROE)
	}
}

func TestGrahamHandWorked(t *testing.T) {
	if v, ok := GrahamNumber(5.1, 50); !ok || math.Abs(v-75.7463) > 0.001 {
		t.Errorf("Graham number %.4f", v) // √(22.5 × 5.1 × 50)
	}
	if _, ok := GrahamNumber(-1, 50); ok {
		t.Error("Graham number with negative EPS")
	}
	if v, ok := GrahamIntrinsic(5.1, 15, 10); !ok || math.Abs(v-86.394) > 0.001 {
		t.Errorf("Graham formula %.4f", v) // 5.1 × (8.5 + 30) × 4.4 ÷ 10
	}
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	rf := 10.0
	g := f.Graham(60, RiskFree{Pct: &rf, Basis: "test"})
	near(t, "Graham number", g.GrahamNumber, 75.75, 0.006)
	near(t, "margin of safety", g.GrahamNumberMOS, 20.79, 0.006) // (75.75 − 60) ÷ 75.75
	// EPS CAGR FY2024/25 4.00 → FY2025/26 4.60 over one year = 15 %.
	if math.Abs(g.Growth.Pct-15) > 1e-6 {
		t.Errorf("growth %.4f (%s)", g.Growth.Pct, g.Growth.Basis)
	}
	near(t, "Graham formula", g.IntrinsicValue, 86.39, 0.006)
	g = f.Graham(60, RiskFree{})
	if g.IntrinsicValue != nil || len(g.Reasons) == 0 {
		t.Error("Graham formula without a CBSL rate should be n/a with a reason")
	}
}

func TestDCFHandWorked(t *testing.T) {
	// A flat 100 a year forever at 10 % is worth 1,000.
	ps, pe, pt, err := DCFValue(100, 1, 0, 0, 10, 1)
	if err != nil || math.Abs(ps-1000) > 1e-6 || math.Abs(pe-90.909) > 0.001 || math.Abs(pt-909.091) > 0.001 {
		t.Errorf("perpetuity: %.4f %.4f %.4f %v", ps, pe, pt, err)
	}
	if _, _, _, err := DCFValue(100, 1, 5, 10, 10, 5); err == nil {
		t.Error("terminal growth equal to the discount rate must fail")
	}
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	rf := 10.0
	v := f.DCF(60, 10, RiskFree{Pct: &rf}, SetCorporate)
	if v.BaseKind != "fcf" || v.BaseCashFlow == nil || *v.BaseCashFlow != 38 {
		t.Fatalf("base %s %v", v.BaseKind, v.BaseCashFlow)
	}
	base := v.Scenarios[1]
	if base.Name != "base" || base.GrowthPct != 15 || base.DiscountPct != 16 || base.TerminalGrowthPct != 4 {
		t.Fatalf("base scenario %+v", base)
	}
	// 38 growing 15 % for 5 years at 16 %, then 4 %: 185.142 + 315.381 = 500.523 → 50.05 a share.
	near(t, "base value per share", base.ValuePerShare, 50.05, 0.006)
	near(t, "upside", base.UpsidePct, -16.58, 0.01)
	if !(*v.Scenarios[0].ValuePerShare < *base.ValuePerShare && *base.ValuePerShare < *v.Scenarios[2].ValuePerShare) {
		t.Error("bear < base < bull expected")
	}

	// Without cash flow the model falls back to earnings, labelled.
	var noCF []db.FilingFact
	for _, x := range facts {
		if !pdf.CashFlowField(x.Field) {
			noCF = append(noCF, x)
		}
	}
	f2 := BuildFinancials("TEST.N0000", docs, noCF, 10, testToday)
	v2 := f2.DCF(60, 10, RiskFree{Pct: &rf}, SetCorporate)
	if v2.BaseKind != "earnings" || v2.FallbackReason == "" || *v2.BaseCashFlow != 51 {
		t.Errorf("fallback %s %q %v", v2.BaseKind, v2.FallbackReason, v2.BaseCashFlow)
	}
	// Banks and insurers discount earnings even when free cash flow is parsed.
	v3 := f.DCF(60, 10, RiskFree{Pct: &rf}, SetBank)
	if v3.BaseKind != "earnings" || *v3.BaseCashFlow != 51 || v3.FCF == nil || v3.FallbackReason == "" {
		t.Errorf("bank base %s %v %q", v3.BaseKind, v3.BaseCashFlow, v3.FallbackReason)
	}
}

func TestSafetyMetrics(t *testing.T) {
	docs, facts := sampleFinancialFacts()
	f := BuildFinancials("TEST.N0000", docs, facts, 10, testToday)
	years := []DividendYear{
		{FiscalYear: "FY2026/27", DPS: 1, Partial: true},
		{FiscalYear: "FY2025/26", DPS: 2},
		{FiscalYear: "FY2024/25", DPS: 1.5},
		{FiscalYear: "FY2023/24", DPS: 0},
		{FiscalYear: "FY2022/23", DPS: 1},
	}
	coe := 16.0
	sv := f.Safety(years, &coe)
	get := func(k string) SafetyMetric {
		for _, m := range sv.Metrics {
			if m.Key == k {
				return m
			}
		}
		t.Fatalf("metric %s missing", k)
		return SafetyMetric{}
	}
	near(t, "earnings power", get("earningsPower").Value, 4.3, 1e-9)            // mean(4.6, 4.0)
	near(t, "EPV", get("earningsPowerValue").Value, 26.88, 0.006)               // 4.3 ÷ 0.16
	near(t, "EPS hit rate", get("epsHitRate").Value, 100, 1e-9)                 // Jun26 1.2 > 1.0, Sep26 1.4 > 1.1
	near(t, "dividend consistency", get("dividendConsistency").Value, 75, 1e-9) // 3 of 4 completed years
	near(t, "dividend streak", get("dividendStreak").Value, 2, 1e-9)
	near(t, "loss quarters", get("lossQuarters").Value, 0, 1e-9)
}

func TestDividendView(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	events := []cse.DividendEvent{
		{Kind: "cash", PeriodType: cse.PeriodFirstInterim, FinancialYear: "2025/26", VotingDPS: p(1), XDDate: "2025-11-14"},
		{Kind: "cash", PeriodType: cse.PeriodFinal, FinancialYear: "2025/26", VotingDPS: p(1.5), XDDate: "2026-06-05"},
		{Kind: "cash", PeriodType: cse.PeriodFirstInterim, FinancialYear: "2026/27", VotingDPS: p(0.5), XDDate: "2026-11-12"},
		// Before a 1:2 sub-division effective 2024-01-10: declared 4, comparable 2.
		{Kind: "cash", PeriodType: cse.PeriodFinal, FinancialYear: "2022/23", VotingDPS: p(4), XDDate: "2023-06-01"},
	}
	splits := []cse.ShareSplit{{AnnouncedOn: "2023-12-01", EffectiveOn: "2024-01-10", VotingFactor: 2}}
	prices := []cse.ChartPoint{
		{Date: "2025-12-05", Price: 40}, {Date: "2026-03-31", Price: 50},
		{Date: "2026-06-04", Price: 45}, {Date: "2026-11-11", Price: 25}, {Date: "2026-12-04", Price: 30},
	}
	v := BuildDividendView(DividendInputs{
		Symbol: "TEST.N0000", Events: events, Splits: splits, FYEMonth: time.March, Prices: prices, Now: testToday,
		AnnualEPS: map[string]float64{"FY2025/26": 5},
	})
	byFY := map[string]DividendYear{}
	for _, y := range v.Years {
		byFY[y.FiscalYear] = y
	}
	fy := byFY["FY2025/26"]
	if fy.DPS != 2.5 || fy.Events != 2 {
		t.Errorf("FY2025/26 DPS %.2f events %d", fy.DPS, fy.Events)
	}
	near(t, "payout", fy.PayoutPct, 50, 1e-9)     // 2.5 ÷ 5
	near(t, "FY-end yield", fy.YieldPct, 5, 1e-9) // 2.5 ÷ 50 (close on 31 Mar 2026)
	if !byFY["FY2026/27"].Partial {
		t.Error("current financial year should be partial")
	}
	if y, ok := byFY["FY2023/24"]; !ok || y.DPS != 0 {
		t.Errorf("gap year FY2023/24 should be present with zero DPS: %+v", y)
	}
	if byFY["FY2022/23"].DPS != 2 {
		t.Errorf("split-adjusted FY2022/23 DPS %.2f, want 2", byFY["FY2022/23"].DPS)
	}
	// Event yield on the close before XD: 1.5 ÷ 45.
	for _, e := range v.Events {
		if e.XDDate == "2026-06-05" {
			near(t, "event yield", e.YieldPct, 3.33, 0.006)
		}
	}
	if v.Years[0].FiscalYear != "FY2026/27" {
		t.Errorf("newest first: %s", v.Years[0].FiscalYear)
	}
}

func TestSectorSnapshot(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	peers := []PeerPoint{
		{Symbol: "A", PE: p(8), PB: p(1), DY: p(5), ROE: p(12)},
		{Symbol: "B", PE: p(10), PB: p(1.5), DY: p(3), ROE: p(15)},
		{Symbol: "C", PE: p(-4), PB: p(0.8), DY: p(0), ROE: p(-5)},
		{Symbol: "D", PE: p(14), PB: p(2), ROE: p(18)},
		{Symbol: "E", PE: p(20), PB: p(3), DY: p(1)},
	}
	snap := BuildSnapshot(peers[1], peers, "Capital Goods.", 6)
	m := map[string]SnapshotMetric{}
	for _, x := range snap.Metrics {
		m[x.Key] = x
	}
	near(t, "P/E median (positive only)", m["pe"].Median, 12, 1e-9) // 8, 10, 14, 20
	near(t, "P/B median", m["pb"].Median, 1.5, 1e-9)
	near(t, "DY median", m["dy"].Median, 2, 1e-9) // 0, 1, 3, 5
	near(t, "ROE median", m["roe"].Median, 13.5, 1e-9)
	if m["pe"].Position != "below" || m["pb"].Position != "near" {
		t.Errorf("positions %s %s", m["pe"].Position, m["pb"].Position)
	}
	if m["evEbit"].Median != nil || m["evEbit"].Reason == "" {
		t.Error("EV/EBIT with no peers should be n/a with a reason")
	}
	if SectorKey("FOOD BEVERAGE & TOBACCO") != SectorKey("Food, Beverage & Tobacco") || SectorKey("Capital Goods.") != "capital goods" ||
		SectorKey("Diversified Financial") != "diversified financials" || SectorKey("Materials (1510)") != "materials" {
		t.Error("sector keys do not normalise")
	}
}
