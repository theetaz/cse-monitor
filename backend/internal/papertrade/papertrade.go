// Package papertrade decides when and at what price a simulated CSE order
// fills. It is pure: callers pass the quote, the clock and the calendar.
//
// Rules (each cited where the CSE publishes it):
//   - Orders fill only during the regular session, 09:30 to 14:30 Asia/Colombo
//     on CSE trading days (CSE Trading Rules, 20 Feb 2025, market phases;
//     holidays from internal/marketcal).
//   - Whole shares only: the CSE trading lot is one share (Trading Rules 2.2).
//   - Prices beyond a percentage of the last close are not accepted (Trading
//     Rules, order validation: "Price exceeding n% of the last close price will
//     not be accepted"). CSE does not publish n; BandPct defaults to 10.
//   - A fill uses a price the stock actually traded at in the current session:
//     the last traded price of today's quote, which lies inside today's
//     high-low range. A stale quote (no trade today) never fills.
//   - The order cannot be larger than the session's traded volume so far.
//   - Fees follow the CSE schedule (analytics.CSEFees).
package papertrade

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// DefaultBandPct is the assumed price band around the previous close.
const DefaultBandPct = 10.0

// GTCDays is how long a good-till-cancelled order rests.
const GTCDays = 30

// Order is the part of a paper order the rules need.
type Order struct {
	Side     string  // BUY | SELL
	Type     string  // market | limit
	Shares   float64 // whole shares
	Limit    float64 // limit orders only
	Validity string  // day | gtc
}

// Decision is the outcome of evaluating an order against a quote.
type Decision struct {
	Fill   bool
	Price  float64
	Reason string // why it did not fill (kept on the pending order)
}

// Validate checks a new order before it is stored.
func Validate(o Order, q cse.StockQuote, bandPct float64) error {
	if o.Side != "BUY" && o.Side != "SELL" {
		return errors.New("side must be BUY or SELL")
	}
	if o.Type != "market" && o.Type != "limit" {
		return errors.New("type must be market or limit")
	}
	if o.Validity != "day" && o.Validity != "gtc" {
		return errors.New("validity must be day or gtc")
	}
	if o.Shares < 1 || o.Shares != math.Trunc(o.Shares) {
		return errors.New("shares must be a whole number of at least 1 (the CSE trading lot is one share)")
	}
	if o.Type == "market" {
		if o.Validity == "gtc" {
			return errors.New("market orders are day orders")
		}
		return nil
	}
	if o.Limit <= 0 {
		return errors.New("a limit order needs a positive limit price")
	}
	if lo, hi, ok := Band(q, bandPct); ok && (o.Limit < lo-1e-9 || o.Limit > hi+1e-9) {
		return fmt.Errorf("limit LKR %.2f is outside the price band LKR %.2f to %.2f (±%.4g%% of the previous close LKR %.2f)",
			o.Limit, lo, hi, bandPct, refPrice(q))
	}
	return nil
}

// refPrice is the previous close, or the last price when CSE gives no previous close.
func refPrice(q cse.StockQuote) float64 {
	if q.PrevClose > 0 {
		return q.PrevClose
	}
	return q.Price
}

// Band returns the accepted price range around the previous close.
func Band(q cse.StockQuote, bandPct float64) (lo, hi float64, ok bool) {
	ref := refPrice(q)
	if bandPct <= 0 || ref <= 0 {
		return 0, 0, false
	}
	return round2(ref * (1 - bandPct/100)), round2(ref * (1 + bandPct/100)), true
}

// Expiry returns when an order placed at t stops resting: the close of the
// session it is first eligible for (day), or GTCDays later (gtc).
func Expiry(cal *marketcal.Calendar, placed time.Time, validity string) (session time.Time, expires time.Time) {
	open := placed
	if !cal.IsOpen(placed) {
		open = cal.NextOpen(placed)
	}
	session = open
	_, closeT := marketcal.SessionBounds(open)
	if validity == "gtc" {
		return session, placed.AddDate(0, 0, GTCDays)
	}
	return session, closeT
}

// Decide evaluates a resting or new order against the current quote.
func Decide(o Order, q cse.StockQuote, now time.Time, cal *marketcal.Calendar, bandPct float64) Decision {
	if !cal.IsOpen(now) {
		return Decision{Reason: "market closed: orders fill only in the regular session (09:30 to 14:30, CSE trading days)"}
	}
	today := marketcal.DateString(now)
	if q.Price <= 0 || !cse.TradedOn(q, today) {
		return Decision{Reason: "no trade in this stock yet today: waiting for a traded price"}
	}
	px := q.Price
	if q.High > 0 && q.Low > 0 && (px > q.High+1e-9 || px < q.Low-1e-9) {
		return Decision{Reason: "last price is outside today's reported high-low range: waiting for the next update"}
	}
	if lo, hi, ok := Band(q, bandPct); ok && (px < lo-1e-9 || px > hi+1e-9) {
		return Decision{Reason: fmt.Sprintf("last price LKR %.2f is outside the ±%.4g%% price band", px, bandPct)}
	}
	if float64(q.Volume) < o.Shares {
		return Decision{Reason: fmt.Sprintf("order size %.0f is larger than today's traded volume %d", o.Shares, q.Volume)}
	}
	if o.Type == "limit" {
		if o.Side == "BUY" && px > o.Limit+1e-9 {
			return Decision{Reason: fmt.Sprintf("last price LKR %.2f is above the buy limit", px)}
		}
		if o.Side == "SELL" && px < o.Limit-1e-9 {
			return Decision{Reason: fmt.Sprintf("last price LKR %.2f is below the sell limit", px)}
		}
	}
	return Decision{Fill: true, Price: round2(px)}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
