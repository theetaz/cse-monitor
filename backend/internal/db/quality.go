package db

import (
	"context"
	_ "embed"
	"fmt"
	"time"
)

//go:embed migrations/017_quality.sql
var qualityMigrationSQL string

func (r *Repo) migrateQuality(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, qualityMigrationSQL); err != nil {
		return fmt.Errorf("apply 017_quality.sql: %w", err)
	}
	return nil
}

// LatestCloses returns each symbol's most recent stored daily close and its trade date. Offline
// filing re-parses use it in place of a live tradeSummary call for the sanity-check prices.
func (r *Repo) LatestCloses(ctx context.Context) (map[string]float64, map[string]time.Time, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (symbol) symbol, close, trade_date FROM daily_candles
		WHERE trade_date > now() - interval '60 days' AND close > 0
		ORDER BY symbol, trade_date DESC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	closes := map[string]float64{}
	dates := map[string]time.Time{}
	for rows.Next() {
		var sym string
		var c float64
		var d time.Time
		if err := rows.Scan(&sym, &c, &d); err != nil {
			return nil, nil, err
		}
		closes[sym], dates[sym] = c, d
	}
	return closes, dates, rows.Err()
}
