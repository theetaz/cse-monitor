package scanner

import (
	"math"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// Field is one indicator usable in a condition.
type Field struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Group     string `json:"group"` // price | trend | momentum | volatility | volume
	Unit      string `json:"unit,omitempty"`
	Period    int    `json:"period,omitempty"` // default look-back; 0 = none
	MinPeriod int    `json:"minPeriod,omitempty"`
	Help      string `json:"help,omitempty"`
	// series computes the indicator over bars for a period.
	series func(bars []ta.Bar, n int) []float64
	// extra warm-up bars beyond the period (e.g. MACD's slow EMA).
	warm func(n int) int
}

func (f Field) warmup(n int) int {
	if f.warm != nil {
		return f.warm(n)
	}
	return n
}

func closes(b []ta.Bar) []float64 { return ta.Closes(b) }

// prior shifts a series one bar later, so the value at t covers the n
// sessions before t (today excluded): "volume above its 20-day average" then
// compares today with the previous 20 sessions.
func prior(x []float64) []float64 {
	out := make([]float64, len(x))
	for i := range out {
		if i == 0 {
			out[i] = math.NaN()
		} else {
			out[i] = x[i-1]
		}
	}
	return out
}

func rolling(x []float64, n int, pick func(a, b float64) float64) []float64 {
	out := make([]float64, len(x))
	for i := range x {
		if i < n-1 {
			out[i] = math.NaN()
			continue
		}
		v := x[i-n+1]
		for j := i - n + 2; j <= i; j++ {
			v = pick(v, x[j])
		}
		out[i] = v
	}
	return out
}

func mapBars(b []ta.Bar, f func(ta.Bar) float64) []float64 {
	out := make([]float64, len(b))
	for i, x := range b {
		out[i] = f(x)
	}
	return out
}

// Fields is the indicator catalogue.
var Fields = []Field{
	{Key: "close", Label: "Close", Group: "price", Unit: "LKR", series: func(b []ta.Bar, _ int) []float64 { return closes(b) }},
	{Key: "high", Label: "High", Group: "price", Unit: "LKR", series: func(b []ta.Bar, _ int) []float64 { return mapBars(b, func(x ta.Bar) float64 { return x.High }) }},
	{Key: "low", Label: "Low", Group: "price", Unit: "LKR", series: func(b []ta.Bar, _ int) []float64 { return mapBars(b, func(x ta.Bar) float64 { return x.Low }) }},
	{Key: "change_pct", Label: "Change", Group: "price", Unit: "%", Help: "Close-to-close change from the previous stored session.",
		series: func(b []ta.Bar, _ int) []float64 { return ta.ROC(closes(b), 1) }, warm: func(int) int { return 1 }},
	{Key: "volume", Label: "Volume", Group: "volume", series: func(b []ta.Bar, _ int) []float64 { return ta.Volumes(b) }},
	{Key: "turnover", Label: "Turnover", Group: "volume", Unit: "LKR", Help: "Close × volume.",
		series: func(b []ta.Bar, _ int) []float64 {
			return mapBars(b, func(x ta.Bar) float64 { return x.Close * x.Volume })
		}},
	{Key: "avg_volume", Label: "Avg volume", Group: "volume", Period: 20, MinPeriod: 2, Help: "Average volume of the previous N sessions (today excluded).",
		series: func(b []ta.Bar, n int) []float64 { return prior(ta.SMA(ta.Volumes(b), n)) }, warm: func(n int) int { return n + 1 }},
	{Key: "avg_turnover", Label: "Avg turnover", Group: "volume", Unit: "LKR", Period: 20, MinPeriod: 2, Help: "Average turnover of the previous N sessions (today excluded).",
		series: func(b []ta.Bar, n int) []float64 {
			return prior(ta.SMA(mapBars(b, func(x ta.Bar) float64 { return x.Close * x.Volume }), n))
		}, warm: func(n int) int { return n + 1 }},
	{Key: "obv", Label: "On-balance volume", Group: "volume", series: func(b []ta.Bar, _ int) []float64 { return ta.OBV(b) }},
	{Key: "mfi", Label: "MFI", Group: "volume", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.MFI(b, n) }, warm: func(n int) int { return n + 1 }},

	{Key: "sma", Label: "SMA", Group: "trend", Unit: "LKR", Period: 50, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.SMA(closes(b), n) }},
	{Key: "ema", Label: "EMA", Group: "trend", Unit: "LKR", Period: 20, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.EMA(closes(b), n) }},
	{Key: "high_n", Label: "N-day high", Group: "trend", Unit: "LKR", Period: 20, MinPeriod: 2, Help: "Highest high of the previous N sessions (today excluded), for breakouts.",
		series: func(b []ta.Bar, n int) []float64 {
			return prior(rolling(mapBars(b, func(x ta.Bar) float64 { return x.High }), n, math.Max))
		}, warm: func(n int) int { return n + 1 }},
	{Key: "low_n", Label: "N-day low", Group: "trend", Unit: "LKR", Period: 20, MinPeriod: 2, Help: "Lowest low of the previous N sessions (today excluded).",
		series: func(b []ta.Bar, n int) []float64 {
			return prior(rolling(mapBars(b, func(x ta.Bar) float64 { return x.Low }), n, math.Min))
		}, warm: func(n int) int { return n + 1 }},
	{Key: "adx", Label: "ADX", Group: "trend", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { a, _, _ := ta.ADX(b, n); return a }, warm: func(n int) int { return 2*n + 1 }},

	{Key: "rsi", Label: "RSI", Group: "momentum", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.RSI(closes(b), n) }, warm: func(n int) int { return n + 1 }},
	{Key: "roc", Label: "Rate of change", Group: "momentum", Unit: "%", Period: 20, MinPeriod: 1, Help: "Per cent change over N sessions.",
		series: func(b []ta.Bar, n int) []float64 { return ta.ROC(closes(b), n) }, warm: func(n int) int { return n + 1 }},
	{Key: "macd", Label: "MACD line", Group: "momentum", Help: "12/26 EMA difference.", series: func(b []ta.Bar, _ int) []float64 { l, _, _ := ta.MACD(closes(b), 12, 26, 9); return l }, warm: func(int) int { return 26 }},
	{Key: "macd_signal", Label: "MACD signal", Group: "momentum", Help: "9-session EMA of the MACD line.", series: func(b []ta.Bar, _ int) []float64 { _, s, _ := ta.MACD(closes(b), 12, 26, 9); return s }, warm: func(int) int { return 35 }},
	{Key: "macd_hist", Label: "MACD histogram", Group: "momentum", series: func(b []ta.Bar, _ int) []float64 { _, _, h := ta.MACD(closes(b), 12, 26, 9); return h }, warm: func(int) int { return 35 }},
	{Key: "stoch_k", Label: "Stochastic %K", Group: "momentum", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { k, _ := ta.Stochastic(b, n, 3, 3); return k }, warm: func(n int) int { return n + 3 }},
	{Key: "williams_r", Label: "Williams %R", Group: "momentum", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.WilliamsR(b, n) }},
	{Key: "cci", Label: "CCI", Group: "momentum", Period: 20, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.CCI(b, n) }},

	{Key: "bb_upper", Label: "Bollinger upper", Group: "volatility", Unit: "LKR", Period: 20, MinPeriod: 2, Help: "Mean + 2 standard deviations.",
		series: func(b []ta.Bar, n int) []float64 { _, u, _ := ta.Bollinger(closes(b), n, 2); return u }},
	{Key: "bb_lower", Label: "Bollinger lower", Group: "volatility", Unit: "LKR", Period: 20, MinPeriod: 2, Help: "Mean − 2 standard deviations.",
		series: func(b []ta.Bar, n int) []float64 { _, _, l := ta.Bollinger(closes(b), n, 2); return l }},
	{Key: "atr", Label: "ATR", Group: "volatility", Unit: "LKR", Period: 14, MinPeriod: 2, series: func(b []ta.Bar, n int) []float64 { return ta.ATR(b, n) }, warm: func(n int) int { return n + 1 }},
	{Key: "atr_pct", Label: "ATR % of close", Group: "volatility", Unit: "%", Period: 14, MinPeriod: 2,
		series: func(b []ta.Bar, n int) []float64 {
			a := ta.ATR(b, n)
			out := make([]float64, len(a))
			for i := range a {
				out[i] = math.NaN()
				if b[i].Close > 0 {
					out[i] = a[i] / b[i].Close * 100
				}
			}
			return out
		}, warm: func(n int) int { return n + 1 }},
}

var fieldIndex = func() map[string]int {
	m := map[string]int{}
	for i, f := range Fields {
		m[f.Key] = i
	}
	return m
}()

// FieldByKey looks up an indicator.
func FieldByKey(key string) (Field, bool) {
	i, ok := fieldIndex[key]
	if !ok {
		return Field{}, false
	}
	return Fields[i], true
}
