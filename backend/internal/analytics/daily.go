package analytics

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Minimum daily bars required before an indicator is reported. Below these the
// legacy helpers silently shorten their lookback (an "SMA-50" over 12 bars), so
// ComputeDailyTechnicals zeroes the field and lists it in Unavailable instead.
const (
	minBarsRSI14  = 15
	minBarsSMA20  = 20
	minBarsSMA50  = 50
	minBarsMACD   = 35 // 26-bar slow EMA + 9-bar signal
	minBarsATR14  = 15
	minBarsRet1W  = 6
	minBarsRet1M  = 22
	minBarsRet3M  = 64
	oneYearDays   = 365
	oneYearSlack  = 10 // CSE's "1Y" chart window spans about 361 days
	isoDateLayout = "2006-01-02"
)

// ComputeDailyTechnicals computes the technical summary on chronological daily bars
// (one per trading day, no downsampling) and marks every field that lacks enough
// history as unavailable. Return1Y is measured from the last bar on or before
// the date one year earlier, not from the first bar of whatever series was given.
func ComputeDailyTechnicals(points []cse.ChartPoint, todayTurnover float64) *cse.TechnicalSummary {
	t := ComputeTechnicals(points, todayTurnover)
	if t == nil {
		return nil
	}
	n := len(points)
	t.Bars = n
	t.AsOfDate = points[n-1].Date

	mark := func(field string, ok bool, zero func()) {
		if !ok {
			zero()
			t.Unavailable = append(t.Unavailable, field)
		}
	}
	mark("rsi14", n >= minBarsRSI14, func() { t.RSI14, t.RSILabel = 0, "n/a" })
	mark("sma20", n >= minBarsSMA20, func() { t.SMA20 = 0 })
	mark("sma50", n >= minBarsSMA50, func() { t.SMA50 = 0 })
	mark("sma50DiffPct", n >= minBarsSMA50, func() { t.SMA50DiffPct = 0 })
	mark("macd", n >= minBarsMACD, func() { t.MACD, t.MACDSignal, t.MACDHist, t.MACDBias = 0, 0, 0, "n/a" })
	mark("atr14Pct", n >= minBarsATR14, func() { t.ATR14Pct = 0 })
	mark("return1W", n >= minBarsRet1W, func() { t.Return1W = 0 })
	mark("return1M", n >= minBarsRet1M, func() { t.Return1M = 0 })
	mark("return3M", n >= minBarsRet3M, func() { t.Return3M = 0 })

	r1y, ok := returnOverDays(points, oneYearDays, oneYearSlack)
	t.Return1Y = round2(r1y)
	mark("return1Y", ok, func() { t.Return1Y = 0 })
	return t
}

// returnOverDays returns the percent change from the last bar dated on or before
// (last date - days) to the last bar. If no bar is that old but the first bar is
// within slack days of it, the first bar is used.
func returnOverDays(points []cse.ChartPoint, days, slack int) (float64, bool) {
	if len(points) < 2 {
		return 0, false
	}
	last, err := time.Parse(isoDateLayout, points[len(points)-1].Date)
	if err != nil {
		return 0, false
	}
	target := last.AddDate(0, 0, -days)
	baseIdx := -1
	for i := len(points) - 2; i >= 0; i-- {
		d, err := time.Parse(isoDateLayout, points[i].Date)
		if err != nil {
			continue
		}
		if !d.After(target) {
			baseIdx = i
			break
		}
	}
	if baseIdx < 0 {
		first, err := time.Parse(isoDateLayout, points[0].Date)
		if err != nil || first.After(target.AddDate(0, 0, slack)) {
			return 0, false
		}
		baseIdx = 0
	}
	base := points[baseIdx].Price
	if base <= 0 {
		return 0, false
	}
	return (points[len(points)-1].Price - base) / base * 100, true
}
