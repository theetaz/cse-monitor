package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/papertrade"
)

// ErrPaperOrder marks a paper order rejected by the trading rules or the account.
var ErrPaperOrder = errors.New("paper order rejected")

// PaperOrderRequest is a new paper order.
type PaperOrderRequest struct {
	Symbol   string  `json:"symbol"`
	Side     string  `json:"side"`
	Type     string  `json:"type"` // market | limit (default: limit when limitPrice is set)
	Shares   float64 `json:"shares"`
	Limit    float64 `json:"limitPrice"`
	Validity string  `json:"validity"` // day | gtc
	Note     string  `json:"note"`
}

// PaperRules describes the rules applied to paper orders, for display.
type PaperRules struct {
	BandPct     float64  `json:"bandPct"`
	LotSize     int      `json:"lotSize"`
	GTCDays     int      `json:"gtcDays"`
	FeePct      float64  `json:"feePct"`
	FeeSource   string   `json:"feeSource"`
	MarketOpen  bool     `json:"marketOpen"`
	NextOpen    string   `json:"nextOpen"`
	SessionNote string   `json:"sessionNote"`
	Rules       []string `json:"rules"`
}

// PaperTradingRules returns the rules and the market state at now.
func PaperTradingRules(now time.Time) PaperRules {
	cal := marketcal.Default()
	return PaperRules{
		BandPct: papertrade.DefaultBandPct, LotSize: 1, GTCDays: papertrade.GTCDays, FeePct: analytics.CSEFeePctRetail,
		FeeSource: analytics.CSEFeeSource, MarketOpen: cal.IsOpen(now),
		NextOpen:    cal.NextOpen(now).Format(time.RFC3339),
		SessionNote: "Regular session 09:30 to 14:30 Asia/Colombo on CSE trading days (CSE Trading Rules, 20 Feb 2025).",
		Rules: []string{
			"Orders fill only during the regular session, at the last traded price of the current session (inside today's high-low range). A quote without a trade today never fills.",
			"Market orders placed outside the session wait for the next session and expire at its close. Limit orders rest as day orders or for up to 30 days (good till cancelled) and fill on a later price update at or through the limit.",
			"Whole shares only (CSE trading lot of one share, Trading Rules 2.2); an order cannot be larger than the shares traded in the session so far.",
			fmt.Sprintf("Limit prices and fills must lie within ±%.0f%% of the previous close. CSE rejects prices beyond a set percentage of the last close but does not publish it, so %.0f%% is an assumption.", papertrade.DefaultBandPct, papertrade.DefaultBandPct),
			"Fees follow the CSE schedule: " + analytics.CSEFeeSource,
			"Long only: a sell cannot exceed the shares held less those in pending sell orders; a buy cannot exceed cash less the cash held for pending buys.",
		},
	}
}

func paperOrder(o db.PaperOrderRow) papertrade.Order {
	po := papertrade.Order{Side: o.Side, Type: o.Type, Shares: o.Shares, Validity: o.Validity}
	if o.LimitPrice != nil {
		po.Limit = *o.LimitPrice
	}
	return po
}

// buyEstimate is the cash a pending buy holds back: shares at the limit (or
// the last price for a market order, plus the band) and fees.
func (s *MarketStore) buyEstimate(o db.PaperOrderRow) float64 {
	px := 0.0
	if o.LimitPrice != nil {
		px = *o.LimitPrice
	} else if q, ok := s.FindStock(o.Symbol); ok {
		if _, hi, ok := papertrade.Band(q, papertrade.DefaultBandPct); ok {
			px = hi
		} else {
			px = q.Price
		}
	}
	gross := o.Shares * px
	return gross + analytics.CSEFees(gross).Total
}

// PaperBuyEstimate is the cash a pending buy order holds back.
func (s *MarketStore) PaperBuyEstimate(o db.PaperOrderRow) float64 { return round2(s.buyEstimate(o)) }

// PlacePaperOrder validates, stores and (during the session, when the price
// allows) fills a paper order.
func (s *MarketStore) PlacePaperOrder(ctx context.Context, userID string, req PaperOrderRequest, now time.Time) (db.PaperOrderRow, *db.PortfolioTransaction, error) {
	var none db.PaperOrderRow
	if s.repo == nil {
		return none, nil, errors.New("PostgreSQL is required for paper trading")
	}
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if sym != "" && !strings.Contains(sym, ".") {
		sym += ".N0000"
	}
	q, ok := s.FindStock(sym)
	if !ok || (q.Price <= 0 && q.PrevClose <= 0) {
		return none, nil, fmt.Errorf("%w: no market quote for %q", ErrPaperOrder, sym)
	}
	side := strings.ToUpper(strings.TrimSpace(req.Side))
	typ := strings.ToLower(strings.TrimSpace(req.Type))
	if typ == "" {
		typ = "market"
		if req.Limit > 0 {
			typ = "limit"
		}
	}
	validity := strings.ToLower(strings.TrimSpace(req.Validity))
	if validity == "" {
		validity = "day"
	}
	po := papertrade.Order{Side: side, Type: typ, Shares: req.Shares, Limit: req.Limit, Validity: validity}
	if err := papertrade.Validate(po, q, papertrade.DefaultBandPct); err != nil {
		return none, nil, fmt.Errorf("%w: %v", ErrPaperOrder, err)
	}
	row := db.PaperOrderRow{UserID: userID, Symbol: sym, Side: side, Type: typ, Shares: req.Shares, Validity: validity, Note: strings.TrimSpace(req.Note)}
	if typ == "limit" {
		l := req.Limit
		row.LimitPrice = &l
	}

	// Account checks against what is already committed to pending orders.
	acct, err := s.repo.GetOrCreatePaperAccount(ctx, userID)
	if err != nil {
		return none, nil, err
	}
	if side == "BUY" {
		reserved, err := s.repo.PendingBuyReserve(ctx, userID, s.buyEstimate)
		if err != nil {
			return none, nil, err
		}
		need := s.buyEstimate(row)
		if need > acct.CashLKR-reserved+0.005 {
			return none, nil, fmt.Errorf("%w: needs about LKR %.2f including fees, but only LKR %.2f is free (cash LKR %.2f, held for pending buys LKR %.2f)",
				ErrPaperOrder, need, acct.CashLKR-reserved, acct.CashLKR, reserved)
		}
	} else {
		txs, err := s.repo.ListTransactions(ctx, userID, "paper")
		if err != nil {
			return none, nil, err
		}
		var mine []db.PortfolioTransaction
		for _, t := range txs {
			if strings.EqualFold(t.Symbol, sym) {
				mine = append(mine, t)
			}
		}
		held, _ := db.NetPosition(mine)
		pending, err := s.repo.PendingSellShares(ctx, userID, sym)
		if err != nil {
			return none, nil, err
		}
		if req.Shares > held-pending+1e-6 {
			return none, nil, fmt.Errorf("%w: sell of %.0f shares exceeds the %.0f held (%.0f already in pending sells); paper trading does not short",
				ErrPaperOrder, req.Shares, held-pending, pending)
		}
	}

	cal := marketcal.Default()
	session, expires := papertrade.Expiry(cal, now, validity)
	row.SessionDate, row.ExpiresAt = marketcal.DateString(session), expires
	d := papertrade.Decide(po, q, now, cal, papertrade.DefaultBandPct)
	row.Reason = d.Reason
	created, err := s.repo.InsertPaperOrder(ctx, row)
	if err != nil {
		return none, nil, err
	}
	if !d.Fill {
		return created, nil, nil
	}
	fees := analytics.CSEFees(created.Shares * d.Price).Total
	return s.repo.FillPaperOrder(ctx, userID, created.ID, marketcal.DateString(now), d.Price, fees)
}

// PaperEvalReport summarises one evaluation pass.
type PaperEvalReport struct {
	Pending  int `json:"pending"`
	Filled   int `json:"filled"`
	Rejected int `json:"rejected"`
	Expired  int `json:"expired"`
}

// EvaluatePaperOrders expires old orders and fills pending ones whose price
// conditions are met by the current quotes. userID "" evaluates every user.
func (s *MarketStore) EvaluatePaperOrders(ctx context.Context, userID string, now time.Time) (PaperEvalReport, error) {
	rep := PaperEvalReport{}
	if s.repo == nil {
		return rep, nil
	}
	n, err := s.repo.ExpirePaperOrders(ctx, now)
	if err != nil {
		return rep, err
	}
	rep.Expired = int(n)
	orders, err := s.repo.ListPendingPaperOrders(ctx, userID)
	if err != nil {
		return rep, err
	}
	rep.Pending = len(orders)
	cal := marketcal.Default()
	for _, o := range orders {
		if marketcal.DateString(now) < o.SessionDate {
			continue
		}
		q, ok := s.FindStock(o.Symbol)
		if !ok {
			continue
		}
		d := papertrade.Decide(paperOrder(o), q, now, cal, papertrade.DefaultBandPct)
		if !d.Fill {
			if d.Reason != o.Reason {
				_, _ = s.repo.SetPaperOrderState(ctx, o.UserID, o.ID, "pending", d.Reason)
			}
			continue
		}
		fees := analytics.CSEFees(o.Shares * d.Price).Total
		res, _, err := s.repo.FillPaperOrder(ctx, o.UserID, o.ID, marketcal.DateString(now), d.Price, fees)
		if err != nil {
			if errors.Is(err, db.ErrConflict) {
				continue // filled or cancelled concurrently
			}
			return rep, err
		}
		switch res.Status {
		case "filled":
			rep.Filled++
		case "rejected":
			rep.Rejected++
		}
	}
	return rep, nil
}

// PaperOrdersJob evaluates resting paper orders on the latest quotes.
func (s *MarketStore) PaperOrdersJob(ctx context.Context) error {
	if s.repo == nil {
		return jobs.Skipped("no database")
	}
	now := time.Now()
	if !marketcal.Default().IsOpen(now) {
		n, err := s.repo.ExpirePaperOrders(ctx, now)
		if err != nil {
			return err
		}
		return jobs.Skipped(fmt.Sprintf("market closed (%d orders expired)", n))
	}
	rep, err := s.EvaluatePaperOrders(ctx, "", now)
	if err != nil {
		return err
	}
	if rep.Pending == 0 {
		return jobs.Skipped("no pending paper orders")
	}
	return nil
}
