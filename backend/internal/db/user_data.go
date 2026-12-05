package db

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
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

// ListHoldings returns the open positions of the user's default portfolio,
// replayed from its ledger (the single-list API kept for older clients;
// named portfolios are served by /api/v1/portfolios). ID is the first trade
// of the position, which DeleteHolding accepts.
func (r *Repo) ListHoldings(ctx context.Context, userID string) ([]Holding, error) {
	p, err := r.EnsureDefaultPortfolio(ctx, userID)
	if err != nil {
		return nil, err
	}
	trades, err := r.ListPortfolioTrades(ctx, userID, p.ID)
	if err != nil {
		return nil, err
	}
	actions, err := r.ListPortfolioActions(ctx, userID, p.ID)
	if err != nil {
		return nil, err
	}
	res := portfolio.Replay(trades, actions, "", p.EffectiveWHT())
	first := map[string]portfolio.Trade{}
	last := map[string]portfolio.Trade{}
	for _, t := range trades {
		sym := normSymbol(t.Symbol)
		if _, ok := first[sym]; !ok {
			first[sym] = t
		}
		last[sym] = t
	}
	out := make([]Holding, 0)
	for _, t := range trades {
		sym := normSymbol(t.Symbol)
		pos := res.Positions[sym]
		if pos == nil || pos.Shares <= 0 || first[sym].ID != t.ID {
			continue
		}
		created, _ := time.Parse("2006-01-02", t.Date)
		out = append(out, Holding{ID: t.ID, Symbol: sym, Shares: pos.Shares, AvgCost: math.Round(pos.AvgCost*10000) / 10000,
			Note: first[sym].Note, Source: last[sym].Source, CreatedAt: created})
	}
	return out, nil
}

// AddHolding records an opening position (BUY at the average cost, dated
// today, no fees) in the user's default portfolio.
func (r *Repo) AddHolding(ctx context.Context, userID string, h Holding) (Holding, error) {
	p, err := r.EnsureDefaultPortfolio(ctx, userID)
	if err != nil {
		return h, err
	}
	t, err := r.AddPortfolioTrade(ctx, userID, p.ID, portfolio.Trade{
		Date: tz.Today(), Symbol: normSymbol(h.Symbol), Side: portfolio.SideBuy, Shares: h.Shares, Price: h.AvgCost,
		Source: "opening", Note: strings.TrimSpace(h.Note),
	})
	if err != nil {
		return h, err
	}
	created, _ := time.Parse("2006-01-02", t.Date)
	return Holding{ID: t.ID, Symbol: t.Symbol, Shares: t.Shares, AvgCost: t.Price, Note: t.Note, Source: t.Source, CreatedAt: created}, nil
}

// DeleteHolding removes a position from the default portfolio: every trade
// and manually recorded corporate action of the symbol whose trade id is
// given (as returned by ListHoldings).
func (r *Repo) DeleteHolding(ctx context.Context, userID string, id int64) error {
	var sym string
	var pid int64
	err := r.pool.QueryRow(ctx, `
		SELECT t.symbol, t.portfolio_id FROM portfolio_transactions t
		JOIN portfolios p ON p.id = t.portfolio_id AND p.user_id = t.user_id AND p.is_default
		WHERE t.id = $1 AND t.user_id = $2`, id, userID).Scan(&sym, &pid)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM portfolio_transactions WHERE user_id = $1 AND portfolio_id = $2 AND symbol = $3`, userID, pid, sym); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM portfolio_corporate_actions WHERE user_id = $1 AND portfolio_id = $2 AND symbol = $3`, userID, pid, sym); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
		WHERE triggered = FALSE AND kind = 'price' AND condition IN ('above', 'below')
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
