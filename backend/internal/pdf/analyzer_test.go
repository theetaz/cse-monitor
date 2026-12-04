package pdf

import "testing"

func TestMatchMetric(t *testing.T) {
	sample := `
	Statement of Profit or Loss
	Basic Earnings Per Share (Rs.)        1.45     0.98
	Net Assets Per Share (Rs.)           24.80    22.10
	`
	eps := matchMetric(epsRe, sample)
	if eps == nil || *eps != 1.45 {
		t.Fatalf("expected EPS 1.45, got %v", eps)
	}
	nav := matchMetric(navRe, sample)
	if nav == nil || *nav != 24.80 {
		t.Fatalf("expected NAV 24.80, got %v", nav)
	}

	negSample := `Basic Earnings per share   (0.75)`
	negEps := matchMetric(epsRe, negSample)
	if negEps == nil || *negEps != -0.75 {
		t.Fatalf("expected negative EPS -0.75, got %v", negEps)
	}
}
