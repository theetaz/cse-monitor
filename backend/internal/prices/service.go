// Package prices maintains stored daily price history: full-universe candle
// backfill, the nightly append after the close, daily index history (ASPI, S&P
// SL20, sector indices) and persisted technical indicators.
//
// Every upstream request goes through a rate-limited CSE client (see
// cse.SharedLimiter, CSE_RATE_LIMIT_RPS) with exponential backoff.
package prices

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Service runs price-history work against CSE and PostgreSQL.
type Service struct {
	CSE  *cse.Client // must be rate limited (cse.Client.WithLimiter)
	Repo *db.Repo
	Cal  *marketcal.Calendar
	Now  func() time.Time
	Logf func(format string, args ...any)
}

// NewService wires a service with the shared CSE rate limiter and default calendar.
func NewService(client *cse.Client, repo *db.Repo) *Service {
	return &Service{
		CSE:  client.WithLimiter(cse.SharedLimiter()),
		Repo: repo,
		Cal:  marketcal.Default(),
		Now:  time.Now,
		Logf: log.Printf,
	}
}

func (s *Service) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// retry wraps an upstream call with exponential backoff (2s, 4s, 8s; 3 tries).
func retry(ctx context.Context, fn func(context.Context) error) error {
	return cse.Backoff(ctx, 3, 2*time.Second, time.Minute, func(c context.Context) error {
		rc, cancel := context.WithTimeout(c, 30*time.Second)
		defer cancel()
		return fn(rc)
	})
}

// lastCompletedDate is the latest session whose close has passed.
func (s *Service) lastCompletedDate() string {
	return marketcal.DateString(s.Cal.LastCompletedSession(s.Now()))
}

// Universe returns every listed security from the trade summary (one request).
func (s *Service) Universe(ctx context.Context) ([]cse.StockQuote, error) {
	var stocks []cse.StockQuote
	err := retry(ctx, func(c context.Context) error {
		var err error
		stocks, _, err = s.CSE.TradeSummary(c)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("trade summary: %w", err)
	}
	return stocks, nil
}

// ResolveSymbols matches requested symbols ("ALL", "JKH", "JKH.N0000") to quotes.
func ResolveSymbols(universe []cse.StockQuote, requested []string) ([]cse.StockQuote, []string) {
	if len(requested) == 0 || (len(requested) == 1 && strings.EqualFold(strings.TrimSpace(requested[0]), "ALL")) {
		out := append([]cse.StockQuote(nil), universe...)
		sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
		return out, nil
	}
	by := map[string]cse.StockQuote{}
	for _, q := range universe {
		by[strings.ToUpper(q.Symbol)] = q
		if _, taken := by[strings.ToUpper(q.ShortSymbol)]; !taken {
			by[strings.ToUpper(q.ShortSymbol)] = q
		}
	}
	var out []cse.StockQuote
	var missing []string
	seen := map[string]bool{}
	for _, r := range requested {
		k := strings.ToUpper(strings.TrimSpace(r))
		if k == "" {
			continue
		}
		q, ok := by[k]
		if !ok {
			missing = append(missing, k)
			continue
		}
		if !seen[q.Symbol] {
			seen[q.Symbol] = true
			out = append(out, q)
		}
	}
	return out, missing
}

// PeriodForDays picks the shortest CSE chart period that covers days calendar
// days. CSE serves at most about one year of daily bars.
func PeriodForDays(days int) string {
	switch {
	case days <= 7:
		return "1W"
	case days <= 31:
		return "1M"
	case days <= 92:
		return "3M"
	default:
		return "1Y"
	}
}

// CandleBackfillOptions configures BackfillCandles.
type CandleBackfillOptions struct {
	Symbols []string // empty or ["ALL"] = every listed security
	Days    int      // calendar days of history (CSE caps at ~365)
	// MaxConsecutiveFailures aborts the run (likely blocked upstream). Default 5.
	MaxConsecutiveFailures int
	// Progress is called after each symbol (optional).
	Progress func(done, total int, symbol string, rows int, err error)
}

// CandleBackfillReport summarises a backfill run.
type CandleBackfillReport struct {
	Symbols   int               `json:"symbols"`
	Succeeded int               `json:"succeeded"`
	Empty     int               `json:"empty"`
	Failed    int               `json:"failed"`
	Rows      int               `json:"rows"`
	Requests  int               `json:"requests"`
	Resolved  []string          `json:"resolved,omitempty"`
	Missing   []string          `json:"missing,omitempty"`
	Failures  map[string]string `json:"failures,omitempty"`
	Duration  time.Duration     `json:"duration"`
	Aborted   bool              `json:"aborted"`
}

// EstimateRequests is the number of CSE requests BackfillCandles makes.
func EstimateRequests(symbols int) int { return symbols + 1 }

// BackfillCandles fetches daily bars for the requested symbols (one request per
// symbol plus one trade-summary request) and upserts them into daily_candles.
// Bars dated after the last completed session are dropped.
func (s *Service) BackfillCandles(ctx context.Context, opts CandleBackfillOptions) (CandleBackfillReport, error) {
	start := s.Now()
	rep := CandleBackfillReport{Failures: map[string]string{}}
	if s.Repo == nil {
		return rep, errors.New("database not configured")
	}
	if opts.Days <= 0 {
		opts.Days = 365
	}
	if opts.MaxConsecutiveFailures <= 0 {
		opts.MaxConsecutiveFailures = 5
	}
	universe, err := s.Universe(ctx)
	rep.Requests++
	if err != nil {
		return rep, err
	}
	targets, missing := ResolveSymbols(universe, opts.Symbols)
	rep.Missing = missing
	rep.Symbols = len(targets)
	for _, q := range targets {
		rep.Resolved = append(rep.Resolved, q.Symbol)
	}

	period := PeriodForDays(opts.Days)
	lastDone := s.lastCompletedDate()
	from := marketcal.DateString(s.Cal.LastCompletedSession(s.Now()).AddDate(0, 0, -opts.Days))
	consecutive := 0
	for i, q := range targets {
		if ctx.Err() != nil {
			rep.Aborted = true
			break
		}
		if q.ID <= 0 {
			rep.Failed++
			rep.Failures[q.Symbol] = "no CSE stock id"
			continue
		}
		var pts []cse.ChartPoint
		err := retry(ctx, func(c context.Context) error {
			var err error
			pts, err = s.CSE.StockChart(c, q.ID, period)
			return err
		})
		rep.Requests++
		rows := 0
		if err == nil {
			pts = filterDates(pts, from, lastDone)
			if len(pts) == 0 {
				rep.Empty++
			} else {
				wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				rows, err = s.Repo.UpsertHistoricalCandles(wctx, q.Symbol, pts, db.CandleSourceCSEChart)
				cancel()
			}
		}
		if err != nil {
			rep.Failed++
			rep.Failures[q.Symbol] = err.Error()
			consecutive++
		} else {
			rep.Succeeded++
			rep.Rows += rows
			consecutive = 0
		}
		if opts.Progress != nil {
			opts.Progress(i+1, len(targets), q.Symbol, rows, err)
		}
		if consecutive >= opts.MaxConsecutiveFailures {
			rep.Aborted = true
			rep.Duration = s.Now().Sub(start)
			return rep, fmt.Errorf("aborted after %d consecutive failures (last: %v)", consecutive, err)
		}
	}
	rep.Duration = s.Now().Sub(start)
	if len(rep.Failures) == 0 {
		rep.Failures = nil
	}
	return rep, nil
}

func filterDates(pts []cse.ChartPoint, from, to string) []cse.ChartPoint {
	out := pts[:0:0]
	for _, p := range pts {
		if p.Date >= from && p.Date <= to {
			out = append(out, p)
		}
	}
	return out
}

// AppendDailyCandles writes today's candle for every security that traded,
// from one trade-summary request, after the close on trading days.
func (s *Service) AppendDailyCandles(ctx context.Context) error {
	now := s.Now()
	if !s.Cal.IsTradingDay(now) {
		return jobs.Skipped("not a CSE trading day")
	}
	if !s.Cal.IsAfterClose(now) {
		return jobs.Skipped("session has not closed")
	}
	date := marketcal.DateString(now)
	stocks, err := s.Universe(ctx)
	if err != nil {
		return err
	}
	n, err := s.Repo.UpsertTradedQuotes(ctx, date, stocks)
	if err != nil {
		return err
	}
	if n == 0 {
		return jobs.Skipped("trade summary has no trades dated " + date + " (unscheduled closure?)")
	}
	s.logf("prices: stored %d candles for %s from the trade summary", n, date)
	return nil
}

// ReconcileCandles re-fetches the last month of bars for every security to fill
// gaps (missed nightly runs, server downtime). About 290 requests.
func (s *Service) ReconcileCandles(ctx context.Context) error {
	rep, err := s.BackfillCandles(ctx, CandleBackfillOptions{Days: 31})
	s.logf("prices: reconcile %d symbols, %d rows, %d failed, %d requests in %s",
		rep.Symbols, rep.Rows, rep.Failed, rep.Requests, rep.Duration.Round(time.Second))
	if err != nil {
		return err
	}
	if rep.Failed > 0 && rep.Succeeded == 0 {
		return fmt.Errorf("all %d symbols failed", rep.Failed)
	}
	return nil
}

// IndexBackfillReport summarises BackfillIndexHistory.
type IndexBackfillReport struct {
	Indices  int            `json:"indices"`
	Rows     map[string]int `json:"rows"`
	Failures map[string]string
	Requests int `json:"requests"`
}

// BackfillIndexHistory stores about one year of daily closes for ASPI, S&P SL20
// and every sector index (one allSectors request plus one chart request per
// index, 23 in total today), and the latest completed session's EOD values.
//
// codes optionally restricts the chart requests to some indices (e.g. "ASPI").
func (s *Service) BackfillIndexHistory(ctx context.Context, codes ...string) (IndexBackfillReport, error) {
	rep := IndexBackfillReport{Rows: map[string]int{}, Failures: map[string]string{}}
	if s.Repo == nil {
		return rep, errors.New("database not configured")
	}
	var snap []cse.IndexEOD
	err := retry(ctx, func(c context.Context) error {
		var err error
		snap, err = s.CSE.IndexSnapshot(c)
		return err
	})
	rep.Requests++
	if err != nil {
		return rep, fmt.Errorf("allSectors: %w", err)
	}
	if err := s.Repo.UpsertMarketIndices(ctx, catalogue(snap)); err != nil {
		return rep, err
	}
	if len(codes) > 0 {
		want := map[string]bool{}
		for _, c := range codes {
			want[strings.ToUpper(strings.TrimSpace(c))] = true
		}
		filtered := snap[:0:0]
		for _, ix := range snap {
			if want[ix.Code] {
				filtered = append(filtered, ix)
			}
		}
		snap = filtered
	}
	rep.Indices = len(snap)
	lastDone := s.lastCompletedDate()
	for _, ix := range snap {
		var pts []cse.IndexChartPoint
		err := retry(ctx, func(c context.Context) error {
			var err error
			pts, err = s.CSE.IndexChart(c, ix.ChartID, "1Y")
			return err
		})
		rep.Requests++
		if err != nil {
			rep.Failures[ix.Code] = err.Error()
			continue
		}
		closes := cse.DailyIndexCloses(pts, lastDone)
		n, err := s.Repo.UpsertIndexCloses(ctx, ix.Code, closes)
		if err != nil {
			rep.Failures[ix.Code] = err.Error()
			continue
		}
		rep.Rows[ix.Code] = n
	}
	// EOD readings for the last completed session override chart-derived values.
	var done []cse.IndexEOD
	for _, e := range snap {
		if e.Date != "" && e.Date <= lastDone {
			done = append(done, e)
		}
	}
	if _, err := s.Repo.UpsertIndexEOD(ctx, done); err != nil {
		return rep, err
	}
	if len(rep.Failures) > 0 && len(rep.Rows) == 0 {
		return rep, fmt.Errorf("every index chart failed")
	}
	return rep, nil
}

// RecordIndexEOD stores today's closing values of all indices (one request).
func (s *Service) RecordIndexEOD(ctx context.Context) error {
	now := s.Now()
	if !s.Cal.IsTradingDay(now) {
		return jobs.Skipped("not a CSE trading day")
	}
	if !s.Cal.IsAfterClose(now) {
		return jobs.Skipped("session has not closed")
	}
	var snap []cse.IndexEOD
	if err := retry(ctx, func(c context.Context) error {
		var err error
		snap, err = s.CSE.IndexSnapshot(c)
		return err
	}); err != nil {
		return err
	}
	today := marketcal.DateString(now)
	var rows []cse.IndexEOD
	for _, e := range snap {
		if e.Date == today {
			rows = append(rows, e)
		}
	}
	if len(rows) == 0 {
		return jobs.Skipped("allSectors has no readings dated " + today)
	}
	if err := s.Repo.UpsertMarketIndices(ctx, catalogue(snap)); err != nil {
		return err
	}
	n, err := s.Repo.UpsertIndexEOD(ctx, rows)
	if err != nil {
		return err
	}
	s.logf("prices: stored %d index closes for %s", n, today)
	return nil
}

func catalogue(snap []cse.IndexEOD) []db.IndexInfo {
	out := make([]db.IndexInfo, 0, len(snap))
	for _, e := range snap {
		out = append(out, db.IndexInfo{Code: e.Code, ChartID: e.ChartID, Name: e.Name, Kind: e.Kind})
	}
	return out
}

// TechnicalsLookbackDays is how much stored history feeds the indicators
// (enough for a 1Y return plus MACD warm-up).
const TechnicalsLookbackDays = 400

// RecomputeTechnicals recomputes indicators for every symbol with stored candles
// from full daily bars (database only, no upstream requests).
func (s *Service) RecomputeTechnicals(ctx context.Context) (int, error) {
	if s.Repo == nil {
		return 0, errors.New("database not configured")
	}
	symbols, err := s.Repo.ListCandleSymbols(ctx)
	if err != nil {
		return 0, err
	}
	from := marketcal.DateString(s.Now().AddDate(0, 0, -TechnicalsLookbackDays))
	ext := s.newExtendedBatch(ctx, from)
	batch := make([]db.StoredTechnicals, 0, 64)
	written := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := s.Repo.UpsertTechnicals(ctx, batch); err != nil {
			return err
		}
		written += len(batch)
		batch = batch[:0]
		return nil
	}
	for _, sym := range symbols {
		if ctx.Err() != nil {
			return written, ctx.Err()
		}
		pts, err := s.Repo.GetCandlesSince(ctx, sym, from)
		if err != nil {
			return written, err
		}
		if len(pts) < 2 {
			continue
		}
		lastTurnover := float64(pts[len(pts)-1].Volume) * pts[len(pts)-1].Price
		if err := ext.add(ctx, sym, pts); err != nil {
			return written, err
		}
		t := analytics.ComputeDailyTechnicals(pts, lastTurnover)
		if t == nil {
			continue
		}
		batch = append(batch, db.StoredTechnicals{Symbol: sym, Summary: t})
		if len(batch) >= 64 {
			if err := flush(); err != nil {
				return written, err
			}
		}
	}
	if err := flush(); err != nil {
		return written, err
	}
	if err := ext.flush(ctx); err != nil {
		return written, err
	}
	s.logf("prices: recomputed technicals for %d symbols (%d with extended screener metrics)", written, ext.written)
	return written, nil
}
