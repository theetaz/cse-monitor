package portfolio

import (
	"strings"
	"testing"
)

func TestHistoryNeverSynthesises(t *testing.T) {
	if got := History(nil, nil, []string{"2025-01-01", "2025-01-02"}, nil, 15); len(got) != 0 {
		t.Fatalf("history without a ledger = %d points, want 0", len(got))
	}
}

func TestHistoryHandWorked(t *testing.T) {
	trades := []Trade{
		{ID: 1, Date: "2025-01-02", Symbol: "A.N0000", Side: SideBuy, Shares: 100, Price: 10, Fees: 0},
		{ID: 2, Date: "2025-01-06", Symbol: "A.N0000", Side: SideSell, Shares: 50, Price: 13, Fees: 0},
	}
	actions := []Action{{ID: 1, Symbol: "A.N0000", Kind: KindCashDividend, ExDate: "2025-01-03", DPS: f(1), WHTPct: f(10), Status: StatusApplied}}
	dates := []string{"2025-01-01", "2025-01-02", "2025-01-03", "2025-01-06"}
	closes := map[string]map[string]float64{"A.N0000": {"2025-01-02": 10, "2025-01-03": 11, "2025-01-06": 12}}
	h := History(trades, actions, dates, closes, 15)
	if len(h) != 3 || h[0].Date != "2025-01-02" {
		t.Fatalf("points = %+v", h)
	}
	// Day 2: 100 x 11 = 1,100; dividend 100 x 1 x 0.9 = 90 income.
	near(t, "mv d2", h[1].MarketValue, 1100, 1e-9)
	near(t, "income d2", h[1].Income, 90, 1e-9)
	near(t, "pnl d2", h[1].TotalPnL, 100+90, 1e-9)
	// Day 3: sell 50 @ 13 -> realised 150, flow -650; 50 x 12 = 600.
	near(t, "mv d3", h[2].MarketValue, 600, 1e-9)
	near(t, "flow d3", h[2].Flow, -650, 1e-9)
	near(t, "pnl d3", h[2].TotalPnL, (600-500)+150+90, 1e-9)

	dts, rets := DailyReturns(h)
	if len(rets) != 2 {
		t.Fatalf("returns = %v", rets)
	}
	near(t, "r d2", rets[0], (1100+90)/1000.0-1, 1e-12)
	near(t, "r d3", rets[1], (600+650)/1100.0-1, 1e-12)
	if dts[1] != "2025-01-06" {
		t.Errorf("dates = %v", dts)
	}
}

func TestComputeRiskHandWorked(t *testing.T) {
	// Three returns: wealth 1.01, 0.9898, 1.019494 -> cumulative 1.95%,
	// drawdown from 1.01 to 0.9898 = -2.00%. Too few for volatility.
	m := ComputeRisk([]string{"d1", "d2", "d3"}, []float64{0.01, -0.02, 0.03}, nil, 240, nil)
	near(t, "cumulative", *m.CumulativeReturn, 1.95, 1e-9)
	near(t, "drawdown", *m.MaxDrawdown, -2, 1e-9)
	if m.Volatility != nil || m.DrawdownPeak != "d1" || m.DrawdownTrough != "d2" {
		t.Fatalf("metrics = %+v", m)
	}

	// 20 returns: benchmark alternates +1%/-1%, portfolio is exactly 2x.
	// Benchmark sample stdev = sqrt(20e-4/19) = 0.0102598 -> x sqrt(240) = 15.89%.
	// Portfolio wealth = (1.02 x 0.98)^10 = 0.9996^10; annualised =
	// 0.9996^120 - 1 = -4.69%; volatility 31.79%; beta 2; correlation 1;
	// Sharpe at 10% = (-4.69 - 10) / 31.79 = -0.46.
	var dates []string
	var rp []float64
	bench := map[string]float64{}
	for i := 0; i < 20; i++ {
		d := string(rune('a'+i)) + "-day"
		r := 0.01
		if i%2 == 1 {
			r = -0.01
		}
		dates = append(dates, d)
		rp = append(rp, 2*r)
		bench[d] = r
	}
	m = ComputeRisk(dates, rp, bench, 240, f(10))
	near(t, "volatility", *m.Volatility, 31.79, 0.01)
	near(t, "benchmark vol", *m.BenchmarkVol, 15.89, 0.01)
	near(t, "annualised", *m.AnnualisedReturn, -4.69, 0.01)
	near(t, "beta", *m.Beta, 2, 1e-9)
	near(t, "correlation", *m.Correlation, 1, 1e-9)
	near(t, "sharpe", *m.Sharpe, -0.46, 0.01)
}

func TestTaxYear(t *testing.T) {
	if y := TaxYearOf("2026-03-31"); y.Label != "2025/26" || y.From != "2025-04-01" || y.To != "2026-03-31" {
		t.Fatalf("TaxYearOf = %+v", y)
	}
	if y := TaxYearOf("2026-04-01"); y.Label != "2026/27" {
		t.Fatalf("TaxYearOf april = %+v", y)
	}
	if y, ok := ParseTaxYear("1999/00"); !ok || y.Label != "1999/00" || y.To != "2000-03-31" {
		t.Fatalf("ParseTaxYear = %+v", y)
	}
}

func TestStatement(t *testing.T) {
	trades := []Trade{
		{ID: 1, Date: "2025-03-20", Symbol: "A.N0000", Side: SideBuy, Shares: 1000, Price: 10, Fees: 112},
		{ID: 2, Date: "2025-09-01", Symbol: "A.N0000", Side: SideSell, Shares: 400, Price: 15, Fees: 67.2},
	}
	actions := []Action{
		{ID: 1, Symbol: "A.N0000", Kind: KindCashDividend, ExDate: "2025-06-01", PayDate: "2025-06-20", DPS: f(2), Status: StatusApplied},
		{ID: 2, Symbol: "A.N0000", Kind: KindCashDividend, ExDate: "2026-03-25", PayDate: "2026-04-10", DPS: f(1), Status: StatusApplied},
	}
	st := BuildStatement(trades, actions, TaxYearStarting(2025), DefaultWHTPct)
	if len(st.Trades) != 1 || len(st.Dividends) != 1 {
		t.Fatalf("trades %d dividends %d", len(st.Trades), len(st.Dividends))
	}
	// Realised: 6,000 - 67.20 - 400 x 10.112 = 1,888.00
	near(t, "realised", st.Totals.RealisedGain, 1888, 1e-9)
	near(t, "gross", st.Totals.DividendsGross, 2000, 1e-9)
	near(t, "wht", st.Totals.WHT, 300, 1e-9)
	if len(st.Opening) != 1 || st.Opening[0].Shares != 1000 || st.Closing[0].Shares != 600 {
		t.Fatalf("opening %+v closing %+v", st.Opening, st.Closing)
	}
	next := BuildStatement(trades, actions, TaxYearStarting(2026), DefaultWHTPct)
	if len(next.Dividends) != 1 || next.Dividends[0].Before != 600 {
		t.Fatalf("dividend paid in April belongs to 2026/27: %+v", next.Dividends)
	}
	csv := string(st.CSV())
	for _, want := range []string{"Year of assessment 2025/26", "Trade,2025-09-01,A.N0000,SELL,400", "Withholding tax,300.00"} {
		if !strings.Contains(csv, want) {
			t.Errorf("CSV missing %q:\n%s", want, csv)
		}
	}
}
