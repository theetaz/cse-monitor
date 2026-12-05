package quant

import (
	"fmt"
	"sort"
	"time"
)

// Basket weighting schemes and rebalancing frequencies.
const (
	WeightEqual  = "equal"
	WeightMcap   = "mcap"
	WeightFloat  = "float"
	RebalNone    = "none"
	RebalMonthly = "monthly"
	RebalQuarter = "quarterly"

	BasketBase       = 1000.0
	BasketMaxMembers = 60
)

// BasketMember is one constituent with the data its weight needs.
type BasketMember struct {
	Symbol   string
	Shares   float64  // shares in issue (for market-cap weights)
	FloatPct *float64 // free float, per cent (for free-float weights)
	FloatSrc string
}

// BasketSpec defines how a basket index is computed.
type BasketSpec struct {
	Weighting string `json:"weighting"`
	Rebalance string `json:"rebalance"`
	BaseDate  string `json:"baseDate,omitempty"` // first session; empty = first stored session
}

// BasketPoint is one daily index value.
type BasketPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// BasketConstituent is a member's current state in the index.
type BasketConstituent struct {
	Symbol       string   `json:"symbol"`
	WeightPct    float64  `json:"weightPct"` // weight at the last session
	ReturnPct    *float64 `json:"returnPct"` // price change since it joined
	IncludedFrom string   `json:"includedFrom,omitempty"`
	FloatPct     *float64 `json:"floatPct,omitempty"`
	Basis        string   `json:"basis,omitempty"`
}

// BasketResult is a computed custom index.
type BasketResult struct {
	Spec         BasketSpec          `json:"spec"`
	Base         float64             `json:"base"`
	BaseDate     string              `json:"baseDate,omitempty"`
	To           string              `json:"to,omitempty"`
	Last         float64             `json:"last"`
	ChangePct    float64             `json:"changePct"`
	Points       []BasketPoint       `json:"points"`
	Constituents []BasketConstituent `json:"constituents"`
	Excluded     []Exclusion         `json:"excluded"`
	Rebalances   int                 `json:"rebalances"`
	Notes        []string            `json:"notes"`
}

// NormalizeBasketSpec fills defaults.
func NormalizeBasketSpec(s BasketSpec) BasketSpec {
	switch s.Weighting {
	case WeightEqual, WeightMcap, WeightFloat:
	default:
		s.Weighting = WeightEqual
	}
	switch s.Rebalance {
	case RebalNone, RebalMonthly, RebalQuarter:
	default:
		if s.Weighting == WeightEqual {
			s.Rebalance = RebalQuarter
		} else {
			s.Rebalance = RebalNone
		}
	}
	return s
}

// ComputeBasket builds a daily price index of the members, 1000 on the base
// session. The index holds index units of each member: on the base date and
// at every rebalance the units are reset to the target weights (equal, market
// cap = shares in issue × price, or free-float cap = market cap × free-float
// share); between rebalances the weights drift with prices. A member without
// a stored price on the base date joins on its first stored close, at which
// point all members are reweighted. Untraded sessions carry the last close
// forward. Closes must be split adjusted; dividends are not reinvested.
func ComputeBasket(spec BasketSpec, members []BasketMember, bars map[string][]Bar, calendar []string) BasketResult {
	spec = NormalizeBasketSpec(spec)
	res := BasketResult{Spec: spec, Base: BasketBase, Points: []BasketPoint{}, Constituents: []BasketConstituent{}, Excluded: []Exclusion{}}
	var cal []string
	for _, d := range calendar {
		if spec.BaseDate == "" || d >= spec.BaseDate {
			cal = append(cal, d)
		}
	}
	if len(cal) == 0 {
		res.Notes = append(res.Notes, "No stored market sessions on or after the base date.")
		return res
	}
	type mem struct {
		BasketMember
		closes []float64
		units  float64
		joined int
		price0 float64
		active bool
	}
	var ms []*mem
	floatFallback := 0
	for _, m := range members {
		if spec.Weighting != WeightEqual && m.Shares <= 0 {
			res.Excluded = append(res.Excluded, Exclusion{m.Symbol, "shares in issue not known, so it cannot be cap weighted"})
			continue
		}
		b := bars[m.Symbol]
		x := &mem{BasketMember: m, closes: make([]float64, len(cal)), joined: -1}
		byDate := map[string]float64{}
		last := 0.0
		for _, bar := range b {
			if bar.Close <= 0 {
				continue
			}
			if bar.Date < cal[0] {
				last = bar.Close
			} else {
				byDate[bar.Date] = bar.Close
			}
		}
		for i, d := range cal {
			if c, ok := byDate[d]; ok {
				last = c
			}
			x.closes[i] = last
		}
		if last == 0 {
			res.Excluded = append(res.Excluded, Exclusion{m.Symbol, "no stored closes on or after the base date"})
			continue
		}
		if spec.Weighting == WeightFloat && m.FloatPct == nil {
			floatFallback++
		}
		ms = append(ms, x)
	}
	if len(ms) == 0 {
		res.Notes = append(res.Notes, "No member has stored prices to build the index from.")
		return res
	}
	if floatFallback > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d member(s) have no free-float figure and are weighted by full market cap.", floatFallback))
	}
	weightOf := func(x *mem, price float64) float64 {
		switch spec.Weighting {
		case WeightMcap:
			return x.Shares * price
		case WeightFloat:
			f := 100.0
			if x.FloatPct != nil && *x.FloatPct > 0 {
				f = *x.FloatPct
			}
			return x.Shares * f / 100 * price
		}
		return 1
	}
	reweight := func(t int, level float64) {
		total := 0.0
		for _, x := range ms {
			if x.active {
				total += weightOf(x, x.closes[t])
			}
		}
		for _, x := range ms {
			if x.active && total > 0 && x.closes[t] > 0 {
				x.units = weightOf(x, x.closes[t]) / total * level / x.closes[t]
			}
		}
	}
	level := BasketBase
	for t := range cal {
		if t > 0 {
			v := 0.0
			for _, x := range ms {
				if x.active {
					v += x.units * x.closes[t]
				}
			}
			level = v
		}
		joined := false
		for _, x := range ms {
			if !x.active && x.closes[t] > 0 {
				x.active, x.joined, x.price0 = true, t, x.closes[t]
				joined = true
			}
		}
		rebal := t > 0 && spec.Rebalance != RebalNone && periodChanged(cal[t-1], cal[t], spec.Rebalance)
		if t == 0 || joined || rebal {
			reweight(t, level)
			if t > 0 {
				res.Rebalances++
			}
		}
		res.Points = append(res.Points, BasketPoint{Date: cal[t], Value: r2(level)})
	}
	last := len(cal) - 1
	res.BaseDate, res.To, res.Last = cal[0], cal[last], r2(level)
	res.ChangePct = r2((level/BasketBase - 1) * 100)
	for _, x := range ms {
		c := BasketConstituent{Symbol: x.Symbol, IncludedFrom: cal[x.joined], FloatPct: x.FloatPct, Basis: x.FloatSrc}
		if level > 0 {
			c.WeightPct = r2(x.units * x.closes[last] / level * 100)
		}
		if x.price0 > 0 {
			c.ReturnPct = ptr(r2((x.closes[last]/x.price0 - 1) * 100))
		}
		res.Constituents = append(res.Constituents, c)
	}
	sort.SliceStable(res.Constituents, func(a, b int) bool { return res.Constituents[a].WeightPct > res.Constituents[b].WeightPct })
	switch spec.Weighting {
	case WeightEqual:
		res.Notes = append(res.Notes, "Equal weight: every member gets the same weight at each rebalance.")
	case WeightMcap:
		res.Notes = append(res.Notes, "Market-cap weight: today's shares in issue × each day's split-adjusted close.")
	case WeightFloat:
		res.Notes = append(res.Notes, "Free-float weight: market cap × the free-float share from the ownership data (a filing figure when one is parsed, otherwise the top-20 shareholder proxy).")
	}
	if spec.Rebalance != RebalNone {
		res.Notes = append(res.Notes, fmt.Sprintf("Rebalanced to target weights at the first session of each %s (%d rebalances, including members joining).", map[string]string{RebalMonthly: "month", RebalQuarter: "quarter"}[spec.Rebalance], res.Rebalances))
	}
	res.Notes = append(res.Notes, "Price index from stored daily closes adjusted for share splits; dividends are not reinvested and untraded sessions carry the last close.")
	return res
}

func parseDay(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

func periodChanged(prev, cur, freq string) bool {
	a, err1 := parseDay(prev)
	b, err2 := parseDay(cur)
	if err1 != nil || err2 != nil {
		return false
	}
	if freq == RebalMonthly {
		return a.Year() != b.Year() || a.Month() != b.Month()
	}
	return a.Year() != b.Year() || (int(a.Month())-1)/3 != (int(b.Month())-1)/3
}
