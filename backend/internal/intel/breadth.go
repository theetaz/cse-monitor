package intel

import (
	"sort"
	"time"
)

// Bar is one stored daily candle used by the market-internals analytics.
type Bar struct {
	Date     string // YYYY-MM-DD
	High     float64
	Low      float64
	Close    float64
	Volume   int64
	Turnover float64
}

// BreadthDay is market breadth for one session. Advancers, decliners and
// unchanged count stocks that traded that session against their previous
// traded close. The SMA counts cover stocks that traded within the last
// ActiveWithinSessions sessions and have at least N bars; "above" means the
// last close is above the simple moving average of the last N traded closes.
// New 52-week highs and lows count stocks that traded that session whose
// high (low) exceeded every bar of the previous 365 days, among stocks with a
// full year of history (HighsLowsN).
type BreadthDay struct {
	Date        string `json:"date"`
	Advancers   int    `json:"advancers"`
	Decliners   int    `json:"decliners"`
	Unchanged   int    `json:"unchanged"`
	Traded      int    `json:"traded"`
	AboveSMA20  *int   `json:"aboveSma20"`
	SMA20N      *int   `json:"sma20N"`
	AboveSMA50  *int   `json:"aboveSma50"`
	SMA50N      *int   `json:"sma50N"`
	AboveSMA200 *int   `json:"aboveSma200"`
	SMA200N     *int   `json:"sma200N"`
	NewHighs    *int   `json:"newHighs52w"`
	NewLows     *int   `json:"newLows52w"`
	HighsLowsN  *int   `json:"highsLowsN"`
}

// ActiveWithinSessions is how recently a stock must have traded to count in
// the moving-average breadth.
const ActiveWithinSessions = 20

// minYearCoverage is how far back a stock's first bar must reach for it to
// count in new 52-week highs and lows (a few holidays short of a year).
const minYearCoverage = 350 * 24 * time.Hour

// Sessions returns the trading sessions present in bars: dates on which at
// least 20% of the busiest day's stocks (and at least 5) traded, ascending.
func Sessions(bars map[string][]Bar) []string {
	count := map[string]int{}
	maxN := 0
	for _, list := range bars {
		for _, b := range list {
			count[b.Date]++
			if count[b.Date] > maxN {
				maxN = count[b.Date]
			}
		}
	}
	min := maxN / 5
	if min < 5 {
		min = 5
	}
	out := make([]string, 0, len(count))
	for d, n := range count {
		if n >= min {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

// ComputeBreadth returns breadth for every session on or after from
// (ascending). bars must be sorted by date per symbol.
func ComputeBreadth(bars map[string][]Bar, sessions []string, from string) []BreadthDay {
	sessIdx := make(map[string]int, len(sessions))
	for i, d := range sessions {
		sessIdx[d] = i
	}
	type sym struct {
		bars   []Bar
		prefix []float64 // prefix[i] = sum of closes of bars[:i]
		first  time.Time
		ptr    int
	}
	syms := make([]*sym, 0, len(bars))
	for _, list := range bars {
		if len(list) == 0 {
			continue
		}
		s := &sym{bars: list, prefix: make([]float64, len(list)+1), ptr: -1}
		for i, b := range list {
			s.prefix[i+1] = s.prefix[i] + b.Close
		}
		s.first, _ = time.Parse("2006-01-02", list[0].Date)
		syms = append(syms, s)
	}

	var out []BreadthDay
	for si, d := range sessions {
		day, _ := time.Parse("2006-01-02", d)
		cutoff := day.AddDate(-1, 0, 0).Format("2006-01-02")
		bd := BreadthDay{Date: d}
		var a20, n20, a50, n50, a200, n200, hi, lo, hln int
		for _, s := range syms {
			for s.ptr+1 < len(s.bars) && s.bars[s.ptr+1].Date <= d {
				s.ptr++
			}
			if d < from || s.ptr < 0 {
				continue
			}
			b := s.bars[s.ptr]
			tradedToday := b.Date == d
			if tradedToday {
				bd.Traded++
				if s.ptr > 0 {
					prev := s.bars[s.ptr-1].Close
					switch {
					case b.Close > prev:
						bd.Advancers++
					case b.Close < prev:
						bd.Decliners++
					default:
						bd.Unchanged++
					}
				}
			}
			bi, ok := sessIdx[b.Date]
			if !ok || si-bi > ActiveWithinSessions {
				continue
			}
			n := s.ptr + 1
			above := func(window int) (bool, bool) {
				if n < window {
					return false, false
				}
				sma := (s.prefix[n] - s.prefix[n-window]) / float64(window)
				return b.Close > sma, true
			}
			if ab, ok := above(20); ok {
				n20++
				if ab {
					a20++
				}
			}
			if ab, ok := above(50); ok {
				n50++
				if ab {
					a50++
				}
			}
			if ab, ok := above(200); ok {
				n200++
				if ab {
					a200++
				}
			}
			if tradedToday && day.Sub(s.first) >= minYearCoverage && s.ptr > 0 {
				hln++
				maxH, minL := 0.0, 0.0
				for j := s.ptr - 1; j >= 0 && s.bars[j].Date >= cutoff; j-- {
					h, l := barHigh(s.bars[j]), barLow(s.bars[j])
					if maxH == 0 || h > maxH {
						maxH = h
					}
					if minL == 0 || l < minL {
						minL = l
					}
				}
				if maxH > 0 && barHigh(b) > maxH {
					hi++
				}
				if minL > 0 && barLow(b) < minL {
					lo++
				}
			}
		}
		if d < from {
			continue
		}
		if n20 > 0 {
			bd.AboveSMA20, bd.SMA20N = intPtr(a20), intPtr(n20)
		}
		if n50 > 0 {
			bd.AboveSMA50, bd.SMA50N = intPtr(a50), intPtr(n50)
		}
		if n200 > 0 {
			bd.AboveSMA200, bd.SMA200N = intPtr(a200), intPtr(n200)
		}
		if hln > 0 {
			bd.NewHighs, bd.NewLows, bd.HighsLowsN = intPtr(hi), intPtr(lo), intPtr(hln)
		}
		out = append(out, bd)
	}
	return out
}

func barHigh(b Bar) float64 {
	if b.High > 0 {
		return b.High
	}
	return b.Close
}

func barLow(b Bar) float64 {
	if b.Low > 0 {
		return b.Low
	}
	return b.Close
}

func intPtr(v int) *int { return &v }

// PctOf returns 100 × part / whole rounded to one decimal, or nil.
func PctOf(part, whole *int) *float64 {
	if part == nil || whole == nil || *whole == 0 {
		return nil
	}
	v := round1(100 * float64(*part) / float64(*whole))
	return &v
}
