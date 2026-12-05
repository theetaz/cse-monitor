package analytics

import (
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Minimum history for the extended screener indicators.
const (
	minBarsBollinger = 20
	minBars52W       = 120 // about six months of sessions before a 52-week range is shown
	minBarsSMA200    = 200
	minBarsVWAP20    = 20
	minBarsSurge     = 11 // the last session plus at least ten earlier ones
	minBetaPairs     = 60 // paired daily returns with the benchmark
	crossLookback    = 20 // sessions in which an SMA-50/200 cross counts as recent
	surgeWindow      = 20
	sixMonthDays     = 182
	sixMonthSlack    = 7
)

// IndexClose is one daily close of a benchmark index.
type IndexClose struct {
	Date  string
	Close float64
}

// ExtendedTechnicals are screener indicators beyond cse.TechnicalSummary, computed
// from stored daily candles. A nil pointer means not enough history; the field
// name is then listed in Unavailable.
type ExtendedTechnicals struct {
	AsOfDate string `json:"asOfDate"`
	Bars     int    `json:"bars"`

	Return6M *float64 `json:"return6M,omitempty"`

	// 52-week range from daily highs and lows (closes when a bar has none) and
	// where the last close sits in it (0 = at the low, 100 = at the high).
	High52W *float64 `json:"high52w,omitempty"`
	Low52W  *float64 `json:"low52w,omitempty"`
	Pos52W  *float64 `json:"pos52w,omitempty"`

	// SMA-200 and the SMA-50/200 relationship: CrossState is "golden_cross" or
	// "death_cross" when the 50-day average crossed the 200-day within the last
	// 20 sessions (CrossDate is that session), else "above" or "below".
	SMA200       *float64 `json:"sma200,omitempty"`
	SMA200GapPct *float64 `json:"sma200GapPct,omitempty"`
	CrossState   string   `json:"crossState,omitempty"`
	CrossDate    string   `json:"crossDate,omitempty"`

	// Bollinger bands (20, 2σ): %B is 0 at the lower band and 100 at the upper.
	BollingerPctB     *float64 `json:"bollingerPctB,omitempty"`
	BollingerWidthPct *float64 `json:"bollingerWidthPct,omitempty"`

	// 20-session volume-weighted average price from typical price × volume.
	VWAP20       *float64 `json:"vwap20,omitempty"`
	VWAP20GapPct *float64 `json:"vwap20GapPct,omitempty"`

	// Beta of daily returns against the benchmark (ASPI) over the last year.
	Beta1Y    *float64 `json:"beta1y,omitempty"`
	BetaPairs int      `json:"betaPairs,omitempty"`

	// Turnover (close × volume) of the last stored session against the median
	// of the previous 20 sessions, and the volume z-score over the same window.
	LastTurnover     *float64 `json:"lastTurnover,omitempty"`
	TurnoverMedian20 *float64 `json:"turnoverMedian20,omitempty"`
	TurnoverSurge    *float64 `json:"turnoverSurge,omitempty"`
	VolumeZ          *float64 `json:"volumeZ,omitempty"`

	Unavailable []string `json:"unavailable,omitempty"`
}

func fptr(v float64) *float64 { return &v }

// ComputeExtendedTechnicals computes the extended indicators on chronological daily
// bars. bench (ASPI daily closes, ascending) feeds beta and may be empty.
func ComputeExtendedTechnicals(points []cse.ChartPoint, bench []IndexClose) *ExtendedTechnicals {
	n := len(points)
	if n < 2 {
		return nil
	}
	e := &ExtendedTechnicals{AsOfDate: points[n-1].Date, Bars: n}
	na := func(f string) { e.Unavailable = append(e.Unavailable, f) }
	closes := make([]float64, n)
	for i, p := range points {
		closes[i] = p.Price
	}
	last := closes[n-1]

	if r, ok := returnOverDays(points, sixMonthDays, sixMonthSlack); ok {
		e.Return6M = fptr(round2(r))
	} else {
		na("return6M")
	}

	// 52-week range.
	if n >= minBars52W {
		hi, lo := range52W(points)
		if hi > 0 && lo > 0 && hi >= lo {
			e.High52W, e.Low52W = fptr(round2(hi)), fptr(round2(lo))
			pos := 50.0
			if hi > lo {
				pos = (last - lo) / (hi - lo) * 100
			}
			e.Pos52W = fptr(round2(math.Max(0, math.Min(100, pos))))
		} else {
			na("pos52w")
		}
	} else {
		na("pos52w")
	}

	// SMA-200 and crosses.
	if n >= minBarsSMA200 {
		s200 := mean(closes[n-200:])
		e.SMA200 = fptr(round2(s200))
		if s200 > 0 {
			e.SMA200GapPct = fptr(round2((last - s200) / s200 * 100))
		}
		e.CrossState, e.CrossDate = smaCross(points, closes)
	} else {
		na("sma200")
		na("crossState")
	}

	// Bollinger (20, 2).
	if n >= minBarsBollinger {
		win := closes[n-20:]
		m := mean(win)
		sd := stddev(win, m)
		upper, lower := m+2*sd, m-2*sd
		if upper > lower {
			e.BollingerPctB = fptr(round2((last - lower) / (upper - lower) * 100))
		} else {
			e.BollingerPctB = fptr(50)
		}
		if m > 0 {
			e.BollingerWidthPct = fptr(round2((upper - lower) / m * 100))
		}
	} else {
		na("bollingerPctB")
	}

	// 20-session VWAP.
	if n >= minBarsVWAP20 {
		var pv, vol float64
		for _, p := range points[n-20:] {
			if p.Volume <= 0 {
				continue
			}
			pv += typicalPrice(p) * float64(p.Volume)
			vol += float64(p.Volume)
		}
		if vol > 0 {
			v := pv / vol
			e.VWAP20 = fptr(round2(v))
			if v > 0 {
				e.VWAP20GapPct = fptr(round2((last - v) / v * 100))
			}
		} else {
			na("vwap20")
		}
	} else {
		na("vwap20")
	}

	// Beta against the benchmark.
	if b, pairs, ok := beta(points, bench, 365); ok {
		e.Beta1Y, e.BetaPairs = fptr(round2(b)), pairs
	} else {
		e.BetaPairs = pairs
		na("beta1y")
	}

	// Turnover surge and volume z-score of the last session.
	if n >= minBarsSurge {
		lastP := points[n-1]
		lt := float64(lastP.Volume) * lastP.Price
		e.LastTurnover = fptr(math.Round(lt))
		start := n - 1 - surgeWindow
		if start < 0 {
			start = 0
		}
		prior := points[start : n-1]
		turns := make([]float64, 0, len(prior))
		vols := make([]float64, 0, len(prior))
		for _, p := range prior {
			turns = append(turns, float64(p.Volume)*p.Price)
			vols = append(vols, float64(p.Volume))
		}
		med := median(turns)
		e.TurnoverMedian20 = fptr(math.Round(med))
		if med > 0 {
			e.TurnoverSurge = fptr(round2(lt / med))
		} else {
			na("turnoverSurge")
		}
		vm := mean(vols)
		if vsd := stddev(vols, vm); vsd > 0 {
			e.VolumeZ = fptr(round2((float64(lastP.Volume) - vm) / vsd))
		} else {
			na("volumeZ")
		}
	} else {
		na("turnoverSurge")
		na("volumeZ")
	}
	return e
}

func typicalPrice(p cse.ChartPoint) float64 {
	if p.High > 0 && p.Low > 0 {
		return (p.High + p.Low + p.Price) / 3
	}
	return p.Price
}

// range52W returns the high and low of the bars dated within 365 days of the last bar.
func range52W(points []cse.ChartPoint) (hi, lo float64) {
	lastDate := points[len(points)-1].Date
	cut := shiftDate(lastDate, -365)
	for _, p := range points {
		if cut != "" && p.Date < cut {
			continue
		}
		h, l := p.High, p.Low
		if h <= 0 {
			h = p.Price
		}
		if l <= 0 {
			l = p.Price
		}
		if h > hi {
			hi = h
		}
		if lo == 0 || l < lo {
			lo = l
		}
	}
	return hi, lo
}

// smaCross reports the SMA-50 vs SMA-200 state, with the most recent cross
// within crossLookback sessions.
func smaCross(points []cse.ChartPoint, closes []float64) (state, date string) {
	n := len(closes)
	diffAt := func(i int) (float64, bool) { // i = index of the last bar included
		if i+1 < 200 {
			return 0, false
		}
		return mean(closes[i+1-50:i+1]) - mean(closes[i+1-200:i+1]), true
	}
	cur, _ := diffAt(n - 1)
	state = "above"
	if cur < 0 {
		state = "below"
	}
	for k := 0; k < crossLookback; k++ {
		i := n - 1 - k
		d1, ok1 := diffAt(i)
		d0, ok0 := diffAt(i - 1)
		if !ok1 || !ok0 {
			break
		}
		if d0 <= 0 && d1 > 0 {
			if cur > 0 {
				return "golden_cross", points[i].Date
			}
			return state, ""
		}
		if d0 >= 0 && d1 < 0 {
			if cur < 0 {
				return "death_cross", points[i].Date
			}
			return state, ""
		}
	}
	return state, ""
}

// beta computes cov(stock, bench) / var(bench) of daily returns between consecutive
// dates on which both have a close, over the last `days` calendar days.
func beta(points []cse.ChartPoint, bench []IndexClose, days int) (float64, int, bool) {
	if len(points) < 2 || len(bench) < 2 {
		return 0, 0, false
	}
	idx := make(map[string]float64, len(bench))
	for _, b := range bench {
		if b.Close > 0 {
			idx[b.Date] = b.Close
		}
	}
	cut := shiftDate(points[len(points)-1].Date, -days)
	var rs, rm []float64
	prevS, prevM := 0.0, 0.0
	for _, p := range points {
		if cut != "" && p.Date < cut {
			continue
		}
		m, ok := idx[p.Date]
		if !ok || p.Price <= 0 {
			continue
		}
		if prevS > 0 && prevM > 0 {
			rs = append(rs, p.Price/prevS-1)
			rm = append(rm, m/prevM-1)
		}
		prevS, prevM = p.Price, m
	}
	pairs := len(rs)
	if pairs < minBetaPairs {
		return 0, pairs, false
	}
	ms, mm := mean(rs), mean(rm)
	var cov, vm float64
	for i := range rs {
		cov += (rs[i] - ms) * (rm[i] - mm)
		vm += (rm[i] - mm) * (rm[i] - mm)
	}
	if vm == 0 {
		return 0, pairs, false
	}
	return cov / vm, pairs, true
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

// stddev is the population standard deviation (as used for Bollinger bands).
func stddev(v []float64, m float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)))
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	mid := len(c) / 2
	if len(c)%2 == 0 {
		return (c[mid-1] + c[mid]) / 2
	}
	return c[mid]
}

func shiftDate(date string, days int) string {
	t, err := parseISODate(date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, days).Format(isoDateLayout)
}

func parseISODate(s string) (time.Time, error) { return time.Parse(isoDateLayout, s) }
