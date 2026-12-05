package prices

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// RangeIntraday is the one-session range served from stored intraday samples.
const RangeIntraday = "1D"

// IntervalIntraday is the bar size of the 1D range.
const IntervalIntraday = "5m"

// intradayBucket is the 1D bar size.
const intradayBucket = 5 * time.Minute

// IntradayLookback is how far back the 1D chart reads samples: the extra sessions warm up
// indicators; only the latest session is returned as bars.
const IntradayLookback = 7 * 24 * time.Hour

// IntradayTimeLayout formats 1D bar times as Colombo wall-clock minutes.
const IntradayTimeLayout = "2006-01-02T15:04"

// ChartRanges lists every selectable chart range, the intraday one first.
func ChartRanges() []string {
	return append([]string{RangeIntraday}, Ranges...)
}

// NormalizeChartRange accepts the daily ranges and 1D.
func NormalizeChartRange(raw string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(raw), RangeIntraday) {
		return RangeIntraday, nil
	}
	if _, err := NormalizeRange(raw); err != nil {
		return "", fmt.Errorf("range must be one of %s", strings.Join(ChartRanges(), ", "))
	}
	return NormalizeRange(raw)
}

// IntradayBars folds per-minute samples into 5-minute bars (Colombo time). The session
// high/low the trade summary reports is used to recover extremes that fell between two samples:
// when the session high rose during a bar, the new session high is that bar's high. The
// session's first bar opens at the session open when sampling began in the opening bar.
// The second result is the index of the first bar of the latest session.
func IntradayBars(mins []db.IntradayMinute) ([]ta.Bar, int) {
	var (
		bars     []ta.Bar
		lastKey  string
		day      string
		prev     *db.IntradayMinute
		prevCum  int64 // cumulative volume at the end of the previous bar of the session
		cum      int64
		latestAt int
	)
	for i := range mins {
		m := &mins[i]
		t := m.Minute.In(marketcal.Colombo)
		d := t.Format("2006-01-02")
		bt := t.Truncate(time.Minute)
		bt = bt.Add(-time.Duration(bt.Minute()%int(intradayBucket/time.Minute)) * time.Minute)
		key := bt.Format(IntradayTimeLayout)
		newDay := d != day
		if newDay {
			day, prev, prevCum, cum = d, nil, 0, 0
			latestAt = len(bars)
		}
		if key != lastKey {
			if len(bars) > 0 && !newDay {
				prevCum = cum
			}
			bars = append(bars, ta.Bar{Time: key, Open: m.Open, High: m.High, Low: m.Low, Close: m.Close, HasOpen: true})
			lastKey = key
		}
		b := &bars[len(bars)-1]
		b.High = math.Max(b.High, m.High)
		b.Low = math.Min(b.Low, m.Low)
		b.Close = m.Close
		if prev == nil {
			open, _ := marketcal.SessionBounds(t)
			if t.Sub(open) < intradayBucket {
				// Sampling started in the opening bar: everything the session has done so far
				// happened inside it.
				if m.SessOpen > 0 {
					b.Open = m.SessOpen
				}
				if m.SessHigh > 0 {
					b.High = math.Max(b.High, m.SessHigh)
				}
				if m.SessLow > 0 {
					b.Low = math.Min(b.Low, m.SessLow)
				}
			}
		} else {
			if m.SessHigh > prev.SessHigh && m.SessHigh > 0 {
				b.High = math.Max(b.High, m.SessHigh)
			}
			if m.SessLow > 0 && (prev.SessLow <= 0 || m.SessLow < prev.SessLow) {
				b.Low = math.Min(b.Low, m.SessLow)
			}
		}
		cum = m.Volume
		b.Volume = float64(cum - prevCum)
		prev = m
	}
	return bars, latestAt
}

// BuildIntradayChart returns the latest stored session as 5-minute bars. Indicators are
// computed over every stored session in mins so their warm-up is honest.
func BuildIntradayChart(mins []db.IntradayMinute, opts ChartOptions) ChartResponse {
	res := ChartResponse{
		Symbol: opts.Symbol, Interval: IntervalIntraday, Range: RangeIntraday,
		Bars: []ChartBar{}, Indicators: []IndicatorResult{},
		Meta: ChartMeta{Source: "stored intraday samples", Notes: opts.Notes, OpenCoverage: "none"},
	}
	bars, from := IntradayBars(mins)
	res.Meta.Ranges = []RangeInfo{{ID: RangeIntraday, Covered: len(bars) > 0}}
	if len(bars) == 0 {
		res.Meta.Notes = append(res.Meta.Notes, fmt.Sprintf(
			"No intraday samples are stored for %s yet. They are recorded from the live trade summary while the market is open and kept for %d days.",
			opts.Symbol, int(db.IntradayRetention/(24*time.Hour))))
		return res
	}
	for _, b := range bars[from:] {
		o := b.Open
		res.Bars = append(res.Bars, ChartBar{T: b.Time, O: &o, H: b.High, L: b.Low, C: b.Close, V: b.Volume})
	}
	res.Meta.DailyBars = len(res.Bars)
	res.Meta.BarsWithOpen = len(res.Bars)
	res.Meta.OpenCoverage = "all"
	res.From, res.To = res.Bars[0].T, res.Bars[len(res.Bars)-1].T
	res.Meta.HistoryFrom, res.Meta.HistoryTo = res.From, res.To
	res.Meta.Notes = append(res.Meta.Notes,
		"5-minute bars built from the trade summary, sampled every 15 seconds while the market is open. "+
			"A bar's high or low is exact when it set a new session extreme; otherwise it is only as fine as the samples.")
	first := mins[0]
	for _, m := range mins {
		if m.Minute.In(marketcal.Colombo).Format("2006-01-02") == res.From[:10] {
			first = m
			break
		}
	}
	ft := first.Minute.In(marketcal.Colombo)
	if open, _ := marketcal.SessionBounds(ft); ft.Sub(open) >= intradayBucket {
		res.Meta.Notes = append(res.Meta.Notes, fmt.Sprintf(
			"Sampling for this session began at %s; the first bar's volume includes every trade before it.", ft.Format("15:04")))
	}
	if day := res.From[:10]; day != marketcal.DateString(time.Now()) {
		res.Meta.Notes = append(res.Meta.Notes, "Showing the latest stored session, "+day+".")
	}
	for _, s := range opts.Indicators {
		res.Indicators = append(res.Indicators, ComputeIndicator(s, bars, from, nil))
	}
	return res
}
