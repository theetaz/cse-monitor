package quant

import (
	"context"
	"math"
	"testing"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (±%g)", name, got, want, tol)
	}
}

func TestPercentileInterpolates(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5}
	near(t, "p25", percentile(xs, 25), 2, 1e-12)
	near(t, "p10", percentile(xs, 10), 1.4, 1e-12)
	near(t, "p100", percentile(xs, 100), 5, 1e-12)
}

// Worked example: v = (0.5, 0.5, 0), caps (0.4, 1, 1), budget 1. With
// τ = -0.05: min(0.55, 0.4) + 0.55 + 0.05 = 1, so w = (0.4, 0.55, 0.05).
func TestProjectCappedSimplex(t *testing.T) {
	w := projectCappedSimplex([]float64{0.5, 0.5, 0}, []float64{0.4, 1, 1}, 1)
	near(t, "w0", w[0], 0.4, 1e-9)
	near(t, "w1", w[1], 0.55, 1e-9)
	near(t, "w2", w[2], 0.05, 1e-9)
	// Caps summing to less than the budget return the caps.
	w = projectCappedSimplex([]float64{1, 1}, []float64{0.3, 0.2}, 1)
	near(t, "capped", w[0]+w[1], 0.5, 1e-12)
}

func diagProblem(vars []float64, caps []float64) *optProblem {
	n := len(vars)
	p := &optProblem{n: n, mu: make([]float64, n), caps: caps, sum: math.Min(1, sumOf(caps))}
	p.cov = make([][]float64, n)
	for i := range p.cov {
		p.cov[i] = make([]float64, n)
		p.cov[i][i] = vars[i]
	}
	return p
}

// Two uncorrelated assets with variances 0.04 and 0.01: the minimum-variance
// weights are proportional to 1/variance, (25, 100)/125 = (0.2, 0.8). With a
// 70% cap the second asset is held at the cap and the first takes the rest.
func TestMinimumVarianceHandWorked(t *testing.T) {
	p := diagProblem([]float64{0.04, 0.01}, []float64{1, 1})
	w := p.solveMeanVariance(0, []float64{0.5, 0.5})
	near(t, "w0", w[0], 0.2, 1e-6)
	near(t, "w1", w[1], 0.8, 1e-6)
	p = diagProblem([]float64{0.04, 0.01}, []float64{1, 0.7})
	w = p.solveMeanVariance(0, []float64{0.5, 0.5})
	near(t, "capped w0", w[0], 0.3, 1e-6)
	near(t, "capped w1", w[1], 0.7, 1e-6)
}

// Equal risk contribution with no correlation: weights ∝ 1/σ, σ = (0.2, 0.1),
// so w = (1/3, 2/3), and each contributes half of the variance.
func TestRiskParityHandWorked(t *testing.T) {
	p := diagProblem([]float64{0.04, 0.01}, []float64{1, 1})
	w, capped := p.solveRiskParity()
	if capped {
		t.Fatal("no cap should bind")
	}
	near(t, "w0", w[0], 1.0/3, 1e-6)
	near(t, "w1", w[1], 2.0/3, 1e-6)
	rc0 := w[0] * w[0] * 0.04
	rc1 := w[1] * w[1] * 0.01
	near(t, "equal contributions", rc0, rc1, 1e-9)
}

func TestLedoitWolfKeepsTraceAndBoundsIntensity(t *testing.T) {
	rets := [][]float64{{0.01, 0.02, -0.01}, {-0.02, 0.01, 0.00}, {0.03, -0.01, 0.02}, {0.00, 0.00, -0.02}, {0.01, 0.03, 0.01}}
	S := covariance(rets, 3)
	L, d := ledoitWolf(rets, 3)
	if d < 0 || d > 1 {
		t.Fatalf("intensity %v", d)
	}
	near(t, "trace", L[0][0]+L[1][1]+L[2][2], S[0][0]+S[1][1]+S[2][2], 1e-12)
}

func constMatrix(days int, r ...float64) ReturnMatrix {
	m := ReturnMatrix{From: "2026-01-01", To: "2026-12-31"}
	for i := range r {
		m.Symbols = append(m.Symbols, string(rune('A'+i))+".N0000")
	}
	for d := 0; d < days; d++ {
		m.R = append(m.R, append([]float64(nil), r...))
	}
	return m
}

// Every historical day returned +0.1%, so every bootstrap path compounds to
// 1.001^242 and nothing can lose money.
func TestMonteCarloConstantReturns(t *testing.T) {
	m := constMatrix(100, 0.001, 0.001)
	pos := []Position{{Symbol: "A.N0000", Value: 60_000}, {Symbol: "B.N0000", Value: 40_000}, {Symbol: "ZZZ.N0000", Value: 10_000}}
	for _, method := range []string{MethodBootstrap, MethodBlock} {
		res, err := SimulatePortfolio(m, pos, MCRequest{Method: method, Paths: 200, HorizonDays: 242})
		if err != nil {
			t.Fatal(err)
		}
		want := 100_000*math.Pow(1.001, 242) + 10_000
		near(t, method+" median", res.Percentiles[4].Value, want, 0.02)
		near(t, method+" p1", res.Percentiles[0].Value, want, 0.02)
		if res.ProbLossPct != 0 || res.FlatValue != 10_000 || res.StartValue != 110_000 {
			t.Fatalf("%s: loss %v flat %v start %v", method, res.ProbLossPct, res.FlatValue, res.StartValue)
		}
		if res.Tails[0].VaRPct >= 0 {
			t.Fatalf("VaR of a sure gain should be negative, got %v", res.Tails[0].VaRPct)
		}
		if len(res.Fan) < 2 || res.Fan[0].P50 != 110_000 {
			t.Fatalf("fan %+v", res.Fan[:1])
		}
	}
}

// Half the days +2%, half -2%: the simulated distribution is reproducible for
// a seed, has losses and gains, and the 99% tail is worse than the 95% one.
func TestMonteCarloSeededAndOrdered(t *testing.T) {
	m := ReturnMatrix{Symbols: []string{"A.N0000"}}
	for i := 0; i < 120; i++ {
		r := 0.02
		if i%2 == 1 {
			r = -0.02
		}
		m.R = append(m.R, []float64{r})
	}
	req := MCRequest{Method: MethodBootstrap, Paths: 2000, Seed: 7}
	a, err := SimulatePortfolio(m, []Position{{Symbol: "A.N0000", Value: 1000}}, req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := SimulatePortfolio(m, []Position{{Symbol: "A.N0000", Value: 1000}}, req)
	if a.Percentiles[4] != b.Percentiles[4] || a.ProbLossPct != b.ProbLossPct {
		t.Fatal("same seed should give the same result")
	}
	if a.ProbLossPct <= 0 || a.ProbLossPct >= 100 {
		t.Fatalf("prob loss %v", a.ProbLossPct)
	}
	if a.Tails[1].VaRPct < a.Tails[0].VaRPct || a.Tails[0].CVaRPct < a.Tails[0].VaRPct {
		t.Fatalf("tails out of order: %+v", a.Tails)
	}
	// Normal draws with the same mean and variance give a similar median.
	n, err := SimulatePortfolio(m, []Position{{Symbol: "A.N0000", Value: 1000}}, MCRequest{Method: MethodNormal, Paths: 2000, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(n.Percentiles[4].ReturnPct-a.Percentiles[4].ReturnPct) > 6 {
		t.Fatalf("normal median %v vs bootstrap %v", n.Percentiles[4].ReturnPct, a.Percentiles[4].ReturnPct)
	}
	if _, err := SimulatePortfolio(constMatrix(20, 0.01), []Position{{Symbol: "A.N0000", Value: 1}}, req); err == nil {
		t.Fatal("20 returns should be too few")
	}
}

func TestAlignReturnsCarriesForwardAndExcludes(t *testing.T) {
	cal := []string{"2026-01-01", "2026-01-02", "2026-01-05", "2026-01-06"}
	var many []Bar
	for i := 0; i < 12; i++ {
		many = append(many, Bar{Date: cal[i%4], Close: 10})
	}
	series := []PriceSeries{
		{Symbol: "A", Bars: []Bar{{Date: "2025-12-31", Close: 10}, {Date: "2026-01-02", Close: 11}, {Date: "2026-01-06", Close: 12.1}}},
		{Symbol: "B", Bars: nil},
	}
	m := AlignReturns(series, cal, "2026-01-01", 1)
	// A traded on only 2 sessions (< MinTradedDays), B has nothing.
	if len(m.Symbols) != 0 || len(m.Excluded) != 2 {
		t.Fatalf("symbols %v excluded %v", m.Symbols, m.Excluded)
	}
	var bars []Bar
	for i := 1; i <= 15; i++ {
		bars = append(bars, Bar{Date: "2026-02-" + twoDigit(i), Close: float64(10 + i)})
	}
	var cal2 []string
	for i := 1; i <= 16; i++ {
		cal2 = append(cal2, "2026-02-"+twoDigit(i))
	}
	m = AlignReturns([]PriceSeries{{Symbol: "C", Bars: bars}}, cal2, "2026-02-01", 5)
	if len(m.R) != 15 || m.Coverage[0].TradedDays != 15 || m.Coverage[0].Sessions != 16 {
		t.Fatalf("rows %d coverage %+v", len(m.R), m.Coverage)
	}
	near(t, "first return", m.R[0][0], 12.0/11-1, 1e-12)
	near(t, "carried day", m.R[14][0], 0, 1e-12)
}

func twoDigit(i int) string {
	if i < 10 {
		return "0" + string(rune('0'+i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func TestOptimizeWithLiquidityCap(t *testing.T) {
	// Three assets, deterministic but varied returns.
	m := ReturnMatrix{Symbols: []string{"A", "B", "C"}, From: "2026-01-01", To: "2026-06-30"}
	for i := 0; i < 120; i++ {
		x := math.Sin(float64(i) * 0.7)
		y := math.Cos(float64(i) * 1.3)
		m.R = append(m.R, []float64{0.01*x + 0.0005, 0.004*y + 0.0003, 0.006*x*y + 0.0004})
	}
	assets := []AssetInput{
		{Symbol: "A", Price: 10, CurrentValue: 500_000, ADT: 1_000_000},
		{Symbol: "B", Price: 20, CurrentValue: 500_000, ADT: 20_000}, // 5 days × 20k = 100k = 10% of capital
		{Symbol: "C", Price: 5, CurrentValue: 0, ADT: 5_000_000},
	}
	rf := 8.0
	res, err := Optimize(m, assets, OptRequest{Objective: ObjMinVariance, MaxWeight: 0.6, LiquidityDays: 5, Capital: 1_000_000, RiskFreePct: &rf})
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	for _, w := range res.Target.Weights {
		sum += w.Weight
		if w.Weight > w.Cap+1e-4 {
			t.Fatalf("%s weight %v above cap %v", w.Symbol, w.Weight, w.Cap)
		}
		if w.Symbol == "B" && (w.CapReason != "liquidity" || math.Abs(w.Cap-0.1) > 1e-9) {
			t.Fatalf("B cap %+v", w)
		}
	}
	near(t, "fully invested", sum, 1, 1e-3)
	if len(res.Frontier) < 2 || res.Current == nil || len(res.Trades) == 0 || len(res.Alternatives) != 2 {
		t.Fatalf("frontier %d current %v trades %d alts %d", len(res.Frontier), res.Current, len(res.Trades), len(res.Alternatives))
	}
	// Frontier volatility rises with return.
	for i := 1; i < len(res.Frontier); i++ {
		if res.Frontier[i].VolPct+0.05 < res.Frontier[i-1].VolPct {
			t.Fatalf("frontier not increasing: %+v", res.Frontier)
		}
	}
	// Max Sharpe is at least as good as minimum variance.
	ms, err := Optimize(m, assets, OptRequest{Objective: ObjMaxSharpe, MaxWeight: 0.6, LiquidityDays: 5, Capital: 1_000_000, RiskFreePct: &rf})
	if err != nil {
		t.Fatal(err)
	}
	if ms.Target.Sharpe == nil || res.Target.Sharpe == nil || *ms.Target.Sharpe+0.01 < *res.Target.Sharpe {
		t.Fatalf("max sharpe %v < min var sharpe %v", ms.Target.Sharpe, res.Target.Sharpe)
	}
	// Tight caps leave cash.
	tight, err := Optimize(m, assets, OptRequest{Objective: ObjRiskParity, MaxWeight: 0.2, LiquidityDays: 5, Capital: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "cash", tight.Target.CashPct, 50, 0.01) // caps 0.2 + 0.1 + 0.2
}

// ASPI 100 → 90 → 95 → 80 → 85 → 100: the worst one-session falls are
// 95→80 (-15.79%) then 100→90 (-10%).
func TestWorstWindows(t *testing.T) {
	d := []string{"d0", "d1", "d2", "d3", "d4", "d5"}
	c := []float64{100, 90, 95, 80, 85, 100}
	w := WorstWindows(d, c, 1, 2)
	if len(w) != 2 || w[0].From != "d2" || w[0].IndexChangePct != -15.79 || w[1].From != "d0" || w[1].IndexChangePct != -10 {
		t.Fatalf("%+v", w)
	}
	// Two-session windows must not overlap.
	w = WorstWindows(d, c, 2, 3)
	for i := range w {
		for j := i + 1; j < len(w); j++ {
			if w[i].From < w[j].To && w[j].From < w[i].To {
				t.Fatalf("overlap %+v %+v", w[i], w[j])
			}
		}
	}
}

func TestBetaOfLeveredStock(t *testing.T) {
	var dates []string
	var idx []float64
	var bars []Bar
	level, price := 1000.0, 50.0
	for i := 0; i < 50; i++ {
		d := "2026-03-" + twoDigit(i%28+1)
		if i >= 28 {
			d = "2026-04-" + twoDigit(i-27)
		}
		r := 0.01 * math.Sin(float64(i))
		if i > 0 {
			level *= 1 + r
			price *= 1 + 2*r
		}
		dates = append(dates, d)
		idx = append(idx, level)
		bars = append(bars, Bar{Date: d, Close: price})
	}
	b, n := Beta(bars, dates, idx, "")
	if b == nil || n != 49 {
		t.Fatalf("beta %v n %d", b, n)
	}
	near(t, "beta", *b, 2, 0.01)
}

func TestApplyShockAndHistorical(t *testing.T) {
	hold := []StressHolding{{Symbol: "BANK.N0000", Sector: "Banks", Value: 100_000}, {Symbol: "MFG.N0000", Sector: "Capital Goods", Value: 50_000}, {Symbol: "NEW.N0000", Value: 50_000}}
	b15, b08 := 1.5, 0.8
	sens := map[string]Sensitivity{
		"BANK.N0000": {BetaMarket: &b08, BetaSector: &b15, SectorIndex: "BNK"},
		"MFG.N0000":  {BetaMarket: &b08},
	}
	res := ApplyShock(hold, sens, Scenario{ID: "x", Name: "x", Shock: Shock{MarketPct: -10, SectorPct: map[string]float64{"banks": -20}, StockPct: map[string]float64{"NEW": -50}}})
	// Bank: 1.5 × -20% = -30% → -30,000; MFG: 0.8 × -10% = -8% → -4,000; NEW: -50% → -25,000.
	near(t, "impact", res.ImpactLKR, -59_000, 1e-9)
	near(t, "pct", res.ImpactPct, -29.5, 1e-9)
	if res.ProxiedPct != 0 {
		t.Fatalf("proxied %v", res.ProxiedPct)
	}
	bars := map[string][]Bar{
		"BANK.N0000": {{Date: "2026-05-01", Close: 100}, {Date: "2026-05-08", Close: 90}},
		"MFG.N0000":  {{Date: "2026-04-30", Close: 20}, {Date: "2026-05-08", Close: 22}},
	}
	h := HistoricalStress(hold, bars, sens, Window{From: "2026-05-01", To: "2026-05-08", Sessions: 5, IndexChangePct: -5})
	// Bank -10% → -10,000; MFG +10% (start close carried from 04-30) → +5,000;
	// NEW has no prices → ASPI change -5% × beta 1 → -2,500.
	near(t, "hist", h.ImpactLKR, -7_500, 1e-9)
	near(t, "proxied", h.ProxiedPct, 25, 1e-9)
	sc, _ := BuiltinScenarios{}.Scenarios(context.Background())
	if len(sc) == 0 || !sc[0].Hypothetical {
		t.Fatal("built-in scenarios should be hypothetical templates")
	}
	if (Shock{MarketPct: -150}).Validate() == nil {
		t.Fatal("-150% should be rejected")
	}
}

// Estimates sit between an explicit stock shock and the sector and market
// shocks: BANK uses its estimate, NEW its explicit stock shock (which wins
// over its estimate) and MFG, with no estimate, its market beta.
func TestApplyShockUsesScenarioEstimates(t *testing.T) {
	hold := []StressHolding{{Symbol: "BANK.N0000", Sector: "Banks", Value: 100_000}, {Symbol: "MFG.N0000", Value: 50_000}, {Symbol: "NEW.N0000", Value: 50_000}}
	b08, b15 := 0.8, 1.5
	sens := map[string]Sensitivity{"BANK.N0000": {BetaMarket: &b08, BetaSector: &b15}, "MFG.N0000": {BetaMarket: &b08}}
	res := ApplyShock(hold, sens, Scenario{ID: "e", Name: "e", Shock: Shock{MarketPct: -5, SectorPct: map[string]float64{"Banks": -20}, StockPct: map[string]float64{"NEW.N0000": -10}},
		Estimates: map[string]StockEstimate{"BANK.N0000": {MovePct: -3, Basis: "engine"}, "NEW.N0000": {MovePct: -99, Basis: "engine"}}})
	// BANK −3% → −3,000; MFG 0.8 × −5% → −2,000; NEW −10% → −5,000.
	near(t, "impact", res.ImpactLKR, -10_000, 1e-9)
	for _, h := range res.Holdings {
		if h.Symbol == "BANK.N0000" && h.Basis != "engine" {
			t.Fatalf("bank basis %q", h.Basis)
		}
	}
}

// Two members: A doubles from 10 to 20, B stays at 10. Equal weight without
// rebalancing: 1000 × (0.5 × 2 + 0.5 × 1) = 1500. Market cap with shares
// A = 1, B = 3: base weights 10/40 and 30/40, so 1000 × (0.25 × 2 + 0.75) = 1250.
func TestBasketHandWorked(t *testing.T) {
	cal := []string{"2026-01-30", "2026-02-02", "2026-02-03"}
	bars := map[string][]Bar{
		"A": {{Date: "2026-01-30", Close: 10}, {Date: "2026-02-02", Close: 15}, {Date: "2026-02-03", Close: 20}},
		"B": {{Date: "2026-01-30", Close: 10}, {Date: "2026-02-03", Close: 10}},
	}
	mem := []BasketMember{{Symbol: "A", Shares: 1}, {Symbol: "B", Shares: 3}}
	eq := ComputeBasket(BasketSpec{Weighting: WeightEqual, Rebalance: RebalNone}, mem, bars, cal)
	near(t, "equal", eq.Last, 1500, 1e-9)
	near(t, "equal day 2", eq.Points[1].Value, 1250, 1e-9)
	mc := ComputeBasket(BasketSpec{Weighting: WeightMcap}, mem, bars, cal)
	near(t, "mcap", mc.Last, 1250, 1e-9)
	near(t, "mcap weight A", mc.Constituents[0].WeightPct+mc.Constituents[1].WeightPct, 100, 0.02)
	// Monthly rebalance at 2026-02-02: level 1250, reset to 625 in each.
	// A: 625/15 units × 20 = 833.33; B: 625/10 × 10 = 625 → 1458.33.
	mo := ComputeBasket(BasketSpec{Weighting: WeightEqual, Rebalance: RebalMonthly}, mem, bars, cal)
	near(t, "monthly", mo.Last, 1458.33, 0.01)
	if mo.Rebalances != 1 {
		t.Fatalf("rebalances %d", mo.Rebalances)
	}
	// Free float: A 50%, B unknown (falls back to full cap) → 5 : 30.
	half := 50.0
	ff := ComputeBasket(BasketSpec{Weighting: WeightFloat}, []BasketMember{{Symbol: "A", Shares: 1, FloatPct: &half}, {Symbol: "B", Shares: 3}}, bars, cal)
	near(t, "float", ff.Last, 1000*(5.0/35*2+30.0/35), 0.01)
	// A member that starts trading later joins on its first close.
	late := map[string][]Bar{"A": bars["A"], "C": {{Date: "2026-02-03", Close: 5}}}
	lj := ComputeBasket(BasketSpec{Weighting: WeightEqual, Rebalance: RebalNone}, []BasketMember{{Symbol: "A"}, {Symbol: "C"}}, late, cal)
	near(t, "join keeps level", lj.Last, 2000, 1e-9)
	if lj.Constituents[1].IncludedFrom != "2026-02-03" && lj.Constituents[0].IncludedFrom != "2026-02-03" {
		t.Fatalf("%+v", lj.Constituents)
	}
}

// 100 shares at 10 and 100 at 20: average 15. To bring it to 12 by buying at
// 10: (3000 + 10n) / (200 + n) = 12 → n = 300.
func TestAverageCostHandWorked(t *testing.T) {
	res, err := AverageCost(AvgCostRequest{Lots: []Lot{{100, 10}, {100, 20}}, TargetAvg: ptr(12), BuyPrice: ptr(10), MarketPrice: ptr(18)})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "avg", res.AvgCost, 15, 1e-12)
	near(t, "break-even", res.BreakEven, 15, 1e-12)
	near(t, "shares", *res.SharesToTarget, 300, 0)
	near(t, "new avg", *res.NewAvgCost, 12, 1e-12)
	near(t, "unrealised", *res.UnrealisedLKR, 600, 1e-9)
	// With fees: 1000 → 11.20, 2000 → 22.40; total 3033.60, average 15.168.
	// Break-even p: 200p − 1.12% of 200p = 3033.60 → p ≈ 15.3398.
	f, _ := AverageCost(AvgCostRequest{Lots: []Lot{{100, 10}, {100, 20}}, IncludeFees: true})
	near(t, "fees", f.Fees, 33.6, 1e-9)
	near(t, "avg with fees", f.AvgCost, 15.168, 1e-9)
	near(t, "break-even with fees", f.BreakEven, 3033.6/(200*0.9888), 0.001)
	bad, _ := AverageCost(AvgCostRequest{Lots: []Lot{{100, 10}}, TargetAvg: ptr(8), BuyPrice: ptr(9)})
	if bad.SharesToTarget != nil || bad.TargetNote == "" {
		t.Fatal("buying at 9 cannot reach an average of 8")
	}
}

// LKR 1,000 a month at closes 10, 30, 7: buys 100 shares (0 left), 33 shares
// (LKR 10 left), 144 shares (1,010 / 7 → 144, LKR 2 left). Lump sum 3,000 at
// 10 = 300 shares.
func TestDCAWholeSharesAndCarry(t *testing.T) {
	bars := []Bar{{Date: "2026-01-02", Close: 10}, {Date: "2026-01-20", Close: 12}, {Date: "2026-02-02", Close: 30}, {Date: "2026-03-03", Close: 7}, {Date: "2026-03-10", Close: 8}}
	res, err := SimulateDCA(DCARequest{Symbol: "X", Amount: 1000, Frequency: FreqMonthly, From: "2026-01-01"}, bars)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Buys) != 3 || res.Buys[0].Shares != 100 || res.Buys[1].Shares != 33 || res.Buys[2].Shares != 144 {
		t.Fatalf("buys %+v", res.Buys)
	}
	near(t, "cash", res.Cash, 2, 1e-9)
	near(t, "value", res.Value, 277*8+2, 1e-9)
	near(t, "lump", res.LumpSumValue, 300*8, 1e-9)
	near(t, "invested", res.Invested, 3000, 0)
}
