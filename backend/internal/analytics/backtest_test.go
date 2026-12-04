package analytics

import (
	"math"
	"testing"
	"time"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
)

func TestRunBacktestStrategies(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pts := make([]cse.ChartPoint, 100)
	for i := range pts {
		// Oscillating upward wave so both SMA crossover and RSI strategies execute trades.
		price := 100.0 + float64(i)*0.25 + math.Sin(float64(i)/5.0)*12.0
		d := base.AddDate(0, 0, i)
		pts[i] = cse.ChartPoint{
			Timestamp: d.UnixMilli(),
			Date:      d.Format("2006-01-02"),
			Price:     price,
		}
	}

	for _, strat := range []string{"sma_crossover", "rsi_mean_reversion", "buy_and_hold"} {
		res, err := RunBacktest(pts, BacktestRequest{
			Symbol:         "JKH.N0000",
			Strategy:       strat,
			InitialCapital: 1_000_000,
			FeePct:         1.12,
		})
		if err != nil {
			t.Fatalf("strategy %s failed: %v", strat, err)
		}
		if res.BarsTested != 100 || len(res.EquityCurve) != 100 {
			t.Fatalf("unexpected curve length for %s: %d", strat, len(res.EquityCurve))
		}
		if res.FinalEquity <= 0 {
			t.Fatalf("expected positive final equity for %s, got %v", strat, res.FinalEquity)
		}
		if len(res.Trades) == 0 {
			t.Fatalf("expected at least 1 trade for %s", strat)
		}
	}
}
