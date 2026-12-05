// Package scanner evaluates rule-based end-of-day technical scans (roadmap
// item 4.3): conditions over technical indicators computed from stored daily
// bars and over the screener's metric catalogue, such as "RSI(14) crosses
// above 30 AND Close > SMA(50) AND Volume > 2 × Avg volume(20)". It is pure:
// the caller passes split-adjusted bars and a metric lookup, so the API,
// workflow engine, TUI and MCP server share one implementation. Scan hits
// are descriptive, not trading signals.
package scanner

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

// Operand types.
const (
	OperandIndicator = "indicator"
	OperandMetric    = "metric"
	OperandNumber    = "number"
)

// Comparison operators.
const (
	OpGT           = "gt"
	OpGTE          = "gte"
	OpLT           = "lt"
	OpLTE          = "lte"
	OpCrossesAbove = "crosses_above"
	OpCrossesBelow = "crosses_below"
)

// Limits.
const (
	MaxConditions = 12
	MaxWithin     = 20
	MaxPeriod     = 250
)

// Operand is one side of a condition: an indicator series, a screener metric
// (today's value only) or a number. Mult scales the value, so
// {indicator avg_volume 20, mult 2} reads "2 × Avg volume(20)".
type Operand struct {
	Type   string   `json:"type"`
	Field  string   `json:"field,omitempty"`  // indicator field
	Period int      `json:"period,omitempty"` // indicator look-back
	Key    string   `json:"key,omitempty"`    // screener metric key
	Value  float64  `json:"value,omitempty"`  // number
	Mult   *float64 `json:"mult,omitempty"`   // multiplier (default 1)
}

// Condition compares two operands. For crosses, Within allows the cross to
// have happened on any of the last Within sessions (default 1: today).
type Condition struct {
	Left   Operand `json:"left"`
	Op     string  `json:"op"`
	Right  Operand `json:"right"`
	Within int     `json:"within,omitempty"`
}

// Rule is a set of conditions combined with AND ("all") or OR ("any").
type Rule struct {
	Combine    string      `json:"combine"`
	Conditions []Condition `json:"conditions"`
}

func (o Operand) mult() float64 {
	if o.Mult == nil {
		return 1
	}
	return *o.Mult
}

// IsSeries reports whether the operand has a value on every bar.
func (o Operand) IsSeries() bool { return o.Type == OperandIndicator }

// Normalize validates a rule and fills defaults (periods, combine, within).
func Normalize(r *Rule) error {
	if r.Combine == "" {
		r.Combine = "all"
	}
	if r.Combine != "all" && r.Combine != "any" {
		return fmt.Errorf("combine must be all or any")
	}
	if len(r.Conditions) == 0 {
		return errors.New("add at least one condition")
	}
	if len(r.Conditions) > MaxConditions {
		return fmt.Errorf("at most %d conditions", MaxConditions)
	}
	for i := range r.Conditions {
		c := &r.Conditions[i]
		if err := normalizeOperand(&c.Left); err != nil {
			return fmt.Errorf("condition %d, left side: %w", i+1, err)
		}
		if err := normalizeOperand(&c.Right); err != nil {
			return fmt.Errorf("condition %d, right side: %w", i+1, err)
		}
		switch c.Op {
		case OpGT, OpGTE, OpLT, OpLTE:
			c.Within = 0
		case OpCrossesAbove, OpCrossesBelow:
			if !c.Left.IsSeries() && !c.Right.IsSeries() {
				return fmt.Errorf("condition %d: a cross needs at least one indicator side (metrics and numbers have no history)", i+1)
			}
			if c.Left.Type == OperandMetric || c.Right.Type == OperandMetric {
				return fmt.Errorf("condition %d: a cross cannot use a screener metric, which has only today's value", i+1)
			}
			if c.Within <= 0 {
				c.Within = 1
			}
			if c.Within > MaxWithin {
				return fmt.Errorf("condition %d: within is at most %d sessions", i+1, MaxWithin)
			}
		default:
			return fmt.Errorf("condition %d: unknown operator %q", i+1, c.Op)
		}
		if c.Left.Type == OperandNumber && c.Right.Type == OperandNumber {
			return fmt.Errorf("condition %d compares two numbers", i+1)
		}
	}
	return nil
}

func normalizeOperand(o *Operand) error {
	if o.Mult != nil {
		if math.IsNaN(*o.Mult) || math.IsInf(*o.Mult, 0) || *o.Mult == 0 || math.Abs(*o.Mult) > 1000 {
			return errors.New("multiplier must be a non-zero number up to 1000")
		}
		if *o.Mult == 1 {
			o.Mult = nil
		}
	}
	switch o.Type {
	case OperandNumber:
		if math.IsNaN(o.Value) || math.IsInf(o.Value, 0) {
			return errors.New("invalid number")
		}
		o.Field, o.Key, o.Period, o.Mult = "", "", 0, nil
	case OperandMetric:
		if _, ok := screener.MetricByKey(o.Key); !ok {
			return fmt.Errorf("unknown screener metric %q", o.Key)
		}
		o.Field, o.Period, o.Value = "", 0, 0
	case OperandIndicator:
		f, ok := FieldByKey(o.Field)
		if !ok {
			return fmt.Errorf("unknown indicator %q", o.Field)
		}
		if f.Period == 0 {
			o.Period = 0
		} else {
			if o.Period == 0 {
				o.Period = f.Period
			}
			if o.Period < f.MinPeriod || o.Period > MaxPeriod {
				return fmt.Errorf("%s period must be between %d and %d", f.Label, f.MinPeriod, MaxPeriod)
			}
		}
		o.Key, o.Value = "", 0
	default:
		return fmt.Errorf("operand type must be indicator, metric or number")
	}
	return nil
}

// Label is a short human description of an operand.
func (o Operand) Label() string {
	var s string
	switch o.Type {
	case OperandNumber:
		return fmtNum(o.Value)
	case OperandMetric:
		m, ok := screener.MetricByKey(o.Key)
		s = o.Key
		if ok {
			s = m.Label
		}
	case OperandIndicator:
		f, ok := FieldByKey(o.Field)
		s = o.Field
		if ok {
			s = f.Label
			if f.Period > 0 {
				s = fmt.Sprintf("%s(%d)", f.Label, o.Period)
			}
		}
	}
	if m := o.mult(); m != 1 {
		s = fmtNum(m) + " × " + s
	}
	return s
}

var opText = map[string]string{OpGT: ">", OpGTE: "≥", OpLT: "<", OpLTE: "≤", OpCrossesAbove: "crosses above", OpCrossesBelow: "crosses below"}

// Describe renders a condition as text.
func (c Condition) Describe() string {
	s := c.Left.Label() + " " + opText[c.Op] + " " + c.Right.Label()
	if (c.Op == OpCrossesAbove || c.Op == OpCrossesBelow) && c.Within > 1 {
		s += fmt.Sprintf(" (within %d sessions)", c.Within)
	}
	return s
}

// Describe renders a rule as text.
func (r Rule) Describe() string {
	parts := make([]string, len(r.Conditions))
	for i, c := range r.Conditions {
		parts[i] = c.Describe()
	}
	sep := " AND "
	if r.Combine == "any" {
		sep = " OR "
	}
	return strings.Join(parts, sep)
}

// NeedsBars is the most bars any indicator in the rule needs to warm up.
func (r Rule) NeedsBars() int {
	n := 2
	for _, c := range r.Conditions {
		for _, o := range []Operand{c.Left, c.Right} {
			if o.Type != OperandIndicator {
				continue
			}
			f, _ := FieldByKey(o.Field)
			need := f.warmup(o.Period) + c.Within + 1
			if need > n {
				n = need
			}
		}
	}
	return n
}

func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}
