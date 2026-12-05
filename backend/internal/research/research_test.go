package research

import (
	"math"
	"strings"
	"testing"
	"time"
)

func near(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %v", name, want)
	}
	if math.Abs(*got-want) > 1e-6 {
		t.Fatalf("%s: got %v, want %v", name, *got, want)
	}
}

func TestIndexAddsDividendsAndGuardsCorporateActions(t *testing.T) {
	closes := []Point{{"2026-01-05", 100}, {"2026-01-06", 110}, {"2026-01-07", 99}, {"2026-01-08", 297}}
	idx := Index(closes, map[string]float64{"2026-01-07": 1}, true)
	// r2 = +10%, r3 = (99+1)/110 − 1 = −9.0909%, r4 = +200% → guarded to 0.
	want := []float64{1, 1.1, 1.1 * (100.0 / 110.0), 1.1 * (100.0 / 110.0)}
	for i, w := range want {
		if math.Abs(idx[i].Value-w) > 1e-12 {
			t.Fatalf("index[%d] = %v, want %v", i, idx[i].Value, w)
		}
	}
	unguarded := Index(closes, nil, false)
	if math.Abs(unguarded[3].Value-2.97) > 1e-12 {
		t.Fatalf("unguarded last = %v, want 2.97", unguarded[3].Value)
	}
}

func TestWeekKeyAndWeeklyReturns(t *testing.T) {
	if k := WeekKey("2026-01-01"); k != "2026-W01" {
		t.Fatalf("WeekKey(2026-01-01) = %s", k)
	}
	if k := WeekKey("2024-12-30"); k != "2025-W01" {
		t.Fatalf("WeekKey(2024-12-30) = %s", k)
	}
	if n := nextWeek("2025-W52"); n != "2026-W01" {
		t.Fatalf("nextWeek(2025-W52) = %s", n)
	}
	s := []Point{
		{"2026-01-05", 100}, {"2026-01-09", 102}, // W02 close 102
		{"2026-01-12", 101}, {"2026-01-16", 107.1}, // W03 close 107.1 → +5%
		{"2026-01-30", 50}, // W05: W04 missing → no return
		{"2026-02-06", 55}, // W06: +10%
	}
	w := WeeklyReturns(s)
	if len(w) != 2 {
		t.Fatalf("weekly returns = %v", w)
	}
	near(t, "W03", ptr(w["2026-W03"]), 0.05)
	near(t, "W06", ptr(w["2026-W06"]), 0.10)
}

func TestOLSExactLine(t *testing.T) {
	x := []float64{-2, -1, 0, 1, 2}
	y := []float64{-3, -1, 1, 3, 5}
	r, ok := OLS(y, x)
	if !ok || math.Abs(r.Beta-2) > 1e-12 || math.Abs(r.Alpha-1) > 1e-12 || math.Abs(r.R2-1) > 1e-12 || r.SE != 0 {
		t.Fatalf("OLS = %+v ok=%v", r, ok)
	}
	// Hand-worked noisy example: x = 1..4, y = 1,3,2,4 → b = 0.8, a = 0.5,
	// residuals 0.3, −0.5... SSE = 1.8, SE = sqrt(1.8/2/5) = 0.4243, R² = 3.2/5 = 0.64.
	r, _ = OLS([]float64{1, 3, 2, 4}, []float64{1, 2, 3, 4})
	if math.Abs(r.Beta-0.8) > 1e-12 || math.Abs(r.Alpha-0.5) > 1e-12 || math.Abs(r.SE-math.Sqrt(0.18)) > 1e-12 || math.Abs(r.R2-0.64) > 1e-12 {
		t.Fatalf("noisy OLS = %+v", r)
	}
}

func TestSeasonalityMonthlyHeatmapAndHiddenAverages(t *testing.T) {
	s := []Point{{"2026-01-15", 100}, {"2026-01-30", 100}, {"2026-02-27", 110}, {"2026-03-31", 99}}
	got := ComputeSeasonality(s)
	if len(got.Months) != 3 || !got.Months[0].Partial || got.Months[0].Return != nil {
		t.Fatalf("months = %+v", got.Months)
	}
	near(t, "Feb", got.Months[1].Return, 10)
	near(t, "Mar", got.Months[2].Return, -10)
	if got.FullMonths != 2 {
		t.Fatalf("full months = %d", got.FullMonths)
	}
	feb := got.MonthOfYear[1]
	if feb.N != 1 || !feb.Hidden || feb.Mean != nil {
		t.Fatalf("Feb average must be hidden with one year: %+v", feb)
	}
	// Three Februaries: +10%, +20%, −6% → mean 8%, median 10%, 2/3 positive.
	var long []Point
	add := func(y int, jan, feb float64) {
		long = append(long, Point{time.Date(y, 1, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), jan},
			Point{time.Date(y, 2, 27, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), feb})
	}
	add(2023, 100, 110)
	add(2024, 100, 120)
	add(2025, 100, 94)
	// The March→January gaps make January partial; only February counts.
	got = ComputeSeasonality(long)
	feb = got.MonthOfYear[1]
	if feb.N != 3 || feb.Hidden {
		t.Fatalf("Feb = %+v", feb)
	}
	near(t, "Feb mean", feb.Mean, 8)
	near(t, "Feb median", feb.Median, 10)
	near(t, "Feb positive", feb.PositivePct, 66.7)
}

func TestSeasonalityWeekday(t *testing.T) {
	// 25 weeks of Monday +1% and Tuesday −1% (other days flat).
	var s []Point
	v := 100.0
	d := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC) // Friday
	s = append(s, Point{d.Format("2006-01-02"), v})
	for i := 0; i < 25*7; i++ {
		d = d.AddDate(0, 0, 1)
		switch d.Weekday() {
		case time.Saturday, time.Sunday:
			continue
		case time.Monday:
			v *= 1.01
		case time.Tuesday:
			v *= 0.99
		}
		s = append(s, Point{d.Format("2006-01-02"), v})
	}
	got := ComputeSeasonality(s)
	mon, tue, wed := got.Weekday[0], got.Weekday[1], got.Weekday[2]
	if mon.N != 25 || mon.Hidden {
		t.Fatalf("Monday = %+v", mon)
	}
	near(t, "Mon mean", mon.Mean, 1)
	near(t, "Tue mean", tue.Mean, -1)
	near(t, "Wed mean", wed.Mean, 0)
	near(t, "Mon positive", mon.PositivePct, 100)
}

func sessions(n int) []string {
	var out []string
	d := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	for len(out) < n {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d.Format("2006-01-02"))
		}
		d = d.AddDate(0, 0, 1)
	}
	return out
}

func TestEventReactionMarketAdjusted(t *testing.T) {
	days := sessions(40)
	var aspi, stock []Point
	m, p := 1000.0, 50.0
	for i, d := range days {
		if i > 0 {
			m *= 1.01 // market +1% every session
			p *= 1.01
			if i == 10 { // event day: stock +10% on top of the market's +1%
				p = p / 1.01 * 1.11
			}
		}
		aspi = append(aspi, Point{d, m})
		stock = append(stock, Point{d, p})
	}
	mkt := NewEventMarket(aspi)
	r := mkt.React(mkt.PrepareStock(stock, nil), days[10])
	if r.Day0 != days[10] || len(r.Days) != 11 {
		t.Fatalf("reaction = %+v", r)
	}
	near(t, "AR day 0", r.Days[5].Abn, 10)
	near(t, "AR day -1", r.Days[4].Abn, 0)
	near(t, "CAR 0..1", r.CAR01, 10)
	near(t, "CAR 0..5", r.CAR05, 10)
	near(t, "CAR 0..20", r.CAR020, 10)
	near(t, "pre CAR", r.PreCAR, 0)
	// Ret 0..1 = 1.11 × 1.01 − 1 = 12.11%.
	near(t, "Ret 0..1", r.Ret01, 12.11)
	if !r.Complete || r.TradedSessions != 6 {
		t.Fatalf("complete=%v traded=%d", r.Complete, r.TradedSessions)
	}
	// An event on a weekend maps to the next session.
	sat := time.Date(2026, 3, 7, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	if r := mkt.React(mkt.PrepareStock(stock, nil), sat); r.Day0 != "2026-03-09" {
		t.Fatalf("weekend day0 = %s", r.Day0)
	}
	// Too early: no base close.
	if r := mkt.React(mkt.PrepareStock(stock, nil), days[2]); r.Reason == "" || r.CAR01 != nil {
		t.Fatalf("early event should have a reason: %+v", r)
	}
	// Recent event: +20 incomplete.
	if r := mkt.React(mkt.PrepareStock(stock, nil), days[35]); r.Complete || r.CAR01 == nil {
		t.Fatalf("recent event: %+v", r)
	}
	avg := AverageCAR([]Reaction{mkt.React(mkt.PrepareStock(stock, nil), days[10])})
	if len(avg) != EventPre+EventLong+1 || avg[len(avg)-1].CAR != 10 {
		t.Fatalf("average path = %+v", avg)
	}
}

func TestRegimeRule(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	in := []SectorInput{
		{Sector: "Banks", MarketCap: 100, PE: f(5)},   // cheap, growing 20% → PEG 0.25 → GARP
		{Sector: "Retail", MarketCap: 100, PE: f(20)}, // growth 5%, rel PE high → expensive
		{Sector: "Hotels", MarketCap: 100, PE: f(10)}, // earnings falling
		{Sector: "Telecom", MarketCap: 100, PE: f(6)}, // growth 5%, rel PE low → value
		{Sector: "Food", MarketCap: 100, PE: f(9)},    // growth 5% → in line
		{Sector: "Energy", MarketCap: 100, PE: f(9)},  // no growth data
	}
	growth := map[string]SectorGrowth{
		"Banks":   {GrowthPct: f(20), CoveragePct: f(90)},
		"Retail":  {GrowthPct: f(5), CoveragePct: f(90)},
		"Hotels":  {GrowthPct: f(-12), CoveragePct: f(90)},
		"Telecom": {GrowthPct: f(5), CoveragePct: f(90)},
		"Food":    {GrowthPct: f(5), CoveragePct: f(90)},
		"Energy":  {GrowthPct: f(5), CoveragePct: f(20)},
	}
	out, mpe := ClassifyRegimes(in, growth, 100)
	// Market P/E = 600 ÷ (20 + 5 + 10 + 16.667 + 11.111 + 11.111) = 600 ÷ 73.889 = 8.12.
	near(t, "market P/E", mpe, 8.12)
	want := map[string]string{"Banks": RegimeGARP, "Retail": RegimeExpensive, "Hotels": RegimeDecline,
		"Telecom": RegimeValue, "Food": RegimeInLine, "Energy": RegimeNoData}
	for _, r := range out {
		if r.Regime != want[r.Sector] {
			t.Fatalf("%s: regime %q (%s), want %q", r.Sector, r.Regime, r.Reason, want[r.Sector])
		}
	}
}

func TestAggregateGrowth(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	lines := []EarningsLine{
		// 10 shares (cap 100 ÷ price 10): earnings 20 now, 10 a year ago.
		{Sector: "A", Issuer: "X", MarketCap: 100, Price: 10, EPSTTM: f(2), EPSPrior: f(1)},
		// 5 shares: earnings −5 now, 5 before.
		{Sector: "A", Issuer: "Y", MarketCap: 100, Price: 20, EPSTTM: f(-1), EPSPrior: f(1)},
		// No prior: excluded from growth, counted in coverage denominator.
		{Sector: "A", Issuer: "Z", MarketCap: 200, Price: 20, EPSTTM: f(1)},
	}
	g := AggregateGrowth(lines)["A"]
	// (15 − 15) / 15 = 0%; coverage 200/400.
	near(t, "growth", g.GrowthPct, 0)
	near(t, "coverage", g.CoveragePct, 50)
	if g.Issuers != 2 || g.Earnings != 15 || g.PriorEarnings != 15 {
		t.Fatalf("growth = %+v", g)
	}
}

func weeklySeries(start time.Time, rets []float64) []Point {
	out := []Point{{start.Format("2006-01-02"), 100}}
	v := 100.0
	for i, r := range rets {
		v *= 1 + r
		out = append(out, Point{start.AddDate(0, 0, 7*(i+1)).Format("2006-01-02"), v})
	}
	return out
}

func TestEngineBetasFallbackAndPortfolio(t *testing.T) {
	start := time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC) // a Friday
	n := 40
	mret := make([]float64, n)
	fx := make([]float64, n)
	for i := range mret {
		mret[i] = 0.01 * float64((i%5)-2)    // −2%..+2%
		fx[i] = 0.005 * float64(((i*3)%7)-3) // independent pattern
	}
	sret, stk := make([]float64, n), make([]float64, n)
	for i := range mret {
		sret[i] = 2*mret[i] - 0.5*fx[i] // sector: beta 2 on ASPI... and −0.5 on FX
		stk[i] = 1.5 * sret[i]          // stock: beta 1.5 on its sector
	}
	aspi := weeklySeries(start, mret)
	in := EngineInput{
		ASPI:    aspi,
		Sectors: []SeriesInput{{Code: "BNK", Name: "Banks", Closes: weeklySeries(start, sret)}},
		Stocks: []SeriesInput{
			{Code: "AAA.N0000", Name: "Liquid", Sector: "BNK", MarketCap: 2, Closes: weeklySeries(start, stk)},
			{Code: "BBB.N0000", Name: "Thin", Sector: "BNK", MarketCap: 1, Closes: aspi[:5]},
		},
		FX: weeklySeries(start, fx),
	}
	e := BuildEngine(in)
	res := e.Run([]Shock{{Factor: FactorSector, Sector: "BNK", Size: -10}})
	var liquid, thin Impact
	for _, s := range res.Stocks {
		if s.Code == "AAA.N0000" {
			liquid = s
		} else {
			thin = s
		}
	}
	near(t, "liquid sector shock", liquid.Impact, -15)
	near(t, "thin stock follows sector", thin.Impact, -10)
	if !thin.SectorLevel || liquid.SectorLevel {
		t.Fatalf("sector-level flags: liquid %v thin %v", liquid.SectorLevel, thin.SectorLevel)
	}
	// Brent and the policy rate have no data: unmeasured, with notes.
	res = e.Run([]Shock{{Factor: FactorBrent, Size: 30}, {Factor: FactorOPR, Size: 100}})
	if res.ASPI.Impact != nil || res.ASPI.Unmeasured != 2 || len(res.Notes) != 2 {
		t.Fatalf("unmeasured run: %+v notes=%v", res.ASPI, res.Notes)
	}
	p := Portfolio(e.Run([]Shock{{Factor: FactorSector, Sector: "BNK", Size: -10}}),
		[]Holding{{Symbol: "AAA.N0000", MarketValue: 3000}, {Symbol: "BBB.N0000", MarketValue: 1000}, {Symbol: "ZZZ.N0000", MarketValue: 1000}})
	// Covered 4000: −450 − 100 = −550 LKR → −13.75%; covered 80%; sector-level 20%.
	near(t, "portfolio LKR", p.ImpactLKR, -550)
	near(t, "portfolio pct", p.ImpactPct, -13.75)
	if p.CoveredPct != 80 || p.SectorLevelPct != 20 {
		t.Fatalf("portfolio = %+v", p)
	}
}

func TestPolicyBetaThroughOrigin(t *testing.T) {
	days := sessions(60)
	var aspi []Point
	v := 1000.0
	// hike +100bp → −2%; cut −50bp → +1%; hike +50bp → −1%; cut −100bp → +2%
	jumps := map[int]float64{10: -0.02, 20: 0.01, 30: -0.01, 40: 0.02}
	for i, d := range days {
		if j, ok := jumps[i]; ok {
			v *= 1 + j
		}
		aspi = append(aspi, Point{d, v})
	}
	e := BuildEngine(EngineInput{ASPI: aspi, Policy: []PolicyChange{
		{Date: days[10], DeltaBP: 100}, {Date: days[20], DeltaBP: -50}, {Date: days[30], DeltaBP: 50},
		{Date: days[40], DeltaBP: -100}, {Date: days[58], DeltaBP: 25}}})
	s := e.aspi.betas[FactorOPR]
	// Every response is exactly −2% per +100 bp, so the slope through the
	// origin is −2 and the residuals are zero.
	near(t, "policy beta", s.Beta, -2)
	if s.N != 4 || s.SE == nil || *s.SE != 0 {
		t.Fatalf("policy sensitivity = %+v", s)
	}
	if e.Factors[3].Obs != 4 || !e.Factors[3].Measured {
		t.Fatalf("policy factor = %+v", e.Factors[3])
	}
	// A +300 bp shock is three times the largest change in the sample (100 bp).
	res := e.Run([]Shock{{Factor: FactorOPR, Size: 300}})
	near(t, "aspi impact", res.ASPI.Impact, -6)
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "3.0×") {
		t.Fatalf("extrapolation note = %q", res.Notes)
	}
	if res = e.Run([]Shock{{Factor: FactorOPR, Size: 100}}); len(res.Notes) != 0 {
		t.Fatalf("unexpected notes %q", res.Notes)
	}
	// Two changes are not enough: the factor is reported as not measured.
	e2 := BuildEngine(EngineInput{ASPI: aspi, Policy: []PolicyChange{{Date: days[10], DeltaBP: 100}, {Date: days[20], DeltaBP: -50}}})
	if e2.Factors[3].Measured || e2.aspi.betas[FactorOPR].Beta != nil || e2.Factors[3].Reason == "" {
		t.Fatalf("two policy changes should not be measured: %+v %+v", e2.Factors[3], e2.aspi.betas[FactorOPR])
	}
}

func TestParseShock(t *testing.T) {
	if _, err := ParseShock("gold:5"); err == nil {
		t.Fatal("unknown factor accepted")
	}
	s, err := ParseShock("opr:100")
	if err != nil || s.Factor != FactorOPR || s.Size != 100 {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = ParseShock("sector:bnk:-7.5")
	if err != nil || s.Sector != "BNK" || s.Size != -7.5 {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := ParseShock("usdlkr:abc"); err == nil {
		t.Fatal("expected error")
	}
}

func TestLocateOffice(t *testing.T) {
	cases := map[string]string{
		"117, Sir Chittampalam A Gardiner Mawatha, Colombo 02.": "Colombo",
		"No. 400, Deans Road, Colombo 10":                       "Colombo",
		"No. 25, Galle Face Terrace, Colombo 03":                "Colombo",
		"No. 52, Negombo Road, Wattala":                         "Gampaha",
		"Kandy Road, Peliyagoda":                                "Gampaha",
		"Bogawantalawa Estate, Hatton":                          "Nuwara Eliya",
		"Lighthouse Hotel, Dadella, Galle":                      "Galle",
		"No. 10, Station Road, Trincomalee":                     "Trincomalee",
		"Sri Jayawardenepura Kotte":                             "Colombo",
		"No 3, Lauries Road, Bambalapitiya":                     "Colombo",
	}
	for addr, want := range cases {
		got, ok := LocateOffice(addr)
		if !ok || got.District != want {
			t.Fatalf("%q → %+v (ok=%v), want %s", addr, got, ok, want)
		}
	}
	if _, ok := LocateOffice("P.O. Box 12"); ok {
		t.Fatal("unknown place should not match")
	}
	g, _ := LocateOffice("No. 52, Negombo Road, Wattala")
	if g.Hub != HubKatunayake || g.Province != "Western" {
		t.Fatalf("hub = %+v", g)
	}
}
