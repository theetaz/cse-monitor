package screener

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSL20LinesOnePerCompany(t *testing.T) {
	b, err := os.ReadFile("../cse/testdata/spsl.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Rows []struct {
			Symbol string `json:"symbol"`
		} `json:"reqSNPIndices"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	var syms []string
	for _, r := range raw.Rows {
		syms = append(syms, r.Symbol)
	}
	if len(syms) != 23 {
		t.Fatalf("fixture has %d rows", len(syms))
	}
	set := SL20Lines(syms)
	if len(set) != 20 {
		t.Fatalf("%d lines, want 20: %v", len(set), set)
	}
	if !set["COMB.N0000"] || set["COMB.X0000"] || set["HNB.X0000"] || set["CIC.X0000"] {
		t.Fatalf("set %v", set)
	}
	// A non-voting line on its own stands for its company.
	if s := SL20Lines([]string{"ABC.X0000", "DEF.N0000"}); !s["ABC.X0000"] || len(s) != 2 {
		t.Fatalf("set %v", s)
	}
}
