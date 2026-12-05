package db

import (
	"context"
	"fmt"
	"time"
)

// CreateGuestUser creates an anonymous user (no e-mail) and seeds its watchlist.
func (r *Repo) CreateGuestUser(ctx context.Context, id string) (User, error) {
	u := User{ID: id, Name: "Guest", Kind: "guest"}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, name, kind, last_login_at)
		VALUES ($1, NULL, 'Guest', 'guest', NOW())
		RETURNING created_at, last_login_at
	`, id).Scan(&u.CreatedAt, &u.LastLoginAt)
	if err != nil {
		return u, err
	}
	if err := r.SeedDefaultWatchlist(ctx, id); err != nil {
		return u, fmt.Errorf("seed watchlist: %w", err)
	}
	return u, nil
}

// UserExists reports whether a user row exists.
func (r *Repo) UserExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// EnsureUserSeeded seeds the default watchlist for a user that has never had
// any watchlist rows (for example a Google user created by older code).
func (r *Repo) EnsureUserSeeded(ctx context.Context, userID string) error {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM watchlist_items WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return r.SeedDefaultWatchlist(ctx, userID)
}

// PruneExpiredSessions deletes expired sessions and returns how many were removed.
func (r *Repo) PruneExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM user_sessions WHERE expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ReassignResult counts rows moved by ReassignUserData.
type ReassignResult struct {
	Watchlist    int64 `json:"watchlist"`
	Holdings     int64 `json:"holdings"`
	Alerts       int64 `json:"alerts"`
	Transactions int64 `json:"transactions"`
	PaperAccount bool  `json:"paperAccount"`
	Screeners    int64 `json:"screenerSections"`
	Workflows    int64 `json:"workflows"`
}

// ReassignUserData moves every per-user row owned by fromID to toID in one
// transaction. It is used when a guest signs in with Google (the guest's data
// follows them) and when the legacy owner's rows are claimed.
//
// Watchlist symbols are merged. The paper account moves only when toID has
// no paper account of its own; otherwise the source paper account and its
// paper transactions stay with fromID so the target's cash ledger stays
// consistent.
func (r *Repo) ReassignUserData(ctx context.Context, fromID, toID string) (ReassignResult, error) {
	var res ReassignResult
	if fromID == "" || toID == "" || fromID == toID {
		return res, fmt.Errorf("invalid reassignment %q -> %q", fromID, toID)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO watchlist_items (user_id, symbol, added_at)
		SELECT $2, symbol, added_at FROM watchlist_items WHERE user_id = $1
		ON CONFLICT DO NOTHING
	`, fromID, toID)
	if err != nil {
		return res, err
	}
	res.Watchlist = tag.RowsAffected()
	if _, err := tx.Exec(ctx, `DELETE FROM watchlist_items WHERE user_id = $1`, fromID); err != nil {
		return res, err
	}

	exec := func(dst *int64, sql string) error {
		tag, err := tx.Exec(ctx, sql, fromID, toID)
		if err != nil {
			return err
		}
		*dst = tag.RowsAffected()
		return nil
	}
	if err := exec(&res.Holdings, `UPDATE portfolio_holdings SET user_id = $2 WHERE user_id = $1`); err != nil {
		return res, err
	}
	if err := exec(&res.Alerts, `UPDATE price_alerts SET user_id = $2 WHERE user_id = $1`); err != nil {
		return res, err
	}
	if err := exec(&res.Screeners, `UPDATE screener_sections SET user_id = $2 WHERE user_id = $1`); err != nil {
		return res, err
	}
	if err := exec(&res.Workflows, `UPDATE saved_workflows SET user_id = $2 WHERE user_id = $1`); err != nil {
		return res, err
	}
	if err := reassignAlertData(ctx, tx, fromID, toID); err != nil {
		return res, err
	}
	if err := reassignQuantData(ctx, tx, fromID, toID); err != nil {
		return res, err
	}
	var chats int64 // AI chat history follows the user (not reported)
	if err := exec(&chats, `UPDATE ai_chat_threads SET user_id = $2 WHERE user_id = $1`); err != nil {
		return res, err
	}
	if err := reassignAIAgentData(ctx, tx, fromID, toID); err != nil {
		return res, err
	}

	var targetHasPaper bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM paper_accounts WHERE user_id = $1)`, toID).Scan(&targetHasPaper); err != nil {
		return res, err
	}
	txFilter := `account_type = 'real'`
	if !targetHasPaper {
		tag, err := tx.Exec(ctx, `UPDATE paper_accounts SET user_id = $2 WHERE user_id = $1`, fromID, toID)
		if err != nil {
			return res, err
		}
		res.PaperAccount = tag.RowsAffected() > 0
		txFilter = `TRUE`
		if _, err := tx.Exec(ctx, `UPDATE paper_orders SET user_id = $2 WHERE user_id = $1`, fromID, toID); err != nil {
			return res, err
		}
	}
	// Imported rows that the target already has (same fingerprint) are dropped
	// instead of violating the unique index.
	if _, err := tx.Exec(ctx, `
		DELETE FROM portfolio_transactions src
		WHERE src.user_id = $1 AND src.external_ref <> '' AND EXISTS (
			SELECT 1 FROM portfolio_transactions dst
			WHERE dst.user_id = $2 AND dst.account_type = src.account_type AND dst.external_ref = src.external_ref
		)
	`, fromID, toID); err != nil {
		return res, err
	}
	if err := exec(&res.Transactions, `UPDATE portfolio_transactions SET user_id = $2 WHERE user_id = $1 AND `+txFilter); err != nil {
		return res, err
	}
	if err := reassignPortfolioData(ctx, tx, fromID, toID); err != nil {
		return res, err
	}
	return res, tx.Commit(ctx)
}

// DeleteGuestUser removes a guest user and its sessions. Only users of kind
// 'guest' are deleted.
func (r *Repo) DeleteGuestUser(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1 AND kind = 'guest'`, id)
	return err
}

// LegacyDataCounts reports how many rows still belong to the legacy owner.
func (r *Repo) LegacyDataCounts(ctx context.Context) (map[string]int64, error) {
	out := map[string]int64{}
	var w, h, a, t int64
	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM watchlist_items WHERE user_id = $1),
			(SELECT COUNT(*) FROM portfolio_holdings WHERE user_id = $1),
			(SELECT COUNT(*) FROM price_alerts WHERE user_id = $1),
			(SELECT COUNT(*) FROM portfolio_transactions WHERE user_id = $1)
	`, LegacyOwnerID).Scan(&w, &h, &a, &t)
	out["watchlist"], out["holdings"], out["alerts"], out["transactions"] = w, h, a, t
	return out, err
}

// sessionTouchInterval limits how often a session's expiry is extended.
const sessionTouchInterval = 24 * time.Hour

// ExtendSession pushes a session's expiry forward (sliding expiry) at most
// once per sessionTouchInterval.
func (r *Repo) ExtendSession(ctx context.Context, tokenHash string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE user_sessions SET expires_at = $2
		WHERE token_hash = $1 AND expires_at < $2 - make_interval(secs => $3)
	`, tokenHash, expiresAt, sessionTouchInterval.Seconds())
	return err
}
