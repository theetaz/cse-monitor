package store

import (
	"context"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// enrichCrossings sets CrossingValue on quotes with crossings. The exact value
// needs the detailedTrades endpoint (about 350 KB), so it is fetched only when
// the set of crossings changes, at most once every two minutes; in between,
// cached values are reused and new crossings fall back to a last-price
// estimate that is labelled as such.
func (s *MarketStore) enrichCrossings(ctx context.Context, stocks []cse.StockQuote) {
	sig := cse.CrossingSignature(stocks)
	if sig == "" {
		return
	}
	m := s.macro()
	m.mu.RLock()
	same := sig == m.crossingsSig && m.crossingsVals != nil
	recent := time.Since(m.crossingsAt) < 2*time.Minute
	cached := m.crossingsVals
	m.mu.RUnlock()

	if same {
		applyCachedCrossings(stocks, cached)
		return
	}
	if !recent {
		detail, err := s.cseClient.DetailedTrades(ctx)
		m.mu.Lock()
		m.crossingsAt = time.Now()
		m.mu.Unlock()
		if err == nil {
			cse.ApplyCrossingValues(stocks, detail)
			vals := make(map[string]cse.StockQuote)
			for _, q := range stocks {
				if q.CrossingVolume > 0 {
					vals[strings.ToUpper(q.Symbol)] = q
				}
			}
			m.mu.Lock()
			m.crossingsSig = sig
			m.crossingsVals = vals
			m.mu.Unlock()
			return
		}
	}
	cse.ApplyCrossingValues(stocks, nil)
	applyCachedCrossings(stocks, cached)
}

func applyCachedCrossings(stocks []cse.StockQuote, cached map[string]cse.StockQuote) {
	for i := range stocks {
		q := &stocks[i]
		if q.CrossingVolume <= 0 {
			continue
		}
		if c, ok := cached[strings.ToUpper(q.Symbol)]; ok && c.CrossingVolume == q.CrossingVolume && c.CrossingValueSource != "" {
			q.CrossingValue = c.CrossingValue
			q.CrossingValueSource = c.CrossingValueSource
		} else if q.CrossingValueSource == "" {
			cse.ApplyCrossingValues(stocks[i:i+1], nil)
		}
	}
}
