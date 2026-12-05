package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// LegacyOwnerID owns rows created before per-user data existed.
const LegacyOwnerID = "default"

// DefaultWatchlist is seeded for every newly created user.
var DefaultWatchlist = []string{"JKH.N0000", "COMB.N0000", "HNB.N0000", "SAMP.N0000", "LOLC.N0000", "AEL.N0000"}

// ErrNotFound is returned when a row does not exist or belongs to another user.
var ErrNotFound = errors.New("not found")

// MaxAlertsPerUser caps active and historical alerts per user.
const MaxAlertsPerUser = 200

// ErrAlertLimit is returned when a user already has MaxAlertsPerUser alerts.
var ErrAlertLimit = errors.New("alert limit reached")

func normSymbol(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// ---- Watchlist ----

// ListWatchlist returns the symbols of the user's default watchlist in
// insertion order (the single-list API kept for the TUI and older clients;
// named lists live in watchlists, see portfolios.go).
func (r *Repo) ListWatchlist(ctx context.Context, userID string) ([]string, error) {
	id, err := r.EnsureDefaultWatchlist(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT symbol FROM watchlist_symbols WHERE watchlist_id = $1 ORDER BY added_at ASC, symbol ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// AddWatchlist adds a symbol to the user's default watchlist (idempotent).
func (r *Repo) AddWatchlist(ctx context.Context, userID, symbol string) error {
	id, err := r.EnsureDefaultWatchlist(ctx, userID)
	if err != nil {
		return err
	}
	return r.AddToWatchlist(ctx, userID, id, symbol)
}

// RemoveWatchlist removes a symbol from the user's default watchlist.
func (r *Repo) RemoveWatchlist(ctx context.Context, userID, symbol string) error {
	id, err := r.EnsureDefaultWatchlist(ctx, userID)
	if err != nil {
		return err
	}
	return r.RemoveFromWatchlist(ctx, userID, id, symbol)
}

// SeedDefaultWatchlist gives a new user the default blue-chip watchlist.
func (r *Repo) SeedDefaultWatchlist(ctx context.Context, userID string) error {
	batch := &pgx.Batch{}
	for i, sym := range DefaultWatchlist {
		// Stagger added_at so the default order is preserved.
		batch.Queue(`
			INSERT INTO watchlist_items (user_id, symbol, added_at)
			VALUES ($1, $2, NOW() + make_interval(secs => $3))
			ON CONFLICT DO NOTHING
		`, userID, sym, float64(i)/1000)
	}
	return r.pool.SendBatch(ctx, batch).Close()
}

// ---- Holdings ----

// ListHoldings returns the user's manually entered and imported holdings.
func (r *Repo) ListHoldings(ctx context.Context, userID string) ([]Holding, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, symbol, shares, avg_cost, note, source, created_at
		FROM portfolio_holdings WHERE user_id = $1 ORDER BY created_at ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Holding, 0)
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.ID, &h.Symbol, &h.Shares, &h.AvgCost, &h.Note, &h.Source, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// AddHolding inserts a holding owned by userID.
func (r *Repo) AddHolding(ctx context.Context, userID string, h Holding) (Holding, error) {
	if h.Source == "" {
		h.Source = "manual"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO portfolio_holdings (user_id, symbol, shares, avg_cost, note, source)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, symbol, shares, avg_cost, note, source, created_at
	`, userID, normSymbol(h.Symbol), h.Shares, h.AvgCost, strings.TrimSpace(h.Note), h.Source).
		Scan(&h.ID, &h.Symbol, &h.Shares, &h.AvgCost, &h.Note, &h.Source, &h.CreatedAt)
	return h, err
}

// DeleteHolding deletes one of the user's holdings.
func (r *Repo) DeleteHolding(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM portfolio_holdings WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- Alerts ----

const alertColumns = `id, user_id, symbol, condition, target_price, note, webhook_url, webhook_status, trigger_msg, triggered, triggered_at, created_at`

func scanAlert(row pgx.Row) (PriceAlert, error) {
	var a PriceAlert
	err := row.Scan(&a.ID, &a.UserID, &a.Symbol, &a.Condition, &a.TargetPrice, &a.Note, &a.WebhookURL,
		&a.WebhookStatus, &a.TriggerMsg, &a.Triggered, &a.TriggeredAt, &a.CreatedAt)
	return a, err
}

// ListAlerts returns the user's alerts, active first.
func (r *Repo) ListAlerts(ctx context.Context, userID string) ([]PriceAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+alertColumns+` FROM price_alerts
		WHERE user_id = $1
		ORDER BY triggered ASC, created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PriceAlert, 0)
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAlert creates an alert owned by userID. The webhook URL must already be validated.
func (r *Repo) AddAlert(ctx context.Context, userID string, a PriceAlert) (PriceAlert, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM price_alerts WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return a, err
	}
	if n >= MaxAlertsPerUser {
		return a, ErrAlertLimit
	}
	return scanAlert(r.pool.QueryRow(ctx, `
		INSERT INTO price_alerts (user_id, symbol, condition, target_price, note, webhook_url)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+alertColumns,
		userID, normSymbol(a.Symbol), a.Condition, a.TargetPrice, strings.TrimSpace(a.Note), strings.TrimSpace(a.WebhookURL)))
}

// DeleteAlert deletes one of the user's alerts.
func (r *Repo) DeleteAlert(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM price_alerts WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AlertHit reports whether a quote price satisfies an alert condition.
func AlertHit(condition string, target, price float64) bool {
	if price <= 0 || target <= 0 {
		return false
	}
	switch condition {
	case "above":
		return price >= target
	case "below":
		return price <= target
	}
	return false
}

// TriggerMessage builds the human-readable message stored with a fired alert.
type TriggerMessage func(a PriceAlert, q cse.StockQuote) string

// EvaluateAlerts checks every active alert against stockMap and atomically
// marks the hits as triggered. Each alert can be returned at most once over
// its lifetime: the UPDATE only matches rows that are still untriggered, so
// overlapping evaluations cannot fire the same alert twice.
func (r *Repo) EvaluateAlerts(ctx context.Context, stockMap map[string]cse.StockQuote, msg TriggerMessage) ([]PriceAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+alertColumns+` FROM price_alerts
		WHERE triggered = FALSE AND condition IN ('above', 'below')
	`)
	if err != nil {
		return nil, err
	}
	var hits []PriceAlert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		q, ok := stockMap[normSymbol(a.Symbol)]
		if ok && AlertHit(a.Condition, a.TargetPrice, q.Price) {
			a.TriggerMsg = msg(a, q)
			hits = append(hits, a)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var fired []PriceAlert
	for _, a := range hits {
		now := time.Now().UTC()
		tag, err := r.pool.Exec(ctx, `
			UPDATE price_alerts
			SET triggered = TRUE, triggered_at = $2, trigger_msg = $3
			WHERE id = $1 AND triggered = FALSE
		`, a.ID, now, a.TriggerMsg)
		if err != nil {
			return fired, err
		}
		if tag.RowsAffected() == 1 {
			a.Triggered = true
			a.TriggeredAt = &now
			fired = append(fired, a)
		}
	}
	return fired, nil
}

// RecordWebhookResult stores the outcome of an alert webhook delivery.
func (r *Repo) RecordWebhookResult(ctx context.Context, alertID int64, status string) error {
	if len(status) > 300 {
		status = status[:300]
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE price_alerts SET webhook_status = $2, webhook_attempted_at = NOW() WHERE id = $1
	`, alertID, status)
	return err
}
