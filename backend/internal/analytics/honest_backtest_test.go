package analytics

import (
	"fmt"
	"math"
	"testing"
)

func TestCSEFeesRetailTier(t *testing.T) {
	f := CSEFees(100_000)
	if f.Total != 1120 || f.Brokerage != 640 || f.CSE != 84 || f.CDS != 24 || f.SEC != 72 || f.STL != 300 {
		t.Fatalf("100k breakdown wrong: %+v", f)
	}
	if f.EffectivePct != 1.12 {
		t.Fatalf("effective pct %v", f.EffectivePct)
	}
}

func TestCSEFeesUpperTierIsMarginal(t *testing.T) {
	// Invest Sri Lanka's example: LKR 102 Mn = 1,120,000 + 12,250.
	if got := CSEFees(102_000_000).Total; got != 1_132_250 {
		t.Fatalf("102M fee = %v, want 1132250", got)
	}
	if got := CSEFees(0).Total; got != 0 {
		t.Fatalf("zero consideration fee = %v", got)
	}
	flat := 0.5
	if got := TradeFees(10_000, &flat); got != 50 {
		t.Fatalf("flat override = %v", got)
	}
}

func honestBars(closes []float64, vol int64) []DailyBar {
	out := make([]DailyBar, len(closes))
	for i, c := range closes {
		out[i] = DailyBar{Date: fmt.Sprintf("2025-01-%02d", i+1), Close: c, Volume: vol}
	}
	return out
}

func flatCloses(n int, v float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func f64(v float64) *float64 { return &v }

func TestHonestBuyAndHoldHandWorked(t *testing.T) {
	c := flatCloses(20, 10)
	c[19] = 12
	b := honestBars(c, 100_000)
	res, err := RunHonestBacktest(b, nil, HonestBacktestRequest{Strategy: "buy_and_hold", InitialCapital: 10_000, FeePct: f64(1)})
	if err != nil {
		t.Fatal(err)
	}
	// Signal on day 1's close, fill on day 2 at 10: floor(10000 / 10.10) = 990 shares,
	// 9,900 + 99 fee; 1 LKR cash left. Final: 1 + 990 x 12 = 11,881.
	if len(res.Trades) != 1 || res.Trades[0].Shares != 990 || res.Trades[0].Fees != 99 || res.Trades[0].Date != "2025-01-02" {
		t.Fatalf("trades: %+v", res.Trades)
	}
	if res.StrategyStats.FinalEquity != 11881 || res.StrategyStats.TotalReturnPct != 18.81 {
		t.Fatalf("stats: %+v", res.StrategyStats)
	}
	if res.BuyHold.FinalEquity != 11881 {
		t.Fatalf("buy and hold should match: %+v", res.BuyHold)
	}
	if res.ASPI != nil || res.ASPIReason == "" {
		t.Fatalf("no ASPI given, expected a reason")
	}
}

func TestHonestLiquidityCapSplitsFills(t *testing.T) {
	b := honestBars(flatCloses(20, 10), 5_000) // 10% of 5,000 = 500 shares per session
	res, err := RunHonestBacktest(b, nil, HonestBacktestRequest{Strategy: "buy_and_hold", InitialCapital: 10_000, FeePct: f64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Trades) != 2 {
		t.Fatalf("want 2 fills, got %+v", res.Trades)
	}
	// Day 2: 500 shares (cap), 5,000 + 50 fee, cash 4,950. Day 3: floor(4950/10.1) = 490.
	if res.Trades[0].Shares != 500 || !res.Trades[0].Partial || res.Trades[1].Shares != 490 || res.Trades[1].Partial {
		t.Fatalf("fills: %+v", res.Trades)
	}
	if res.PartialFills != 1 {
		t.Fatalf("partials = %d", res.PartialFills)
	}
	if res.Curve[len(res.Curve)-1].Shares != 990 {
		t.Fatalf("final shares %d", res.Curve[len(res.Curve)-1].Shares)
	}
}

func TestHonestPriceBandAndNoVolumeBlockFills(t *testing.T) {
	c := flatCloses(20, 10)
	c[1] = 11 // +10%: locked limit-up, no buy fills
	c[2] = 11
	b := honestBars(c, 100_000)
	b[2].Volume = 0 // no trades: nothing fills
	res, err := RunHonestBacktest(b, nil, HonestBacktestRequest{Strategy: "buy_and_hold", InitialCapital: 10_000, FeePct: f64(0)})
	if err != nil {
		t.Fatal(err)
	}
	if res.BlockedPriceBand != 1 || res.BlockedNoVolume != 1 {
		t.Fatalf("blocked band=%d noVol=%d", res.BlockedPriceBand, res.BlockedNoVolume)
	}
	if len(res.Trades) != 1 || res.Trades[0].Date != "2025-01-04" || res.Trades[0].Price != 10 {
		t.Fatalf("expected a fill on day 4 at 10: %+v", res.Trades)
	}
	// With the band disabled the day-2 fill goes through.
	res, _ = RunHonestBacktest(b, nil, HonestBacktestRequest{Strategy: "buy_and_hold", InitialCapital: 10_000, FeePct: f64(0), PriceBandPct: f64(0)})
	if res.Trades[0].Date != "2025-01-02" {
		t.Fatalf("band disabled: %+v", res.Trades[0])
	}
}

func TestHonestSMANoShortAndRoundTrip(t *testing.T) {
	var c []float64
	for i := 0; i < 15; i++ {
		c = append(c, 20-float64(i)*0.5) // falling: no entry, and never a short
	}
	for i := 0; i < 15; i++ {
		c = append(c, 13+float64(i)) // rising: long
	}
	for i := 0; i < 15; i++ {
		c = append(c, 27-float64(i)) // falling: exit
	}
	b := make([]DailyBar, len(c))
	for i, v := range c {
		b[i] = DailyBar{Date: fmt.Sprintf("2025-%02d-%02d", 1+i/28, 1+i%28), Close: v, Volume: 1_000_000}
	}
	res, err := RunHonestBacktest(b, nil, HonestBacktestRequest{Strategy: "sma_crossover", FastPeriod: 3, SlowPeriod: 8, InitialCapital: 100_000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Trades) != 2 || res.Trades[0].Side != "BUY" || res.Trades[1].Side != "SELL" {
		t.Fatalf("want one buy then one sell: %+v", res.Trades)
	}
	if res.Trades[0].Date <= res.Trades[0].SignalDate {
		t.Fatalf("fill must come after the signal session: %+v", res.Trades[0])
	}
	if res.Trades[1].Shares != res.Trades[0].Shares || res.Trades[1].PnLPct == nil || res.RoundTrips != 1 {
		t.Fatalf("sell must close the whole position: %+v", res.Trades)
	}
	fees := res.Trades[0].Fees + res.Trades[1].Fees
	if math.Abs(fees-res.StrategyStats.FeesLKR) > 0.01 {
		t.Fatalf("fees %v vs stats %v", fees, res.StrategyStats.FeesLKR)
	}
	// Fees follow the CSE schedule (1.12% per side below LKR 100 Mn).
	if math.Abs(res.Trades[0].Fees-res.Trades[0].Gross*0.0112) > 0.02 {
		t.Fatalf("buy fee %v on %v", res.Trades[0].Fees, res.Trades[0].Gross)
	}
	last := res.Curve[len(res.Curve)-1]
	if last.Shares != 0 || last.DrawdownPct > 0 {
		t.Fatalf("flat at the end, drawdown <= 0: %+v", last)
	}
	for _, p := range res.Curve {
		if p.Shares < 0 {
			t.Fatal("negative position")
		}
	}
}

func TestHonestASPIRebased(t *testing.T) {
	b := honestBars(flatCloses(20, 10), 100_000)
	aspi := []IndexClose{{Date: "2024-12-31", Close: 1000}, {Date: "2025-01-10", Close: 1100}}
	res, err := RunHonestBacktest(b, aspi, HonestBacktestRequest{Strategy: "buy_and_hold", InitialCapital: 10_000})
	if err != nil {
		t.Fatal(err)
	}
	if res.ASPI == nil || res.ASPI.TotalReturnPct != 10 {
		t.Fatalf("aspi stats %+v", res.ASPI)
	}
	if v := res.Curve[0].ASPI; v == nil || *v != 10_000 {
		t.Fatalf("aspi rebased start %v", v)
	}
}

func TestHonestRejectsShortHistory(t *testing.T) {
	if _, err := RunHonestBacktest(honestBars(flatCloses(5, 10), 1), nil, HonestBacktestRequest{}); err == nil {
		t.Fatal("want error")
	}
}
