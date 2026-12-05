package store

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
)

func TestFYEFromSecurity(t *testing.T) {
	cases := map[string]time.Month{"31-Mar": time.March, "December": time.December, "30 June": time.June, "": 0, "n/a": 0}
	for in, want := range cases {
		if got := fyeFromSecurity(cse.Security{FinYearEnd: in}, true); got != want {
			t.Errorf("%q -> %v, want %v", in, got, want)
		}
	}
	if fyeFromSecurity(cse.Security{FinYearEnd: "31-Mar"}, false) != 0 {
		t.Error("missing security should give 0")
	}
}

func TestPeerPointFromRatios(t *testing.T) {
	pe, roe := 8.5, 14.0
	groups := []filings.RatioGroup{
		{Key: "profitability", Ratios: []filings.Ratio{{Key: "roe", Value: &roe}}},
		{Key: "valuation", Ratios: []filings.Ratio{{Key: "pe", Value: &pe}, {Key: "pb", Reason: "no NAV"}}},
	}
	p := peerPoint("ABC.N0000", groups)
	if p.PE == nil || *p.PE != 8.5 || p.ROE == nil || *p.ROE != 14 || p.PB != nil || p.Symbol != "ABC.N0000" {
		t.Errorf("peer point %+v", p)
	}
}

func TestSectorMembersOneLinePerIssuer(t *testing.T) {
	s := &MarketStore{stocks: []cse.StockQuote{
		{Symbol: "AAA.X0000", ShareClass: "X", Sector: "Capital Goods"},
		{Symbol: "AAA.N0000", ShareClass: "N", Sector: "Capital Goods"},
		{Symbol: "BBB.N0000", ShareClass: "N", Sector: "CAPITAL GOODS."},
		{Symbol: "BBB.W0021", ShareClass: "W", Sector: "Capital Goods"},
		{Symbol: "CCC.N0000", ShareClass: "N", Sector: "Banks"},
	}}
	got := s.sectorMembers(filings.SectorKey("Capital Goods"))
	if len(got) != 2 || got[0].Symbol != "AAA.N0000" || got[1].Symbol != "BBB.N0000" {
		t.Errorf("members %+v", got)
	}
}
