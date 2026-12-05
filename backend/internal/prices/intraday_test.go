package prices

import (
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

func at(day int, hh, mm int) time.Time {
	return time.Date(2026, 12, day, hh, mm, 0, 0, marketcal.Colombo)
}

func TestIntradayBarsFromSamples(t *testing.T) {
	mins := []db.IntradayMinute{
		// Previous session: one bar, kept only for indicator warm-up.
		{Minute: at(3, 14, 20), Open: 99, High: 99, Low: 99, Close: 99, Volume: 500, SessOpen: 98, SessHigh: 100, SessLow: 97},
		// Opening bar: sampling began at 09:31, so the session open/high/low so far belong to it.
		{Minute: at(4, 9, 31), Open: 101, High: 101, Low: 100.5, Close: 100.5, Volume: 1000, SessOpen: 100, SessHigh: 102, SessLow: 100},
		{Minute: at(4, 9, 33), Open: 100.75, High: 101, Low: 100.75, Close: 101, Volume: 1500, SessOpen: 100, SessHigh: 102, SessLow: 100},
		// 09:35 bar: the session high rose to 104 between samples, so the bar's high is 104.
		{Minute: at(4, 9, 36), Open: 103, High: 103, Low: 103, Close: 103, Volume: 1800, SessOpen: 100, SessHigh: 104, SessLow: 100},
		// 09:45 bar (no samples in 09:40): volume is the cumulative difference.
		{Minute: at(4, 9, 47), Open: 101, High: 101, Low: 101, Close: 101, Volume: 2600, SessOpen: 100, SessHigh: 104, SessLow: 100},
	}
	bars, from := IntradayBars(mins)
	if len(bars) != 4 || from != 1 {
		t.Fatalf("bars=%d from=%d, want 4 and 1", len(bars), from)
	}
	b := bars[1]
	if b.Time != "2026-12-04T09:30" || b.Open != 100 || b.High != 102 || b.Low != 100 || b.Close != 101 || b.Volume != 1500 {
		t.Fatalf("opening bar %+v", b)
	}
	if b := bars[2]; b.Time != "2026-12-04T09:35" || b.High != 104 || b.Low != 103 || b.Volume != 300 {
		t.Fatalf("09:35 bar %+v", b)
	}
	if b := bars[3]; b.Time != "2026-12-04T09:45" || b.Volume != 800 || b.High != 101 {
		t.Fatalf("09:45 bar %+v", b)
	}
	if bars[0].Volume != 500 {
		t.Fatalf("previous session volume restarted wrongly: %+v", bars[0])
	}
}

func TestBuildIntradayChartLatestSessionOnly(t *testing.T) {
	mins := []db.IntradayMinute{
		{Minute: at(3, 14, 20), Open: 99, High: 99, Low: 99, Close: 99, Volume: 500},
		{Minute: at(4, 10, 2), Open: 101, High: 101, Low: 101, Close: 101, Volume: 1000, SessOpen: 100, SessHigh: 102, SessLow: 100},
		{Minute: at(4, 10, 8), Open: 102, High: 102, Low: 102, Close: 102, Volume: 1200, SessOpen: 100, SessHigh: 102, SessLow: 100},
	}
	res := BuildIntradayChart(mins, ChartOptions{Symbol: "JKH.N0000", Indicators: []IndicatorSpec{{ID: "sma", Params: []float64{2}}}})
	if res.Range != RangeIntraday || res.Interval != IntervalIntraday {
		t.Fatalf("range/interval %s/%s", res.Range, res.Interval)
	}
	if len(res.Bars) != 2 || res.From != "2026-12-04T10:00" || res.To != "2026-12-04T10:05" {
		t.Fatalf("bars %+v", res.Bars)
	}
	// Sampling began after the opening bar: the open is not the session open and a note says so.
	if *res.Bars[0].O != 101 || res.Bars[0].H != 101 {
		t.Fatalf("late first bar must not take the session open/high: %+v", res.Bars[0])
	}
	joined := strings.Join(res.Meta.Notes, " ")
	if !strings.Contains(joined, "began at 10:02") {
		t.Fatalf("missing late-start note: %v", res.Meta.Notes)
	}
	if len(res.Indicators) != 1 || len(res.Indicators[0].Lines) == 0 || len(res.Indicators[0].Lines[0].Points) != 2 {
		t.Fatalf("indicator not computed over the session: %+v", res.Indicators)
	}
}

func TestBuildIntradayChartEmpty(t *testing.T) {
	res := BuildIntradayChart(nil, ChartOptions{Symbol: "JKH.N0000"})
	if len(res.Bars) != 0 || len(res.Meta.Notes) == 0 || res.Meta.Ranges[0].Covered {
		t.Fatalf("empty response %+v", res)
	}
}

func TestNormalizeChartRange(t *testing.T) {
	if r, err := NormalizeChartRange("1d"); err != nil || r != RangeIntraday {
		t.Fatalf("1d -> %q %v", r, err)
	}
	if r, err := NormalizeChartRange(""); err != nil || r != "1Y" {
		t.Fatalf("default -> %q %v", r, err)
	}
	if _, err := NormalizeRange("1D"); err == nil {
		t.Fatal("daily-only NormalizeRange must still reject 1D (compare)")
	}
}
