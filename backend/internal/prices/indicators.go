package prices

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// Pane values for IndicatorDef.Pane.
const (
	PanePrice    = "price"    // drawn over the price series
	PaneSeparate = "separate" // drawn in its own pane below the price
)

// ParamDef describes one user-settable indicator parameter.
type ParamDef struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Default float64 `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Step    float64 `json:"step"`
}

// LineDef describes one output line of an indicator.
type LineDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Style string `json:"style"` // line | histogram | dots | dashed
}

// IndicatorDef is one entry of the indicator catalogue served to the UI.
type IndicatorDef struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Short       string     `json:"short"`
	Group       string     `json:"group"` // trend | momentum | volatility | volume
	Pane        string     `json:"pane"`
	Params      []ParamDef `json:"params"`
	Lines       []LineDef  `json:"lines"`
	Levels      []float64  `json:"levels,omitempty"` // reference lines (e.g. RSI 30/70)
	NeedsVolume bool       `json:"needsVolume,omitempty"`
	Description string     `json:"description"`
	compute     func(bars []ta.Bar, p []float64) map[string][]float64
	// shift returns, per line key, how many bars ahead (positive) the line is
	// plotted. Only Ichimoku's leading spans use it.
	shift func(p []float64) map[string]int
}

func ints(p []float64, i int) int { return int(math.Round(p[i])) }

func line(key, label string) LineDef     { return LineDef{Key: key, Label: label, Style: "line"} }
func dashed(key, label string) LineDef   { return LineDef{Key: key, Label: label, Style: "dashed"} }
func histLine(key, label string) LineDef { return LineDef{Key: key, Label: label, Style: "histogram"} }
func period(def float64, max float64) ParamDef {
	return ParamDef{Key: "period", Label: "Period", Default: def, Min: 2, Max: max, Step: 1}
}

// Catalog lists every indicator the chart engine computes, in menu order.
var Catalog = []IndicatorDef{
	{
		ID: "sma", Name: "Simple moving average", Short: "SMA", Group: "trend", Pane: PanePrice,
		Params: []ParamDef{period(20, 400)}, Lines: []LineDef{line("value", "SMA")},
		Description: "Average close over the period.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.SMA(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "ema", Name: "Exponential moving average", Short: "EMA", Group: "trend", Pane: PanePrice,
		Params: []ParamDef{period(21, 400)}, Lines: []LineDef{line("value", "EMA")},
		Description: "Moving average that weights recent closes more (alpha 2/(n+1)).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.EMA(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "wma", Name: "Weighted moving average", Short: "WMA", Group: "trend", Pane: PanePrice,
		Params: []ParamDef{period(20, 400)}, Lines: []LineDef{line("value", "WMA")},
		Description: "Linearly weighted average close, newest bar heaviest.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.WMA(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "bb", Name: "Bollinger Bands", Short: "BB", Group: "volatility", Pane: PanePrice,
		Params:      []ParamDef{period(20, 200), {Key: "mult", Label: "Std devs", Default: 2, Min: 0.5, Max: 5, Step: 0.1}},
		Lines:       []LineDef{dashed("upper", "Upper"), line("mid", "Middle"), dashed("lower", "Lower")},
		Description: "SMA with bands at k population standard deviations.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			mid, up, lo := ta.Bollinger(ta.Closes(b), ints(p, 0), p[1])
			return map[string][]float64{"upper": up, "mid": mid, "lower": lo}
		},
	},
	{
		ID: "keltner", Name: "Keltner Channels", Short: "KC", Group: "volatility", Pane: PanePrice,
		Params:      []ParamDef{period(20, 200), {Key: "atr", Label: "ATR period", Default: 10, Min: 2, Max: 100, Step: 1}, {Key: "mult", Label: "ATR multiple", Default: 2, Min: 0.5, Max: 5, Step: 0.1}},
		Lines:       []LineDef{dashed("upper", "Upper"), line("mid", "EMA"), dashed("lower", "Lower")},
		Description: "EMA of the close with bands at a multiple of ATR.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			mid, up, lo := ta.Keltner(b, ints(p, 0), ints(p, 1), p[2])
			return map[string][]float64{"upper": up, "mid": mid, "lower": lo}
		},
	},
	{
		ID: "donchian", Name: "Donchian Channels", Short: "DC", Group: "volatility", Pane: PanePrice,
		Params:      []ParamDef{period(20, 200)},
		Lines:       []LineDef{dashed("upper", "Upper"), line("mid", "Middle"), dashed("lower", "Lower")},
		Description: "Highest high and lowest low over the period.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			up, mid, lo := ta.Donchian(b, ints(p, 0))
			return map[string][]float64{"upper": up, "mid": mid, "lower": lo}
		},
	},
	{
		ID: "vwap", Name: "Rolling VWAP", Short: "VWAP", Group: "volume", Pane: PanePrice, NeedsVolume: true,
		Params:      []ParamDef{period(20, 200)},
		Lines:       []LineDef{line("value", "VWAP")},
		Description: "Volume-weighted average typical price over the last n bars (daily bars have no intraday trades, so this is not a session VWAP).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.RollingVWAP(b, ints(p, 0))}
		},
	},
	{
		ID: "psar", Name: "Parabolic SAR", Short: "SAR", Group: "trend", Pane: PanePrice,
		Params:      []ParamDef{{Key: "step", Label: "Step", Default: 0.02, Min: 0.005, Max: 0.2, Step: 0.005}, {Key: "max", Label: "Max", Default: 0.2, Min: 0.05, Max: 1, Step: 0.05}},
		Lines:       []LineDef{{Key: "value", Label: "SAR", Style: "dots"}},
		Description: "Wilder's stop-and-reverse trailing level.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.ParabolicSAR(b, p[0], p[1])}
		},
	},
	{
		ID: "ichimoku", Name: "Ichimoku Cloud", Short: "ICHI", Group: "trend", Pane: PanePrice,
		Params: []ParamDef{
			{Key: "conv", Label: "Conversion", Default: 9, Min: 2, Max: 100, Step: 1},
			{Key: "base", Label: "Base", Default: 26, Min: 2, Max: 200, Step: 1},
			{Key: "spanB", Label: "Span B", Default: 52, Min: 2, Max: 300, Step: 1},
			{Key: "disp", Label: "Displacement", Default: 26, Min: 1, Max: 200, Step: 1},
		},
		Lines:       []LineDef{line("tenkan", "Conversion"), line("kijun", "Base"), dashed("spanA", "Span A"), dashed("spanB", "Span B"), line("chikou", "Lagging")},
		Description: "Conversion and base lines with leading spans plotted ahead and the lagging close plotted behind.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			ic := ta.IchimokuCloud(b, ints(p, 0), ints(p, 1), ints(p, 2), ints(p, 3))
			return map[string][]float64{"tenkan": ic.Tenkan, "kijun": ic.Kijun, "spanA": ic.SpanA, "spanB": ic.SpanB, "chikou": ic.Chikou}
		},
		shift: func(p []float64) map[string]int {
			d := ints(p, 3)
			return map[string]int{"spanA": d, "spanB": d}
		},
	},
	{
		ID: "rsi", Name: "Relative strength index", Short: "RSI", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{period(14, 100)}, Lines: []LineDef{line("value", "RSI")}, Levels: []float64{30, 70},
		Description: "Wilder's RSI, 0 to 100.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.RSI(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "macd", Name: "MACD", Short: "MACD", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{
			{Key: "fast", Label: "Fast", Default: 12, Min: 2, Max: 100, Step: 1},
			{Key: "slow", Label: "Slow", Default: 26, Min: 3, Max: 200, Step: 1},
			{Key: "signal", Label: "Signal", Default: 9, Min: 2, Max: 100, Step: 1},
		},
		Lines:       []LineDef{histLine("hist", "Histogram"), line("macd", "MACD"), line("signal", "Signal")},
		Levels:      []float64{0},
		Description: "Difference of two EMAs with a signal EMA and histogram.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			l, s, h := ta.MACD(ta.Closes(b), ints(p, 0), ints(p, 1), ints(p, 2))
			return map[string][]float64{"macd": l, "signal": s, "hist": h}
		},
	},
	{
		ID: "stoch", Name: "Stochastic oscillator", Short: "STOCH", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{
			{Key: "k", Label: "%K period", Default: 14, Min: 2, Max: 100, Step: 1},
			{Key: "smooth", Label: "%K smoothing", Default: 3, Min: 1, Max: 20, Step: 1},
			{Key: "d", Label: "%D period", Default: 3, Min: 1, Max: 20, Step: 1},
		},
		Lines: []LineDef{line("k", "%K"), line("d", "%D")}, Levels: []float64{20, 80},
		Description: "Where the close sits in the recent high-low range (slow stochastic).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			k, d := ta.Stochastic(b, ints(p, 0), ints(p, 1), ints(p, 2))
			return map[string][]float64{"k": k, "d": d}
		},
	},
	{
		ID: "willr", Name: "Williams %R", Short: "%R", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{period(14, 100)}, Lines: []LineDef{line("value", "%R")}, Levels: []float64{-80, -20},
		Description: "Close relative to the period high, 0 to -100.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.WilliamsR(b, ints(p, 0))}
		},
	},
	{
		ID: "cci", Name: "Commodity channel index", Short: "CCI", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{period(20, 100)}, Lines: []LineDef{line("value", "CCI")}, Levels: []float64{-100, 100},
		Description: "Typical price versus its average, scaled by mean deviation.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.CCI(b, ints(p, 0))}
		},
	},
	{
		ID: "roc", Name: "Rate of change", Short: "ROC", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{period(12, 250)}, Lines: []LineDef{line("value", "ROC %")}, Levels: []float64{0},
		Description: "Percent change of the close over the period.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.ROC(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "mom", Name: "Momentum", Short: "MOM", Group: "momentum", Pane: PaneSeparate,
		Params: []ParamDef{period(10, 250)}, Lines: []LineDef{line("value", "Momentum")}, Levels: []float64{0},
		Description: "Close minus the close n bars earlier (LKR).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.Momentum(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "adx", Name: "Average directional index", Short: "ADX", Group: "trend", Pane: PaneSeparate,
		Params: []ParamDef{period(14, 100)}, Lines: []LineDef{line("adx", "ADX"), line("plusDI", "+DI"), line("minusDI", "-DI")}, Levels: []float64{25},
		Description: "Wilder's trend-strength index with directional lines.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			a, pl, mi := ta.ADX(b, ints(p, 0))
			return map[string][]float64{"adx": a, "plusDI": pl, "minusDI": mi}
		},
	},
	{
		ID: "atr", Name: "Average true range", Short: "ATR", Group: "volatility", Pane: PaneSeparate,
		Params: []ParamDef{period(14, 100)}, Lines: []LineDef{line("value", "ATR")},
		Description: "Wilder's average true range (LKR).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.ATR(b, ints(p, 0))}
		},
	},
	{
		ID: "stddev", Name: "Standard deviation", Short: "STDEV", Group: "volatility", Pane: PaneSeparate,
		Params: []ParamDef{period(20, 200)}, Lines: []LineDef{line("value", "Std dev")},
		Description: "Rolling population standard deviation of the close (LKR).",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.StdDev(ta.Closes(b), ints(p, 0))}
		},
	},
	{
		ID: "obv", Name: "On-balance volume", Short: "OBV", Group: "volume", Pane: PaneSeparate, NeedsVolume: true,
		Lines:       []LineDef{line("value", "OBV")},
		Description: "Running total of volume signed by the close-to-close move.",
		compute: func(b []ta.Bar, _ []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.OBV(b)}
		},
	},
	{
		ID: "mfi", Name: "Money flow index", Short: "MFI", Group: "volume", Pane: PaneSeparate, NeedsVolume: true,
		Params: []ParamDef{period(14, 100)}, Lines: []LineDef{line("value", "MFI")}, Levels: []float64{20, 80},
		Description: "Volume-weighted RSI of the typical price.",
		compute: func(b []ta.Bar, p []float64) map[string][]float64 {
			return map[string][]float64{"value": ta.MFI(b, ints(p, 0))}
		},
	},
}

var catalogByID = func() map[string]*IndicatorDef {
	m := make(map[string]*IndicatorDef, len(Catalog))
	for i := range Catalog {
		m[Catalog[i].ID] = &Catalog[i]
	}
	return m
}()

// LookupIndicator returns a catalogue entry by id.
func LookupIndicator(id string) (*IndicatorDef, bool) {
	d, ok := catalogByID[strings.ToLower(strings.TrimSpace(id))]
	return d, ok
}

// MaxIndicators caps indicators per request.
const MaxIndicators = 12

// IndicatorSpec is one requested indicator instance ("bb:20,2").
type IndicatorSpec struct {
	ID     string    `json:"id"`
	Params []float64 `json:"params"`
}

// Key is the canonical instance key, e.g. "bb:20,2".
func (s IndicatorSpec) Key() string {
	if len(s.Params) == 0 {
		return s.ID
	}
	parts := make([]string, len(s.Params))
	for i, p := range s.Params {
		parts[i] = strconv.FormatFloat(p, 'f', -1, 64)
	}
	return s.ID + ":" + strings.Join(parts, ",")
}

// ParseIndicatorSpec parses "id" or "id:p1,p2". Missing parameters take their
// defaults; values are clamped to the declared range.
func ParseIndicatorSpec(raw string) (IndicatorSpec, error) {
	raw = strings.TrimSpace(raw)
	id, rest, _ := strings.Cut(raw, ":")
	def, ok := LookupIndicator(id)
	if !ok {
		return IndicatorSpec{}, fmt.Errorf("unknown indicator %q", id)
	}
	var given []string
	if strings.TrimSpace(rest) != "" {
		given = strings.Split(rest, ",")
	}
	if len(given) > len(def.Params) {
		return IndicatorSpec{}, fmt.Errorf("%s takes %d parameters", def.ID, len(def.Params))
	}
	return NormalizeSpec(def, given)
}

// NormalizeSpec fills defaults and clamps parameter values.
func NormalizeSpec(def *IndicatorDef, given []string) (IndicatorSpec, error) {
	spec := IndicatorSpec{ID: def.ID, Params: make([]float64, len(def.Params))}
	for i, p := range def.Params {
		v := p.Default
		if i < len(given) && strings.TrimSpace(given[i]) != "" {
			f, err := strconv.ParseFloat(strings.TrimSpace(given[i]), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return IndicatorSpec{}, fmt.Errorf("%s: bad %s %q", def.ID, p.Key, given[i])
			}
			v = f
		}
		v = math.Max(p.Min, math.Min(p.Max, v))
		if p.Step >= 1 {
			v = math.Round(v)
		}
		spec.Params[i] = v
	}
	if def.ID == "macd" && spec.Params[0] >= spec.Params[1] {
		return IndicatorSpec{}, fmt.Errorf("macd: fast period must be shorter than slow")
	}
	return spec, nil
}

// ParseIndicatorList parses a list of specs separated by "|" or ";",
// dropping duplicates. (URL queries cannot carry ";"; the API also accepts a
// repeated ind= parameter, joined with "|".)
func ParseIndicatorList(raw string) ([]IndicatorSpec, error) {
	var out []IndicatorSpec
	seen := map[string]bool{}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '|' || r == ';' })
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			continue
		}
		s, err := ParseIndicatorSpec(part)
		if err != nil {
			return nil, err
		}
		if seen[s.Key()] {
			continue
		}
		seen[s.Key()] = true
		out = append(out, s)
		if len(out) > MaxIndicators {
			return nil, fmt.Errorf("at most %d indicators per chart", MaxIndicators)
		}
	}
	return out, nil
}

// Point is one plotted value.
type Point struct {
	T string  `json:"t"`
	V float64 `json:"v"`
}

// LineSeries is one computed indicator line.
type LineSeries struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Style  string  `json:"style"`
	Points []Point `json:"points"`
}

// IndicatorResult is one computed indicator instance.
type IndicatorResult struct {
	Key    string       `json:"key"`
	ID     string       `json:"id"`
	Label  string       `json:"label"`
	Pane   string       `json:"pane"`
	Params []float64    `json:"params"`
	Levels []float64    `json:"levels,omitempty"`
	Lines  []LineSeries `json:"lines"`
	Note   string       `json:"note,omitempty"`
}

// ComputeIndicator runs one indicator on every bar and returns its lines
// restricted to bars at or after fromIdx. future holds the times of the bars
// that follow the series (used by lines plotted ahead, like Ichimoku spans).
func ComputeIndicator(spec IndicatorSpec, bars []ta.Bar, fromIdx int, future []string) IndicatorResult {
	def, _ := LookupIndicator(spec.ID)
	res := IndicatorResult{Key: spec.Key(), ID: def.ID, Pane: def.Pane, Params: spec.Params, Levels: def.Levels}
	res.Label = def.Short
	if len(spec.Params) > 0 {
		parts := make([]string, len(spec.Params))
		for i, p := range spec.Params {
			parts[i] = strconv.FormatFloat(p, 'f', -1, 64)
		}
		res.Label += " " + strings.Join(parts, ",")
	}
	if def.NeedsVolume {
		vol := 0.0
		for _, b := range bars {
			vol += b.Volume
		}
		if vol == 0 {
			res.Note = "no volume recorded for these bars"
		}
	}
	values := def.compute(bars, spec.Params)
	shifts := map[string]int{}
	if def.shift != nil {
		shifts = def.shift(spec.Params)
	}
	timeAt := func(i int) (string, bool) {
		if i < len(bars) {
			return bars[i].Time, true
		}
		j := i - len(bars)
		if j < len(future) {
			return future[j], true
		}
		return "", false
	}
	for _, ld := range def.Lines {
		vals := values[ld.Key]
		ls := LineSeries{Key: ld.Key, Label: ld.Label, Style: ld.Style, Points: []Point{}}
		sh := shifts[ld.Key]
		for i, v := range vals {
			if math.IsNaN(v) || math.IsInf(v, 0) || i+sh < fromIdx {
				continue
			}
			t, ok := timeAt(i + sh)
			if !ok {
				break
			}
			ls.Points = append(ls.Points, Point{T: t, V: round(v, 4)})
		}
		res.Lines = append(res.Lines, ls)
	}
	return res
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
