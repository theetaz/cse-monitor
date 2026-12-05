package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// The web client translates server-supplied labels by stable key fields. These tests pin the
// JSON names of those fields so a rename cannot silently drop a translation back to English.

func TestCoInvestorLinkCarriesCategoryKey(t *testing.T) {
	b, err := json.Marshal(CoInvestorLink{Name: "X", InvestorType: holders.CategoryLabel(holders.CatFund), Category: holders.CatFund})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"category":"fund"`) || !strings.Contains(string(b), `"investorType":"Fund"`) {
		t.Fatalf("unexpected JSON %s", b)
	}
}
