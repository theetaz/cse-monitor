package store

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Data feeds for the chart API (internal/api/charts_handlers.go). Daily bars
// come from stored candles; CSE is asked only when a symbol has no fresh
// stored history, and that answer is stored by dailyBars.

// ChartDailyBars returns every stored daily bar of a symbol, oldest first.
// When stored history is missing or stale it falls back to CSE's one-year
// chart (stored for next time) and keeps older stored bars in front of it.
func (s *MarketStore) ChartDailyBars(ctx context.Context, symbol string) ([]cse.ChartPoint, string) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	var stored []cse.ChartPoint
	if s.repo != nil {
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		pts, err := s.repo.GetAllCandles(qctx, sym)
		cancel()
		if err == nil {
			stored = pts
		}
	}
	cal := marketcal.Default()
	lastDone := cal.LastCompletedSession(time.Now())
	freshFrom := marketcal.DateString(cal.PreviousTradingDay(lastDone))
	if len(stored) > 0 && stored[len(stored)-1].Date >= freshFrom {
		return stored, "stored_candles"
	}
	var stockID int64
	if q, ok := s.FindStock(sym); ok {
		stockID = q.ID
	}
	if stockID <= 0 {
		if len(stored) > 0 {
			return stored, "stored_candles"
		}
		return nil, ""
	}
	recent, meta := s.dailyBars(ctx, sym, stockID, "1Y")
	if len(recent) == 0 {
		return stored, "stored_candles"
	}
	first := recent[0].Date
	merged := make([]cse.ChartPoint, 0, len(stored)+len(recent))
	for _, p := range stored {
		if p.Date < first {
			merged = append(merged, p)
		}
	}
	merged = append(merged, recent...)
	src := "stored_candles"
	if meta != nil {
		src = meta.Source
	}
	return merged, src
}

type annCacheEntry struct {
	list    []cse.Announcement
	expires time.Time
}

var (
	chartAnnMu      sync.Mutex
	chartAnnCache   = map[string]annCacheEntry{}
	chartAnnClient  *cse.Client
	chartAnnOnce    sync.Once
	chartAnnTTL     = 30 * time.Minute
	chartAnnFailTTL = 2 * time.Minute
)

// CompanyAnnouncementsCached returns CSE's announcement list for a company
// (one getAnnouncementByCompany request through the shared CSE rate limiter,
// cached for 30 minutes per symbol). Used for rights, bonus and meeting
// markers, which are not stored in any table.
func (s *MarketStore) CompanyAnnouncementsCached(ctx context.Context, symbol string) ([]cse.Announcement, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	chartAnnMu.Lock()
	if e, ok := chartAnnCache[sym]; ok && time.Now().Before(e.expires) {
		chartAnnMu.Unlock()
		return e.list, nil
	}
	chartAnnMu.Unlock()
	chartAnnOnce.Do(func() { chartAnnClient = s.cseClient.WithLimiter(cse.SharedLimiter()) })
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := chartAnnClient.CompanyAnnouncements(cctx, sym)
	ttl := chartAnnTTL
	if err != nil {
		// Remember the failure briefly so a broken upstream is not hammered.
		ttl = chartAnnFailTTL
		list = nil
	}
	chartAnnMu.Lock()
	chartAnnCache[sym] = annCacheEntry{list: list, expires: time.Now().Add(ttl)}
	if len(chartAnnCache) > 2000 {
		now := time.Now()
		for k, e := range chartAnnCache {
			if now.After(e.expires) {
				delete(chartAnnCache, k)
			}
		}
	}
	chartAnnMu.Unlock()
	return list, err
}
