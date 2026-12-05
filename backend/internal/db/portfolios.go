package db

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
)

//go:embed migrations/013_portfolios_watchlists.sql
var portfoliosMigrationSQL string

func (r *Repo) migratePortfolios(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, portfoliosMigrationSQL); err != nil {
		return fmt.Errorf("apply 013_portfolios_watchlists.sql: %w", err)
	}
	return nil
}

// ErrConflict is returned for a duplicate name or a forbidden change.
var ErrConflict = errors.New("conflict")

// Portfolio is a named portfolio.
type Portfolio struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"isDefault"`
	WHTPct    *float64  `json:"whtPct"` // nil = DefaultWHTPct
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// EffectiveWHT returns the dividend withholding rate applied to the portfolio.
func (p Portfolio) EffectiveWHT() float64 {
	if p.WHTPct != nil {
		return *p.WHTPct
	}
	return portfolio.DefaultWHTPct
}

const portfolioCols = `id, name, is_default, wht_pct, created_at, updated_at`

func scanPortfolio(row pgx.Row) (Portfolio, error) {
	var p Portfolio
	err := row.Scan(&p.ID, &p.Name, &p.IsDefault, &p.WHTPct, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505")
}

// EnsureDefaultPortfolio returns the user's default portfolio, creating
// "Main" when the user has none, and attaches real transactions that have
// no portfolio (rows written by older routes) to it.
func (r *Repo) EnsureDefaultPortfolio(ctx context.Context, userID string) (Portfolio, error) {
	p, err := scanPortfolio(r.pool.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND is_default`, userID))
	if errors.Is(err, ErrNotFound) {
		// Promote the oldest portfolio, or create one.
		p, err = scanPortfolio(r.pool.QueryRow(ctx, `
			UPDATE portfolios SET is_default = TRUE, updated_at = NOW()
			WHERE id = (SELECT id FROM portfolios WHERE user_id = $1 ORDER BY created_at, id LIMIT 1)
			RETURNING `+portfolioCols, userID))
		if errors.Is(err, ErrNotFound) {
			p, err = scanPortfolio(r.pool.QueryRow(ctx, `
				INSERT INTO portfolios (user_id, name, is_default) VALUES ($1, 'Main', TRUE)
				ON CONFLICT DO NOTHING
				RETURNING `+portfolioCols, userID))
			if errors.Is(err, ErrNotFound) { // lost a race: read the winner
				p, err = scanPortfolio(r.pool.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND is_default`, userID))
			}
		}
	}
	if err != nil {
		return p, err
	}
	_, err = r.pool.Exec(ctx, `
		UPDATE portfolio_transactions SET portfolio_id = $2
		WHERE user_id = $1 AND account_type = 'real' AND portfolio_id IS NULL
	`, userID, p.ID)
	return p, err
}

// ListPortfolios returns the user's portfolios, default first.
func (r *Repo) ListPortfolios(ctx context.Context, userID string) ([]Portfolio, error) {
	if _, err := r.EnsureDefaultPortfolio(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 ORDER BY is_default DESC, created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Portfolio{}
	for rows.Next() {
		p, err := scanPortfolio(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPortfolio returns one of the user's portfolios.
func (r *Repo) GetPortfolio(ctx context.Context, userID string, id int64) (Portfolio, error) {
	return scanPortfolio(r.pool.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND id = $2`, userID, id))
}

// CreatePortfolio adds a named portfolio.
func (r *Repo) CreatePortfolio(ctx context.Context, userID, name string) (Portfolio, error) {
	if _, err := r.EnsureDefaultPortfolio(ctx, userID); err != nil {
		return Portfolio{}, err
	}
	p, err := scanPortfolio(r.pool.QueryRow(ctx, `
		INSERT INTO portfolios (user_id, name) VALUES ($1, $2) RETURNING `+portfolioCols, userID, name))
	if isUniqueViolation(err) {
		return p, fmt.Errorf("%w: a portfolio named %q already exists", ErrConflict, name)
	}
	return p, err
}

// PortfolioUpdate is a partial update.
type PortfolioUpdate struct {
	Name        *string
	MakeDefault bool
	WHTPct      *float64 // with SetWHT; nil resets to the default rate
	SetWHT      bool
}

// UpdatePortfolio renames a portfolio, makes it the default or changes its
// withholding tax rate.
func (r *Repo) UpdatePortfolio(ctx context.Context, userID string, id int64, u PortfolioUpdate) (Portfolio, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Portfolio{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := scanPortfolio(tx.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id)); err != nil {
		return Portfolio{}, err
	}
	if u.Name != nil {
		if _, err := tx.Exec(ctx, `UPDATE portfolios SET name = $3, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id, *u.Name); err != nil {
			if isUniqueViolation(err) {
				return Portfolio{}, fmt.Errorf("%w: a portfolio named %q already exists", ErrConflict, *u.Name)
			}
			return Portfolio{}, err
		}
	}
	if u.MakeDefault {
		if _, err := tx.Exec(ctx, `UPDATE portfolios SET is_default = FALSE WHERE user_id = $1 AND is_default AND id <> $2`, userID, id); err != nil {
			return Portfolio{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE portfolios SET is_default = TRUE, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id); err != nil {
			return Portfolio{}, err
		}
	}
	if u.SetWHT {
		if _, err := tx.Exec(ctx, `UPDATE portfolios SET wht_pct = $3, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id, u.WHTPct); err != nil {
			return Portfolio{}, err
		}
	}
	p, err := scanPortfolio(tx.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND id = $2`, userID, id))
	if err != nil {
		return p, err
	}
	return p, tx.Commit(ctx)
}

// DeletePortfolio removes a portfolio with its ledger and corporate actions.
// When the default is deleted the oldest remaining portfolio becomes the
// default.
func (r *Repo) DeletePortfolio(ctx context.Context, userID string, id int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := scanPortfolio(tx.QueryRow(ctx, `SELECT `+portfolioCols+` FROM portfolios WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM portfolio_transactions WHERE user_id = $1 AND portfolio_id = $2`, userID, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM portfolios WHERE user_id = $1 AND id = $2`, userID, id); err != nil {
		return err
	}
	if p.IsDefault {
		if _, err := tx.Exec(ctx, `
			UPDATE portfolios SET is_default = TRUE
			WHERE id = (SELECT id FROM portfolios WHERE user_id = $1 ORDER BY created_at, id LIMIT 1)
		`, userID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---- ledger ----

// ListPortfolioTrades returns a portfolio's trades in ledger order.
func (r *Repo) ListPortfolioTrades(ctx context.Context, userID string, portfolioID int64) ([]portfolio.Trade, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, TO_CHAR(trade_date, 'YYYY-MM-DD'), symbol, side, shares, price, fees_lkr, source, note
		FROM portfolio_transactions
		WHERE user_id = $1 AND portfolio_id = $2 AND account_type = 'real'
		ORDER BY trade_date ASC, id ASC
	`, userID, portfolioID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []portfolio.Trade{}
	for rows.Next() {
		var t portfolio.Trade
		if err := rows.Scan(&t.ID, &t.Date, &t.Symbol, &t.Side, &t.Shares, &t.Price, &t.Fees, &t.Source, &t.Note); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddPortfolioTrade records one trade.
func (r *Repo) AddPortfolioTrade(ctx context.Context, userID string, portfolioID int64, t portfolio.Trade) (portfolio.Trade, error) {
	if t.Source == "" {
		t.Source = "manual"
	}
	t.Symbol = normSymbol(t.Symbol)
	err := r.pool.QueryRow(ctx, `
		INSERT INTO portfolio_transactions (user_id, account_type, portfolio_id, trade_date, symbol, side, shares, price, fees_lkr, source, note)
		SELECT $1, 'real', p.id, $3::date, $4, $5, $6, $7, $8, $9, $10 FROM portfolios p WHERE p.user_id = $1 AND p.id = $2
		RETURNING id
	`, userID, portfolioID, t.Date, t.Symbol, t.Side, t.Shares, t.Price, t.Fees, t.Source, t.Note).Scan(&t.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// DeletePortfolioTrade removes one trade from a portfolio.
func (r *Repo) DeletePortfolioTrade(ctx context.Context, userID string, portfolioID, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM portfolio_transactions WHERE user_id = $1 AND portfolio_id = $2 AND id = $3`, userID, portfolioID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// MoveSymbol moves every trade and manually recorded corporate action of a
// symbol to another of the user's portfolios and returns the trades moved
// (imported rows the target already holds are dropped as duplicates). Automatic actions are dropped
// from the source; the target re-applies them on its next sync.
func (r *Repo) MoveSymbol(ctx context.Context, userID string, from, to int64, symbol string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM portfolios WHERE user_id = $1 AND id IN ($2, $3)`, userID, from, to).Scan(&n); err != nil {
		return 0, err
	}
	if n != 2 || from == to {
		return 0, ErrNotFound
	}
	sym := normSymbol(symbol)
	prefix := fmt.Sprintf("p%d:", to)
	// A broker row already imported into the target is a duplicate: drop it.
	dropped, err := tx.Exec(ctx, `
		DELETE FROM portfolio_transactions src
		WHERE src.user_id = $1 AND src.portfolio_id = $2 AND src.symbol = $3 AND src.external_ref <> ''
		  AND EXISTS (SELECT 1 FROM portfolio_transactions dst
		              WHERE dst.user_id = $1 AND dst.account_type = src.account_type
		                AND dst.external_ref = regexp_replace(src.external_ref, '^p[0-9]+:', $4))
	`, userID, from, sym, prefix)
	if err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE portfolio_transactions
		SET portfolio_id = $3,
		    external_ref = CASE WHEN external_ref = '' THEN '' ELSE regexp_replace(external_ref, '^p[0-9]+:', $5) END
		WHERE user_id = $1 AND portfolio_id = $2 AND symbol = $4
	`, userID, from, to, sym, prefix)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE portfolio_corporate_actions SET portfolio_id = $3 WHERE user_id = $1 AND portfolio_id = $2 AND symbol = $4 AND NOT auto`, userID, from, to, sym); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM portfolio_corporate_actions WHERE user_id = $1 AND portfolio_id = $2 AND symbol = $3 AND auto`, userID, from, sym); err != nil {
		return 0, err
	}
	return tag.RowsAffected() + dropped.RowsAffected(), tx.Commit(ctx)
}

// importRef namespaces a broker reference by portfolio, so the same file can
// be imported into two portfolios.
func importRef(portfolioID int64, ref string) string { return fmt.Sprintf("p%d:%s", portfolioID, ref) }

// ImportRefs returns the imported trades of a portfolio keyed by their
// broker reference (without the portfolio prefix).
func (r *Repo) ImportRefs(ctx context.Context, userID string, portfolioID int64) (map[string]portfolio.ExistingTrade, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, external_ref, TO_CHAR(trade_date, 'YYYY-MM-DD'), shares, price
		FROM portfolio_transactions
		WHERE user_id = $1 AND portfolio_id = $2 AND external_ref LIKE $3
	`, userID, portfolioID, fmt.Sprintf("p%d:%%", portfolioID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]portfolio.ExistingTrade{}
	prefix := fmt.Sprintf("p%d:", portfolioID)
	for rows.Next() {
		var e portfolio.ExistingTrade
		var ref string
		if err := rows.Scan(&e.ID, &ref, &e.Date, &e.Shares, &e.Price); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(ref, prefix)] = e
	}
	return out, rows.Err()
}

// ImportOutcome counts what an import did.
type ImportOutcome struct {
	Inserted   int `json:"inserted"`
	Updated    int `json:"updated"`
	Duplicates int `json:"duplicates"`
}

// ApplyImportedTrades writes broker rows in one transaction. A row whose
// reference exists with the same date, quantity and price is a duplicate;
// with different values (an ATrad order that filled further since the last
// import) the stored row is updated.
func (r *Repo) ApplyImportedTrades(ctx context.Context, userID string, portfolioID int64, source string, rows []portfolio.ImportedTrade) (ImportOutcome, error) {
	var out ImportOutcome
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM portfolios WHERE user_id = $1 AND id = $2)`, userID, portfolioID).Scan(&ok); err != nil {
		return out, err
	}
	if !ok {
		return out, ErrNotFound
	}
	for _, t := range rows {
		note := t.Note
		if t.FeesEstimated {
			note = strings.TrimSpace(note + " (fees estimated at 1.12%)")
		}
		var inserted bool
		err := tx.QueryRow(ctx, `
			INSERT INTO portfolio_transactions
				(user_id, account_type, portfolio_id, trade_date, symbol, side, shares, price, fees_lkr, source, note, external_ref)
			VALUES ($1, 'real', $2, $3::date, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (user_id, account_type, external_ref) WHERE external_ref <> '' DO UPDATE SET
				trade_date = EXCLUDED.trade_date, shares = EXCLUDED.shares, price = EXCLUDED.price,
				fees_lkr = EXCLUDED.fees_lkr, side = EXCLUDED.side, note = EXCLUDED.note
			WHERE (portfolio_transactions.trade_date, portfolio_transactions.shares, portfolio_transactions.price)
				IS DISTINCT FROM (EXCLUDED.trade_date, EXCLUDED.shares, EXCLUDED.price)
			RETURNING (xmax = 0)
		`, userID, portfolioID, t.Date, normSymbol(t.Symbol), t.Side, t.Shares, t.Price, t.Fees, source, note, importRef(portfolioID, t.Ref)).Scan(&inserted)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			out.Duplicates++
		case err != nil:
			return out, err
		case inserted:
			out.Inserted++
		default:
			out.Updated++
		}
	}
	return out, tx.Commit(ctx)
}

// AddPortfolioTrades records several trades (holdings sync adjustments) in
// one transaction.
func (r *Repo) AddPortfolioTrades(ctx context.Context, userID string, portfolioID int64, trades []portfolio.Trade) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	n := 0
	for _, t := range trades {
		tag, err := tx.Exec(ctx, `
			INSERT INTO portfolio_transactions (user_id, account_type, portfolio_id, trade_date, symbol, side, shares, price, fees_lkr, source, note)
			SELECT $1, 'real', p.id, $3::date, $4, $5, $6, $7, $8, $9, $10 FROM portfolios p WHERE p.user_id = $1 AND p.id = $2
		`, userID, portfolioID, t.Date, normSymbol(t.Symbol), t.Side, t.Shares, t.Price, t.Fees, t.Source, t.Note)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() == 0 {
			return 0, ErrNotFound
		}
		n++
	}
	return n, tx.Commit(ctx)
}

// ---- corporate actions ----

const actionCols = `id, symbol, kind, TO_CHAR(ex_date, 'YYYY-MM-DD'), COALESCE(TO_CHAR(pay_date, 'YYYY-MM-DD'), ''),
	dps, ratio_held, factor, price, shares, wht_pct, status, auto, source_key, note`

func scanAction(row pgx.Row) (portfolio.Action, error) {
	var a portfolio.Action
	err := row.Scan(&a.ID, &a.Symbol, &a.Kind, &a.ExDate, &a.PayDate, &a.DPS, &a.RatioHeld, &a.Factor, &a.Price, &a.Shares,
		&a.WHTPct, &a.Status, &a.Auto, &a.SourceKey, &a.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// ListPortfolioActions returns a portfolio's corporate actions.
func (r *Repo) ListPortfolioActions(ctx context.Context, userID string, portfolioID int64) ([]portfolio.Action, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+actionCols+` FROM portfolio_corporate_actions
		WHERE user_id = $1 AND portfolio_id = $2 ORDER BY ex_date, id`, userID, portfolioID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []portfolio.Action{}
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// InsertPortfolioActions records corporate actions. Automatic actions
// already present (same source key) are left as they are.
func (r *Repo) InsertPortfolioActions(ctx context.Context, userID string, portfolioID int64, actions []portfolio.Action) ([]portfolio.Action, error) {
	var out []portfolio.Action
	for _, a := range actions {
		var pay any
		if a.PayDate != "" {
			pay = a.PayDate
		}
		status := a.Status
		if status == "" {
			status = portfolio.StatusApplied
		}
		row, err := scanAction(r.pool.QueryRow(ctx, `
			INSERT INTO portfolio_corporate_actions
				(user_id, portfolio_id, symbol, kind, source_key, ex_date, pay_date, dps, ratio_held, factor, price, shares, wht_pct, status, auto, note)
			SELECT $1, p.id, $3, $4, $5, $6::date, $7::date, $8, $9, $10, $11, $12, $13, $14, $15, $16
			FROM portfolios p WHERE p.user_id = $1 AND p.id = $2
			ON CONFLICT DO NOTHING
			RETURNING `+actionCols,
			userID, portfolioID, normSymbol(a.Symbol), a.Kind, a.SourceKey, a.ExDate, pay, a.DPS, a.RatioHeld, a.Factor, a.Price, a.Shares,
			a.WHTPct, status, a.Auto, a.Note))
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		out = append(out, row)
	}
	return out, nil
}

// SetPortfolioActionStatus reverses or re-applies a corporate action.
func (r *Repo) SetPortfolioActionStatus(ctx context.Context, userID string, portfolioID, id int64, status string) (portfolio.Action, error) {
	return scanAction(r.pool.QueryRow(ctx, `
		UPDATE portfolio_corporate_actions SET status = $4, updated_at = NOW()
		WHERE user_id = $1 AND portfolio_id = $2 AND id = $3
		RETURNING `+actionCols, userID, portfolioID, id, status))
}

// SetPortfolioActionWHT overrides the withholding rate of one dividend.
func (r *Repo) SetPortfolioActionWHT(ctx context.Context, userID string, portfolioID, id int64, wht *float64) (portfolio.Action, error) {
	return scanAction(r.pool.QueryRow(ctx, `
		UPDATE portfolio_corporate_actions SET wht_pct = $4, updated_at = NOW()
		WHERE user_id = $1 AND portfolio_id = $2 AND id = $3
		RETURNING `+actionCols, userID, portfolioID, id, wht))
}

// DeletePortfolioAction deletes a manually recorded corporate action.
// Automatic actions are reversed instead, so they are not applied again.
func (r *Repo) DeletePortfolioAction(ctx context.Context, userID string, portfolioID, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM portfolio_corporate_actions WHERE user_id = $1 AND portfolio_id = $2 AND id = $3 AND NOT auto`, userID, portfolioID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---- market data in bulk ----

// ClosesSince returns daily closes for several symbols from a date on:
// symbol -> date -> close.
func (r *Repo) ClosesSince(ctx context.Context, symbols []string, from string) (map[string]map[string]float64, error) {
	out := map[string]map[string]float64{}
	if len(symbols) == 0 {
		return out, nil
	}
	up := make([]string, len(symbols))
	for i, s := range symbols {
		up[i] = normSymbol(s)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, TO_CHAR(trade_date, 'YYYY-MM-DD'), close FROM daily_candles
		WHERE symbol = ANY($1) AND trade_date >= $2::date AND close > 0
	`, up, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sym, d string
		var c float64
		if err := rows.Scan(&sym, &d, &c); err != nil {
			return nil, err
		}
		if out[sym] == nil {
			out[sym] = map[string]float64{}
		}
		out[sym][d] = c
	}
	return out, rows.Err()
}

// LastClose is a symbol's latest stored daily close.
type LastClose struct {
	Date  string
	Close float64
}

// LatestCloses returns the latest stored daily close of each symbol.
func (r *Repo) LatestCloses(ctx context.Context, symbols []string) (map[string]LastClose, error) {
	out := map[string]LastClose{}
	up := make([]string, len(symbols))
	for i, s := range symbols {
		up[i] = normSymbol(s)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (symbol) symbol, TO_CHAR(trade_date, 'YYYY-MM-DD'), close
		FROM daily_candles WHERE symbol = ANY($1) AND close > 0
		ORDER BY symbol, trade_date DESC
	`, up)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sym string
		var c LastClose
		if err := rows.Scan(&sym, &c.Date, &c.Close); err != nil {
			return nil, err
		}
		out[sym] = c
	}
	return out, rows.Err()
}

// RiskFreeRate is the annual rate used for Sharpe ratios, with provenance.
type RiskFreeRate struct {
	RatePct float64 `json:"ratePct"`
	Label   string  `json:"label"`
	AsOf    string  `json:"asOf"`
	Source  string  `json:"source"`
}

// LatestRiskFreeRate returns the 1-year Treasury bill yield from the latest
// stored CBSL quotes (the tenor closest to 364 days), falling back to the
// CBSL Overnight Policy Rate. It returns nil when neither is stored.
func (r *Repo) LatestRiskFreeRate(ctx context.Context) (*RiskFreeRate, error) {
	var rf RiskFreeRate
	var days int
	err := r.pool.QueryRow(ctx, `
		SELECT mid_yield_pct, tenor, days_to_maturity, TO_CHAR(as_of, 'YYYY-MM-DD'), source
		FROM yield_curve_points
		WHERE instrument ILIKE 'T-Bill%' AND days_to_maturity BETWEEN 300 AND 380
		ORDER BY as_of DESC, ABS(days_to_maturity - 364) ASC
		LIMIT 1
	`).Scan(&rf.RatePct, &rf.Label, &days, &rf.AsOf, &rf.Source)
	if err == nil {
		rf.Label = fmt.Sprintf("CBSL Treasury bill %s (%d days) mid yield", rf.Label, days)
		return &rf, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	err = r.pool.QueryRow(ctx, `
		SELECT value, TO_CHAR(obs_date, 'YYYY-MM-DD'), source FROM macro_observations
		WHERE series_id = 'cbsl.opr' ORDER BY obs_date DESC LIMIT 1
	`).Scan(&rf.RatePct, &rf.AsOf, &rf.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rf.Label = "CBSL Overnight Policy Rate (no 1-year T-bill quote stored)"
	return &rf, nil
}

// ---- watchlists ----

// Watchlist is a named list of symbols.
type Watchlist struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"isDefault"`
	Symbols   []string  `json:"symbols"`
	CreatedAt time.Time `json:"createdAt"`
}

// EnsureDefaultWatchlist returns the id of the user's default watchlist. A
// user without named watchlists gets "Main", filled from the single-list
// table that older versions used.
func (r *Repo) EnsureDefaultWatchlist(ctx context.Context, userID string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `SELECT id FROM watchlists WHERE user_id = $1 AND is_default`, userID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM watchlists WHERE user_id = $1`, userID).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
		err = tx.QueryRow(ctx, `
			UPDATE watchlists SET is_default = TRUE
			WHERE id = (SELECT id FROM watchlists WHERE user_id = $1 ORDER BY position, created_at, id LIMIT 1)
			RETURNING id`, userID).Scan(&id)
		if err != nil {
			return 0, err
		}
		return id, tx.Commit(ctx)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO watchlists (user_id, name, is_default) VALUES ($1, 'Main', TRUE)
		ON CONFLICT DO NOTHING RETURNING id`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		return id, r.pool.QueryRow(ctx, `SELECT id FROM watchlists WHERE user_id = $1 AND is_default`, userID).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO watchlist_symbols (watchlist_id, symbol, added_at)
		SELECT $2, symbol, added_at FROM watchlist_items WHERE user_id = $1
		ON CONFLICT DO NOTHING`, userID, id); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// ListWatchlists returns the user's watchlists with their symbols.
func (r *Repo) ListWatchlists(ctx context.Context, userID string) ([]Watchlist, error) {
	if _, err := r.EnsureDefaultWatchlist(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT w.id, w.name, w.is_default, w.created_at,
			COALESCE(ARRAY_AGG(s.symbol ORDER BY s.added_at, s.symbol) FILTER (WHERE s.symbol IS NOT NULL), '{}')
		FROM watchlists w LEFT JOIN watchlist_symbols s ON s.watchlist_id = w.id
		WHERE w.user_id = $1
		GROUP BY w.id
		ORDER BY w.is_default DESC, w.position, w.created_at, w.id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Watchlist{}
	for rows.Next() {
		var w Watchlist
		if err := rows.Scan(&w.ID, &w.Name, &w.IsDefault, &w.CreatedAt, &w.Symbols); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// CreateWatchlist adds a named watchlist.
func (r *Repo) CreateWatchlist(ctx context.Context, userID, name string) (Watchlist, error) {
	if _, err := r.EnsureDefaultWatchlist(ctx, userID); err != nil {
		return Watchlist{}, err
	}
	w := Watchlist{Name: name, Symbols: []string{}}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO watchlists (user_id, name, position)
		VALUES ($1, $2, COALESCE((SELECT MAX(position) + 1 FROM watchlists WHERE user_id = $1), 0))
		RETURNING id, created_at`, userID, name).Scan(&w.ID, &w.CreatedAt)
	if isUniqueViolation(err) {
		return w, fmt.Errorf("%w: a watchlist named %q already exists", ErrConflict, name)
	}
	return w, err
}

// UpdateWatchlist renames a watchlist and/or makes it the default.
func (r *Repo) UpdateWatchlist(ctx context.Context, userID string, id int64, name *string, makeDefault bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM watchlists WHERE user_id = $1 AND id = $2)`, userID, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	if name != nil {
		if _, err := tx.Exec(ctx, `UPDATE watchlists SET name = $3, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id, *name); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: a watchlist named %q already exists", ErrConflict, *name)
			}
			return err
		}
	}
	if makeDefault {
		if _, err := tx.Exec(ctx, `UPDATE watchlists SET is_default = FALSE WHERE user_id = $1 AND is_default AND id <> $2`, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE watchlists SET is_default = TRUE, updated_at = NOW() WHERE user_id = $1 AND id = $2`, userID, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteWatchlist deletes a watchlist. The last list cannot be deleted; when
// the default is deleted the next list becomes the default.
func (r *Repo) DeleteWatchlist(ctx context.Context, userID string, id int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var isDefault bool
	if err := tx.QueryRow(ctx, `SELECT is_default FROM watchlists WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&isDefault); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM watchlists WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	if n <= 1 {
		return fmt.Errorf("%w: keep at least one watchlist", ErrConflict)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM watchlists WHERE user_id = $1 AND id = $2`, userID, id); err != nil {
		return err
	}
	if isDefault {
		if _, err := tx.Exec(ctx, `
			UPDATE watchlists SET is_default = TRUE
			WHERE id = (SELECT id FROM watchlists WHERE user_id = $1 ORDER BY position, created_at, id LIMIT 1)`, userID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// AddToWatchlist adds a symbol to one of the user's lists (idempotent).
func (r *Repo) AddToWatchlist(ctx context.Context, userID string, id int64, symbol string) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO watchlist_symbols (watchlist_id, symbol)
		SELECT id, $3 FROM watchlists WHERE user_id = $1 AND id = $2
		ON CONFLICT DO NOTHING`, userID, id, normSymbol(symbol))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var ok bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM watchlists WHERE user_id = $1 AND id = $2)`, userID, id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
	}
	return nil
}

// RemoveFromWatchlist removes a symbol from one of the user's lists.
func (r *Repo) RemoveFromWatchlist(ctx context.Context, userID string, id int64, symbol string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM watchlist_symbols s USING watchlists w
		WHERE s.watchlist_id = w.id AND w.user_id = $1 AND w.id = $2 AND s.symbol = $3`, userID, id, normSymbol(symbol))
	return err
}

// ---- notes ----

// StockNote is a private note on one stock.
type StockNote struct {
	Symbol    string    `json:"symbol"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ListStockNotes returns the user's notes, newest first.
func (r *Repo) ListStockNotes(ctx context.Context, userID string) ([]StockNote, error) {
	rows, err := r.pool.Query(ctx, `SELECT symbol, body, created_at, updated_at FROM stock_notes WHERE user_id = $1 ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockNote{}
	for rows.Next() {
		var n StockNote
		if err := rows.Scan(&n.Symbol, &n.Body, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// GetStockNote returns one note (ErrNotFound when none).
func (r *Repo) GetStockNote(ctx context.Context, userID, symbol string) (StockNote, error) {
	var n StockNote
	err := r.pool.QueryRow(ctx, `SELECT symbol, body, created_at, updated_at FROM stock_notes WHERE user_id = $1 AND symbol = $2`,
		userID, normSymbol(symbol)).Scan(&n.Symbol, &n.Body, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

// SaveStockNote creates or replaces a note; an empty body deletes it.
func (r *Repo) SaveStockNote(ctx context.Context, userID, symbol, body string) (StockNote, error) {
	sym := normSymbol(symbol)
	if strings.TrimSpace(body) == "" {
		_, err := r.pool.Exec(ctx, `DELETE FROM stock_notes WHERE user_id = $1 AND symbol = $2`, userID, sym)
		return StockNote{Symbol: sym}, err
	}
	var n StockNote
	err := r.pool.QueryRow(ctx, `
		INSERT INTO stock_notes (user_id, symbol, body) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, symbol) DO UPDATE SET body = EXCLUDED.body, updated_at = NOW()
		RETURNING symbol, body, created_at, updated_at`, userID, sym, body).Scan(&n.Symbol, &n.Body, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

// ---- guest to account hand-over ----

// reassignPortfolioData moves portfolios, corporate actions, watchlists and
// notes from one user to another inside ReassignUserData's transaction.
// Clashing names get a " (guest N)" suffix; the target keeps its default
// portfolio and watchlist; the target's note on a stock wins.
func reassignPortfolioData(ctx context.Context, tx pgx.Tx, fromID, toID string) error {
	stmts := []string{
		`UPDATE portfolios p SET name = p.name || ' (guest ' || p.id || ')'
		 WHERE p.user_id = $1 AND EXISTS (SELECT 1 FROM portfolios q WHERE q.user_id = $2 AND lower(q.name) = lower(p.name))`,
		`UPDATE portfolios SET is_default = FALSE
		 WHERE user_id = $1 AND is_default AND EXISTS (SELECT 1 FROM portfolios WHERE user_id = $2 AND is_default)`,
		`UPDATE portfolios SET user_id = $2 WHERE user_id = $1`,
		`UPDATE portfolio_corporate_actions SET user_id = $2 WHERE user_id = $1`,
		`UPDATE watchlists w SET name = w.name || ' (guest ' || w.id || ')'
		 WHERE w.user_id = $1 AND EXISTS (SELECT 1 FROM watchlists q WHERE q.user_id = $2 AND lower(q.name) = lower(w.name))`,
		`UPDATE watchlists SET is_default = FALSE
		 WHERE user_id = $1 AND is_default AND EXISTS (SELECT 1 FROM watchlists WHERE user_id = $2 AND is_default)`,
		`UPDATE watchlists SET user_id = $2 WHERE user_id = $1`,
		`INSERT INTO stock_notes (user_id, symbol, body, created_at, updated_at)
		 SELECT $2, symbol, body, created_at, updated_at FROM stock_notes WHERE user_id = $1
		 ON CONFLICT (user_id, symbol) DO NOTHING`,
		`DELETE FROM stock_notes WHERE user_id = $1`,
	}
	for _, s := range stmts {
		args := []any{fromID, toID}
		if !strings.Contains(s, "$2") {
			args = args[:1]
		}
		if _, err := tx.Exec(ctx, s, args...); err != nil {
			return err
		}
	}
	return nil
}
