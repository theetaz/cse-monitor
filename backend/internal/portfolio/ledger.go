// Package portfolio holds the pure portfolio calculations used by the API:
// ledger replay with corporate actions, valuation, value history, risk
// metrics, the Sri Lankan tax-year activity statement and broker file
// imports. Nothing here touches the database or the network.
package portfolio

import (
	"math"
	"sort"
	"strings"
)

// Trade sides.
const (
	SideBuy  = "BUY"
	SideSell = "SELL"
)

// Corporate action kinds (match portfolio_corporate_actions.kind).
const (
	KindCashDividend  = "cash_dividend"
	KindScripDividend = "scrip_dividend"
	KindSplit         = "split"
	KindBonus         = "bonus"
	KindRights        = "rights"
)

// Corporate action status values.
const (
	StatusApplied  = "applied"
	StatusReversed = "reversed"
)

// DefaultWHTPct is the Sri Lankan withholding tax on dividends paid by a
// resident company: 15 per cent, deducted at source as a final tax. Basis:
// Inland Revenue Act No. 24 of 2017 as amended (section 88(1A)(aa), in force
// from 1 January 2023, confirmed for the year of assessment 2025/26 by the
// Inland Revenue (Amendment) Act No. 2 of 2025); see the IRD tax chart
// https://www.ird.gov.lk/en/publications/SitePages/tax_chart_2526.aspx.
// It is a per-portfolio setting because exemptions and treaty rates exist.
const DefaultWHTPct = 15.0

// DefaultWHTSource is shown next to the default rate in the UI.
const DefaultWHTSource = "Inland Revenue Act No. 24 of 2017 s.88(1A)(aa) as amended; IRD tax chart 2025/26 (15% final WHT on dividends)"

// FeeRate is the estimate used for broker rows that carry no fee column:
// the standard CSE equity transaction cost (brokerage plus SEC, CSE, CDS and
// STL levies) of 1.12% of consideration.
const FeeRate = 0.0112

// Trade is one BUY or SELL in a portfolio ledger.
type Trade struct {
	ID     int64   `json:"id"`
	Date   string  `json:"date"` // YYYY-MM-DD
	Symbol string  `json:"symbol"`
	Side   string  `json:"side"`
	Shares float64 `json:"shares"`
	Price  float64 `json:"price"`
	Fees   float64 `json:"fees"`
	Source string  `json:"source,omitempty"`
	Note   string  `json:"note,omitempty"`
}

// Action is a corporate action with its terms. Amounts are not stored: the
// entitlement depends on the shares held before the ex date, which Replay
// computes from the ledger.
type Action struct {
	ID        int64    `json:"id"`
	Symbol    string   `json:"symbol"`
	Kind      string   `json:"kind"`
	ExDate    string   `json:"exDate"`
	PayDate   string   `json:"payDate,omitempty"`
	DPS       *float64 `json:"dps,omitempty"`
	RatioHeld *float64 `json:"ratioHeld,omitempty"` // scrip: shares held per new share
	Factor    *float64 `json:"factor,omitempty"`    // split/bonus: resulting shares per held; rights: new per held
	Price     *float64 `json:"price,omitempty"`     // scrip consideration / rights subscription price
	Shares    *float64 `json:"shares,omitempty"`    // rights: shares subscribed (nil = full entitlement)
	WHTPct    *float64 `json:"whtPct,omitempty"`    // override of the portfolio rate
	Status    string   `json:"status"`
	Auto      bool     `json:"auto"`
	SourceKey string   `json:"sourceKey,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// Entry is one ledger line after replay: a trade or a corporate action with
// the amounts it produced.
type Entry struct {
	Date      string  `json:"date"`
	Type      string  `json:"type"` // BUY | SELL | cash_dividend | scrip_dividend | split | bonus | rights
	Symbol    string  `json:"symbol"`
	TradeID   int64   `json:"tradeId,omitempty"`
	ActionID  int64   `json:"actionId,omitempty"`
	Status    string  `json:"status,omitempty"` // actions only
	Auto      bool    `json:"auto,omitempty"`
	Source    string  `json:"source,omitempty"`
	Note      string  `json:"note,omitempty"`
	PayDate   string  `json:"payDate,omitempty"`
	Pending   bool    `json:"pending,omitempty"` // dividend not yet paid at the as-of date
	Entitled  bool    `json:"entitled"`
	Before    float64 `json:"sharesBefore"`
	Delta     float64 `json:"sharesDelta"`
	After     float64 `json:"sharesAfter"`
	Price     float64 `json:"price,omitempty"`
	Gross     float64 `json:"gross"`
	Fees      float64 `json:"fees,omitempty"`
	WHTPct    float64 `json:"whtPct,omitempty"`
	WHT       float64 `json:"wht,omitempty"`
	Net       float64 `json:"net"`       // cash to (+) or from (-) the investor
	CostDelta float64 `json:"costDelta"` // change in cost basis
	Realised  float64 `json:"realised,omitempty"`
	Warning   string  `json:"warning,omitempty"`
}

// Position is the replayed state of one symbol.
type Position struct {
	Symbol           string  `json:"symbol"`
	Shares           float64 `json:"shares"`
	Cost             float64 `json:"cost"` // cost basis of the open shares, fees included
	AvgCost          float64 `json:"avgCost"`
	Realised         float64 `json:"realised"`
	Dividends        float64 `json:"dividends"` // net cash dividends paid
	DividendsPending float64 `json:"dividendsPending"`
	ScripValue       float64 `json:"scripValue"`
	WHT              float64 `json:"wht"`
	Fees             float64 `json:"fees"`
	Bought           float64 `json:"bought"`   // gross consideration of buys and rights subscriptions
	Invested         float64 `json:"invested"` // cash paid in: buy consideration plus buy fees, and rights
	Sold             float64 `json:"sold"`
	FirstDate        string  `json:"firstDate"`
	LastDate         string  `json:"lastDate"`
}

// Result is a full ledger replay.
type Result struct {
	Entries   []Entry              `json:"entries"`
	Positions map[string]*Position `json:"-"`
	Warnings  []string             `json:"warnings,omitempty"`
}

// item is one dated ledger event during replay.
type item struct {
	date   string
	rank   int // same-day order: corporate actions (by kind) before trades
	seq    int
	trade  *Trade
	action *Action
}

func actionRank(kind string) int {
	switch kind {
	case KindCashDividend:
		return 0
	case KindScripDividend:
		return 1
	case KindRights:
		return 2
	case KindBonus:
		return 3
	case KindSplit:
		return 4
	}
	return 5
}

// orderItems merges trades and actions into replay order. Entitlement to a
// corporate action is fixed by the shares held before its ex date, and a
// split takes effect on its effective date, so actions dated D apply before
// trades dated D. Trades on one day keep their input order.
func orderItems(trades []Trade, actions []Action) []item {
	items := make([]item, 0, len(trades)+len(actions))
	for i := range actions {
		items = append(items, item{date: actions[i].ExDate, rank: actionRank(actions[i].Kind), seq: i, action: &actions[i]})
	}
	for i := range trades {
		items = append(items, item{date: trades[i].Date, rank: 10, seq: i, trade: &trades[i]})
	}
	sort.SliceStable(items, func(a, b int) bool {
		if items[a].date != items[b].date {
			return items[a].date < items[b].date
		}
		if items[a].rank != items[b].rank {
			return items[a].rank < items[b].rank
		}
		return items[a].seq < items[b].seq
	})
	return items
}

// book is the mutable replay state.
type book struct {
	asOf       string
	defaultWHT float64
	pos        map[string]*Position
	warnings   []string
}

func newBook(asOf string, defaultWHT float64) *book {
	return &book{asOf: asOf, defaultWHT: defaultWHT, pos: map[string]*Position{}}
}

func (b *book) position(sym, date string) *Position {
	p := b.pos[sym]
	if p == nil {
		p = &Position{Symbol: sym, FirstDate: date}
		b.pos[sym] = p
	}
	p.LastDate = date
	return p
}

const eps = 1e-6

func floorShares(v float64) float64 { return math.Floor(v + 1e-9) }

func (b *book) applyTrade(t Trade) Entry {
	sym := strings.ToUpper(t.Symbol)
	p := b.position(sym, t.Date)
	e := Entry{Date: t.Date, Type: t.Side, Symbol: sym, TradeID: t.ID, Source: t.Source, Note: t.Note,
		Entitled: true, Before: p.Shares, Price: t.Price, Fees: t.Fees}
	gross := t.Shares * t.Price
	switch t.Side {
	case SideBuy:
		p.Shares += t.Shares
		p.Cost += gross + t.Fees
		p.Fees += t.Fees
		p.Bought += gross
		p.Invested += gross + t.Fees
		e.Delta = t.Shares
		e.Gross = gross
		e.Net = -(gross + t.Fees)
		e.CostDelta = gross + t.Fees
	case SideSell:
		sold := t.Shares
		if sold > p.Shares+eps {
			e.Warning = "sell exceeds shares held; only the held shares were sold"
			b.warnings = append(b.warnings, t.Date+" "+sym+": "+e.Warning)
			sold = p.Shares
		}
		avg := 0.0
		if p.Shares > eps {
			avg = p.Cost / p.Shares
		}
		// Fees scale with the shares actually sold.
		fees := t.Fees
		if t.Shares > 0 && sold < t.Shares {
			fees = t.Fees * sold / t.Shares
		}
		proceeds := sold*t.Price - fees
		realised := proceeds - sold*avg
		p.Shares -= sold
		p.Cost -= sold * avg
		if p.Shares < eps {
			p.Shares, p.Cost = 0, 0
		}
		p.Realised += realised
		p.Fees += fees
		p.Sold += sold * t.Price
		e.Delta = -sold
		e.Gross = sold * t.Price
		e.Fees = fees
		e.Net = proceeds
		e.CostDelta = -sold * avg
		e.Realised = realised
	}
	e.After = p.Shares
	return e
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func (b *book) applyAction(a Action) Entry {
	sym := strings.ToUpper(a.Symbol)
	p := b.position(sym, a.ExDate)
	held := p.Shares
	e := Entry{Date: a.ExDate, Type: a.Kind, Symbol: sym, ActionID: a.ID, Status: a.Status, Auto: a.Auto,
		Note: a.Note, PayDate: a.PayDate, Before: held, After: held}
	if a.Status == StatusReversed {
		return e
	}
	switch a.Kind {
	case KindCashDividend:
		dps := val(a.DPS)
		e.Entitled = held > eps && dps > 0
		if !e.Entitled {
			return e
		}
		rate := b.defaultWHT
		if a.WHTPct != nil {
			rate = *a.WHTPct
		}
		e.Price = dps
		e.Gross = held * dps
		e.WHTPct = rate
		e.WHT = e.Gross * rate / 100
		e.Net = e.Gross - e.WHT
		pay := a.PayDate
		if pay == "" {
			pay = a.ExDate
		}
		e.Pending = b.asOf != "" && pay > b.asOf
		if e.Pending {
			p.DividendsPending += e.Net
		} else {
			p.Dividends += e.Net
		}
		p.WHT += e.WHT
	case KindScripDividend:
		ratio := val(a.RatioHeld)
		e.Entitled = held > eps && ratio > 0
		if !e.Entitled {
			return e
		}
		newShares := floorShares(held / ratio)
		price := val(a.Price)
		e.Price = price
		e.Delta = newShares
		e.Gross = newShares * price
		e.CostDelta = e.Gross
		p.Shares += newShares
		p.Cost += e.Gross
		p.ScripValue += e.Gross
		if newShares == 0 {
			e.Warning = "holding too small for one scrip share; fractions are settled in cash by the company"
		}
	case KindSplit, KindBonus:
		f := val(a.Factor)
		e.Entitled = held > eps && f > 0
		if !e.Entitled {
			return e
		}
		after := floorShares(held * f)
		e.Delta = after - held
		p.Shares = after
		if p.Shares < eps {
			p.Shares, p.Cost = 0, 0
		}
	case KindRights:
		price := val(a.Price)
		var subscribed float64
		if a.Shares != nil {
			subscribed = *a.Shares
		} else {
			subscribed = floorShares(held * val(a.Factor))
		}
		e.Entitled = subscribed > 0
		if !e.Entitled {
			return e
		}
		e.Price = price
		e.Delta = subscribed
		e.Gross = subscribed * price
		e.Net = -e.Gross
		e.CostDelta = e.Gross
		p.Shares += subscribed
		p.Cost += e.Gross
		p.Bought += e.Gross
		p.Invested += e.Gross
	}
	e.After = p.Shares
	return e
}

func (b *book) apply(it item) Entry {
	if it.trade != nil {
		return b.applyTrade(*it.trade)
	}
	return b.applyAction(*it.action)
}

func (b *book) finish() {
	for _, p := range b.pos {
		if p.Shares > eps {
			p.AvgCost = p.Cost / p.Shares
		} else {
			p.Shares, p.Cost, p.AvgCost = 0, 0, 0
		}
	}
}

// Replay applies trades and corporate actions in date order. asOf (ISO date)
// separates paid from pending dividends; defaultWHT is the portfolio's
// dividend withholding rate in per cent.
func Replay(trades []Trade, actions []Action, asOf string, defaultWHT float64) Result {
	b := newBook(asOf, defaultWHT)
	items := orderItems(trades, actions)
	entries := make([]Entry, 0, len(items))
	for _, it := range items {
		entries = append(entries, b.apply(it))
	}
	b.finish()
	return Result{Entries: entries, Positions: b.pos, Warnings: b.warnings}
}

// SharesHeldBefore returns the shares of symbol held before date (exclusive),
// replaying only trades and applied actions dated earlier. It decides
// whether a corporate action creates an entitlement.
func SharesHeldBefore(trades []Trade, actions []Action, symbol, date string) float64 {
	var ts []Trade
	for _, t := range trades {
		if t.Date < date && strings.EqualFold(t.Symbol, symbol) {
			ts = append(ts, t)
		}
	}
	var as []Action
	for _, a := range actions {
		if a.ExDate < date && strings.EqualFold(a.Symbol, symbol) {
			as = append(as, a)
		}
	}
	r := Replay(ts, as, "", 0)
	if p := r.Positions[strings.ToUpper(symbol)]; p != nil {
		return p.Shares
	}
	return 0
}

// Round2 rounds to two decimals (LKR cents).
func Round2(v float64) float64 { return math.Round(v*100) / 100 }
