// Package ta is the server-side technical indicator engine used by the chart
// API. Every function works on chronological daily (or aggregated weekly and
// monthly) bars, never on thinned display series, and returns slices aligned
// with its input: index i holds the value as of bar i, and NaN where the
// indicator is still warming up or undefined.
//
// Conventions follow the original definitions (Wilder smoothing for RSI, ATR
// and ADX; population standard deviation for Bollinger Bands; EMAs seeded
// with the simple average of their first n values).
package ta

import "math"

// Bar is one OHLCV bar. HasOpen is false when the source published no open
// (CSE's historical chart endpoint), in which case Open is 0 and must not be
// used.
type Bar struct {
	Time    string  // YYYY-MM-DD (first trading date of the period for W/M bars)
	Open    float64 // valid only when HasOpen
	High    float64
	Low     float64
	Close   float64
	Volume  float64
	HasOpen bool
}

// NaN is the warm-up / undefined marker.
var NaN = math.NaN()

func nans(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = NaN
	}
	return out
}

// Closes extracts closing prices.
func Closes(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = b.Close
	}
	return out
}

// Volumes extracts volumes.
func Volumes(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = b.Volume
	}
	return out
}

// TypicalPrices returns (high + low + close) / 3 per bar.
func TypicalPrices(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = (b.High + b.Low + b.Close) / 3
	}
	return out
}

// SMA is the simple moving average over n values.
func SMA(x []float64, n int) []float64 {
	out := nans(len(x))
	if n <= 0 {
		return out
	}
	sum := 0.0
	valid := 0 // consecutive non-NaN values ending at i
	for i, v := range x {
		if math.IsNaN(v) {
			sum, valid = 0, 0
			continue
		}
		sum += v
		valid++
		if valid > n {
			sum -= x[i-n]
			valid = n
		}
		if valid == n {
			out[i] = sum / float64(n)
		}
	}
	return out
}

// EMA is the exponential moving average with alpha = 2/(n+1), seeded with the
// SMA of the first n non-NaN values. Leading NaNs (e.g. from a previous
// indicator's warm-up) are skipped.
func EMA(x []float64, n int) []float64 {
	return emaAlpha(x, n, 2/float64(n+1))
}

// WilderMA is Wilder's smoothing (alpha = 1/n), seeded with an SMA.
func WilderMA(x []float64, n int) []float64 {
	return emaAlpha(x, n, 1/float64(n))
}

func emaAlpha(x []float64, n int, alpha float64) []float64 {
	out := nans(len(x))
	if n <= 0 {
		return out
	}
	start := 0
	for start < len(x) && math.IsNaN(x[start]) {
		start++
	}
	if len(x)-start < n {
		return out
	}
	sum := 0.0
	for i := start; i < start+n; i++ {
		sum += x[i]
	}
	prev := sum / float64(n)
	out[start+n-1] = prev
	for i := start + n; i < len(x); i++ {
		if math.IsNaN(x[i]) {
			out[i] = prev
			continue
		}
		prev = alpha*x[i] + (1-alpha)*prev
		out[i] = prev
	}
	return out
}

// WMA is the linearly weighted moving average (weights 1..n, newest heaviest).
func WMA(x []float64, n int) []float64 {
	out := nans(len(x))
	if n <= 0 {
		return out
	}
	den := float64(n*(n+1)) / 2
	for i := n - 1; i < len(x); i++ {
		s := 0.0
		ok := true
		for j := 0; j < n; j++ {
			v := x[i-n+1+j]
			if math.IsNaN(v) {
				ok = false
				break
			}
			s += v * float64(j+1)
		}
		if ok {
			out[i] = s / den
		}
	}
	return out
}

// StdDev is the rolling population standard deviation over n values.
func StdDev(x []float64, n int) []float64 {
	out := nans(len(x))
	mean := SMA(x, n)
	for i := n - 1; i < len(x); i++ {
		if math.IsNaN(mean[i]) {
			continue
		}
		sq := 0.0
		for j := i - n + 1; j <= i; j++ {
			d := x[j] - mean[i]
			sq += d * d
		}
		out[i] = math.Sqrt(sq / float64(n))
	}
	return out
}

// Bollinger returns the middle (SMA n), upper and lower bands at k standard
// deviations (population).
func Bollinger(x []float64, n int, k float64) (mid, upper, lower []float64) {
	mid = SMA(x, n)
	sd := StdDev(x, n)
	upper, lower = nans(len(x)), nans(len(x))
	for i := range x {
		if math.IsNaN(mid[i]) {
			continue
		}
		upper[i] = mid[i] + k*sd[i]
		lower[i] = mid[i] - k*sd[i]
	}
	return mid, upper, lower
}

// RSI is Wilder's relative strength index over n periods. The first value is
// at index n (it needs n price changes).
func RSI(x []float64, n int) []float64 {
	out := nans(len(x))
	if n <= 0 || len(x) <= n {
		return out
	}
	var avgGain, avgLoss float64
	for i := 1; i <= n; i++ {
		d := x[i] - x[i-1]
		if d > 0 {
			avgGain += d
		} else {
			avgLoss -= d
		}
	}
	avgGain /= float64(n)
	avgLoss /= float64(n)
	out[n] = rsiValue(avgGain, avgLoss)
	for i := n + 1; i < len(x); i++ {
		d := x[i] - x[i-1]
		g, l := 0.0, 0.0
		if d > 0 {
			g = d
		} else {
			l = -d
		}
		avgGain = (avgGain*float64(n-1) + g) / float64(n)
		avgLoss = (avgLoss*float64(n-1) + l) / float64(n)
		out[i] = rsiValue(avgGain, avgLoss)
	}
	return out
}

func rsiValue(gain, loss float64) float64 {
	if loss == 0 {
		if gain == 0 {
			return 50
		}
		return 100
	}
	return 100 - 100/(1+gain/loss)
}

// MACD returns the MACD line (EMA fast - EMA slow), its signal line (EMA of
// the MACD line) and the histogram (MACD - signal).
func MACD(x []float64, fast, slow, signal int) (line, sig, hist []float64) {
	ef, es := EMA(x, fast), EMA(x, slow)
	line = nans(len(x))
	for i := range x {
		if !math.IsNaN(ef[i]) && !math.IsNaN(es[i]) {
			line[i] = ef[i] - es[i]
		}
	}
	sig = EMA(line, signal)
	hist = nans(len(x))
	for i := range x {
		if !math.IsNaN(line[i]) && !math.IsNaN(sig[i]) {
			hist[i] = line[i] - sig[i]
		}
	}
	return line, sig, hist
}

func highest(bars []Bar, i, n int) float64 {
	h := bars[i].High
	for j := i - n + 1; j < i; j++ {
		h = math.Max(h, bars[j].High)
	}
	return h
}

func lowest(bars []Bar, i, n int) float64 {
	l := bars[i].Low
	for j := i - n + 1; j < i; j++ {
		l = math.Min(l, bars[j].Low)
	}
	return l
}

// Stochastic returns the slow stochastic oscillator: the raw %K over kN bars
// smoothed by an SMA of smooth bars, and %D as the SMA(dN) of that %K.
// smooth = 1 gives the fast stochastic.
func Stochastic(bars []Bar, kN, smooth, dN int) (k, d []float64) {
	raw := nans(len(bars))
	for i := kN - 1; i < len(bars); i++ {
		hh, ll := highest(bars, i, kN), lowest(bars, i, kN)
		if hh-ll == 0 {
			raw[i] = 50
			continue
		}
		raw[i] = (bars[i].Close - ll) / (hh - ll) * 100
	}
	k = raw
	if smooth > 1 {
		k = SMA(raw, smooth)
	}
	d = SMA(k, dN)
	return k, d
}

// WilliamsR is Williams %R over n bars (0 to -100).
func WilliamsR(bars []Bar, n int) []float64 {
	out := nans(len(bars))
	for i := n - 1; i < len(bars); i++ {
		hh, ll := highest(bars, i, n), lowest(bars, i, n)
		if hh-ll == 0 {
			out[i] = -50
			continue
		}
		out[i] = (hh - bars[i].Close) / (hh - ll) * -100
	}
	return out
}

// TrueRange returns the true range per bar; the first bar uses high - low.
func TrueRange(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		tr := b.High - b.Low
		if i > 0 {
			pc := bars[i-1].Close
			tr = math.Max(tr, math.Max(math.Abs(b.High-pc), math.Abs(b.Low-pc)))
		}
		out[i] = tr
	}
	return out
}

// ATR is Wilder's average true range over n bars. It is seeded with the mean
// of the true ranges of bars 1..n (each has a previous close), so the first
// value is at index n.
func ATR(bars []Bar, n int) []float64 {
	out := nans(len(bars))
	if n <= 0 || len(bars) <= n {
		return out
	}
	tr := TrueRange(bars)
	return WilderMA(append([]float64{NaN}, tr[1:]...), n)[:len(bars)]
}

// ADX returns Wilder's average directional index with the +DI and -DI lines
// over n bars. +DI/-DI start at index n, ADX at index 2n-1.
func ADX(bars []Bar, n int) (adx, plusDI, minusDI []float64) {
	l := len(bars)
	adx, plusDI, minusDI = nans(l), nans(l), nans(l)
	if n <= 0 || l <= n {
		return
	}
	tr := TrueRange(bars)
	pdm, mdm := make([]float64, l), make([]float64, l)
	for i := 1; i < l; i++ {
		up := bars[i].High - bars[i-1].High
		down := bars[i-1].Low - bars[i].Low
		if up > down && up > 0 {
			pdm[i] = up
		}
		if down > up && down > 0 {
			mdm[i] = down
		}
	}
	// Wilder's running sums, seeded with the sum of bars 1..n.
	var sTR, sP, sM float64
	for i := 1; i <= n; i++ {
		sTR += tr[i]
		sP += pdm[i]
		sM += mdm[i]
	}
	dx := nans(l)
	for i := n; i < l; i++ {
		if i > n {
			sTR = sTR - sTR/float64(n) + tr[i]
			sP = sP - sP/float64(n) + pdm[i]
			sM = sM - sM/float64(n) + mdm[i]
		}
		if sTR == 0 {
			continue
		}
		p, m := 100*sP/sTR, 100*sM/sTR
		plusDI[i], minusDI[i] = p, m
		if p+m == 0 {
			dx[i] = 0
		} else {
			dx[i] = 100 * math.Abs(p-m) / (p + m)
		}
	}
	adx = WilderMA(dx, n)
	return adx, plusDI, minusDI
}

// OBV is on-balance volume, starting at 0 on the first bar.
func OBV(bars []Bar) []float64 {
	out := make([]float64, len(bars))
	for i := 1; i < len(bars); i++ {
		switch {
		case bars[i].Close > bars[i-1].Close:
			out[i] = out[i-1] + bars[i].Volume
		case bars[i].Close < bars[i-1].Close:
			out[i] = out[i-1] - bars[i].Volume
		default:
			out[i] = out[i-1]
		}
	}
	return out
}

// RollingVWAP is the volume-weighted average of the typical price over the
// last n bars. Daily bars carry no intraday trades, so this is the standard
// multi-day approximation, not an intraday VWAP. Windows with zero volume are
// undefined.
func RollingVWAP(bars []Bar, n int) []float64 {
	out := nans(len(bars))
	tp := TypicalPrices(bars)
	for i := n - 1; i < len(bars); i++ {
		var pv, v float64
		for j := i - n + 1; j <= i; j++ {
			pv += tp[j] * bars[j].Volume
			v += bars[j].Volume
		}
		if v > 0 {
			out[i] = pv / v
		}
	}
	return out
}

// CCI is the commodity channel index over n bars with Lambert's 0.015 constant.
func CCI(bars []Bar, n int) []float64 {
	out := nans(len(bars))
	tp := TypicalPrices(bars)
	ma := SMA(tp, n)
	for i := n - 1; i < len(bars); i++ {
		md := 0.0
		for j := i - n + 1; j <= i; j++ {
			md += math.Abs(tp[j] - ma[i])
		}
		md /= float64(n)
		if md == 0 {
			out[i] = 0
			continue
		}
		out[i] = (tp[i] - ma[i]) / (0.015 * md)
	}
	return out
}

// ROC is the rate of change in percent over n bars.
func ROC(x []float64, n int) []float64 {
	out := nans(len(x))
	for i := n; i < len(x); i++ {
		if x[i-n] != 0 {
			out[i] = (x[i] - x[i-n]) / x[i-n] * 100
		}
	}
	return out
}

// Momentum is close minus the close n bars earlier.
func Momentum(x []float64, n int) []float64 {
	out := nans(len(x))
	for i := n; i < len(x); i++ {
		out[i] = x[i] - x[i-n]
	}
	return out
}

// MFI is the money flow index over n bars (a volume-weighted RSI on the
// typical price).
func MFI(bars []Bar, n int) []float64 {
	out := nans(len(bars))
	tp := TypicalPrices(bars)
	for i := n; i < len(bars); i++ {
		var pos, neg float64
		for j := i - n + 1; j <= i; j++ {
			flow := tp[j] * bars[j].Volume
			switch {
			case tp[j] > tp[j-1]:
				pos += flow
			case tp[j] < tp[j-1]:
				neg += flow
			}
		}
		switch {
		case neg == 0 && pos == 0:
			out[i] = 50
		case neg == 0:
			out[i] = 100
		default:
			out[i] = 100 - 100/(1+pos/neg)
		}
	}
	return out
}

// Donchian returns the highest high, lowest low and their midpoint over n bars.
func Donchian(bars []Bar, n int) (upper, mid, lower []float64) {
	upper, mid, lower = nans(len(bars)), nans(len(bars)), nans(len(bars))
	for i := n - 1; i < len(bars); i++ {
		upper[i], lower[i] = highest(bars, i, n), lowest(bars, i, n)
		mid[i] = (upper[i] + lower[i]) / 2
	}
	return
}

// Keltner returns Keltner channels: an EMA(n) of the close, plus and minus
// mult times ATR(atrN).
func Keltner(bars []Bar, n, atrN int, mult float64) (mid, upper, lower []float64) {
	mid = EMA(Closes(bars), n)
	atr := ATR(bars, atrN)
	upper, lower = nans(len(bars)), nans(len(bars))
	for i := range bars {
		if math.IsNaN(mid[i]) || math.IsNaN(atr[i]) {
			continue
		}
		upper[i] = mid[i] + mult*atr[i]
		lower[i] = mid[i] - mult*atr[i]
	}
	return
}

// ParabolicSAR is Wilder's stop-and-reverse with acceleration step and cap.
// The first value is at index 1. The trend starts in the direction of the
// first close-to-close move.
func ParabolicSAR(bars []Bar, step, maxAF float64) []float64 {
	l := len(bars)
	out := nans(l)
	if l < 2 {
		return out
	}
	up := bars[1].Close >= bars[0].Close
	af := step
	var ep, sar float64
	if up {
		sar, ep = bars[0].Low, bars[0].High
	} else {
		sar, ep = bars[0].High, bars[0].Low
	}
	for i := 1; i < l; i++ {
		sar = sar + af*(ep-sar)
		if up {
			// SAR may not sit above the two previous lows.
			sar = math.Min(sar, bars[i-1].Low)
			if i >= 2 {
				sar = math.Min(sar, bars[i-2].Low)
			}
			if bars[i].Low < sar {
				up, sar, ep, af = false, ep, bars[i].Low, step
			} else if bars[i].High > ep {
				ep = bars[i].High
				af = math.Min(af+step, maxAF)
			}
		} else {
			sar = math.Max(sar, bars[i-1].High)
			if i >= 2 {
				sar = math.Max(sar, bars[i-2].High)
			}
			if bars[i].High > sar {
				up, sar, ep, af = true, ep, bars[i].High, step
			} else if bars[i].Low < ep {
				ep = bars[i].Low
				af = math.Min(af+step, maxAF)
			}
		}
		out[i] = sar
	}
	return out
}

// Ichimoku holds the five Ichimoku lines. SpanA and SpanB are returned
// unshifted (value at index i is computed from bars up to i); the caller plots
// them displacement bars ahead. Chikou is the close plotted displacement bars
// behind, so Chikou[i] = close[i + displacement].
type Ichimoku struct {
	Tenkan, Kijun, SpanA, SpanB, Chikou []float64
}

// IchimokuCloud computes Ichimoku Kinko Hyo with the usual 9/26/52 periods.
func IchimokuCloud(bars []Bar, conv, base, spanB, displacement int) Ichimoku {
	l := len(bars)
	mid := func(n int) []float64 {
		out := nans(l)
		for i := n - 1; i < l; i++ {
			out[i] = (highest(bars, i, n) + lowest(bars, i, n)) / 2
		}
		return out
	}
	r := Ichimoku{Tenkan: mid(conv), Kijun: mid(base), SpanB: mid(spanB), SpanA: nans(l), Chikou: nans(l)}
	for i := 0; i < l; i++ {
		if !math.IsNaN(r.Tenkan[i]) && !math.IsNaN(r.Kijun[i]) {
			r.SpanA[i] = (r.Tenkan[i] + r.Kijun[i]) / 2
		}
		if i+displacement < l {
			r.Chikou[i] = bars[i+displacement].Close
		}
	}
	return r
}
