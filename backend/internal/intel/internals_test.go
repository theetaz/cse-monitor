package intel

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestRealisedVolHandWorked(t *testing.T) {
	// Log returns ln(1.1) = 0.0953102 and ln(0.9) = -0.1053605; mean -0.0050252;
	// sample sd = sqrt(2 × 0.1003353² / 1) = 0.1418958; × sqrt(252) × 100 = 225.26.
	v := RealisedVolPct([]float64{100, 110, 99}, 2)
	if v == nil || !near(*v, 225.26, 0.01) {
		t.Fatalf("vol = %v", v)
	}
	if RealisedVolPct([]float64{100, 101}, 2) != nil {
		t.Error("too few closes must give nil")
	}
	if v := RealisedVolPct([]float64{100, 100, 100, 100}, 3); v == nil || *v != 0 {
		t.Errorf("flat series vol = %v", v)
	}
}

func TestReturnPct(t *testing.T) {
	if r := ReturnPct([]float64{100, 105, 110}, 2); r == nil || *r != 10 {
		t.Fatalf("got %v", r)
	}
	if ReturnPct([]float64{100}, 1) != nil {
		t.Error("want nil")
	}
}

func TestTurnoverConcentration(t *testing.T) {
	c := TurnoverConcentration("2026-12-04", map[string]float64{"A": 50, "B": 30, "C": 20, "D": 0})
	// Shares 50%, 30%, 20%: HHI = 2500 + 900 + 400 = 3800.
	if c.Total != 100 || c.Traded != 3 || *c.Top5Pct != 100 || *c.HHI != 3800 {
		t.Fatalf("%+v", c)
	}
	if c.TopSymbols[0] != "A" || len(c.TopSymbols) != 3 {
		t.Fatalf("top %v", c.TopSymbols)
	}
	if e := TurnoverConcentration("d", nil); e.HHI != nil || e.Top10Pct != nil {
		t.Error("empty day must have nil shares")
	}
}

func TestPriceImpactPerMn(t *testing.T) {
	// Every session moves 1% on LKR 2 mn: impact = 1 / 2 = 0.5% per LKR 1 mn.
	var bars []Bar
	c := 100.0
	for i := 0; i < 8; i++ {
		bars = append(bars, Bar{Date: fmt.Sprintf("2026-11-%02d", i+1), Close: c, Turnover: 2e6})
		c *= 1.01
	}
	v := PriceImpactPerMn(bars, 20)
	if v == nil || !near(*v, 0.5, 1e-9) {
		t.Fatalf("impact = %v", v)
	}
	if PriceImpactPerMn(bars[:4], 20) != nil {
		t.Error("fewer than 5 observations must give nil")
	}
}

func series(dates []string, vals []float64) []SeriesPoint {
	out := make([]SeriesPoint, len(vals))
	for i := range vals {
		out[i] = SeriesPoint{Date: dates[i], Value: vals[i]}
	}
	return out
}

func dates(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("D%04d", i)
	}
	return out
}

func TestComputeRotationQuadrants(t *testing.T) {
	n := 80
	d := dates(n)
	aspi := make([]float64, n)
	lead := make([]float64, n)
	lag := make([]float64, n)
	for i := 0; i < n; i++ {
		aspi[i] = 100
		lead[i] = 100 * math.Pow(1.01, float64(i)) // keeps accelerating vs a flat ASPI
		lag[i] = 100 * math.Pow(0.99, float64(i))
	}
	r := ComputeRotation("X", "X", series(d, lead), series(d, aspi))
	// Constant outperformance: positive RS, zero change in RS -> leading.
	if r.Quadrant != QuadLeading || r.RS3M == nil || *r.RS3M <= 0 || *r.RSMomentum != 0 {
		t.Fatalf("leading: %+v", r)
	}
	// 1M return of the leader: 1.01^21 - 1 = 23.24%; ASPI flat, so RS1M = 23.24.
	if !near(*r.RS1M, 23.24, 0.01) {
		t.Fatalf("rs1m = %v", *r.RS1M)
	}
	if g := ComputeRotation("Y", "Y", series(d, lag), series(d, aspi)); g.Quadrant != QuadLagging {
		t.Fatalf("lagging: %+v", g)
	}
	if e := ComputeRotation("Z", "Z", nil, series(d, aspi)); e.Quadrant != "" || e.RS1M != nil {
		t.Fatal("empty sector must have no reading")
	}
}

func TestComputeBreadthHandWorked(t *testing.T) {
	// Three stocks over 21 sessions. A rises every day, B falls every day,
	// C trades only on day 0 and day 20 at the same price.
	n := 21
	d := make([]string, n)
	for i := range d {
		d[i] = fmt.Sprintf("2026-11-%02d", i+1)
	}
	bars := map[string][]Bar{}
	for i := 0; i < n; i++ {
		bars["A"] = append(bars["A"], Bar{Date: d[i], Close: float64(10 + i), High: float64(10 + i), Low: float64(10 + i)})
		bars["B"] = append(bars["B"], Bar{Date: d[i], Close: float64(50 - i)})
	}
	bars["C"] = []Bar{{Date: d[0], Close: 5}, {Date: d[20], Close: 5}}
	if len(Sessions(bars)) != 0 {
		t.Fatal("fewer than 5 stocks a day are not sessions")
	}
	out := ComputeBreadth(bars, d, d[19])
	if len(out) != 2 {
		t.Fatalf("days = %d", len(out))
	}
	last := out[1]
	if last.Advancers != 1 || last.Decliners != 1 || last.Unchanged != 1 || last.Traded != 3 {
		t.Fatalf("adv/dec %+v", last)
	}
	// A and B have 21 bars (SMA20 defined): A above, B below. C has 2 bars.
	if *last.SMA20N != 2 || *last.AboveSMA20 != 1 || last.SMA50N != nil {
		t.Fatalf("sma20 %v/%v sma50 %v", *last.AboveSMA20, *last.SMA20N, last.SMA50N)
	}
	if last.NewHighs != nil {
		t.Fatal("no stock has a year of history, so no 52-week reading")
	}
	if p := PctOf(last.AboveSMA20, last.SMA20N); p == nil || *p != 50 {
		t.Fatalf("pct = %v", p)
	}
}

func TestComputeBreadthNewHighs(t *testing.T) {
	// One stock with daily bars over 400 days; the last bar breaks the high.
	var list []Bar
	start := mustDay("2025-10-01")
	for i := 0; i < 400; i++ {
		c := 100.0
		if i == 399 {
			c = 120
		}
		list = append(list, Bar{Date: start.AddDate(0, 0, i).Format("2006-01-02"), Close: c, High: c, Low: c})
	}
	bars := map[string][]Bar{"A": list}
	for i := 0; i < 5; i++ { // Sessions() needs at least 5 stocks per day
		bars[fmt.Sprintf("F%d", i)] = list
	}
	out := ComputeBreadth(bars, Sessions(bars), list[399].Date)
	if len(out) != 1 || out[0].NewHighs == nil || *out[0].NewHighs != 6 || *out[0].NewLows != 0 || *out[0].HighsLowsN != 6 {
		t.Fatalf("%+v", out)
	}
}

func TestSentimentBands(t *testing.T) {
	cases := map[float64]string{0: BandExtremeFear, 24.9: BandExtremeFear, 25: BandFear, 50: BandNeutral, 60: BandGreed, 80: BandExtremeGreed}
	for s, want := range cases {
		if got := SentimentBand(s); got != want {
			t.Errorf("%v -> %s, want %s", s, got, want)
		}
	}
}

func TestComputeSentimentComponents(t *testing.T) {
	n := 120
	d := make([]string, n)
	aspi := make([]SeriesPoint, n)
	turn := make([]SeriesPoint, n)
	start := mustDay("2026-06-01")
	for i := 0; i < n; i++ {
		d[i] = start.AddDate(0, 0, i).Format("2006-01-02")
		// Alternating up/down with a gentle uptrend.
		v := 1000 + float64(i) + 5*float64(i%2)
		aspi[i] = SeriesPoint{Date: d[i], Value: v}
		turn[i] = SeriesPoint{Date: d[i], Value: 1e9}
	}
	breadth := []BreadthDay{{Date: d[n-1], Advancers: 30, Decliners: 10, AboveSMA50: intPtr(60), SMA50N: intPtr(200)}}
	foreign := []ForeignFlowDay{{Date: d[n-2], Purchases: 20, Sales: 10}, {Date: d[n-1], Purchases: 10, Sales: 0}}
	g := ComputeSentiment(SentimentInputs{ASPI: aspi, Breadth: breadth, Turnover: turn, Foreign: foreign}, 30)
	by := map[string]SentimentComponent{}
	for _, c := range g.Components {
		by[c.ID] = c
	}
	// Breadth: 60 of 200 above SMA50 = 30.
	if s := by["breadth"].Score; s == nil || *s != 30 {
		t.Fatalf("breadth %v", s)
	}
	// Advance/decline: 30 / 40 = 75.
	if s := by["advance_decline"].Score; s == nil || *s != 75 {
		t.Fatalf("a/d %v", s)
	}
	// Foreign: (30 - 10) / 40 = 0.5 -> 50 + 25 = 75.
	if s := by["foreign_flow"].Score; s == nil || *s != 75 {
		t.Fatalf("foreign %v", s)
	}
	// Up-turnover: the last 10 sessions alternate, 5 up of 10 equal-turnover days = 50.
	if s := by["up_turnover"].Score; s == nil || *s != 50 {
		t.Fatalf("up turnover %v", s)
	}
	if by["highs_lows"].Score != nil || by["highs_lows"].Reason == "" {
		t.Fatal("highs/lows must be unavailable with a reason")
	}
	if g.Score == nil || g.Band == "" || !g.Heuristic || g.Note == "" {
		t.Fatalf("gauge %+v", g)
	}
	// Composite is the simple average of the available component scores.
	sum, k := 0.0, 0
	for _, c := range g.Components {
		if c.Score != nil {
			sum += *c.Score
			k++
		}
	}
	if k != g.Available || !near(*g.Score, sum/float64(k), 0.06) {
		t.Fatalf("composite %v vs %v/%d", *g.Score, sum, k)
	}
	if len(g.History) == 0 {
		t.Fatal("want history")
	}
	empty := ComputeSentiment(SentimentInputs{}, 10)
	if empty.Score != nil || len(empty.Components) != 7 {
		t.Fatalf("empty gauge %+v", empty)
	}
}

func TestPercentileRank(t *testing.T) {
	h := make([]float64, 20)
	for i := range h {
		h[i] = float64(i + 1)
	}
	if r := PercentileRank(h, 10); r == nil || *r != 50 {
		t.Fatalf("got %v", r)
	}
	if PercentileRank(h[:5], 1) != nil {
		t.Error("short history must give nil")
	}
}

func mustDay(s string) time.Time {
	v, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestReturnSincePct(t *testing.T) {
	pts := []SeriesPoint{{"2025-12-05", 100}, {"2026-06-01", 110}, {"2026-12-04", 125}}
	// One year before 2026-12-04 is 2025-12-04; the series starts a day later,
	// inside the 7-day grace, so the base is 100: +25%.
	v, from := ReturnSincePct(pts, 1, 0, 0, 7)
	if v == nil || *v != 25 || from != "2025-12-05" {
		t.Fatalf("1Y = %v from %s", v, from)
	}
	// Without grace the base is missing.
	if v, _ := ReturnSincePct(pts, 1, 0, 0, 0); v != nil {
		t.Fatalf("expected nil without grace, got %v", *v)
	}
	// Six months: last close on or before 2026-06-04 is 110: 125/110-1 = 13.64%.
	if v, from := ReturnSincePct(pts, 0, 6, 0, 0); v == nil || *v != 13.64 || from != "2026-06-01" {
		t.Fatalf("6M = %v from %s", v, from)
	}
}
