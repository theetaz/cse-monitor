package store

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

func TestApplyTechnicalsLeavesUnavailableNil(t *testing.T) {
	q := cse.StockQuote{}
	applyTechnicals(&q, &cse.TechnicalSummary{RSI14: 55, Return1M: 2, Return1Y: 0, Unavailable: []string{"return1Y", "sma50DiffPct"}})
	if q.RSI14 == nil || *q.RSI14 != 55 || q.Return1M == nil {
		t.Fatalf("available fields missing: %+v", q)
	}
	if q.Return1Y != nil || q.SMA50DiffPct != nil {
		t.Fatalf("unavailable fields must stay nil, got 1Y=%v sma=%v", q.Return1Y, q.SMA50DiffPct)
	}
}

func TestChartMetaAndIntraday(t *testing.T) {
	pts := []cse.ChartPoint{{Date: "2026-12-03", Price: 1, Open: 1}, {Date: "2026-12-04", Price: 2}}
	m := chartMeta("stored_candles", pts, "")
	if m.OpenAvailable || m.Bars != 2 || m.From != "2026-12-03" || m.To != "2026-12-04" {
		t.Fatalf("meta = %+v", m)
	}
	ticks := make([]cse.ChartPoint, 1000)
	for i := range ticks {
		ticks[i] = cse.ChartPoint{Timestamp: int64(i), Date: "2026-12-04", Price: float64(i + 1)}
	}
	out, im := intradayChart(ticks)
	if len(out) != intradayDisplayPoints || !im.Downsampled || im.Source != "cse_intraday" {
		t.Fatalf("intraday: %d points meta=%+v", len(out), im)
	}
	if out[len(out)-1].Price != 1000 {
		t.Fatal("last tick must be kept")
	}
}

func TestPollIntervalUsesCalendar(t *testing.T) {
	s := NewMarketStore(nil, nil)
	at := func(v string) time.Time {
		tm, _ := time.ParseInLocation("2006-01-02 15:04", v, marketcal.Colombo)
		return tm
	}
	cases := map[string]time.Duration{
		"2026-12-04 10:00": 15 * time.Second, // session
		"2026-12-04 16:00": 5 * time.Minute,  // trading day, after close
		"2026-12-05 10:00": 15 * time.Minute, // Saturday
		"2026-11-24 10:00": 15 * time.Minute, // Il Full Moon Poya
	}
	for v, want := range cases {
		if got := s.pollInterval(at(v)); got != want {
			t.Errorf("pollInterval(%s) = %s, want %s", v, got, want)
		}
	}
}

func TestSessionDateIsColombo(t *testing.T) {
	// 2026-12-04 00:10 Colombo is still 2026-12-03 in UTC.
	ms := time.Date(2026, 12, 4, 0, 10, 0, 0, marketcal.Colombo).UnixMilli()
	if got := sessionDate(cse.MarketOverview{TradeDateMs: ms}); got != "2026-12-04" {
		t.Fatalf("sessionDate = %s", got)
	}
}
