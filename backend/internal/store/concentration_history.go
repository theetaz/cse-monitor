package store

import (
	"context"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// Market-level shareholder concentration history (O6), cached for an hour.

var concentrationCache struct {
	mu    sync.Mutex
	entry map[*MarketStore]ttlEntry[*holders.ConcentrationHistory]
}

// ConcentrationHistory returns top-5/10/20 shareholder concentration across the market per
// quarter. It returns nil and a reason when no database is configured.
func (s *MarketStore) ConcentrationHistory(ctx context.Context) (*holders.ConcentrationHistory, string) {
	if s.repo == nil {
		return nil, "PostgreSQL is required: the history is built from the stored top-20 shareholder tables"
	}
	concentrationCache.mu.Lock()
	if concentrationCache.entry == nil {
		concentrationCache.entry = map[*MarketStore]ttlEntry[*holders.ConcentrationHistory]{}
	}
	if e, ok := concentrationCache.entry[s]; ok && time.Now().Before(e.expiresAt) {
		concentrationCache.mu.Unlock()
		return e.value, ""
	}
	concentrationCache.mu.Unlock()
	rows, err := s.repo.ConcentrationRows(ctx)
	if err != nil {
		return nil, "could not read the shareholder tables: " + err.Error()
	}
	caps := map[string]float64{}
	for _, q := range s.Stocks() {
		if q.MarketCap > 0 {
			caps[q.Symbol] = q.MarketCap
		}
	}
	h := holders.BuildConcentrationHistory(rows, caps)
	concentrationCache.mu.Lock()
	concentrationCache.entry[s] = ttlEntry[*holders.ConcentrationHistory]{value: &h, expiresAt: time.Now().Add(time.Hour)}
	concentrationCache.mu.Unlock()
	return &h, ""
}
