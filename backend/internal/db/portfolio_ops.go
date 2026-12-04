package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrInsufficientCash and ErrInsufficientShares are returned by PlacePaperOrder.
var (
	ErrInsufficientCash   = errors.New("insufficient paper cash")
	ErrInsufficientShares = errors.New("insufficient shares")
)

// PaperOrder is a fully priced paper trade ready to be booked.
type PaperOrder struct {
	UserID    string
	TradeDate string // YYYY-MM-DD, Asia/Colombo
	Symbol    string
	Side      string // BUY | SELL
	Shares    float64
	Price     float64
	FeesLKR   float64
	Note      string
}

// PaperOrderError carries the amounts behind a rejected order.
type PaperOrderError struct {
	Err       error
	Need      float64
	Available float64
}

func (e *PaperOrderError) Error() string {
	if errors.Is(e.Err, ErrInsufficientCash) {
		return fmt.Sprintf("insufficient paper cash: need LKR %.2f (incl. fees), have LKR %.2f", e.Need, e.Available)
	}
	return fmt.Sprintf("insufficient shares to sell: requested %.2f, held %.2f", e.Need, e.Available)
}

func (e *PaperOrderError) Unwrap() error { return e.Err }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// PlacePaperOrder books a paper trade atomically: the paper account row is
// locked, cash (for buys) or the held position (for sells) is checked inside
// the same transaction, the cash balance is updated and the order is
// inserted. Concurrent orders for one user are serialised by the row lock.
func (r *Repo) PlacePaperOrder(ctx context.Context, o PaperOrder) (PortfolioTransaction, PaperAccount, error) {
	var created PortfolioTransaction
	var acct PaperAccount
	if o.UserID == "" || o.Shares <= 0 || o.Price <= 0 || (o.Side != "BUY" && o.Side != "SELL") {
		return created, acct, errors.New("invalid paper order")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return created, acct, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO paper_accounts (user_id, cash_lkr, initial_cash_lkr)
		VALUES ($1, 1000000, 1000000)
		ON CONFLICT (user_id) DO NOTHING
	`, o.UserID); err != nil {
		return created, acct, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT user_id, cash_lkr, initial_cash_lkr, updated_at
		FROM paper_accounts WHERE user_id = $1 FOR UPDATE
	`, o.UserID).Scan(&acct.UserID, &acct.CashLKR, &acct.InitialCashLKR, &acct.UpdatedAt); err != nil {
		return created, acct, err
	}

	gross := o.Shares * o.Price
	var newCash float64
	if o.Side == "BUY" {
		need := round2(gross + o.FeesLKR)
		if need > acct.CashLKR+0.005 {
			return created, acct, &PaperOrderError{Err: ErrInsufficientCash, Need: need, Available: acct.CashLKR}
		}
		newCash = round2(acct.CashLKR - need)
	} else {
		var held float64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(CASE WHEN side = 'BUY' THEN shares ELSE -shares END), 0)
			FROM portfolio_transactions
			WHERE user_id = $1 AND account_type = 'paper' AND symbol = $2
		`, o.UserID, strings.ToUpper(o.Symbol)).Scan(&held); err != nil {
			return created, acct, err
		}
		if o.Shares > held+1e-6 {
			return created, acct, &PaperOrderError{Err: ErrInsufficientShares, Need: o.Shares, Available: held}
		}
		newCash = round2(acct.CashLKR + gross - o.FeesLKR)
	}

	if err := tx.QueryRow(ctx, `
		UPDATE paper_accounts SET cash_lkr = $2, updated_at = NOW() WHERE user_id = $1
		RETURNING cash_lkr, updated_at
	`, o.UserID, newCash).Scan(&acct.CashLKR, &acct.UpdatedAt); err != nil {
		return created, acct, err
	}

	created = PortfolioTransaction{
		UserID:      o.UserID,
		AccountType: "paper",
		TradeDate:   o.TradeDate,
		Symbol:      strings.ToUpper(o.Symbol),
		Side:        o.Side,
		Shares:      o.Shares,
		Price:       o.Price,
		FeesLKR:     o.FeesLKR,
		Source:      "paper",
		Note:        o.Note,
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO portfolio_transactions (user_id, account_type, trade_date, symbol, side, shares, price, fees_lkr, source, note)
		VALUES ($1, 'paper', $2::date, $3, $4, $5, $6, $7, 'paper', $8)
		RETURNING id, created_at
	`, created.UserID, created.TradeDate, created.Symbol, created.Side, created.Shares, created.Price, created.FeesLKR, created.Note).
		Scan(&created.ID, &created.CreatedAt); err != nil {
		return created, acct, err
	}
	return created, acct, tx.Commit(ctx)
}

// ImportedTransaction is a broker row with a stable fingerprint.
type ImportedTransaction struct {
	PortfolioTransaction
	ExternalRef string
}

// ImportResult summarises an import run.
type ImportResult struct {
	Inserted       int      `json:"importedTransactions"`
	Duplicates     int      `json:"duplicateTransactions"`
	SyncedHoldings int      `json:"syncedHoldings"`
	Symbols        []string `json:"symbols"`
}

// NetPosition replays BUY/SELL rows (in order) into shares held and the
// average-cost basis of those shares (fees included on buys).
func NetPosition(txs []PortfolioTransaction) (shares, cost float64) {
	for _, t := range txs {
		switch t.Side {
		case "BUY":
			shares += t.Shares
			cost += t.Shares*t.Price + t.FeesLKR
		case "SELL":
			if shares <= 0 {
				continue
			}
			sold := math.Min(t.Shares, shares)
			cost -= sold * (cost / shares)
			shares -= sold
		}
	}
	if shares < 1e-6 {
		return 0, 0
	}
	return shares, cost
}

// ImportBrokerTransactions inserts real-account broker rows for userID,
// skipping rows whose fingerprint was imported before, then rebuilds one
// source='atrad' holding per affected symbol from the user's full imported
// ledger (replacing the previous imported holding instead of appending).
// Manually entered holdings are not touched. Everything runs in one
// transaction.
func (r *Repo) ImportBrokerTransactions(ctx context.Context, userID, source string, rows []ImportedTransaction) (ImportResult, error) {
	var res ImportResult
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	touched := map[string]bool{}
	for _, it := range rows {
		t := it.PortfolioTransaction
		sym := strings.ToUpper(strings.TrimSpace(t.Symbol))
		tag, err := tx.Exec(ctx, `
			INSERT INTO portfolio_transactions
				(user_id, account_type, trade_date, symbol, side, shares, price, fees_lkr, source, note, external_ref)
			VALUES ($1, 'real', $2::date, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (user_id, account_type, external_ref) WHERE external_ref <> '' DO NOTHING
		`, userID, t.TradeDate, sym, t.Side, t.Shares, t.Price, t.FeesLKR, source, t.Note, it.ExternalRef)
		if err != nil {
			return res, err
		}
		if tag.RowsAffected() == 1 {
			res.Inserted++
			touched[sym] = true
		} else {
			res.Duplicates++
		}
	}

	for sym := range touched {
		res.Symbols = append(res.Symbols, sym)
		ledger, err := tx.Query(ctx, `
			SELECT side, shares, price, fees_lkr
			FROM portfolio_transactions
			WHERE user_id = $1 AND account_type = 'real' AND source = $2 AND symbol = $3
			ORDER BY trade_date ASC, id ASC
		`, userID, source, sym)
		if err != nil {
			return res, err
		}
		var txs []PortfolioTransaction
		for ledger.Next() {
			var t PortfolioTransaction
			if err := ledger.Scan(&t.Side, &t.Shares, &t.Price, &t.FeesLKR); err != nil {
				ledger.Close()
				return res, err
			}
			txs = append(txs, t)
		}
		ledger.Close()
		if err := ledger.Err(); err != nil {
			return res, err
		}

		if _, err := tx.Exec(ctx, `
			DELETE FROM portfolio_holdings WHERE user_id = $1 AND symbol = $2 AND source = $3
		`, userID, sym, source); err != nil {
			return res, err
		}
		shares, cost := NetPosition(txs)
		if shares <= 0 || cost <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO portfolio_holdings (user_id, symbol, shares, avg_cost, note, source)
			VALUES ($1, $2, $3, $4, 'Imported from ATrad', $5)
		`, userID, sym, round2(shares), round2(cost/shares), source); err != nil {
			return res, err
		}
		res.SyncedHoldings++
	}
	return res, tx.Commit(ctx)
}
