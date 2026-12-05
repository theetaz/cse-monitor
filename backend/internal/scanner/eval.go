package scanner

import (
	"fmt"
	"math"
	"sort"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// MetricFunc returns a screener metric of the symbol being evaluated (nil
// when not available).
type MetricFunc func(key string) *float64

// Value is one operand's value at the evaluated bar.
type Value struct {
	Label string   `json:"label"`
	Value *float64 `json:"value"`
}

// Outcome is the evaluation of a rule on one symbol.
type Outcome struct {
	Matched      bool    `json:"matched"`
	Insufficient bool    `json:"insufficient"` // some value could not be computed
	Values       []Value `json:"values"`
	Met          []bool  `json:"met"` // per condition
}

type evaluator struct {
	bars   []ta.Bar
	metric MetricFunc
	cache  map[string][]float64
}

func (e *evaluator) series(o Operand) []float64 {
	k := fmt.Sprintf("%s/%d", o.Field, o.Period)
	if s, ok := e.cache[k]; ok {
		return s
	}
	f, _ := FieldByKey(o.Field)
	s := f.series(e.bars, o.Period)
	e.cache[k] = s
	return s
}

// at returns the operand's value at bar t (NaN when unknown).
func (e *evaluator) at(o Operand, t int) float64 {
	var v float64
	switch o.Type {
	case OperandNumber:
		return o.Value
	case OperandMetric:
		if e.metric == nil {
			return math.NaN()
		}
		p := e.metric(o.Key)
		if p == nil {
			return math.NaN()
		}
		v = *p
	case OperandIndicator:
		s := e.series(o)
		if t < 0 || t >= len(s) {
			return math.NaN()
		}
		v = s[t]
	default:
		return math.NaN()
	}
	return v * o.mult()
}

func compare(op string, a, b float64) bool {
	switch op {
	case OpGT:
		return a > b
	case OpGTE:
		return a >= b
	case OpLT:
		return a < b
	case OpLTE:
		return a <= b
	}
	return false
}

// Evaluate applies a normalised rule to bars (oldest first, split adjusted)
// at the last bar. Crosses compare the last bar with the one before it (or
// any of the last Within bars). A condition with an unknown value is not met
// and marks the outcome Insufficient.
func Evaluate(r Rule, bars []ta.Bar, metric MetricFunc) Outcome {
	e := &evaluator{bars: bars, metric: metric, cache: map[string][]float64{}}
	last := len(bars) - 1
	out := Outcome{Met: make([]bool, len(r.Conditions))}
	seen := map[string]bool{}
	for i, c := range r.Conditions {
		ok, unknown := e.condition(c, last)
		out.Met[i] = ok
		if unknown {
			out.Insufficient = true
		}
		for _, o := range []Operand{c.Left, c.Right} {
			if o.Type == OperandNumber {
				continue
			}
			l := o.Label()
			if seen[l] {
				continue
			}
			seen[l] = true
			v := e.at(o, last)
			val := Value{Label: l}
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				x := math.Round(v*10000) / 10000
				val.Value = &x
			}
			out.Values = append(out.Values, val)
		}
	}
	if r.Combine == "any" {
		for _, m := range out.Met {
			if m {
				out.Matched = true
			}
		}
	} else {
		out.Matched = len(out.Met) > 0
		for _, m := range out.Met {
			if !m {
				out.Matched = false
			}
		}
	}
	return out
}

func (e *evaluator) condition(c Condition, t int) (met, unknown bool) {
	switch c.Op {
	case OpCrossesAbove, OpCrossesBelow:
		anyKnown := false
		for k := 0; k < c.Within; k++ {
			i := t - k
			a0, b0 := e.at(c.Left, i-1), e.at(c.Right, i-1)
			a1, b1 := e.at(c.Left, i), e.at(c.Right, i)
			if math.IsNaN(a0) || math.IsNaN(b0) || math.IsNaN(a1) || math.IsNaN(b1) {
				continue
			}
			anyKnown = true
			if c.Op == OpCrossesAbove && a0 <= b0 && a1 > b1 {
				return true, false
			}
			if c.Op == OpCrossesBelow && a0 >= b0 && a1 < b1 {
				return true, false
			}
		}
		return false, !anyKnown
	default:
		a, b := e.at(c.Left, t), e.at(c.Right, t)
		if math.IsNaN(a) || math.IsNaN(b) {
			return false, true
		}
		return compare(c.Op, a, b), false
	}
}

// Input is one symbol to scan.
type Input struct {
	Symbol string
	Name   string
	Bars   []ta.Bar
	Metric MetricFunc
}

// Hit is a symbol that matched.
type Hit struct {
	Symbol    string   `json:"symbol"`
	Name      string   `json:"name,omitempty"`
	Date      string   `json:"date"`
	Close     float64  `json:"close"`
	ChangePct *float64 `json:"changePct"`
	Volume    float64  `json:"volume"`
	Values    []Value  `json:"values"`
}

// Result summarises a scan over a universe.
type Result struct {
	AsOf         string   `json:"asOf"`
	Rule         string   `json:"rule"`
	Universe     int      `json:"universe"`
	Evaluated    int      `json:"evaluated"`
	Stale        int      `json:"stale"`        // no stored bar on AsOf
	NoHistory    int      `json:"noHistory"`    // too few bars for the indicators
	Insufficient int      `json:"insufficient"` // evaluated, but a value was missing
	Matched      int      `json:"matched"`
	Hits         []Hit    `json:"hits"`
	Notes        []string `json:"notes"`
}

// Scan evaluates the rule on every input whose last stored bar is asOf
// (symbols that did not trade that day are counted as stale and skipped, so
// an old bar never produces a fresh hit). When asOf is empty the latest bar
// date across inputs is used.
func Scan(r Rule, inputs []Input, asOf string) Result {
	if asOf == "" {
		for _, in := range inputs {
			if n := len(in.Bars); n > 0 && in.Bars[n-1].Time > asOf {
				asOf = in.Bars[n-1].Time
			}
		}
	}
	res := Result{AsOf: asOf, Rule: r.Describe(), Universe: len(inputs), Hits: []Hit{}}
	need := r.NeedsBars()
	for _, in := range inputs {
		n := len(in.Bars)
		if n == 0 || in.Bars[n-1].Time != asOf {
			res.Stale++
			continue
		}
		if n < need {
			res.NoHistory++
			continue
		}
		res.Evaluated++
		o := Evaluate(r, in.Bars, in.Metric)
		if o.Insufficient {
			res.Insufficient++
		}
		if !o.Matched {
			continue
		}
		b := in.Bars[n-1]
		h := Hit{Symbol: in.Symbol, Name: in.Name, Date: b.Time, Close: b.Close, Volume: b.Volume, Values: o.Values}
		if n > 1 && in.Bars[n-2].Close > 0 {
			c := math.Round((b.Close/in.Bars[n-2].Close-1)*10000) / 100
			h.ChangePct = &c
		}
		res.Hits = append(res.Hits, h)
	}
	res.Matched = len(res.Hits)
	sort.SliceStable(res.Hits, func(i, j int) bool { return res.Hits[i].Symbol < res.Hits[j].Symbol })
	res.Notes = append(res.Notes,
		fmt.Sprintf("Evaluated on stored daily bars for %s, adjusted for share splits. Stocks without a trade that day are skipped, not matched on old data.", asOf),
		"Scan hits describe price and volume patterns; they are not buy or sell signals.")
	if res.NoHistory > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d stock(s) have fewer than the %d stored sessions the indicators need.", res.NoHistory, need))
	}
	return res
}

// Latest returns an operand's value at the last bar (nil when unknown), for
// ranking symbols by an indicator or metric.
func Latest(o Operand, bars []ta.Bar, metric MetricFunc) *float64 {
	e := &evaluator{bars: bars, metric: metric, cache: map[string][]float64{}}
	v := e.at(o, len(bars)-1)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}
