package portfolio

import (
	"sort"
	"strings"
)

// HistoryPoint is the portfolio state at the close of one trading day.
type HistoryPoint struct {
	Date        string  `json:"date"`
	MarketValue float64 `json:"marketValue"`
	Cost        float64 `json:"cost"`      // cost basis of open shares
	Realised    float64 `json:"realised"`  // cumulative
	Dividends   float64 `json:"dividends"` // cumulative net cash dividends, accrued at the ex date
	Invested    float64 `json:"invested"`  // cumulative cash paid in
	TotalPnL    float64 `json:"totalPnl"`  // unrealised + realised + dividends
	ReturnPct   float64 `json:"returnPct"` // total P&L / cash invested
	Flow        float64 `json:"flow"`      // net cash into the holdings that day (buys - sale proceeds)
	Income      float64 `json:"income"`    // net cash dividends that day
	// StalePrices counts held symbols valued at a price older than the day
	// (last close carried forward, or the last trade price when no candle
	// exists yet).
	StalePrices int `json:"stalePrices,omitempty"`
}

// History values the ledger at each date in dates (ascending trading days)
// using daily closes (symbol -> date -> close). It starts at the first
// ledger date: with no trades it returns nothing, never a back-projection
// of current holdings. Corporate actions apply on their ex date; closes are
// expected to be as traded (not split-adjusted), matching the share count
// before and after a split.
func History(trades []Trade, actions []Action, dates []string, closes map[string]map[string]float64, defaultWHT float64) []HistoryPoint {
	if len(trades) == 0 {
		return []HistoryPoint{}
	}
	items := orderItems(trades, actions)
	first := items[0].date
	b := newBook("", defaultWHT)
	last := map[string]float64{}
	idx := 0
	var realised, dividends, invested float64
	out := make([]HistoryPoint, 0, len(dates))
	sorted := append([]string(nil), dates...)
	sort.Strings(sorted)
	for _, d := range sorted {
		if d < first {
			continue
		}
		var flow, income float64
		for idx < len(items) && items[idx].date <= d {
			e := b.apply(items[idx])
			if t := items[idx].trade; t != nil {
				last[strings.ToUpper(t.Symbol)] = t.Price // seed until a close exists
			}
			idx++
			switch e.Type {
			case SideBuy, SideSell, KindRights:
				flow += -e.Net
				if e.Net < 0 {
					invested += -e.Net
				}
				realised += e.Realised
			case KindCashDividend:
				income += e.Net
				dividends += e.Net
			}
		}
		var mv, cost float64
		stale := 0
		for sym, p := range b.pos {
			if p.Shares <= eps {
				continue
			}
			if c, ok := closes[sym][d]; ok && c > 0 {
				last[sym] = c
			} else {
				stale++
			}
			mv += p.Shares * last[sym]
			cost += p.Cost
		}
		pnl := mv - cost + realised + dividends
		ret := 0.0
		if invested > 0 {
			ret = pnl / invested * 100
		}
		out = append(out, HistoryPoint{
			Date: d, MarketValue: Round2(mv), Cost: Round2(cost), Realised: Round2(realised),
			Dividends: Round2(dividends), Invested: Round2(invested), TotalPnL: Round2(pnl),
			ReturnPct: Round2(ret), Flow: Round2(flow), Income: Round2(income), StalePrices: stale,
		})
	}
	return out
}
