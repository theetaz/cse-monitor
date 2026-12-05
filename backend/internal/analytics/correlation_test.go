package analytics

import "testing"

func TestCorrelationsHandWorked(t *testing.T) {
	sessions := []string{"d1", "d2", "d3", "d4"}
	closes := map[string]map[string]float64{
		"A": {"d1": 100, "d2": 110, "d3": 99, "d4": 108.9}, // +10%, -10%, +10%
		"B": {"d1": 50, "d2": 60, "d3": 48, "d4": 57.6},    // +20%, -20%, +20%
		"C": {"d1": 100, "d2": 90, "d3": 99, "d4": 89.1},   // -10%, +10%, -10%
		"D": {"d1": 100, "d3": 105},                        // skipped a session: no usable return
	}
	m := Correlations([]string{"A", "B", "C", "D"}, closes, sessions, 3)
	get := func(i, j int) *float64 { return m.Values[i][j] }
	if v := get(0, 1); v == nil || *v != 1 {
		t.Fatalf("A~B = %v, want 1", v)
	}
	if v := get(0, 2); v == nil || *v != -1 {
		t.Fatalf("A~C = %v, want -1", v)
	}
	if v := get(0, 0); v == nil || *v != 1 {
		t.Fatalf("diagonal = %v", v)
	}
	if get(0, 3) != nil || m.Returns[3] != 0 || m.Overlap[0][3] != 0 {
		t.Fatalf("D should have no returns: %v %d", get(0, 3), m.Returns[3])
	}
	if m.Overlap[1][2] != 3 || m.Overlap[2][1] != 3 {
		t.Fatalf("overlap %v", m.Overlap)
	}
	// Below the minimum overlap the cell is n/a.
	m = Correlations([]string{"A", "B"}, closes, sessions, 20)
	if m.Values[0][1] != nil {
		t.Fatal("short overlap must be nil")
	}
}
