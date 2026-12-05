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
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/012_charts.sql
var chartsMigrationSQL string

func (r *Repo) migrateCharts(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, chartsMigrationSQL); err != nil {
		return fmt.Errorf("apply 012_charts.sql: %w", err)
	}
	return nil
}

// MaxDrawingsPerSymbol caps a user's drawings on one symbol.
const MaxDrawingsPerSymbol = 200

// ErrDrawingLimit is returned when a user already has MaxDrawingsPerSymbol drawings.
var ErrDrawingLimit = errors.New("drawing limit reached for this symbol")

// DrawingPoint anchors a drawing at a bar date and price.
type DrawingPoint struct {
	T string  `json:"t"`
	P float64 `json:"p"`
}

// ChartDrawing is one saved drawing.
type ChartDrawing struct {
	ID        int64          `json:"id"`
	Symbol    string         `json:"symbol"`
	Kind      string         `json:"kind"` // hline | trend | rect | text
	Points    []DrawingPoint `json:"points"`
	Text      string         `json:"text,omitempty"`
	Color     string         `json:"color,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// ListChartDrawings returns a user's drawings on a symbol, oldest first.
func (r *Repo) ListChartDrawings(ctx context.Context, userID, symbol string) ([]ChartDrawing, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, symbol, kind, points, text, color, created_at, updated_at
		FROM chart_drawings WHERE user_id = $1 AND symbol = $2
		ORDER BY created_at ASC, id ASC
	`, userID, normSymbol(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChartDrawing, 0)
	for rows.Next() {
		var d ChartDrawing
		var raw []byte
		if err := rows.Scan(&d.ID, &d.Symbol, &d.Kind, &raw, &d.Text, &d.Color, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &d.Points); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SaveChartDrawing inserts a drawing (ID 0) or updates one the user owns.
func (r *Repo) SaveChartDrawing(ctx context.Context, userID string, d ChartDrawing) (ChartDrawing, error) {
	pts, err := json.Marshal(d.Points)
	if err != nil {
		return d, err
	}
	d.Symbol = normSymbol(d.Symbol)
	if d.ID > 0 {
		err = r.pool.QueryRow(ctx, `
			UPDATE chart_drawings SET kind = $4, points = $5, text = $6, color = $7, updated_at = NOW()
			WHERE id = $1 AND user_id = $2 AND symbol = $3
			RETURNING created_at, updated_at
		`, d.ID, userID, d.Symbol, d.Kind, pts, d.Text, d.Color).Scan(&d.CreatedAt, &d.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return d, ErrNotFound
		}
		return d, err
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM chart_drawings WHERE user_id = $1 AND symbol = $2`, userID, d.Symbol).Scan(&n); err != nil {
		return d, err
	}
	if n >= MaxDrawingsPerSymbol {
		return d, ErrDrawingLimit
	}
	err = r.pool.QueryRow(ctx, `
		INSERT INTO chart_drawings (user_id, symbol, kind, points, text, color)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`, userID, d.Symbol, d.Kind, pts, d.Text, d.Color).Scan(&d.ID, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

// DeleteChartDrawing removes one drawing the user owns.
func (r *Repo) DeleteChartDrawing(ctx context.Context, userID, symbol string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM chart_drawings WHERE id = $1 AND user_id = $2 AND symbol = $3`, id, userID, normSymbol(symbol))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearChartDrawings removes all of a user's drawings on a symbol.
func (r *Repo) ClearChartDrawings(ctx context.Context, userID, symbol string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM chart_drawings WHERE user_id = $1 AND symbol = $2`, userID, normSymbol(symbol))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// GetChartSettings returns a user's raw chart settings document (nil when unset).
func (r *Repo) GetChartSettings(ctx context.Context, userID string) ([]byte, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT settings FROM chart_settings WHERE user_id = $1`, userID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return raw, err
}

// SaveChartSettings stores a user's chart settings document.
func (r *Repo) SaveChartSettings(ctx context.Context, userID string, settings []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chart_settings (user_id, settings, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET settings = EXCLUDED.settings, updated_at = NOW()
	`, userID, settings)
	return err
}

// ReassignChartData moves chart settings and drawings from one user to
// another (a guest signing in with Google). The target's own settings win.
func (r *Repo) ReassignChartData(ctx context.Context, fromID, toID string) error {
	if fromID == "" || toID == "" || fromID == toID {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE chart_drawings SET user_id = $2 WHERE user_id = $1`, fromID, toID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO chart_settings (user_id, settings, updated_at)
		SELECT $2, settings, updated_at FROM chart_settings WHERE user_id = $1
		ON CONFLICT (user_id) DO NOTHING
	`, fromID, toID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM chart_settings WHERE user_id = $1`, fromID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListShareSplitsFor returns the stored share sub-division notices of one company.
func (r *Repo) ListShareSplitsFor(ctx context.Context, companyCode string) ([]cse.ShareSplit, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT record FROM dividend_announcements
		WHERE company_code = $1 AND parsed AND record IS NOT NULL AND record->>'kind' = 'split'
	`, strings.ToUpper(strings.TrimSpace(companyCode)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cse.ShareSplit
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var rec cse.DividendRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		if rec.Split != nil {
			out = append(out, *rec.Split)
		}
	}
	return out, rows.Err()
}

// GetAllCandles returns every stored daily candle of a symbol, oldest first.
func (r *Repo) GetAllCandles(ctx context.Context, symbol string) ([]cse.ChartPoint, error) {
	return r.GetCandlesSince(ctx, symbol, "1900-01-01")
}
