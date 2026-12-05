package store

import (
	"context"
	"log"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
)

// loadFundamentalsFromDB warms the in-memory fundamentals map from PostgreSQL on startup.
func (s *MarketStore) loadFundamentalsFromDB(ctx context.Context) {
	if s.repo == nil {
		return
	}
	recs, err := s.repo.ListLatestFundamentals(ctx)
	if err != nil {
		log.Printf("loadFundamentalsFromDB: %v", err)
		return
	}
	s.fundMu.Lock()
	for k, v := range recs {
		s.fundBySymbol[k] = v
	}
	s.fundMu.Unlock()
	if len(recs) > 0 {
		log.Printf("loaded %d cached fundamental records from PostgreSQL", len(recs))
	}
}

// MaxFundamentalsSyncLimit is the largest batch one fundamentals sync accepts.
// Larger requests are capped here; they used to be silently reset to 20.
const MaxFundamentalsSyncLimit = 60

func clampSyncLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	return min(limit, MaxFundamentalsSyncLimit)
}

// SyncFundamentals parses the latest filings of the most actively traded
// stocks (by turnover), up to limit. It is a convenience wrapper around
// SyncFilings for the POST /fundamentals/sync route: EPS, NAV and ROE come from
// stored filing facts (valuations.go) and dividends from refdata.SyncDividends.
// Filings already parsed with the current parser version are skipped.
func (s *MarketStore) SyncFundamentals(ctx context.Context, limit int) int {
	limit = clampSyncLimit(limit)
	stocks := s.Stocks()
	sort.Slice(stocks, func(i, j int) bool { return stocks[i].Turnover > stocks[j].Turnover })
	symbols := make([]string, 0, limit)
	for _, st := range stocks {
		if len(symbols) >= limit {
			break
		}
		symbols = append(symbols, st.Symbol)
	}
	if len(symbols) == 0 {
		return 0
	}
	rep := s.SyncFilings(ctx, symbols, filings.Options{})
	log.Printf("fundamentals sync: filings for %d symbols: %+v", len(symbols), rep)
	return len(symbols)
}

// RecordFundamental stores an ad-hoc analysis record (POST analyze-pdf). These
// records are kept for reference only: P/E and P/B on quotes come from
// valuations derived from parsed filings, not from this table.
func (s *MarketStore) RecordFundamental(ctx context.Context, rec db.FundamentalRecord) {
	if s.repo != nil {
		_ = s.repo.UpsertFundamental(ctx, rec)
	}
	s.fundMu.Lock()
	s.fundBySymbol[strings.ToUpper(rec.Symbol)] = rec
	s.fundMu.Unlock()
}
