package portfolio

import (
	"sort"
)

// Quote is the market data Valuate needs for one symbol.
type Quote struct {
	OK           bool
	Price        float64
	Change       float64 // today's change per share
	Name         string
	Sector       string
	SectorSource string
	// Source describes the price when it is not the live last traded price,
	// for example "close 2026-12-04".
	Source string
}

// Holding is one valued position.
type Holding struct {
	Symbol           string   `json:"symbol"`
	Name             string   `json:"name,omitempty"`
	Sector           string   `json:"sector,omitempty"`
	SectorSource     string   `json:"sectorSource,omitempty"`
	Shares           float64  `json:"shares"`
	AvgCost          float64  `json:"avgCost"`
	Cost             float64  `json:"cost"`
	Price            *float64 `json:"price"` // nil when no market price is known
	MarketValue      float64  `json:"marketValue"`
	Unrealised       float64  `json:"unrealised"`
	UnrealisedPct    *float64 `json:"unrealisedPct"`
	DayChange        float64  `json:"dayChange"`
	Realised         float64  `json:"realised"`
	Dividends        float64  `json:"dividends"`
	DividendsPending float64  `json:"dividendsPending"`
	ScripValue       float64  `json:"scripValue"`
	WHT              float64  `json:"wht"`
	Fees             float64  `json:"fees"`
	Invested         float64  `json:"invested"`
	TotalReturn      float64  `json:"totalReturn"`
	Weight           *float64 `json:"weight"` // share of portfolio market value, per cent
	FirstDate        string   `json:"firstDate"`
	PriceMissing     bool     `json:"priceMissing,omitempty"`
	PriceSource      string   `json:"priceSource,omitempty"`
}

// Totals sums a portfolio.
type Totals struct {
	MarketValue      float64  `json:"marketValue"`
	Cost             float64  `json:"cost"`
	Unrealised       float64  `json:"unrealised"`
	UnrealisedPct    *float64 `json:"unrealisedPct"`
	Realised         float64  `json:"realised"`
	Dividends        float64  `json:"dividends"`
	DividendsPending float64  `json:"dividendsPending"`
	ScripValue       float64  `json:"scripValue"`
	WHT              float64  `json:"wht"`
	Fees             float64  `json:"fees"`
	Invested         float64  `json:"invested"`
	DayChange        float64  `json:"dayChange"`
	TotalReturn      float64  `json:"totalReturn"`
	TotalReturnPct   *float64 `json:"totalReturnPct"` // total return / cash invested
	OpenPositions    int      `json:"openPositions"`
	MissingPrices    int      `json:"missingPrices"`
}

// Summary is a valued portfolio: open holdings, closed positions (realised
// P&L or dividends only) and totals.
type Summary struct {
	Holdings []Holding `json:"holdings"`
	Closed   []Holding `json:"closed"`
	Totals   Totals    `json:"totals"`
}

func pct(num, den float64) *float64 {
	if den <= 0 {
		return nil
	}
	v := Round2(num / den * 100)
	return &v
}

// Valuate marks replayed positions to market. A position without a known
// price is valued at cost (unrealised 0) and flagged, never at an invented
// price. Total return = unrealised + realised + net dividends (paid or
// pending) + scrip shares are already in market value.
func Valuate(res Result, quote func(symbol string) Quote) Summary {
	var s Summary
	for _, p := range res.Positions {
		q := quote(p.Symbol)
		h := Holding{
			Symbol: p.Symbol, Name: q.Name, Sector: q.Sector, SectorSource: q.SectorSource,
			Shares: p.Shares, AvgCost: Round2(p.AvgCost), Cost: Round2(p.Cost),
			Realised: Round2(p.Realised), Dividends: Round2(p.Dividends), DividendsPending: Round2(p.DividendsPending),
			ScripValue: Round2(p.ScripValue), WHT: Round2(p.WHT), Fees: Round2(p.Fees), Invested: Round2(p.Invested),
			FirstDate: p.FirstDate,
		}
		if p.Shares > eps {
			if q.OK && q.Price > 0 {
				price := q.Price
				h.Price = &price
				h.PriceSource = q.Source
				h.MarketValue = Round2(p.Shares * price)
				h.DayChange = Round2(p.Shares * q.Change)
			} else {
				h.MarketValue = Round2(p.Cost)
				h.PriceMissing = true
				s.Totals.MissingPrices++
			}
			h.Unrealised = Round2(h.MarketValue - p.Cost)
			h.UnrealisedPct = pct(h.Unrealised, p.Cost)
		}
		h.TotalReturn = Round2(h.Unrealised + p.Realised + p.Dividends + p.DividendsPending)
		if p.Shares > eps {
			s.Holdings = append(s.Holdings, h)
		} else {
			s.Closed = append(s.Closed, h)
		}
		t := &s.Totals
		t.MarketValue += h.MarketValue
		t.Cost += p.Cost
		t.Unrealised += h.Unrealised
		t.Realised += p.Realised
		t.Dividends += p.Dividends
		t.DividendsPending += p.DividendsPending
		t.ScripValue += p.ScripValue
		t.WHT += p.WHT
		t.Fees += p.Fees
		t.Invested += p.Invested
		t.DayChange += h.DayChange
	}
	t := &s.Totals
	for i := range s.Holdings {
		s.Holdings[i].Weight = pct(s.Holdings[i].MarketValue, t.MarketValue)
	}
	t.OpenPositions = len(s.Holdings)
	t.TotalReturn = Round2(t.Unrealised + t.Realised + t.Dividends + t.DividendsPending)
	t.TotalReturnPct = pct(t.TotalReturn, t.Invested)
	t.UnrealisedPct = pct(t.Unrealised, t.Cost)
	for _, f := range []*float64{&t.MarketValue, &t.Cost, &t.Unrealised, &t.Realised, &t.Dividends, &t.DividendsPending, &t.ScripValue, &t.WHT, &t.Fees, &t.Invested, &t.DayChange} {
		*f = Round2(*f)
	}
	sort.Slice(s.Holdings, func(i, j int) bool { return s.Holdings[i].MarketValue > s.Holdings[j].MarketValue })
	sort.Slice(s.Closed, func(i, j int) bool { return s.Closed[i].Symbol < s.Closed[j].Symbol })
	if s.Holdings == nil {
		s.Holdings = []Holding{}
	}
	if s.Closed == nil {
		s.Closed = []Holding{}
	}
	return s
}

// Slice is one allocation bucket.
type Slice struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	MarketValue float64 `json:"marketValue"`
	Weight      float64 `json:"weight"` // per cent
	Count       int     `json:"count"`
	Unrealised  float64 `json:"unrealised"`
}

// Allocation groups open holdings by symbol and by sector. Holdings with no
// sector fall in "Unclassified". officialOnly lists the sectors that came
// from the CSE company profile (others are flagged by the caller).
func Allocation(holdings []Holding) (byStock, bySector []Slice) {
	total := 0.0
	for _, h := range holdings {
		total += h.MarketValue
	}
	if total <= 0 {
		return []Slice{}, []Slice{}
	}
	sec := map[string]*Slice{}
	for _, h := range holdings {
		byStock = append(byStock, Slice{Key: h.Symbol, Label: h.Name, MarketValue: h.MarketValue,
			Weight: Round2(h.MarketValue / total * 100), Count: 1, Unrealised: h.Unrealised})
		name := h.Sector
		if name == "" {
			name = "Unclassified"
		}
		s := sec[name]
		if s == nil {
			s = &Slice{Key: name, Label: name}
			sec[name] = s
		}
		s.MarketValue += h.MarketValue
		s.Unrealised += h.Unrealised
		s.Count++
	}
	for _, s := range sec {
		s.MarketValue = Round2(s.MarketValue)
		s.Unrealised = Round2(s.Unrealised)
		s.Weight = Round2(s.MarketValue / total * 100)
		bySector = append(bySector, *s)
	}
	sort.Slice(byStock, func(i, j int) bool { return byStock[i].MarketValue > byStock[j].MarketValue })
	sort.Slice(bySector, func(i, j int) bool { return bySector[i].MarketValue > bySector[j].MarketValue })
	return byStock, bySector
}
