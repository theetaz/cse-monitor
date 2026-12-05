package holders

import "testing"

func TestTrajectoryUsesHoldingsKnownAtEachDate(t *testing.T) {
	// Hand-worked: A held 100 from 2026-01-01; B's first table (50 shares) is dated 2026-01-03.
	//   d1: 100*10 = 1000                       (TWR 0)
	//   d2: 100*11 = 1100; r = 100/1000 = 10%    (TWR 10%)
	//   d3: 100*12 + 50*22 = 2300; r on d2 holdings (A only) = 100/1100 -> cum 1.1*1.0909 = 1.2 (20%)
	//   d4: 100*12 + 50*24 = 2400; r = (0 + 50*2)/(1200 + 1100) = 4.3478% -> cum 1.252174 (25.22%)
	pos := map[string][]Position{
		"A": {{AsOf: "2026-01-01", Shares: 100}},
		"B": {{AsOf: "2026-01-03", Shares: 50}},
	}
	closes := map[string][]Bar{
		"A": {{"2026-01-01", 10}, {"2026-01-02", 11}, {"2026-01-03", 12}, {"2026-01-04", 12}},
		"B": {{"2026-01-01", 20}, {"2026-01-02", 20}, {"2026-01-03", 22}, {"2026-01-04", 24}},
	}
	pts, g := Trajectory(pos, closes, "2026-01-01")
	want := []TrajectoryPoint{
		{"2026-01-01", 1000, 0, 1},
		{"2026-01-02", 1100, 10, 1},
		{"2026-01-03", 2300, 20, 2},
		{"2026-01-04", 2400, 25.22, 2},
	}
	if len(pts) != len(want) {
		t.Fatalf("points = %+v", pts)
	}
	for i := range want {
		if pts[i] != want[i] {
			t.Errorf("point %d = %+v, want %+v", i, pts[i], want[i])
		}
	}
	if g == nil || *g != 25.22 {
		t.Errorf("growth = %v", g)
	}
}

func TestTrajectoryDropsExitedHoldingsAndSkipsCorporateActions(t *testing.T) {
	pos := map[string][]Position{
		// Holder left A's top 20 in the table dated 2026-01-03.
		"A": {{AsOf: "2026-01-03", Shares: 0}, {AsOf: "2026-01-01", Shares: 100}},
		// B splits 1:2 on 2026-01-03: the price halves; the holding is not restated until the next table.
		"B": {{AsOf: "2026-01-01", Shares: 10}},
	}
	closes := map[string][]Bar{
		"A": {{"2026-01-01", 10}, {"2026-01-02", 10}, {"2026-01-03", 10}},
		"B": {{"2026-01-01", 100}, {"2026-01-02", 100}, {"2026-01-03", 50}},
	}
	pts, g := Trajectory(pos, closes, "2026-01-01")
	if len(pts) != 3 || pts[2].Companies != 1 || pts[2].ValueLKR != 500 {
		t.Fatalf("points = %+v", pts)
	}
	if g == nil || *g != 0 {
		t.Errorf("split day must not count as a loss: growth = %v", *g)
	}
}

func TestValueAt(t *testing.T) {
	pos := map[string][]Position{
		"A": {{AsOf: "2026-03-31", Shares: 100}, {AsOf: "2026-06-30", Shares: 200}},
		"B": {{AsOf: "2026-06-30", Shares: 10}},
	}
	closes := map[string][]Bar{
		"A": {{"2026-06-27", 5}, {"2026-03-31", 4}, {"2026-07-01", 6}},
		"B": {{"2026-06-30", 30}},
	}
	if v, n := ValueAt(pos, closes, "2026-03-31"); v != 400 || n != 1 {
		t.Errorf("Q1 = %v (%d)", v, n)
	}
	// A: 200 shares at the last close on or before 2026-06-30 (5); B: 10 * 30.
	if v, n := ValueAt(pos, closes, "2026-06-30"); v != 1300 || n != 2 {
		t.Errorf("Q2 = %v (%d)", v, n)
	}
}
