package filings

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// NTB on 4 Dec 2026: two rights lines traded beside the voting and non-voting shares. Counting
// them as issued shares put group NAV per share at 259.94 instead of 295.38.
var ntbStocks = []cse.StockQuote{
	{Symbol: "NTB.N0000", Price: 305, MarketCap: 87_989_922_140, ShareClass: "N"},
	{Symbol: "NTB.X0000", Price: 329.5, MarketCap: 14_806_154_331, ShareClass: "X"},
	{Symbol: "NTB.R0000", Price: 1.6, MarketCap: 62_943_609.6, ShareClass: "R"},
	{Symbol: "NTB.R0001", Price: 13, MarketCap: 79_657_890}, // class from the suffix
}

func TestIssuedSharesExcludesRightsLines(t *testing.T) {
	if n := IssuedShares(ntbStocks, "NTB.N0000"); n != 288_491_548+44_935_218 {
		t.Fatalf("shares %v", n)
	}
	q := QuoteRefFrom(ntbStocks, "NTB.R0000")
	if q.Price != 305 || q.MarketCap != 87_989_922_140+14_806_154_331 || q.Shares != 333_426_766 {
		t.Fatalf("rights line quote ref %+v", q)
	}
	if q := QuoteRefFrom(ntbStocks, "NTB.X0000"); q.Price != 329.5 {
		t.Fatalf("X price %v", q.Price)
	}
}

func TestSharesInIssueByIssuer(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	secs := []cse.Security{
		// CINS.N0000 did not trade on 4 Dec 2026, so market cap / price saw only the X line.
		{Symbol: "CINS.N0000", CompanyCode: "CINS", ShareClass: "N", SharesInIssue: n(20_000_000), ListingStatus: "active"},
		{Symbol: "CINS.X0000", CompanyCode: "CINS", ShareClass: "X", SharesInIssue: n(6_414_480), ListingStatus: "active"},
		{Symbol: "NTB.N0000", CompanyCode: "NTB", ShareClass: "N", SharesInIssue: n(288_491_548), ListingStatus: "active"},
		{Symbol: "NTB.R0000", CompanyCode: "NTB", ShareClass: "R", SharesInIssue: n(39_339_756), ListingStatus: "active"},
		{Symbol: "AAF.N0000", CompanyCode: "AAF", ShareClass: "N", ListingStatus: "active"}, // count unknown
		{Symbol: "OLD.N0000", CompanyCode: "OLD", ShareClass: "N", SharesInIssue: n(5), ListingStatus: "delisted"},
	}
	got := SharesInIssueByIssuer(secs)
	if got["CINS"] != 26_414_480 || got["NTB"] != 288_491_548 || len(got) != 2 {
		t.Fatalf("%v", got)
	}
}
