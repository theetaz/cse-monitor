package scanner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

func mkBars(closes []float64, vols []float64) []ta.Bar {
	out := make([]ta.Bar, len(closes))
	for i, c := range closes {
		v := 100.0
		if vols != nil {
			v = vols[i]
		}
		out[i] = ta.Bar{Time: fmt.Sprintf("2026-01-%02d", i+1), Close: c, High: c, Low: c, Volume: v}
	}
	return out
}

func ind(field string, period int) Operand {
	return Operand{Type: OperandIndicator, Field: field, Period: period}
}
func num(v float64) Operand { return Operand{Type: OperandNumber, Value: v} }

// Closes 10, 9, 8, 7, 8, 12 with SMA(3): on the 4th bar close 7 < SMA 8, on
// the 5th close 8 > SMA 7.67 (the cross), on the 6th close 12 > SMA 9 (still
// above, no new cross).
func TestCrossWithinSessions(t *testing.T) {
	bars := mkBars([]float64{10, 9, 8, 7, 8, 12}, nil)
	r := Rule{Conditions: []Condition{{Left: ind("close", 0), Op: OpCrossesAbove, Right: ind("sma", 3)}}}
	if err := Normalize(&r); err != nil {
		t.Fatal(err)
	}
	if Evaluate(r, bars, nil).Matched {
		t.Fatal("no cross on the last bar")
	}
	if !Evaluate(r, bars[:5], nil).Matched {
		t.Fatal("cross on bar 5")
	}
	r.Conditions[0].Within = 2
	if !Evaluate(r, bars, nil).Matched {
		t.Fatal("cross within two sessions")
	}
	r.Conditions[0].Op = OpCrossesBelow
	if Evaluate(r, bars, nil).Matched {
		t.Fatal("no downward cross")
	}
}

// Twenty sessions of 100 shares then 250: 250 > 2 × 100 (the previous 20
// sessions' average; today is excluded from it).
func TestVolumeSurgeAgainstPriorAverage(t *testing.T) {
	var c, v []float64
	for i := 0; i < 20; i++ {
		c = append(c, 10)
		v = append(v, 100)
	}
	c = append(c, 11)
	v = append(v, 250)
	two := 2.0
	r := Rule{Conditions: []Condition{{Left: ind("volume", 0), Op: OpGT, Right: Operand{Type: OperandIndicator, Field: "avg_volume", Mult: &two}}}}
	if err := Normalize(&r); err != nil {
		t.Fatal(err)
	}
	o := Evaluate(r, mkBars(c, v), nil)
	if !o.Matched || o.Insufficient {
		t.Fatalf("%+v", o)
	}
	if *o.Values[1].Value != 200 || o.Values[1].Label != "2 × Avg volume(20)" {
		t.Fatalf("values %+v", o.Values)
	}
	v[20] = 199
	if Evaluate(r, mkBars(c, v), nil).Matched {
		t.Fatal("199 is not above 200")
	}
}

func TestRSICrossMatchesTheSeries(t *testing.T) {
	var c []float64
	p := 100.0
	for i := 0; i < 25; i++ {
		p *= 0.97
		c = append(c, p)
	}
	for i := 0; i < 10; i++ {
		p *= 1.04
		c = append(c, p)
	}
	bars := mkBars(c, nil)
	rsi := ta.RSI(ta.Closes(bars), 14)
	cross := -1
	for i := 1; i < len(rsi); i++ {
		if rsi[i-1] <= 30 && rsi[i] > 30 {
			cross = i
			break
		}
	}
	if cross < 0 {
		t.Fatal("test series should cross 30")
	}
	r := Rule{Conditions: []Condition{{Left: ind("rsi", 0), Op: OpCrossesAbove, Right: num(30)}}}
	if err := Normalize(&r); err != nil || r.Conditions[0].Left.Period != 14 {
		t.Fatalf("normalize: %v %+v", err, r)
	}
	if !Evaluate(r, bars[:cross+1], nil).Matched || Evaluate(r, bars[:cross], nil).Matched {
		t.Fatal("RSI cross should match exactly on its bar")
	}
}

func TestMetricOperandsAndAny(t *testing.T) {
	pe := 8.0
	metric := func(k string) *float64 {
		if k == "pe" {
			return &pe
		}
		return nil
	}
	r := Rule{Combine: "any", Conditions: []Condition{
		{Left: Operand{Type: OperandMetric, Key: "pe"}, Op: OpLT, Right: num(10)},
		{Left: Operand{Type: OperandMetric, Key: "dividendYield"}, Op: OpGT, Right: num(5)},
	}}
	if err := Normalize(&r); err != nil {
		t.Fatal(err)
	}
	o := Evaluate(r, mkBars([]float64{1, 2}, nil), metric)
	if !o.Matched || !o.Insufficient || o.Met[1] {
		t.Fatalf("%+v", o)
	}
	r.Combine = "all"
	if Evaluate(r, mkBars([]float64{1, 2}, nil), metric).Matched {
		t.Fatal("missing yield fails an AND rule")
	}
}

func TestNormalizeRejects(t *testing.T) {
	bad := []Rule{
		{},
		{Conditions: []Condition{{Left: num(1), Op: OpGT, Right: num(2)}}},
		{Conditions: []Condition{{Left: ind("nope", 0), Op: OpGT, Right: num(2)}}},
		{Conditions: []Condition{{Left: Operand{Type: OperandMetric, Key: "pe"}, Op: OpCrossesAbove, Right: num(2)}}},
		{Conditions: []Condition{{Left: ind("sma", 1), Op: OpGT, Right: num(2)}}},
		{Conditions: []Condition{{Left: ind("close", 0), Op: "eq", Right: num(2)}}},
		{Combine: "xor", Conditions: []Condition{{Left: ind("close", 0), Op: OpGT, Right: num(2)}}},
	}
	for i, r := range bad {
		if err := Normalize(&r); err == nil {
			t.Fatalf("rule %d should be rejected", i)
		}
	}
}

func TestScanSkipsStaleAndDescribes(t *testing.T) {
	two := 2.0
	r := Rule{Conditions: []Condition{
		{Left: ind("rsi", 14), Op: OpCrossesAbove, Right: num(30)},
		{Left: ind("close", 0), Op: OpGT, Right: ind("sma", 50)},
		{Left: ind("volume", 0), Op: OpGT, Right: Operand{Type: OperandIndicator, Field: "avg_volume", Period: 20, Mult: &two}},
	}}
	if err := Normalize(&r); err != nil {
		t.Fatal(err)
	}
	want := "RSI(14) crosses above 30 AND Close > SMA(50) AND Volume > 2 × Avg volume(20)"
	if r.Describe() != want {
		t.Fatalf("describe = %q", r.Describe())
	}
	up := Rule{Conditions: []Condition{{Left: ind("close", 0), Op: OpGT, Right: num(5)}}}
	_ = Normalize(&up)
	fresh := mkBars([]float64{4, 6}, nil)
	stale := mkBars([]float64{9}, nil)
	res := Scan(up, []Input{{Symbol: "A", Bars: fresh}, {Symbol: "B", Bars: stale}, {Symbol: "C"}}, "")
	if res.AsOf != "2026-01-02" || res.Matched != 1 || res.Stale != 2 || res.Hits[0].Symbol != "A" || *res.Hits[0].ChangePct != 50 {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "not buy or sell signals") {
		t.Fatal("hits must be labelled as descriptive")
	}
}

func TestLatest(t *testing.T) {
	var bars []ta.Bar
	for i := 1; i <= 5; i++ {
		bars = append(bars, ta.Bar{Time: fmt.Sprintf("2026-01-0%d", i), Close: float64(i), High: float64(i), Low: float64(i), Volume: 100})
	}
	v := Latest(Operand{Type: OperandIndicator, Field: "sma", Period: 3}, bars, nil)
	if v == nil || *v != 4 {
		t.Fatalf("sma3 = %v, want 4", v)
	}
	if Latest(Operand{Type: OperandIndicator, Field: "sma", Period: 10}, bars, nil) != nil {
		t.Fatal("sma10 on 5 bars should be nil")
	}
	m := Latest(Operand{Type: OperandMetric, Key: "pe"}, bars, func(string) *float64 { x := 7.5; return &x })
	if m == nil || *m != 7.5 {
		t.Fatalf("metric = %v", m)
	}
}
