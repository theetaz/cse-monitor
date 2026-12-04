package analytics

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func dailyBars(start string, n int, price func(i int) float64) []cse.ChartPoint {
	d, _ := time.Parse("2006-01-02", start)
	out := make([]cse.ChartPoint, 0, n)
	for len(out) < n {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			p := price(len(out))
			out = append(out, cse.ChartPoint{Date: d.Format("2006-01-02"), Price: p, High: p * 1.01, Low: p * 0.99})
		}
		d = d.AddDate(0, 0, 1)
	}
	return out
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestComputeDailyTechnicalsMarksShortHistory(t *testing.T) {
	pts := dailyBars("2026-11-02", 30, func(i int) float64 { return 100 + float64(i) })
	tech := ComputeDailyTechnicals(pts, 0)
	if tech == nil {
		t.Fatal("nil technicals")
	}
	for _, f := range []string{"sma50", "sma50DiffPct", "macd", "return3M", "return1Y"} {
		if !has(tech.Unavailable, f) {
			t.Errorf("%s should be unavailable with 30 bars: %v", f, tech.Unavailable)
		}
	}
	for _, f := range []string{"rsi14", "sma20", "atr14Pct", "return1M"} {
		if has(tech.Unavailable, f) {
			t.Errorf("%s should be available with 30 bars", f)
		}
	}
	if tech.Return1Y != 0 || tech.SMA50 != 0 {
		t.Errorf("unavailable fields must be zeroed: %+v", tech)
	}
	if tech.Bars != 30 || tech.AsOfDate != pts[29].Date {
		t.Errorf("bars/asOf = %d %s", tech.Bars, tech.AsOfDate)
	}
}

func TestReturn1YUsesCalendarYear(t *testing.T) {
	// ~2 years of bars: price = 100 + i. The 1Y base must be the bar one year back,
	// not the first bar of the series.
	pts := dailyBars("2024-12-02", 520, func(i int) float64 { return 100 + float64(i) })
	tech := ComputeDailyTechnicals(pts, 0)
	if has(tech.Unavailable, "return1Y") {
		t.Fatal("return1Y unavailable with 2y of bars")
	}
	last, _ := time.Parse("2006-01-02", pts[len(pts)-1].Date)
	target := last.AddDate(-1, 0, 0)
	var base float64
	for _, p := range pts {
		d, _ := time.Parse("2006-01-02", p.Date)
		if !d.After(target) {
			base = p.Price
		}
	}
	want := round2((pts[len(pts)-1].Price - base) / base * 100)
	if tech.Return1Y != want {
		t.Fatalf("Return1Y = %v, want %v", tech.Return1Y, want)
	}
	whole := round2((pts[len(pts)-1].Price - pts[0].Price) / pts[0].Price * 100)
	if tech.Return1Y == whole {
		t.Fatal("Return1Y still measured over the whole series")
	}
}

func TestReturn1YAcceptsCSEOneYearWindow(t *testing.T) {
	// CSE's 1Y chart starts ~361 days before the last bar.
	pts := dailyBars("2025-12-08", 260, func(i int) float64 { return 50 })
	for pts[len(pts)-1].Date > "2026-12-04" {
		pts = pts[:len(pts)-1]
	}
	tech := ComputeDailyTechnicals(pts, 0)
	if has(tech.Unavailable, "return1Y") {
		t.Fatalf("CSE 1Y window (%s..%s) should yield a 1Y return", pts[0].Date, pts[len(pts)-1].Date)
	}
}
