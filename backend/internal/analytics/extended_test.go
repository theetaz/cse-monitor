package analytics

import (
	"math"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// bars builds consecutive weekday bars ending on 2026-11-27 from closes and volumes.
func bars(closes []float64, vols []int64) []cse.ChartPoint {
	n := len(closes)
	dates := make([]string, n)
	d := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	for i := n - 1; i >= 0; i-- {
		for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, -1)
		}
		dates[i] = d.Format(isoDateLayout)
		d = d.AddDate(0, 0, -1)
	}
	out := make([]cse.ChartPoint, n)
	for i := range closes {
		v := int64(100)
		if vols != nil {
			v = vols[i]
		}
		out[i] = cse.ChartPoint{Date: dates[i], Price: closes[i], High: closes[i], Low: closes[i], Volume: v}
	}
	return out
}

func repeat(v float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func near(t *testing.T, name string, got *float64, want, tol float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %v", name, want)
	}
	if math.Abs(*got-want) > tol {
		t.Fatalf("%s: got %v, want %v", name, *got, want)
	}
}

func TestExtendedBollinger(t *testing.T) {
	// 19 closes of 10 then 12: mean 10.1, population σ = sqrt((19·0.01 + 3.61)/20) = 0.43589.
	// Bands 10.1 ± 0.87178 → %B = (12 − 9.22822) / 1.74356 = 158.97.
	closes := append(repeat(10, 19), 12)
	e := ComputeExtendedTechnicals(bars(closes, nil), nil)
	near(t, "pctB", e.BollingerPctB, 158.97, 0.01)
	near(t, "width", e.BollingerWidthPct, 17.26, 0.01) // 1.74356 / 10.1
}

func TestExtended52WeekPosition(t *testing.T) {
	closes := repeat(15, 130)
	closes[10], closes[50] = 20, 10
	e := ComputeExtendedTechnicals(bars(closes, nil), nil)
	near(t, "high", e.High52W, 20, 0)
	near(t, "low", e.Low52W, 10, 0)
	near(t, "pos", e.Pos52W, 50, 0)

	short := ComputeExtendedTechnicals(bars(repeat(15, 60), nil), nil)
	if short.Pos52W != nil {
		t.Fatal("52-week position needs about six months of bars")
	}
}

func TestExtendedVWAP(t *testing.T) {
	// 10 bars at 10 × 100 and 10 at 20 × 300: VWAP = (10·1000 + 20·3000) / 4000 = 17.5.
	closes := append(repeat(10, 10), repeat(20, 10)...)
	vols := make([]int64, 20)
	for i := range vols {
		vols[i] = 100
		if i >= 10 {
			vols[i] = 300
		}
	}
	e := ComputeExtendedTechnicals(bars(closes, vols), nil)
	near(t, "vwap", e.VWAP20, 17.5, 0)
	near(t, "gap", e.VWAP20GapPct, 14.29, 0.01) // (20 − 17.5) / 17.5
}

func TestExtendedTurnoverSurge(t *testing.T) {
	closes := repeat(10, 21)
	vols := []int64{80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 80, 120, 500}
	e := ComputeExtendedTechnicals(bars(closes, vols), nil)
	// Median prior turnover = 10 × 100 = 1000; last = 5000 → 5×.
	near(t, "median", e.TurnoverMedian20, 1000, 0)
	near(t, "surge", e.TurnoverSurge, 5, 0)
	// Prior volumes: mean 100, σ 20 → z = (500 − 100) / 20 = 20.
	near(t, "volZ", e.VolumeZ, 20, 0)
}

func TestExtendedGoldenCross(t *testing.T) {
	closes := append(repeat(100, 230), repeat(200, 5)...)
	pts := bars(closes, nil)
	e := ComputeExtendedTechnicals(pts, nil)
	if e.CrossState != "golden_cross" || e.CrossDate != pts[230].Date {
		t.Fatalf("cross = %q %q, want golden_cross on %s", e.CrossState, e.CrossDate, pts[230].Date)
	}
	down := ComputeExtendedTechnicals(bars(append(repeat(100, 230), repeat(50, 5)...), nil), nil)
	if down.CrossState != "death_cross" {
		t.Fatalf("cross = %q, want death_cross", down.CrossState)
	}
	flat := ComputeExtendedTechnicals(bars(append(repeat(100, 200), repeat(120, 60)...), nil), nil)
	if flat.CrossState != "above" {
		t.Fatalf("cross = %q, want above (cross older than 20 sessions)", flat.CrossState)
	}
	near(t, "sma200", flat.SMA200, 106, 0) // 140·100 + 60·120 over 200
}

func TestExtendedBeta(t *testing.T) {
	// The stock moves exactly twice the benchmark each day → beta 2.
	n := 120
	bench := make([]float64, n)
	stock := make([]float64, n)
	bench[0], stock[0] = 1000, 50
	for i := 1; i < n; i++ {
		r := 0.01
		if i%3 == 0 {
			r = -0.015
		}
		bench[i] = bench[i-1] * (1 + r)
		stock[i] = stock[i-1] * (1 + 2*r)
	}
	pts := bars(stock, nil)
	idx := make([]IndexClose, n)
	for i := range pts {
		idx[i] = IndexClose{Date: pts[i].Date, Close: bench[i]}
	}
	e := ComputeExtendedTechnicals(pts, idx)
	near(t, "beta", e.Beta1Y, 2, 0.001)
	if e.BetaPairs != n-1 {
		t.Fatalf("pairs = %d", e.BetaPairs)
	}
	none := ComputeExtendedTechnicals(pts, nil)
	if none.Beta1Y != nil {
		t.Fatal("beta without a benchmark must be n/a")
	}
}

func TestExtendedReturn6M(t *testing.T) {
	closes := make([]float64, 140)
	for i := range closes {
		closes[i] = 100 + float64(i)
	}
	pts := bars(closes, nil)
	e := ComputeExtendedTechnicals(pts, nil)
	// Base is the last bar on or before 182 days before 2026-11-27 (2026-05-29).
	var base float64
	for _, p := range pts {
		if p.Date <= "2026-05-29" {
			base = p.Price
		}
	}
	near(t, "ret6m", e.Return6M, round2((closes[139]-base)/base*100), 0)
}
