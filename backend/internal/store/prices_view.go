package store

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// intradayDisplayPoints caps 1D intraday tick series for display only. Daily
// series are never thinned: overlays, RSI, events and backtests need every bar.
const intradayDisplayPoints = 400

// ReloadTechnicals replaces the in-memory indicator cache with the snapshots
// persisted in stock_technicals (computed from stored daily candles).
func (s *MarketStore) ReloadTechnicals(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	stored, err := s.repo.LoadTechnicals(ctx)
	if err != nil {
		return err
	}
	next := make(map[string]*cse.TechnicalSummary, len(stored))
	for sym, st := range stored {
		next[strings.ToUpper(sym)] = st.Summary
	}
	s.techMu.Lock()
	s.techBySymbol = next
	s.techMu.Unlock()
	s.InvalidateScreener()
	log.Printf("loaded persisted technicals for %d symbols", len(next))
	return nil
}

// applyTechnicals copies screener fields from a technical summary onto a quote,
// leaving fields without enough history nil so the UI can show n/a.
func applyTechnicals(q *cse.StockQuote, t *cse.TechnicalSummary) {
	na := map[string]bool{}
	for _, f := range t.Unavailable {
		na[f] = true
	}
	set := func(field string, v float64) *float64 {
		if na[field] {
			return nil
		}
		return &v
	}
	q.RSI14 = set("rsi14", t.RSI14)
	q.SMA50DiffPct = set("sma50DiffPct", t.SMA50DiffPct)
	q.Return1M = set("return1M", t.Return1M)
	q.Return1Y = set("return1Y", t.Return1Y)
	q.Sparkline90D = t.Sparkline90D
}

// periodDays maps chart periods to calendar days of daily bars.
func periodDays(period string) int {
	switch strings.ToUpper(period) {
	case "1W":
		return 7
	case "1M":
		return 31
	case "3M":
		return 92
	case "6M":
		return 183
	case "2Y":
		return 730
	case "5Y":
		return 1826
	default:
		return 365
	}
}

// dailyBars returns every daily bar for the period, from stored candles when they
// cover it, otherwise from CSE's chart endpoint (which is then stored).
func (s *MarketStore) dailyBars(ctx context.Context, symbol string, stockID int64, period string) ([]cse.ChartPoint, *cse.ChartMeta) {
	cal := marketcal.Default()
	now := time.Now()
	lastDone := cal.LastCompletedSession(now)
	from := lastDone.AddDate(0, 0, -periodDays(period))
	fromStr := marketcal.DateString(from)

	var stored []cse.ChartPoint
	if s.repo != nil {
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		pts, err := s.repo.GetCandlesSince(qctx, symbol, fromStr)
		cancel()
		if err == nil {
			stored = pts
		}
	}
	expected := cal.TradingDaysBetween(from, lastDone)
	fresh := len(stored) > 0 && stored[len(stored)-1].Date >= marketcal.DateString(cal.PreviousTradingDay(lastDone))
	if fresh && expected > 0 && len(stored) >= expected*8/10 {
		return stored, chartMeta("stored_candles", stored, "")
	}

	if stockID > 0 {
		cseP := period
		if periodDays(period) > 365 {
			cseP = "1Y"
		}
		if pts, err := s.cseClient.StockChart(ctx, stockID, cseP); err == nil && len(pts) > 0 {
			if s.repo != nil {
				go func(sym string, pts []cse.ChartPoint) {
					pCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if err := s.repo.UpsertChartCandles(pCtx, sym, pts); err != nil {
						log.Printf("postgres UpsertChartCandles %s: %v", sym, err)
					}
				}(symbol, pts)
			}
			if len(pts) >= len(stored) {
				note := ""
				if periodDays(period) > 365 {
					note = "CSE serves at most one year of daily bars; longer history needs the stored backfill or CSV import"
				}
				return pts, chartMeta("cse_live", pts, note)
			}
		}
	}
	if len(stored) > 0 {
		return stored, chartMeta("stored_candles", stored, "stored history is incomplete for this period")
	}
	return nil, nil
}

func chartMeta(source string, pts []cse.ChartPoint, note string) *cse.ChartMeta {
	m := &cse.ChartMeta{Source: source, Bars: len(pts), Note: note, OpenAvailable: len(pts) > 0}
	for _, p := range pts {
		if p.Open <= 0 {
			m.OpenAvailable = false
			break
		}
	}
	if len(pts) > 0 {
		m.From, m.To = pts[0].Date, pts[len(pts)-1].Date
	}
	return m
}

// intradayChart thins a 1D tick series for display and describes it.
func intradayChart(pts []cse.ChartPoint) ([]cse.ChartPoint, *cse.ChartMeta) {
	out := downsampleChart(pts, intradayDisplayPoints)
	m := chartMeta("cse_intraday", out, "")
	m.OpenAvailable = false
	m.Downsampled = len(out) < len(pts)
	if m.Downsampled {
		m.Note = "intraday ticks thinned for display"
	}
	return out, m
}

// benchmarkFor returns stored daily ASPI closes covering the chart's dates.
func (s *MarketStore) benchmarkFor(ctx context.Context, chart []cse.ChartPoint) []cse.ChartPoint {
	if s.repo == nil || len(chart) < 2 {
		return nil
	}
	first, last := chart[0].Date, chart[len(chart)-1].Date
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	rows, err := s.repo.GetIndexHistory(qctx, "ASPI", first)
	cancel()
	if err != nil {
		return nil
	}
	out := make([]cse.ChartPoint, 0, len(rows))
	for _, r := range rows {
		if r.Date > last {
			break
		}
		d, err := time.ParseInLocation("2006-01-02", r.Date, marketcal.Colombo)
		if err != nil {
			continue
		}
		out = append(out, cse.ChartPoint{Timestamp: d.UnixMilli(), Date: r.Date, Price: r.Close})
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// pollInterval chooses the market refresh cadence from the CSE trading calendar
// (Asia/Colombo), with CSE's own status string as a secondary signal.
func (s *MarketStore) pollInterval(now time.Time) time.Duration {
	cal := marketcal.Default()
	switch {
	case cal.IsOpen(now) || s.IsMarketOpen():
		return 15 * time.Second
	case cal.IsTradingDay(now):
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// sessionDate is the Asia/Colombo date of the session a trade-summary snapshot
// belongs to.
func sessionDate(ov cse.MarketOverview) string {
	if ov.TradeDateMs > 0 {
		return cse.ColomboDate(ov.TradeDateMs)
	}
	return marketcal.DateString(time.Now())
}

// backtestBars returns full daily bars for a backtest window.
func (s *MarketStore) backtestBars(ctx context.Context, symbol string, stockID int64, days int) ([]cse.ChartPoint, *cse.ChartMeta) {
	period := "1Y"
	switch {
	case days > 730:
		period = "5Y"
	case days > 365:
		period = "2Y"
	}
	pts, meta := s.dailyBars(ctx, symbol, stockID, period)
	if days > 0 && len(pts) > 0 {
		cut := marketcal.DateString(time.Now().AddDate(0, 0, -days))
		i := 0
		for i < len(pts) && pts[i].Date < cut {
			i++
		}
		pts = pts[i:]
		meta = chartMeta(meta.Source, pts, meta.Note)
	}
	return pts, meta
}

// computeExplorerTechnicals computes indicators on one year of full daily bars.
func computeExplorerTechnicals(yearPts []cse.ChartPoint, todayTurnover float64) *cse.TechnicalSummary {
	return analytics.ComputeDailyTechnicals(yearPts, todayTurnover)
}
