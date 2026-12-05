package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// Split-adjusted daily history shared by the quant desk, the scanner and
// workflows. The whole market's last ~14 months is about 80k rows; it is
// read once and cached until a newer candle is stored or the TTL passes.
const (
	quantHistoryDays = 430 // enough for SMA-200 plus a year of returns
	quantCacheTTL    = 10 * time.Minute
)

type quantHistory struct {
	from     string
	loadedAt time.Time
	bars     map[string][]analytics.DailyBar
	notes    map[string][]string
	lastDate string
}

type quantCache struct {
	mu   sync.Mutex
	hist *quantHistory
}

var (
	quantCachesMu sync.Mutex
	quantCaches   = map[*MarketStore]*quantCache{}
)

func (s *MarketStore) quantCache() *quantCache {
	quantCachesMu.Lock()
	defer quantCachesMu.Unlock()
	c, ok := quantCaches[s]
	if !ok {
		c = &quantCache{}
		quantCaches[s] = c
	}
	return c
}

func shareClass(sym string) (code, class string) {
	code, class = sym, "N"
	if i := strings.Index(sym, "."); i > 0 {
		code = sym[:i]
		if len(sym) > i+1 {
			class = sym[i+1 : i+2]
		}
	}
	return code, class
}

// marketHistory returns split-adjusted daily bars of every stored symbol
// from about 14 months ago (cached).
func (s *MarketStore) marketHistory(ctx context.Context) (*quantHistory, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	c := s.quantCache()
	c.mu.Lock()
	defer c.mu.Unlock()
	if h := c.hist; h != nil && time.Since(h.loadedAt) < quantCacheTTL {
		return h, nil
	}
	from := time.Now().AddDate(0, 0, -quantHistoryDays).Format("2006-01-02")
	pts, err := s.repo.SymbolCandlesSince(ctx, nil, from)
	if err != nil {
		return nil, err
	}
	splits, err := s.repo.AllShareSplits(ctx)
	if err != nil {
		return nil, err
	}
	h := &quantHistory{from: from, loadedAt: time.Now(), bars: make(map[string][]analytics.DailyBar, len(pts)), notes: map[string][]string{}}
	for sym, p := range pts {
		code, class := shareClass(sym)
		bars, notes := adjustBarsForSplits(p, splits[code], class)
		h.bars[sym] = bars
		if len(notes) > 0 {
			h.notes[sym] = notes
		}
		if n := len(bars); n > 0 && bars[n-1].Date > h.lastDate {
			h.lastDate = bars[n-1].Date
		}
	}
	c.hist = h
	return h, nil
}

// InvalidateQuantHistory drops the cached history (after new candles).
func (s *MarketStore) InvalidateQuantHistory() {
	c := s.quantCache()
	c.mu.Lock()
	c.hist = nil
	c.mu.Unlock()
}

// symbolHistory returns split-adjusted bars for symbols not in the cached
// window (older history), read directly.
func (s *MarketStore) symbolHistory(ctx context.Context, symbols []string, from string) (map[string][]analytics.DailyBar, map[string][]string, error) {
	if s.repo == nil {
		return nil, nil, ErrNoDatabase
	}
	if from >= time.Now().AddDate(0, 0, -quantHistoryDays+7).Format("2006-01-02") {
		h, err := s.marketHistory(ctx)
		if err != nil {
			return nil, nil, err
		}
		out := map[string][]analytics.DailyBar{}
		notes := map[string][]string{}
		for _, sym := range symbols {
			var kept []analytics.DailyBar
			for _, b := range h.bars[sym] {
				if b.Date >= from {
					kept = append(kept, b)
				}
			}
			out[sym] = kept
			notes[sym] = h.notes[sym]
		}
		return out, notes, nil
	}
	pts, err := s.repo.SymbolCandlesSince(ctx, symbols, from)
	if err != nil {
		return nil, nil, err
	}
	splits, err := s.repo.AllShareSplits(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := map[string][]analytics.DailyBar{}
	notes := map[string][]string{}
	for _, sym := range symbols {
		code, class := shareClass(sym)
		out[sym], notes[sym] = adjustBarsForSplits(pts[sym], splits[code], class)
	}
	return out, notes, nil
}

func toQuantBars(b []analytics.DailyBar) []quant.Bar {
	out := make([]quant.Bar, len(b))
	for i, x := range b {
		out[i] = quant.Bar{Date: x.Date, Close: x.Close, Turnover: x.Close * float64(x.Volume)}
	}
	return out
}

func toTABars(b []analytics.DailyBar) []ta.Bar {
	out := make([]ta.Bar, len(b))
	for i, x := range b {
		hi, lo := x.High, x.Low
		if hi <= 0 {
			hi = x.Close
		}
		if lo <= 0 {
			lo = x.Close
		}
		if hi < x.Close {
			hi = x.Close
		}
		if lo > x.Close {
			lo = x.Close
		}
		out[i] = ta.Bar{Time: x.Date, Close: x.Close, High: hi, Low: lo, Volume: float64(x.Volume)}
		if x.Open > 0 {
			out[i].Open, out[i].HasOpen = x.Open, true
		}
	}
	return out
}

// indexSeries returns an index's stored closes from a date on.
func (s *MarketStore) indexSeries(ctx context.Context, code, from string) ([]string, []float64, error) {
	rows, err := s.repo.GetIndexHistory(ctx, code, from)
	if err != nil {
		return nil, nil, err
	}
	d := make([]string, 0, len(rows))
	c := make([]float64, 0, len(rows))
	for _, r := range rows {
		if r.Close > 0 {
			d = append(d, r.Date)
			c = append(c, r.Close)
		}
	}
	return d, c, nil
}

// sessionsPerYear counts ASPI sessions in the last year of stored history,
// or returns quant.TradingDaysPerYear when less than about a year is stored.
func sessionsPerYear(dates []string) float64 {
	if len(dates) < 150 {
		return quant.TradingDaysPerYear
	}
	last, err1 := time.Parse("2006-01-02", dates[len(dates)-1])
	first, err2 := time.Parse("2006-01-02", dates[0])
	if err1 != nil || err2 != nil || last.Sub(first) < 330*24*time.Hour {
		return quant.TradingDaysPerYear
	}
	cut := last.AddDate(-1, 0, 0).Format("2006-01-02")
	n := 0
	for _, d := range dates {
		if d > cut {
			n++
		}
	}
	return float64(n)
}

// screenerIndex maps symbols to their screener rows.
func (s *MarketStore) screenerIndex(ctx context.Context) map[string]*screener.Row {
	rows, _ := s.ScreenerRows(ctx)
	out := make(map[string]*screener.Row, len(rows))
	for i := range rows {
		out[rows[i].Symbol] = &rows[i]
	}
	return out
}

func lookbackFrom(days int) string {
	if days <= 0 {
		days = 365
	}
	if days > 3650 {
		days = 3650
	}
	return tz.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

// returnMatrix aligns split-adjusted returns of symbols over ASPI's stored
// sessions in the lookback.
func (s *MarketStore) returnMatrix(ctx context.Context, symbols []string, lookbackDays, minObs int) (quant.ReturnMatrix, []string, []string, error) {
	from := lookbackFrom(lookbackDays)
	bars, notes, err := s.symbolHistory(ctx, symbols, mustDate(from).AddDate(0, 0, -40).Format("2006-01-02"))
	if err != nil {
		return quant.ReturnMatrix{}, nil, nil, err
	}
	cal, _, err := s.indexSeries(ctx, "ASPI", from)
	if err != nil {
		return quant.ReturnMatrix{}, nil, nil, err
	}
	series := make([]quant.PriceSeries, 0, len(symbols))
	var adj []string
	for _, sym := range symbols {
		series = append(series, quant.PriceSeries{Symbol: sym, Bars: toQuantBars(bars[sym])})
		adj = append(adj, notes[sym]...)
	}
	return quant.AlignReturns(series, cal, from, minObs), cal, adj, nil
}

func mustDate(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Now()
	}
	return t
}

// quantRiskFree returns the stored CBSL rate used for Sharpe ratios.
func (s *MarketStore) quantRiskFree(ctx context.Context) (*float64, string, error) {
	rf, err := s.repo.LatestRiskFreeRate(ctx)
	if err != nil || rf == nil {
		return nil, "", err
	}
	v := rf.RatePct
	return &v, fmt.Sprintf("%s, %s", rf.Label, rf.AsOf), nil
}

// equitySymbols lists ordinary share lines with stored history, for when the
// live screener rows are not available.
func (s *MarketStore) equitySymbols(h *quantHistory) []string {
	out := make([]string, 0, len(h.bars))
	for sym := range h.bars {
		_, class := shareClass(sym)
		if class == "N" || class == "X" {
			out = append(out, sym)
		}
	}
	return out
}

// latestSession returns the latest stored candle date across the market.
func (s *MarketStore) latestSession(ctx context.Context) (string, error) {
	h, err := s.marketHistory(ctx)
	if err != nil {
		return "", err
	}
	return h.lastDate, nil
}

var _ = cse.ChartPoint{}
var _ = db.ErrNotFound
