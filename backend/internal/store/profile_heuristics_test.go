package store

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestSmartScoreLabelsAreHeuristic(t *testing.T) {
	q := cse.StockQuote{Pct: 3, Return1Y: f64(30), RSI14: f64(55), PE: f64(8), PB: f64(1), DividendYield: f64(6), CrossingVolume: 10}
	score, label, factors := computeSmartScore(q, nil)
	if label != "HEURISTIC: MANY POSITIVE FACTORS" {
		t.Fatalf("label %q (score %d)", label, score)
	}
	withoutCrossing := q
	withoutCrossing.CrossingVolume = 0
	s2, _, _ := computeSmartScore(withoutCrossing, nil)
	if s2 != score {
		t.Fatalf("crossings must not change the score: %d vs %d", score, s2)
	}
	found := false
	for _, f := range factors {
		if f == "Negotiated crossing today" {
			found = true
		}
	}
	if !found {
		t.Fatalf("factors %v", factors)
	}
}
