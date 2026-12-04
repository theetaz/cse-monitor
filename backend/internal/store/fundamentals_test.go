package store

import "testing"

func TestParseDividendPerShare(t *testing.T) {
	cases := []struct {
		remarks string
		want    float64
		ok      bool
	}{
		{"Interim dividend of Rs.0.10 per share for the Financial year 2026/2027", 0.10, true},
		{"First and final cash dividend of Rs. 4.50 per voting share", 4.50, true},
		{"Declared LKR 12.25 per ordinary share", 12.25, true},
		{"Notice of Annual General Meeting", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseDividendPerShare(tc.remarks)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseDividendPerShare(%q) = (%v, %v), want (%v, %v)", tc.remarks, got, ok, tc.want, tc.ok)
		}
	}
}
