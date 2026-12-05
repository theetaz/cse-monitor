package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/018_analytics.sql
var analyticsMigrationSQL string

func (r *Repo) migrateAnalytics(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, analyticsMigrationSQL); err != nil {
		return fmt.Errorf("apply 018_analytics.sql: %w", err)
	}
	return nil
}

// ---- company boards ----

// BoardMemberRow is one stored board seat.
type BoardMemberRow struct {
	Symbol     string    `json:"symbol"`
	DirectorID int64     `json:"directorId"`
	Name       string    `json:"name"`
	Role       string    `json:"role,omitempty"`
	PersonKey  string    `json:"personKey"`
	FetchedAt  time.Time `json:"fetchedAt"`
}

// SaveCompanyBoard replaces the stored board of one company and records the read.
func (r *Repo) SaveCompanyBoard(ctx context.Context, symbol string, members []BoardMemberRow) error {
	symbol = normSymbol(symbol)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM company_directors WHERE symbol = $1`, symbol); err != nil {
		return err
	}
	for _, m := range members {
		if _, err := tx.Exec(ctx, `
			INSERT INTO company_directors (symbol, director_id, name, role, person_key, fetched_at)
			VALUES ($1, $2, $3, $4, $5, NOW())
			ON CONFLICT (symbol, director_id) DO UPDATE SET name = EXCLUDED.name, role = EXCLUDED.role,
				person_key = EXCLUDED.person_key, fetched_at = NOW()
		`, symbol, m.DirectorID, m.Name, m.Role, m.PersonKey); err != nil {
			return err
		}
	}
	status := "ok"
	if len(members) == 0 {
		status = "empty"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO company_board_sync (symbol, status, members, reason, fetched_at) VALUES ($1, $2, $3, '', NOW())
		ON CONFLICT (symbol) DO UPDATE SET status = EXCLUDED.status, members = EXCLUDED.members, reason = '', fetched_at = NOW()
	`, symbol, status, len(members)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MarkCompanyBoardFailed records a board read that failed (the stored board is kept).
func (r *Repo) MarkCompanyBoardFailed(ctx context.Context, symbol, reason string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO company_board_sync (symbol, status, members, reason, fetched_at) VALUES ($1, 'failed', 0, $2, NOW())
		ON CONFLICT (symbol) DO UPDATE SET status = 'failed', reason = EXCLUDED.reason, fetched_at = NOW()
	`, normSymbol(symbol), reason)
	return err
}

// CompanyBoardsReadSince returns the symbols whose board was read (ok or empty) after t.
func (r *Repo) CompanyBoardsReadSince(ctx context.Context, t time.Time) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT symbol FROM company_board_sync WHERE status <> 'failed' AND fetched_at >= $1`, t)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// ListCompanyBoards returns every stored board seat.
func (r *Repo) ListCompanyBoards(ctx context.Context) ([]BoardMemberRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, director_id, name, role, person_key, fetched_at FROM company_directors ORDER BY symbol, director_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoardMemberRow
	for rows.Next() {
		var m BoardMemberRow
		if err := rows.Scan(&m.Symbol, &m.DirectorID, &m.Name, &m.Role, &m.PersonKey, &m.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DirectorCompanyRow aggregates director dealing notices per director and company.
type DirectorCompanyRow struct {
	Director     string `json:"director"`
	Symbol       string `json:"symbol"`
	Company      string `json:"company"`
	Lines        int    `json:"lines"`
	LastAnnounce string `json:"lastAnnounced,omitempty"`
}

// ListDirectorCompanies returns every (director, company) pair seen in stored
// director dealing notices with a resolved symbol.
func (r *Repo) ListDirectorCompanies(ctx context.Context) ([]DirectorCompanyRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT director, symbol, MAX(company), COUNT(*),
			COALESCE(TO_CHAR(MAX(COALESCE(announced_date, trade_date)), 'YYYY-MM-DD'), '')
		FROM director_dealings
		WHERE symbol <> '' AND director <> ''
		GROUP BY director, symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DirectorCompanyRow
	for rows.Next() {
		var d DirectorCompanyRow
		if err := rows.Scan(&d.Director, &d.Symbol, &d.Company, &d.Lines, &d.LastAnnounce); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---- watchlist analytics ----

// GetWatchlistColumns returns the saved analytics columns of one of the user's
// watchlists (nil when none are saved).
func (r *Repo) GetWatchlistColumns(ctx context.Context, userID string, id int64) ([]string, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT columns FROM watchlists WHERE user_id = $1 AND id = $2`, userID, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil || raw == nil {
		return nil, err
	}
	var cols []string
	if err := json.Unmarshal(raw, &cols); err != nil {
		return nil, nil
	}
	return cols, nil
}

// SaveWatchlistColumns stores the analytics columns of one of the user's watchlists.
func (r *Repo) SaveWatchlistColumns(ctx context.Context, userID string, id int64, cols []string) error {
	raw, err := json.Marshal(cols)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `UPDATE watchlists SET columns = $3, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id, raw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// WatchlistEntry is one symbol of a watchlist with the time it was added.
type WatchlistEntry struct {
	Symbol  string    `json:"symbol"`
	AddedAt time.Time `json:"addedAt"`
}

// GetWatchlist returns one of the user's watchlists with entry dates.
func (r *Repo) GetWatchlist(ctx context.Context, userID string, id int64) (Watchlist, []WatchlistEntry, error) {
	var w Watchlist
	err := r.pool.QueryRow(ctx, `SELECT id, name, is_default, created_at FROM watchlists WHERE user_id = $1 AND id = $2`, userID, id).
		Scan(&w.ID, &w.Name, &w.IsDefault, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, nil, ErrNotFound
	}
	if err != nil {
		return w, nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT symbol, added_at FROM watchlist_symbols WHERE watchlist_id = $1 ORDER BY added_at, symbol`, id)
	if err != nil {
		return w, nil, err
	}
	defer rows.Close()
	var out []WatchlistEntry
	w.Symbols = []string{}
	for rows.Next() {
		var e WatchlistEntry
		if err := rows.Scan(&e.Symbol, &e.AddedAt); err != nil {
			return w, nil, err
		}
		out = append(out, e)
		w.Symbols = append(w.Symbols, e.Symbol)
	}
	return w, out, rows.Err()
}

// AddWatchlistSymbols adds symbols to one of the user's lists in one
// transaction and returns how many were new.
func (r *Repo) AddWatchlistSymbols(ctx context.Context, userID string, id int64, symbols []string) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM watchlists WHERE user_id = $1 AND id = $2)`, userID, id).Scan(&ok); err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrNotFound
	}
	added := 0
	for _, s := range symbols {
		tag, err := tx.Exec(ctx, `INSERT INTO watchlist_symbols (watchlist_id, symbol) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, normSymbol(s))
		if err != nil {
			return 0, err
		}
		added += int(tag.RowsAffected())
	}
	return added, tx.Commit(ctx)
}

// ClosesFor returns stored daily closes since from for several symbols, by symbol and date.
func (r *Repo) ClosesFor(ctx context.Context, symbols []string, from string) (map[string]map[string]float64, error) {
	up := make([]string, len(symbols))
	for i, s := range symbols {
		up[i] = normSymbol(s)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, TO_CHAR(trade_date, 'YYYY-MM-DD'), close FROM daily_candles
		WHERE symbol = ANY($1) AND trade_date >= $2::date AND close > 0`, up, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]float64{}
	for rows.Next() {
		var s, d string
		var c float64
		if err := rows.Scan(&s, &d, &c); err != nil {
			return nil, err
		}
		if out[s] == nil {
			out[s] = map[string]float64{}
		}
		out[s][d] = c
	}
	return out, rows.Err()
}

// ---- paper orders ----

// PaperOrderRow is a stored paper order.
type PaperOrderRow struct {
	ID            int64      `json:"id"`
	UserID        string     `json:"-"`
	Symbol        string     `json:"symbol"`
	Side          string     `json:"side"`
	Type          string     `json:"type"`
	Shares        float64    `json:"shares"`
	LimitPrice    *float64   `json:"limitPrice"`
	Validity      string     `json:"validity"`
	Status        string     `json:"status"`
	SessionDate   string     `json:"sessionDate"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	FillPrice     *float64   `json:"fillPrice"`
	FeesLKR       *float64   `json:"feesLkr"`
	FilledAt      *time.Time `json:"filledAt"`
	TransactionID *int64     `json:"transactionId"`
	Reason        string     `json:"reason,omitempty"`
	Note          string     `json:"note,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

const paperOrderCols = `id, user_id, symbol, side, order_type, shares, limit_price, validity, status,
	TO_CHAR(session_date, 'YYYY-MM-DD'), expires_at, fill_price, fees_lkr, filled_at, transaction_id, reason, note, created_at, updated_at`

func scanPaperOrder(row pgx.Row) (PaperOrderRow, error) {
	var o PaperOrderRow
	err := row.Scan(&o.ID, &o.UserID, &o.Symbol, &o.Side, &o.Type, &o.Shares, &o.LimitPrice, &o.Validity, &o.Status,
		&o.SessionDate, &o.ExpiresAt, &o.FillPrice, &o.FeesLKR, &o.FilledAt, &o.TransactionID, &o.Reason, &o.Note,
		&o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// InsertPaperOrder stores a new pending order.
func (r *Repo) InsertPaperOrder(ctx context.Context, o PaperOrderRow) (PaperOrderRow, error) {
	return scanPaperOrder(r.pool.QueryRow(ctx, `
		INSERT INTO paper_orders (user_id, symbol, side, order_type, shares, limit_price, validity, status, session_date, expires_at, reason, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', $8::date, $9, $10, $11)
		RETURNING `+paperOrderCols,
		o.UserID, normSymbol(o.Symbol), o.Side, o.Type, o.Shares, o.LimitPrice, o.Validity, o.SessionDate, o.ExpiresAt, o.Reason, o.Note))
}

// ListPaperOrders returns the user's orders, newest first.
func (r *Repo) ListPaperOrders(ctx context.Context, userID string, limit int) ([]PaperOrderRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.pool.Query(ctx, `SELECT `+paperOrderCols+` FROM paper_orders WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaperOrderRow{}
	for rows.Next() {
		o, err := scanPaperOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListPendingPaperOrders returns every pending order ("" userID) or one user's.
func (r *Repo) ListPendingPaperOrders(ctx context.Context, userID string) ([]PaperOrderRow, error) {
	q := `SELECT ` + paperOrderCols + ` FROM paper_orders WHERE status = 'pending'`
	args := []any{}
	if userID != "" {
		q += ` AND user_id = $1`
		args = append(args, userID)
	}
	rows, err := r.pool.Query(ctx, q+` ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PaperOrderRow
	for rows.Next() {
		o, err := scanPaperOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// PendingBuyReserve returns the cash held back by the user's pending buy
// orders: shares times the limit (or estimate for market orders) plus fees,
// as computed by estimate.
func (r *Repo) PendingBuyReserve(ctx context.Context, userID string, estimate func(o PaperOrderRow) float64) (float64, error) {
	orders, err := r.ListPendingPaperOrders(ctx, userID)
	if err != nil {
		return 0, err
	}
	total := 0.0
	for _, o := range orders {
		if o.Side == "BUY" {
			total += estimate(o)
		}
	}
	return round2(total), nil
}

// PendingSellShares returns shares of symbol already committed to pending sell orders.
func (r *Repo) PendingSellShares(ctx context.Context, userID, symbol string) (float64, error) {
	var n float64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(shares), 0) FROM paper_orders
		WHERE user_id = $1 AND symbol = $2 AND side = 'SELL' AND status = 'pending'`, userID, normSymbol(symbol)).Scan(&n)
	return n, err
}

// SetPaperOrderState moves a pending order to cancelled, expired or rejected,
// or updates the pending reason. Orders that are no longer pending are not changed.
func (r *Repo) SetPaperOrderState(ctx context.Context, userID string, id int64, status, reason string) (PaperOrderRow, error) {
	return scanPaperOrder(r.pool.QueryRow(ctx, `
		UPDATE paper_orders SET status = $3, reason = $4, updated_at = NOW()
		WHERE id = $2 AND user_id = $1 AND status = 'pending'
		RETURNING `+paperOrderCols, userID, id, status, reason))
}

// FillPaperOrder books a pending order at price with fees in one transaction:
// the order row is locked, the paper trade is booked (cash and position
// checked), and the order is marked filled. When the account cannot cover
// it the order is marked rejected with the reason and no trade is booked.
func (r *Repo) FillPaperOrder(ctx context.Context, userID string, id int64, tradeDate string, price, fees float64) (PaperOrderRow, *PortfolioTransaction, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return PaperOrderRow{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	o, err := scanPaperOrder(tx.QueryRow(ctx, `SELECT `+paperOrderCols+` FROM paper_orders WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID))
	if err != nil {
		return o, nil, err
	}
	if o.Status != "pending" {
		return o, nil, fmt.Errorf("%w: order is %s", ErrConflict, o.Status)
	}
	note := fmt.Sprintf("paper %s order #%d", o.Type, o.ID)
	if o.Note != "" {
		note += ": " + o.Note
	}
	created, _, err := bookPaperOrder(ctx, tx, PaperOrder{UserID: userID, TradeDate: tradeDate, Symbol: o.Symbol, Side: o.Side,
		Shares: o.Shares, Price: price, FeesLKR: fees, Note: note})
	var perr *PaperOrderError
	if errors.As(err, &perr) {
		_ = tx.Rollback(ctx)
		rej, err2 := r.SetPaperOrderState(ctx, userID, id, "rejected", perr.Error())
		if err2 != nil {
			return o, nil, err2
		}
		return rej, nil, nil
	}
	if err != nil {
		return o, nil, err
	}
	o, err = scanPaperOrder(tx.QueryRow(ctx, `
		UPDATE paper_orders SET status = 'filled', fill_price = $3, fees_lkr = $4, filled_at = NOW(), transaction_id = $5,
			reason = '', updated_at = NOW()
		WHERE id = $1 AND user_id = $2 RETURNING `+paperOrderCols, id, userID, price, fees, created.ID))
	if err != nil {
		return o, nil, err
	}
	return o, &created, tx.Commit(ctx)
}

// ExpirePaperOrders marks pending orders past their expiry as expired.
func (r *Repo) ExpirePaperOrders(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE paper_orders SET status = 'expired', reason = 'not filled before it expired', updated_at = NOW()
		WHERE status = 'pending' AND expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
