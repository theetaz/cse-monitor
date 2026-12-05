package store

import (
	"context"
	"log"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

// recordIntraday stores a per-minute sample of every line that traded today. Lines whose last
// trade is not on today's Colombo date (the summary still lists the previous session before the
// open) are skipped.
func (s *MarketStore) recordIntraday(ctx context.Context, ov cse.MarketOverview, stocks []cse.StockQuote) {
	at := ov.CapturedAt
	if at.IsZero() {
		at = time.Now()
	}
	today := marketcal.DateString(at)
	traded := make([]cse.StockQuote, 0, len(stocks))
	for _, q := range stocks {
		if cse.TradedOn(q, today) {
			traded = append(traded, q)
		}
	}
	y, m, d := at.In(marketcal.Colombo).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, marketcal.Colombo)
	if err := s.repo.RecordStockIntraday(ctx, at, start, traded); err != nil {
		log.Printf("postgres RecordStockIntraday: %v", err)
	}
}

// ChartIntraday returns the stored per-minute samples behind the 1D chart.
func (s *MarketStore) ChartIntraday(ctx context.Context, symbol string) ([]db.IntradayMinute, error) {
	if s.repo == nil {
		return nil, nil
	}
	return s.repo.IntradayMinutes(ctx, symbol, time.Now().Add(-prices.IntradayLookback))
}
