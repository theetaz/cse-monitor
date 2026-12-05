package holders

import (
	"math"
	"sort"
)

// Position is a holder's stake in one company as printed in one dated Top-20 table. Shares 0
// means the table for that date exists but the holder is not in it (left the top 20; the true
// holding is unknown and below the 20th-largest).
type Position struct {
	AsOf   string // YYYY-MM-DD period end of the table
	Shares int64
}

// Bar is one daily close.
type Bar struct {
	Date  string
	Close float64
}

// TrajectoryPoint is the estimated value of a holder's known positions on one trading day.
type TrajectoryPoint struct {
	Date      string  `json:"date"`
	ValueLKR  float64 `json:"valueLkr"`
	ReturnPct float64 `json:"returnPct"` // time-weighted price return since the first point
	Companies int     `json:"companies"` // companies with a known non-zero holding on this date
}

// TrajectoryBasis describes how Trajectory values a holder.
const TrajectoryBasis = "Each day values the holdings printed in the latest top-20 table dated on or before that day (shares are not carried back before a company's first stored table). The return is time-weighted from daily price moves of the holdings known the day before, so changes in holdings do not count as gains; single-day moves over 40% are treated as corporate actions and skipped."

// corporateActionMove is the daily price move treated as a split, bonus or rights adjustment
// rather than a market move (CSE price bands are far tighter).
const corporateActionMove = 0.40

// Trajectory values a holder's dated positions day by day from `from` (YYYY-MM-DD) using daily
// closes. positions and closes are keyed by symbol; positions need not be sorted. It returns the
// series and the cumulative time-weighted return in percent (nil when fewer than two points).
func Trajectory(positions map[string][]Position, closes map[string][]Bar, from string) ([]TrajectoryPoint, *float64) {
	pos := map[string][]Position{}
	for sym, ps := range positions {
		cp := append([]Position(nil), ps...)
		sort.Slice(cp, func(i, j int) bool { return cp[i].AsOf < cp[j].AsOf })
		pos[sym] = cp
	}
	dateSet := map[string]bool{}
	px := map[string]map[string]float64{}
	for sym, bars := range closes {
		if _, ok := pos[sym]; !ok {
			continue
		}
		m := map[string]float64{}
		for _, b := range bars {
			if b.Close > 0 && b.Date >= from {
				m[b.Date] = b.Close
				dateSet[b.Date] = true
			}
		}
		// The last close before `from` seeds the carried price.
		for _, b := range bars {
			if b.Close > 0 && b.Date < from {
				m[""] = b.Close
			}
		}
		px[sym] = m
	}
	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	held := func(sym, d string) (int64, bool) {
		ps := pos[sym]
		i := sort.Search(len(ps), func(i int) bool { return ps[i].AsOf > d }) - 1
		if i < 0 {
			return 0, false
		}
		return ps[i].Shares, true
	}

	syms := make([]string, 0, len(px))
	for s := range px {
		syms = append(syms, s)
	}
	sort.Strings(syms)

	last := map[string]float64{}
	for _, s := range syms {
		if p := px[s][""]; p > 0 {
			last[s] = p
		}
	}
	var out []TrajectoryPoint
	cum := 1.0
	prevDate := ""
	for _, d := range dates {
		prevPx := map[string]float64{}
		for _, s := range syms {
			prevPx[s] = last[s]
			if p, ok := px[s][d]; ok {
				last[s] = p
			}
		}
		// Daily return on the holdings known at the previous point.
		if prevDate != "" {
			num, den := 0.0, 0.0
			for _, s := range syms {
				sh, ok := held(s, prevDate)
				if !ok || sh <= 0 || prevPx[s] <= 0 || last[s] <= 0 {
					continue
				}
				move := last[s]/prevPx[s] - 1
				if math.Abs(move) > corporateActionMove {
					continue
				}
				num += float64(sh) * (last[s] - prevPx[s])
				den += float64(sh) * prevPx[s]
			}
			if den > 0 {
				cum *= 1 + num/den
			}
		}
		val := 0.0
		n := 0
		for _, s := range syms {
			sh, ok := held(s, d)
			if !ok || sh <= 0 || last[s] <= 0 {
				continue
			}
			val += float64(sh) * last[s]
			n++
		}
		if n == 0 {
			continue // nothing known yet
		}
		out = append(out, TrajectoryPoint{Date: d, ValueLKR: math.Round(val), ReturnPct: round2((cum - 1) * 100), Companies: n})
		prevDate = d
	}
	if len(out) < 2 {
		return out, nil
	}
	g := out[len(out)-1].ReturnPct
	return out, &g
}

// ValueAt returns the value of positions known on date d using the last close on or before d,
// and the number of companies valued.
func ValueAt(positions map[string][]Position, closes map[string][]Bar, d string) (float64, int) {
	val := 0.0
	n := 0
	for sym, ps := range positions {
		asOf := ""
		var sh int64
		for _, p := range ps {
			if p.AsOf <= d && p.AsOf > asOf {
				asOf, sh = p.AsOf, p.Shares
			}
		}
		if asOf == "" || sh <= 0 {
			continue
		}
		price, pd := 0.0, ""
		for _, b := range closes[sym] {
			if b.Date <= d && b.Date > pd && b.Close > 0 {
				price, pd = b.Close, b.Date
			}
		}
		if price <= 0 {
			continue
		}
		val += float64(sh) * price
		n++
	}
	return math.Round(val), n
}
