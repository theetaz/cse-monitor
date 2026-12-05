package holders

import (
	"testing"
	"time"
)

func rowsFor(sym string, at time.Time, pcts ...float64) []ConcentrationRow {
	var out []ConcentrationRow
	for i, p := range pcts {
		out = append(out, ConcentrationRow{Symbol: sym, AsOf: at, Rank: i + 1, Pct: p})
	}
	return out
}

func twenty(first float64, rest float64) []float64 {
	v := []float64{first}
	for i := 1; i < 20; i++ {
		v = append(v, rest)
	}
	return v
}

func TestConcentrationHistoryHandWorked(t *testing.T) {
	q3 := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	q3early := time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)
	q2 := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	var rows []ConcentrationRow
	// AAA: 50 then 19 x 2 -> top5 58, top10 68, top20 88
	rows = append(rows, rowsFor("AAA", q3, twenty(50, 2)...)...)
	// AAA earlier in the same quarter is superseded by the 30 Sep table
	rows = append(rows, rowsFor("AAA", q3early, twenty(10, 1)...)...)
	// BBB: 70 then 19 x 1 -> top5 74, top10 79, top20 89
	rows = append(rows, rowsFor("BBB", q3, twenty(70, 1)...)...)
	// CCC: 80 then 19 x 1 -> top5 84, top10 89, top20 99 (highly concentrated)
	rows = append(rows, rowsFor("CCC", q3, twenty(80, 1)...)...)
	// DDD: only 8 ranks -> top5 only
	rows = append(rows, rowsFor("DDD", q3, 30, 10, 5, 5, 5, 1, 1, 1)...)
	// EEE: parse error, sums to 150 -> excluded
	rows = append(rows, rowsFor("EEE", q3, twenty(131, 1)...)...)
	// Q2: AAA only
	rows = append(rows, rowsFor("AAA", q2, twenty(40, 2)...)...)

	caps := map[string]float64{"AAA": 300, "BBB": 100}
	h := BuildConcentrationHistory(rows, caps)
	if h.Excluded != 1 {
		t.Fatalf("excluded %d, want 1", h.Excluded)
	}
	if len(h.Quarters) != 2 || h.Quarters[0].Quarter != "2026-Q2" || h.Quarters[1].Quarter != "2026-Q3" {
		t.Fatalf("quarters %+v", h.Quarters)
	}
	q := h.Quarters[1]
	if q.Companies != 4 || q.QuarterEnd != "2026-09-30" || !q.Thin {
		t.Fatalf("q3 %+v", q)
	}
	// top20: AAA 88, BBB 89, CCC 99 -> median 89, mean 92, p25 88.5, p75 94
	if q.Top20.N != 3 || *q.Top20.Median != 89 || *q.Top20.Mean != 92 || *q.Top20.P25 != 88.5 || *q.Top20.P75 != 94 {
		t.Fatalf("top20 %+v", q.Top20)
	}
	// cap-weighted top20: (300*88 + 100*89) / 400 = 88.25
	if *q.Top20.CapWeighted != 88.25 {
		t.Fatalf("cap weighted %v", *q.Top20.CapWeighted)
	}
	// top5: AAA 58, BBB 74, CCC 84, DDD 55 -> median (58+74)/2 = 66
	if q.Top5.N != 4 || *q.Top5.Median != 66 {
		t.Fatalf("top5 %+v", q.Top5)
	}
	if q.HighlyConcentrated != 1 {
		t.Fatalf("highly concentrated %d", q.HighlyConcentrated)
	}
	// Q2 AAA: 40 + 19*2 = 78
	if *h.Quarters[0].Top20.Median != 78 {
		t.Fatalf("q2 %+v", h.Quarters[0].Top20)
	}
}
