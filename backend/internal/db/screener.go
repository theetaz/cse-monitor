package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/analytics"
)

//go:embed migrations/009_screener.sql
var screenerMigrationSQL string

func (r *Repo) migrateScreener(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, screenerMigrationSQL); err != nil {
		return fmt.Errorf("apply 009_screener.sql: %w", err)
	}
	return nil
}

// StoredExtended pairs a symbol with its persisted extended technicals.
type StoredExtended struct {
	Symbol     string
	Metrics    *analytics.ExtendedTechnicals
	ComputedAt time.Time
}

// UpsertScreenerMetrics stores the latest extended technicals per symbol.
func (r *Repo) UpsertScreenerMetrics(ctx context.Context, items []StoredExtended) error {
	batch := &pgx.Batch{}
	for _, it := range items {
		if it.Metrics == nil || it.Symbol == "" || it.Metrics.AsOfDate == "" {
			continue
		}
		raw, err := json.Marshal(it.Metrics)
		if err != nil {
			return err
		}
		batch.Queue(`
			INSERT INTO stock_screener_metrics (symbol, as_of_date, bars, metrics, computed_at)
			VALUES ($1, $2::date, $3, $4, NOW())
			ON CONFLICT (symbol) DO UPDATE SET
				as_of_date = EXCLUDED.as_of_date, bars = EXCLUDED.bars,
				metrics = EXCLUDED.metrics, computed_at = NOW()
		`, strings.ToUpper(it.Symbol), it.Metrics.AsOfDate, it.Metrics.Bars, raw)
	}
	return r.execBatch(ctx, batch)
}

// LoadScreenerMetrics returns every persisted extended-technicals document keyed by symbol.
func (r *Repo) LoadScreenerMetrics(ctx context.Context) (map[string]StoredExtended, error) {
	rows, err := r.pool.Query(ctx, `SELECT symbol, metrics, computed_at FROM stock_screener_metrics`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]StoredExtended{}
	for rows.Next() {
		var sym string
		var raw []byte
		var at time.Time
		if err := rows.Scan(&sym, &raw, &at); err != nil {
			return nil, err
		}
		var m analytics.ExtendedTechnicals
		if err := json.Unmarshal(raw, &m); err != nil {
			continue // a document from an incompatible version: recomputed by the next job run
		}
		out[sym] = StoredExtended{Symbol: sym, Metrics: &m, ComputedAt: at}
	}
	return out, rows.Err()
}

// MaxScreenerPrefsBytes bounds a stored preferences document.
const MaxScreenerPrefsBytes = 32 << 10

// GetScreenerPrefs returns a user's screener preferences document, or nil when none is saved.
func (r *Repo) GetScreenerPrefs(ctx context.Context, userID string) (json.RawMessage, time.Time, error) {
	var raw []byte
	var at time.Time
	err := r.pool.QueryRow(ctx, `SELECT prefs, updated_at FROM screener_prefs WHERE user_id = $1`, userID).Scan(&raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, time.Time{}, nil
	}
	return raw, at, err
}

// SaveScreenerPrefs replaces a user's screener preferences document.
func (r *Repo) SaveScreenerPrefs(ctx context.Context, userID string, prefs json.RawMessage) (time.Time, error) {
	if userID == "" {
		return time.Time{}, errors.New("user id required")
	}
	if len(prefs) > MaxScreenerPrefsBytes {
		return time.Time{}, fmt.Errorf("preferences exceed %d bytes", MaxScreenerPrefsBytes)
	}
	var at time.Time
	err := r.pool.QueryRow(ctx, `
		INSERT INTO screener_prefs (user_id, prefs, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET prefs = EXCLUDED.prefs, updated_at = NOW()
		RETURNING updated_at
	`, userID, []byte(prefs)).Scan(&at)
	return at, err
}
