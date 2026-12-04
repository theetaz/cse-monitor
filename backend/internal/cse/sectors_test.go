package cse

import "testing"

func TestClassifySector(t *testing.T) {
	cases := []struct {
		sym  string
		name string
		want string
	}{
		{"JKH.N0000", "JOHN KEELLS HOLDINGS PLC", "Capital Goods"},
		{"COMB.N0000", "COMMERCIAL BANK OF CEYLON PLC", "Banks"},
		{"LOLC.N0000", "LOLC HOLDINGS PLC", "Diversified Financials"},
		{"LIOC.N0000", "LANKA IOC PLC", "Energy"},
		{"TJL.N0000", "TEEJAY LANKA PLC", "Consumer Durables & Apparel"},
		{"TEST.N0000", "CEYLON TEA PLANTATIONS PLC", "Food, Beverage & Tobacco"},
		{"TEST2.N0000", "LANKA HOSPITALS MEDICAL PLC", "Health Care Equipment & Services"},
	}
	for _, tc := range cases {
		if got := ClassifySector(tc.sym, tc.name); got != tc.want {
			t.Errorf("ClassifySector(%q, %q) = %q, want %q", tc.sym, tc.name, got, tc.want)
		}
	}
}
