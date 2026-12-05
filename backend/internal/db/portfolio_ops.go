package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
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
	created, acct, err = bookPaperOrder(ctx, tx, o)
	if err != nil {
		return created, acct, err
	}
	return created, acct, tx.Commit(ctx)
}

// bookPaperOrder books o inside tx: it locks the paper account row, checks
// cash (buys) or the held position (sells), updates cash and inserts the
// paper transaction. The caller commits.
func bookPaperOrder(ctx context.Context, tx pgx.Tx, o PaperOrder) (PortfolioTransaction, PaperAccount, error) {
	var created PortfolioTransaction
	var acct PaperAccount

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
	return created, acct, nil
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
