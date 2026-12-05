package prices

import (
	"context"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// BetaBenchmark is the index the screener's beta is measured against.
const BetaBenchmark = "ASPI"

// extendedBatch accumulates extended screener technicals (52-week range,
// SMA-200 crosses, Bollinger, VWAP, beta, turnover surge) during
// RecomputeTechnicals so they are persisted by the same job from the same bars.
type extendedBatch struct {
	repo    *db.Repo
	bench   []analytics.IndexClose
	items   []db.StoredExtended
	written int
}

func (s *Service) newExtendedBatch(ctx context.Context, from string) *extendedBatch {
	b := &extendedBatch{repo: s.Repo}
	rows, err := s.Repo.GetIndexHistory(ctx, BetaBenchmark, from)
	if err != nil {
		s.logf("prices: %s history for beta unavailable: %v", BetaBenchmark, err)
		return b
	}
	b.bench = make([]analytics.IndexClose, 0, len(rows))
	for _, r := range rows {
		b.bench = append(b.bench, analytics.IndexClose{Date: r.Date, Close: r.Close})
	}
	return b
}

func (b *extendedBatch) add(ctx context.Context, symbol string, pts []cse.ChartPoint) error {
	if e := analytics.ComputeExtendedTechnicals(pts, b.bench); e != nil {
		b.items = append(b.items, db.StoredExtended{Symbol: symbol, Metrics: e})
	}
	if len(b.items) >= 64 {
		return b.flush(ctx)
	}
	return nil
}

func (b *extendedBatch) flush(ctx context.Context) error {
	if len(b.items) == 0 {
		return nil
	}
	if err := b.repo.UpsertScreenerMetrics(ctx, b.items); err != nil {
		return err
	}
	b.written += len(b.items)
	b.items = b.items[:0]
	return nil
}
