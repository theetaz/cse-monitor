package quant

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
)

// Lot is one purchase.
type Lot struct {
	Shares float64 `json:"shares"`
	Price  float64 `json:"price"`
}

// AvgCostRequest is the input of the average-cost calculator.
type AvgCostRequest struct {
	Lots        []Lot    `json:"lots"`
	IncludeFees bool     `json:"includeFees"`
	MarketPrice *float64 `json:"marketPrice,omitempty"` // to value the position
	TargetAvg   *float64 `json:"targetAvg,omitempty"`   // average cost to reach by buying more
	BuyPrice    *float64 `json:"buyPrice,omitempty"`    // price of that extra purchase
}

// LotCost is one purchase with its fees.
type LotCost struct {
	Shares        float64 `json:"shares"`
	Price         float64 `json:"price"`
	Consideration float64 `json:"consideration"`
	Fees          float64 `json:"fees"`
	Total         float64 `json:"total"`
}

// AvgCostResult is the average-cost calculator output.
type AvgCostResult struct {
	Lots           []LotCost `json:"lots"`
	Shares         float64   `json:"shares"`
	Consideration  float64   `json:"consideration"`
	Fees           float64   `json:"fees"`
	TotalCost      float64   `json:"totalCost"`
	AvgPrice       float64   `json:"avgPrice"`  // consideration ÷ shares
	AvgCost        float64   `json:"avgCost"`   // total cost incl. buy fees ÷ shares
	BreakEven      float64   `json:"breakEven"` // sale price that returns the total cost after sell fees
	MarketValue    *float64  `json:"marketValue,omitempty"`
	NetProceeds    *float64  `json:"netProceeds,omitempty"` // after sell fees
	UnrealisedLKR  *float64  `json:"unrealisedLkr,omitempty"`
	UnrealisedPct  *float64  `json:"unrealisedPct,omitempty"`
	SharesToTarget *float64  `json:"sharesToTarget,omitempty"`
	CostToTarget   *float64  `json:"costToTarget,omitempty"`
	NewAvgCost     *float64  `json:"newAvgCost,omitempty"`
	TargetNote     string    `json:"targetNote,omitempty"`
	FeeBasis       string    `json:"feeBasis"`
}

func fees(v float64, on bool) float64 {
	if !on || v <= 0 {
		return 0
	}
	return analytics.CSEFees(v).Total
}

// AverageCost computes the weighted average cost of lots, with the CSE fee
// schedule on each purchase when IncludeFees is set, the break-even sale
// price after sell-side fees, and how many shares at BuyPrice would bring the
// average cost down (or up) to TargetAvg.
func AverageCost(req AvgCostRequest) (*AvgCostResult, error) {
	if len(req.Lots) == 0 {
		return nil, errors.New("add at least one purchase")
	}
	if len(req.Lots) > 100 {
		return nil, errors.New("at most 100 purchases")
	}
	res := &AvgCostResult{Lots: []LotCost{}, FeeBasis: "No fees."}
	if req.IncludeFees {
		res.FeeBasis = analytics.CSEFeeSource
	}
	for i, l := range req.Lots {
		if l.Shares <= 0 || l.Price <= 0 || math.IsInf(l.Shares, 0) || math.IsInf(l.Price, 0) {
			return nil, fmt.Errorf("purchase %d needs positive shares and price", i+1)
		}
		c := l.Shares * l.Price
		f := fees(c, req.IncludeFees)
		res.Lots = append(res.Lots, LotCost{Shares: l.Shares, Price: l.Price, Consideration: r2(c), Fees: f, Total: r2(c + f)})
		res.Shares += l.Shares
		res.Consideration += c
		res.Fees += f
	}
	res.TotalCost = r2(res.Consideration + res.Fees)
	res.Consideration, res.Fees = r2(res.Consideration), r2(res.Fees)
	res.AvgPrice = round(res.Consideration/res.Shares, 4)
	res.AvgCost = round(res.TotalCost/res.Shares, 4)
	res.BreakEven = round(breakEven(res.Shares, res.TotalCost, req.IncludeFees), 4)
	if req.MarketPrice != nil && *req.MarketPrice > 0 {
		mv := res.Shares * *req.MarketPrice
		net := mv - fees(mv, req.IncludeFees)
		res.MarketValue = ptr(r2(mv))
		res.NetProceeds = ptr(r2(net))
		res.UnrealisedLKR = ptr(r2(net - res.TotalCost))
		res.UnrealisedPct = ptr(r2((net/res.TotalCost - 1) * 100))
	}
	if req.TargetAvg != nil && req.BuyPrice != nil {
		y, x := *req.TargetAvg, *req.BuyPrice
		switch {
		case y <= 0 || x <= 0:
			res.TargetNote = "Target average and purchase price must be positive."
		case math.Abs(y-res.AvgCost) < 1e-9:
			res.TargetNote = "The average cost is already at the target."
		case (x < y) != (y < res.AvgCost):
			res.TargetNote = fmt.Sprintf("A purchase at LKR %.2f cannot move the average cost from LKR %.2f to LKR %.2f: the price must lie beyond the target.", x, res.AvgCost, y)
		default:
			n := sharesToTarget(res.Shares, res.TotalCost, x, y, req.IncludeFees)
			c := n * x
			total := c + fees(c, req.IncludeFees)
			res.SharesToTarget = ptr(n)
			res.CostToTarget = ptr(r2(total))
			res.NewAvgCost = ptr(round((res.TotalCost+total)/(res.Shares+n), 4))
		}
	}
	return res, nil
}

// breakEven finds the sale price p with p×shares − sell fees = cost.
func breakEven(shares, cost float64, withFees bool) float64 {
	if !withFees {
		return cost / shares
	}
	lo, hi := cost/shares, cost/shares*1.1+1
	for k := 0; k < 200; k++ {
		mid := (lo + hi) / 2
		v := mid * shares
		if v-fees(v, true) < cost {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// sharesToTarget returns the whole number of shares at price x that brings
// the average cost (fees included when on) closest to target y without
// overshooting it.
func sharesToTarget(shares, cost, x, y float64, withFees bool) float64 {
	avg := func(n float64) float64 {
		c := n * x
		return (cost + c + fees(c, withFees)) / (shares + n)
	}
	down := y < cost/shares
	reached := func(n float64) bool {
		if down {
			return avg(n) <= y
		}
		return avg(n) >= y
	}
	hi := 1.0
	for !reached(hi) && hi < 1e12 {
		hi *= 2
	}
	if !reached(hi) {
		return hi
	}
	lo := 0.0
	for hi-lo > 1 {
		mid := math.Floor((lo + hi) / 2)
		if reached(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// DCA plan frequencies.
const (
	FreqWeekly  = "weekly"
	FreqMonthly = "monthly"
)

// DCARequest simulates investing a fixed amount on a schedule in one stock.
type DCARequest struct {
	Symbol      string  `json:"symbol"`
	Amount      float64 `json:"amount"`
	Frequency   string  `json:"frequency"`
	From        string  `json:"from"`
	IncludeFees bool    `json:"includeFees"`
}

// DCABuy is one scheduled purchase.
type DCABuy struct {
	Date       string  `json:"date"`
	Price      float64 `json:"price"`
	Shares     float64 `json:"shares"`
	Cost       float64 `json:"cost"`
	Fees       float64 `json:"fees"`
	CashCarry  float64 `json:"cashCarry"` // budget left over, carried to the next purchase
	TotalShare float64 `json:"totalShares"`
	AvgCost    float64 `json:"avgCost"`
}

// DCAPoint is the plan's value on one session.
type DCAPoint struct {
	Date     string  `json:"date"`
	Invested float64 `json:"invested"`
	Value    float64 `json:"value"`
	LumpSum  float64 `json:"lumpSum"`
}

// DCAResult summarises a historical DCA plan against a lump sum.
type DCAResult struct {
	Request       DCARequest `json:"request"`
	Buys          []DCABuy   `json:"buys"`
	Points        []DCAPoint `json:"points"`
	Invested      float64    `json:"invested"`
	Shares        float64    `json:"shares"`
	Cash          float64    `json:"cash"`
	AvgCost       float64    `json:"avgCost"`
	LastPrice     float64    `json:"lastPrice"`
	LastDate      string     `json:"lastDate"`
	Value         float64    `json:"value"` // shares × last price + cash
	ReturnPct     float64    `json:"returnPct"`
	LumpSumValue  float64    `json:"lumpSumValue"`
	LumpSumReturn float64    `json:"lumpSumReturnPct"`
	LumpSumShares float64    `json:"lumpSumShares"`
	Assumptions   []string   `json:"assumptions"`
}

// SimulateDCA buys whole shares worth Amount at the first stored close on or
// after each scheduled date (weekly or monthly from From), carrying unspent
// cash forward, and compares the result with investing the same total on the
// first purchase date. Closes must be split adjusted.
func SimulateDCA(req DCARequest, bars []Bar) (*DCAResult, error) {
	if req.Amount <= 0 {
		return nil, errors.New("amount must be positive")
	}
	if req.Frequency != FreqWeekly {
		req.Frequency = FreqMonthly
	}
	from, err := parseDay(req.From)
	if err != nil {
		return nil, errors.New("from must be a date (YYYY-MM-DD)")
	}
	var bs []Bar
	for _, b := range bars {
		if b.Close > 0 {
			bs = append(bs, b)
		}
	}
	if len(bs) == 0 {
		return nil, errors.New("no stored closes for this symbol")
	}
	lastBar := bs[len(bs)-1]
	if req.From > lastBar.Date {
		return nil, fmt.Errorf("the last stored close is %s, before the start date", lastBar.Date)
	}
	res := &DCAResult{Request: req, Buys: []DCABuy{}, Points: []DCAPoint{}, LastPrice: lastBar.Close, LastDate: lastBar.Date}
	var schedule []string
	for d := from; d.Format("2006-01-02") <= lastBar.Date; {
		schedule = append(schedule, d.Format("2006-01-02"))
		if req.Frequency == FreqWeekly {
			d = d.AddDate(0, 0, 7)
		} else {
			d = d.AddDate(0, 1, 0)
		}
		if len(schedule) > 600 {
			break
		}
	}
	buyOn := map[string]int{} // bar date → number of scheduled purchases landing on it
	for _, s := range schedule {
		i := sort.Search(len(bs), func(i int) bool { return bs[i].Date >= s })
		if i < len(bs) {
			buyOn[bs[i].Date]++
		}
	}
	cash, shares, cost := 0.0, 0.0, 0.0
	invested := 0.0
	var lumpShares, lumpCash float64
	lumpStarted := false
	totalPlanned := 0.0
	for _, n := range buyOn {
		totalPlanned += float64(n) * req.Amount
	}
	for _, b := range bs {
		if b.Date < req.From {
			continue
		}
		if k := buyOn[b.Date]; k > 0 {
			if !lumpStarted {
				lumpStarted = true
				lumpShares, lumpCash = buyWhole(totalPlanned, b.Close, req.IncludeFees)
			}
			budget := cash + float64(k)*req.Amount
			invested += float64(k) * req.Amount
			n, left := buyWhole(budget, b.Close, req.IncludeFees)
			c := n * b.Close
			f := fees(c, req.IncludeFees)
			shares += n
			cost += c + f
			cash = left
			buy := DCABuy{Date: b.Date, Price: b.Close, Shares: n, Cost: r2(c), Fees: f, CashCarry: r2(cash), TotalShare: shares}
			if shares > 0 {
				buy.AvgCost = round(cost/shares, 4)
			}
			res.Buys = append(res.Buys, buy)
		}
		if lumpStarted {
			res.Points = append(res.Points, DCAPoint{Date: b.Date, Invested: r2(invested), Value: r2(shares*b.Close + cash),
				LumpSum: r2(lumpShares*b.Close + lumpCash)})
		}
	}
	if len(res.Buys) == 0 {
		return nil, errors.New("no stored closes on or after the start date")
	}
	res.Invested, res.Shares, res.Cash = r2(invested), shares, r2(cash)
	if shares > 0 {
		res.AvgCost = round(cost/shares, 4)
	}
	res.Value = r2(shares*lastBar.Close + cash)
	res.ReturnPct = r2((res.Value/invested - 1) * 100)
	res.LumpSumShares = lumpShares
	res.LumpSumValue = r2(lumpShares*lastBar.Close + lumpCash)
	res.LumpSumReturn = r2((res.LumpSumValue/totalPlanned - 1) * 100)
	res.Assumptions = []string{
		fmt.Sprintf("LKR %.0f is invested %s from %s at the first stored close on or after each date (%d purchases to %s).", req.Amount, req.Frequency, req.From, len(res.Buys), lastBar.Date),
		"Only whole shares are bought; unspent money is carried to the next purchase and counted in the value at zero interest.",
		"Lump sum: the same total invested at the first purchase's close.",
		"Closes are adjusted for share splits with a known effective date. Dividends are not included, so both figures understate total return for dividend payers.",
	}
	if req.IncludeFees {
		res.Assumptions = append(res.Assumptions, "Buy fees follow the CSE schedule (1.12% a side up to LKR 100 Mn); the value is before sell-side fees.")
	}
	return res, nil
}

// buyWhole spends up to budget on whole shares at price, fees included.
func buyWhole(budget, price float64, withFees bool) (shares, left float64) {
	if price <= 0 || budget <= 0 {
		return 0, budget
	}
	fits := func(n float64) bool { return n*price+fees(n*price, withFees) <= budget+1e-9 }
	n := math.Floor(budget / price)
	if withFees {
		n = math.Floor(budget / (price * (1 + analytics.CSEFeePctRetail/100)))
	}
	for fits(n + 1) {
		n++
	}
	for n > 0 && !fits(n) {
		n--
	}
	c := n * price
	return n, budget - c - fees(c, withFees)
}

// DefaultDCAStart is one year before asOf.
func DefaultDCAStart(asOf time.Time) string { return asOf.AddDate(-1, 0, 0).Format("2006-01-02") }
