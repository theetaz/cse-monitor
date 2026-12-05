package prices

import (
	"fmt"
	"math"
	"sort"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// Tone of a heuristic reading. These are descriptions of what the indicator
// shows, not trading signals.
const (
	TonePositive = "positive"
	ToneNegative = "negative"
	ToneNeutral  = "neutral"
	ToneNA       = "n/a"
)

// SignalLine is one mini-chart line of a reading.
type SignalLine struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Style  string  `json:"style"`
	Points []Point `json:"points"`
}

// SignalReading is one indicator panel of the Signals tab.
type SignalReading struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Value   string       `json:"value"`
	Tone    string       `json:"tone"`
	Summary string       `json:"summary"` // plain-language reading
	Facts   []EventField `json:"facts,omitempty"`
	Lines   []SignalLine `json:"lines,omitempty"`
	Levels  []float64    `json:"levels,omitempty"`
}

// Level is a support or resistance zone derived from swing points.
type Level struct {
	Kind        string  `json:"kind"` // support | resistance
	Price       float64 `json:"price"`
	Low         float64 `json:"low"`  // lowest swing price in the cluster
	High        float64 `json:"high"` // highest swing price in the cluster
	Touches     int     `json:"touches"`
	LastTouch   string  `json:"lastTouch"`
	DistancePct float64 `json:"distancePct"` // from the last close
}

// SignalsResponse is the payload of GET /api/v1/charts/{symbol}/signals.
type SignalsResponse struct {
	Symbol     string          `json:"symbol"`
	AsOf       string          `json:"asOf,omitempty"`
	Close      float64         `json:"close,omitempty"`
	Bars       int             `json:"bars"`
	Readings   []SignalReading `json:"readings"`
	Levels     []Level         `json:"levels"`
	LevelsNote string          `json:"levelsNote"`
	Heuristic  string          `json:"heuristic"`
}

// signalWindow is how many recent bars each mini chart shows.
const signalWindow = 126

// SwingWindow is the number of bars on each side a swing high/low must beat.
const SwingWindow = 5

func tail(bars []ta.Bar, vals []float64, n int) []Point {
	start := max(0, len(bars)-n)
	out := []Point{}
	for i := start; i < len(bars) && i < len(vals); i++ {
		if !math.IsNaN(vals[i]) {
			out = append(out, Point{T: bars[i].Time, V: round(vals[i], 4)})
		}
	}
	return out
}

func lastValid(v []float64) (float64, int) {
	for i := len(v) - 1; i >= 0; i-- {
		if !math.IsNaN(v[i]) {
			return v[i], i
		}
	}
	return math.NaN(), -1
}

// barsSinceCross returns how many bars ago series a last crossed series b
// (within lookback) and whether it crossed upward; -1 when no cross.
func barsSinceCross(a, b []float64, lookback int) (int, bool) {
	n := len(a)
	for i := n - 1; i > 0 && i >= n-lookback; i-- {
		if math.IsNaN(a[i]) || math.IsNaN(b[i]) || math.IsNaN(a[i-1]) || math.IsNaN(b[i-1]) {
			return -1, false
		}
		prev, cur := a[i-1]-b[i-1], a[i]-b[i]
		if prev <= 0 && cur > 0 {
			return n - 1 - i, true
		}
		if prev >= 0 && cur < 0 {
			return n - 1 - i, false
		}
	}
	return -1, false
}

func agoText(n int) string {
	switch n {
	case 0:
		return "on the latest bar"
	case 1:
		return "1 bar ago"
	}
	return fmt.Sprintf("%d bars ago", n)
}

func f2(v float64) string { return fmt.Sprintf("%.2f", v) }

// BuildSignals computes the Signals tab panels on daily bars.
func BuildSignals(symbol string, bars []ta.Bar) SignalsResponse {
	res := SignalsResponse{
		Symbol: symbol, Bars: len(bars), Readings: []SignalReading{}, Levels: []Level{},
		Heuristic:  "Heuristic readings of standard indicators on stored daily bars. They describe recent price behaviour; they are not buy or sell signals and have not been back-tested.",
		LevelsNote: fmt.Sprintf("Support and resistance are clusters of swing highs and lows (a bar whose high or low beats the %d bars on each side) over the last year, merged when within 1.5%% of each other or 0.5 ATR. Heuristic.", SwingWindow),
	}
	if len(bars) == 0 {
		return res
	}
	last := bars[len(bars)-1]
	res.AsOf, res.Close = last.Time, last.Close
	closes := ta.Closes(bars)

	res.Readings = append(res.Readings, rsiReading(bars, closes), macdReading(bars, closes),
		bollingerReading(bars, closes), smaReading(bars, closes))
	res.Levels = SupportResistance(bars, SwingWindow, 250, 3)
	return res
}

func naReading(id, title string, need, have int) SignalReading {
	return SignalReading{ID: id, Title: title, Value: "n/a", Tone: ToneNA,
		Summary: fmt.Sprintf("Needs at least %d daily bars; %d stored.", need, have)}
}

func rsiReading(bars []ta.Bar, closes []float64) SignalReading {
	const id, title = "rsi", "RSI (14)"
	rsi := ta.RSI(closes, 14)
	v, idx := lastValid(rsi)
	if idx < 0 {
		return naReading(id, title, 15, len(bars))
	}
	r := SignalReading{ID: id, Title: title, Value: fmt.Sprintf("%.1f", v), Levels: []float64{30, 70},
		Lines: []SignalLine{{Key: "rsi", Label: "RSI 14", Style: "line", Points: tail(bars, rsi, signalWindow)}}}
	switch {
	case v >= 70:
		r.Tone = ToneNegative
		r.Summary = "In the overbought zone (70+): gains have dominated recent sessions. Such readings often come before a pause or pullback, but can persist in strong uptrends."
	case v <= 30:
		r.Tone = TonePositive
		r.Summary = "In the oversold zone (30 or below): losses have dominated recent sessions. Such readings often come before a rebound, but can persist in strong downtrends."
	case v >= 50:
		r.Tone = TonePositive
		r.Summary = "Between 50 and 70: average gains have outweighed average losses, without being stretched."
	default:
		r.Tone = ToneNegative
		r.Summary = "Between 30 and 50: average losses have outweighed average gains, without being stretched."
	}
	// Days since the last visit to either extreme.
	for i := len(rsi) - 1; i >= 0 && !math.IsNaN(rsi[i]); i-- {
		if rsi[i] >= 70 || rsi[i] <= 30 {
			zone := "overbought"
			if rsi[i] <= 30 {
				zone = "oversold"
			}
			r.Facts = append(r.Facts, EventField{Label: "Last " + zone, Value: bars[i].Time})
			break
		}
	}
	return r
}

func macdReading(bars []ta.Bar, closes []float64) SignalReading {
	const id, title = "macd", "MACD (12, 26, 9)"
	line, sig, hist := ta.MACD(closes, 12, 26, 9)
	h, idx := lastValid(hist)
	if idx < 0 {
		return naReading(id, title, 34, len(bars))
	}
	l, s := line[idx], sig[idx]
	r := SignalReading{ID: id, Title: title, Value: f2(l), Levels: []float64{0},
		Lines: []SignalLine{
			{Key: "hist", Label: "Histogram", Style: "histogram", Points: tail(bars, hist, signalWindow)},
			{Key: "macd", Label: "MACD", Style: "line", Points: tail(bars, line, signalWindow)},
			{Key: "signal", Label: "Signal", Style: "line", Points: tail(bars, sig, signalWindow)},
		}}
	above := l > s
	widening := idx > 0 && !math.IsNaN(hist[idx-1]) && math.Abs(h) > math.Abs(hist[idx-1])
	if above {
		r.Tone = TonePositive
		r.Summary = "MACD is above its signal line: the short-term average is pulling away upward from the longer one."
	} else {
		r.Tone = ToneNegative
		r.Summary = "MACD is below its signal line: the short-term average is pulling away downward from the longer one."
	}
	if widening {
		r.Summary += " The gap is widening."
	} else {
		r.Summary += " The gap is narrowing."
	}
	if l > 0 {
		r.Summary += " The MACD line is above zero (12-bar EMA over the 26-bar EMA)."
	} else {
		r.Summary += " The MACD line is below zero (12-bar EMA under the 26-bar EMA)."
	}
	if ago, up := barsSinceCross(line, sig, 20); ago >= 0 {
		dir := "below"
		if up {
			dir = "above"
		}
		r.Facts = append(r.Facts, EventField{Label: "Last crossover", Value: "crossed " + dir + " the signal " + agoText(ago)})
	}
	r.Facts = append(r.Facts, EventField{Label: "Signal", Value: f2(s)}, EventField{Label: "Histogram", Value: f2(h)})
	return r
}

func bollingerReading(bars []ta.Bar, closes []float64) SignalReading {
	const id, title = "bollinger", "Bollinger Bands (20, 2)"
	mid, up, lo := ta.Bollinger(closes, 20, 2)
	_, idx := lastValid(mid)
	if idx < 0 {
		return naReading(id, title, 20, len(bars))
	}
	c := closes[idx]
	width := up[idx] - lo[idx]
	pctB := 0.5
	if width > 0 {
		pctB = (c - lo[idx]) / width
	}
	r := SignalReading{ID: id, Title: title, Value: fmt.Sprintf("%%B %.2f", pctB),
		Lines: []SignalLine{
			{Key: "close", Label: "Close", Style: "line", Points: tail(bars, closes, signalWindow)},
			{Key: "upper", Label: "Upper", Style: "dashed", Points: tail(bars, up, signalWindow)},
			{Key: "mid", Label: "SMA 20", Style: "line", Points: tail(bars, mid, signalWindow)},
			{Key: "lower", Label: "Lower", Style: "dashed", Points: tail(bars, lo, signalWindow)},
		}}
	switch {
	case c > up[idx]:
		r.Tone = ToneNegative
		r.Summary = "The close is above the upper band: the move is unusually large for the last 20 bars. Price often drifts back inside the bands."
	case c < lo[idx]:
		r.Tone = TonePositive
		r.Summary = "The close is below the lower band: the drop is unusually large for the last 20 bars. Price often drifts back inside the bands."
	case pctB >= 0.8:
		r.Tone = TonePositive
		r.Summary = "The close is near the upper band, in the top fifth of the 20-bar range."
	case pctB <= 0.2:
		r.Tone = ToneNegative
		r.Summary = "The close is near the lower band, in the bottom fifth of the 20-bar range."
	default:
		r.Tone = ToneNeutral
		r.Summary = "The close is inside the bands, near the 20-bar average."
	}
	// Squeeze: current band width against its median over the last six months.
	var widths []float64
	for i := max(0, idx-125); i <= idx; i++ {
		if !math.IsNaN(mid[i]) && mid[i] > 0 {
			widths = append(widths, (up[i]-lo[i])/mid[i])
		}
	}
	if len(widths) >= 40 && mid[idx] > 0 {
		sorted := append([]float64(nil), widths...)
		sort.Float64s(sorted)
		med := sorted[len(sorted)/2]
		cur := width / mid[idx]
		if cur < med*0.6 {
			r.Summary += " The bands are much narrower than usual (a squeeze), which often comes before a larger move in either direction."
		}
		r.Facts = append(r.Facts, EventField{Label: "Band width", Value: fmt.Sprintf("%.1f%% of price (6-month median %.1f%%)", cur*100, med*100)})
	}
	r.Facts = append(r.Facts, EventField{Label: "Upper / lower", Value: f2(up[idx]) + " / " + f2(lo[idx])})
	return r
}

func smaReading(bars []ta.Bar, closes []float64) SignalReading {
	const id, title = "sma", "Moving averages (20, 50, 200)"
	if len(bars) < 20 {
		return naReading(id, title, 20, len(bars))
	}
	s20, s50, s200 := ta.SMA(closes, 20), ta.SMA(closes, 50), ta.SMA(closes, 200)
	c := closes[len(closes)-1]
	r := SignalReading{ID: id, Title: title, Lines: []SignalLine{
		{Key: "close", Label: "Close", Style: "line", Points: tail(bars, closes, signalWindow)},
		{Key: "sma20", Label: "SMA 20", Style: "line", Points: tail(bars, s20, signalWindow)},
		{Key: "sma50", Label: "SMA 50", Style: "line", Points: tail(bars, s50, signalWindow)},
		{Key: "sma200", Label: "SMA 200", Style: "line", Points: tail(bars, s200, signalWindow)},
	}}
	above, total := 0, 0
	for _, p := range []struct {
		n int
		v []float64
	}{{20, s20}, {50, s50}, {200, s200}} {
		v := p.v[len(p.v)-1]
		label := fmt.Sprintf("SMA %d", p.n)
		if math.IsNaN(v) {
			r.Facts = append(r.Facts, EventField{Label: label, Value: fmt.Sprintf("n/a (needs %d bars, %d stored)", p.n, len(bars))})
			continue
		}
		total++
		pos := "below"
		if c > v {
			above++
			pos = "above"
		}
		r.Facts = append(r.Facts, EventField{Label: label, Value: fmt.Sprintf("%s (close %s, %+.1f%%)", f2(v), pos, (c/v-1)*100)})
	}
	r.Value = fmt.Sprintf("above %d of %d", above, total)
	switch {
	case above == total:
		r.Tone = TonePositive
		r.Summary = "The close is above every available moving average: the trend has been up on each horizon."
	case above == 0:
		r.Tone = ToneNegative
		r.Summary = "The close is below every available moving average: the trend has been down on each horizon."
	default:
		r.Tone = ToneNeutral
		r.Summary = "The close sits between its moving averages: short and long horizons disagree."
	}
	if ago, up := barsSinceCross(s50, s200, 30); ago >= 0 {
		name := "death cross (SMA 50 fell below SMA 200)"
		if up {
			name = "golden cross (SMA 50 rose above SMA 200)"
		}
		r.Facts = append(r.Facts, EventField{Label: "Cross", Value: name + " " + agoText(ago)})
	}
	return r
}

type pivot struct {
	price float64
	date  string
}

// SupportResistance finds swing highs and lows over the last lookback bars
// (a swing beats the k bars on each side), clusters them by price and returns
// up to perSide levels below the last close (support) and above it
// (resistance), nearest first.
func SupportResistance(bars []ta.Bar, k, lookback, perSide int) []Level {
	out := []Level{}
	if len(bars) < 2*k+1 {
		return out
	}
	start := max(0, len(bars)-lookback)
	var pivots []pivot
	for i := start + k; i < len(bars)-k; i++ {
		isHigh, isLow := true, true
		for j := i - k; j <= i+k; j++ {
			if j == i {
				continue
			}
			if bars[j].High >= bars[i].High {
				isHigh = false
			}
			if bars[j].Low <= bars[i].Low {
				isLow = false
			}
		}
		if isHigh {
			pivots = append(pivots, pivot{bars[i].High, bars[i].Time})
		}
		if isLow {
			pivots = append(pivots, pivot{bars[i].Low, bars[i].Time})
		}
	}
	if len(pivots) == 0 {
		return out
	}
	last := bars[len(bars)-1].Close
	atr, _ := lastValid(ta.ATR(bars, 14))
	tol := 0.015 * last
	if !math.IsNaN(atr) {
		tol = math.Max(tol, 0.5*atr)
	}
	sort.Slice(pivots, func(i, j int) bool { return pivots[i].price < pivots[j].price })
	type cluster struct {
		sum, lo, hi float64
		n           int
		last        string
	}
	var cl []cluster
	for _, p := range pivots {
		if len(cl) > 0 {
			c := &cl[len(cl)-1]
			if p.price-c.sum/float64(c.n) <= tol {
				c.sum += p.price
				c.n++
				c.hi = p.price
				if p.date > c.last {
					c.last = p.date
				}
				continue
			}
		}
		cl = append(cl, cluster{sum: p.price, lo: p.price, hi: p.price, n: 1, last: p.date})
	}
	var sup, res []Level
	for _, c := range cl {
		price := c.sum / float64(c.n)
		lv := Level{Price: round(price, 2), Low: c.lo, High: c.hi, Touches: c.n, LastTouch: c.last,
			DistancePct: round((price/last-1)*100, 2)}
		if price < last {
			lv.Kind = "support"
			sup = append(sup, lv)
		} else {
			lv.Kind = "resistance"
			res = append(res, lv)
		}
	}
	sort.Slice(sup, func(i, j int) bool { return sup[i].Price > sup[j].Price })
	sort.Slice(res, func(i, j int) bool { return res[i].Price < res[j].Price })
	if len(sup) > perSide {
		sup = sup[:perSide]
	}
	if len(res) > perSide {
		res = res[:perSide]
	}
	out = append(out, res...)
	out = append(out, sup...)
	sort.Slice(out, func(i, j int) bool { return out[i].Price > out[j].Price })
	return out
}
