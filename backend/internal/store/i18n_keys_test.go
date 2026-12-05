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

func TestSummaryCacheSubjectPerLanguage(t *testing.T) {
	if summaryCacheSubject("JKH.N0000", "en") != "JKH.N0000" || summaryCacheSubject("JKH.N0000", "") != "JKH.N0000" {
		t.Fatal("English summaries keep the plain cache subject")
	}
	if summaryCacheSubject("JKH.N0000", "si") != "JKH.N0000@si" || summaryCacheSubject("JKH.N0000", "ta") != "JKH.N0000@ta" {
		t.Fatal("si/ta summaries need their own cache subject")
	}
}
