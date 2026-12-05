package quant

import (
	"fmt"
	"sort"
)

// Bar is one stored daily bar, split adjusted by the caller.
type Bar struct {
	Date     string  `json:"date"`
	Close    float64 `json:"close"`
	Turnover float64 `json:"turnover"` // close × volume in LKR (unadjusted)
}

// PriceSeries is the stored daily history of one symbol, oldest first.
type PriceSeries struct {
	Symbol string
	Bars   []Bar
}

// Coverage describes how much of the sample a symbol actually traded.
type Coverage struct {
	Symbol     string  `json:"symbol"`
	TradedDays int     `json:"tradedDays"` // sessions with a stored bar inside the sample
	Sessions   int     `json:"sessions"`   // sessions in the sample
	TradedPct  float64 `json:"tradedPct"`
	First      string  `json:"first,omitempty"`
	Last       string  `json:"last,omitempty"`
}

// Exclusion is a symbol left out of a calculation, with the reason.
type Exclusion struct {
	Symbol string `json:"symbol"`
	Reason string `json:"reason"`
}

// ReturnMatrix holds aligned daily simple returns: R[t][i] is symbol i's
// return from Dates[t-1]'s close to Dates[t]'s close (the first row is the
// return into the sample's second session). A session without a stored bar
// carries the last close forward, so its return is zero; Coverage reports how
// often that happened.
type ReturnMatrix struct {
	Symbols  []string    `json:"symbols"`
	Dates    []string    `json:"-"`
	R        [][]float64 `json:"-"`
	From     string      `json:"from,omitempty"`
	To       string      `json:"to,omitempty"`
	Coverage []Coverage  `json:"coverage"`
	Excluded []Exclusion `json:"excluded"`
}

// Observations is the number of daily returns in the matrix.
func (m ReturnMatrix) Observations() int { return len(m.R) }

// MinTradedDays is the fewest sessions with a stored bar a symbol needs inside
// a sample before its returns are used.
const MinTradedDays = 10

// AlignReturns builds a return matrix over calendar (ascending session dates,
// usually ASPI's stored closes) from from on. Symbols whose first stored
// close leaves fewer than minObs returns, or that traded on fewer than
// MinTradedDays sessions, are excluded with a reason; the sample starts at
// the latest first close among the rest so the matrix is rectangular.
func AlignReturns(series []PriceSeries, calendar []string, from string, minObs int) ReturnMatrix {
	out := ReturnMatrix{Symbols: []string{}, Coverage: []Coverage{}, Excluded: []Exclusion{}}
	var cal []string
	for _, d := range calendar {
		if d >= from {
			cal = append(cal, d)
		}
	}
	if len(cal) < 2 {
		for _, s := range series {
			out.Excluded = append(out.Excluded, Exclusion{s.Symbol, "no stored market calendar in the sample"})
		}
		return out
	}
	type filled struct {
		sym    string
		closes []float64 // per calendar session, 0 = no price yet
		traded []bool
		first  int
	}
	var keep []filled
	for _, s := range series {
		byDate := map[string]float64{}
		var before float64
		for _, b := range s.Bars {
			if b.Close <= 0 {
				continue
			}
			if b.Date < cal[0] {
				before = b.Close
				continue
			}
			byDate[b.Date] = b.Close
		}
		f := filled{sym: s.Symbol, closes: make([]float64, len(cal)), traded: make([]bool, len(cal)), first: -1}
		last := before
		tradedN := 0
		for i, d := range cal {
			if c, ok := byDate[d]; ok {
				last = c
				f.traded[i] = true
				tradedN++
			}
			f.closes[i] = last
			if last > 0 && f.first < 0 {
				f.first = i
			}
		}
		switch {
		case f.first < 0:
			out.Excluded = append(out.Excluded, Exclusion{s.Symbol, "no stored closes in the sample"})
		case tradedN < MinTradedDays:
			out.Excluded = append(out.Excluded, Exclusion{s.Symbol, fmt.Sprintf("traded on only %d of %d sessions in the sample (need %d)", tradedN, len(cal), MinTradedDays)})
		case len(cal)-1-f.first < minObs:
			out.Excluded = append(out.Excluded, Exclusion{s.Symbol, fmt.Sprintf("first stored close %s leaves %d daily returns (need %d)", cal[f.first], len(cal)-1-f.first, minObs)})
		default:
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		return out
	}
	start := 0
	for _, f := range keep {
		if f.first > start {
			start = f.first
		}
	}
	out.Dates = cal[start:]
	out.From, out.To = cal[start], cal[len(cal)-1]
	for _, f := range keep {
		out.Symbols = append(out.Symbols, f.sym)
		cv := Coverage{Symbol: f.sym, Sessions: len(cal) - start}
		for i := start; i < len(cal); i++ {
			if f.traded[i] {
				cv.TradedDays++
				if cv.First == "" {
					cv.First = cal[i]
				}
				cv.Last = cal[i]
			}
		}
		cv.TradedPct = r2(float64(cv.TradedDays) / float64(cv.Sessions) * 100)
		out.Coverage = append(out.Coverage, cv)
	}
	for t := start + 1; t < len(cal); t++ {
		row := make([]float64, len(keep))
		for i, f := range keep {
			row[i] = f.closes[t]/f.closes[t-1] - 1
		}
		out.R = append(out.R, row)
	}
	out.Dates = cal[start+1:]
	return out
}

// CloseOn returns the last close on or before date, and the date of that bar.
func CloseOn(bars []Bar, date string) (float64, string, bool) {
	i := sort.Search(len(bars), func(i int) bool { return bars[i].Date > date })
	for i--; i >= 0; i-- {
		if bars[i].Close > 0 {
			return bars[i].Close, bars[i].Date, true
		}
	}
	return 0, "", false
}

// AverageTurnover is the mean daily turnover (LKR) over the last n sessions
// of calendar up to and including asOf, counting sessions without a trade as
// zero turnover. It also returns the number of sessions averaged.
func AverageTurnover(bars []Bar, calendar []string, asOf string, n int) (float64, int) {
	end := sort.Search(len(calendar), func(i int) bool { return calendar[i] > asOf })
	startIdx := end - n
	if startIdx < 0 {
		startIdx = 0
	}
	window := calendar[startIdx:end]
	if len(window) == 0 {
		return 0, 0
	}
	set := map[string]float64{}
	for _, b := range bars {
		if b.Date >= window[0] && b.Date <= window[len(window)-1] {
			set[b.Date] = b.Turnover
		}
	}
	sum := 0.0
	for _, d := range window {
		sum += set[d]
	}
	return sum / float64(len(window)), len(window)
}
