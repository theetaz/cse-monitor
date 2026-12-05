package cse

import (
	"os"
	"testing"
)

func TestParseDailyMarketSummarySample(t *testing.T) {
	raw, err := os.ReadFile("testdata/daily_market_summery.json")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseDailyMarketSummary(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(rows))
	}
	d := rows[0]
	if d.TradeDate != "2026-12-04" || rows[1].TradeDate != "2026-12-03" {
		t.Fatalf("dates %s %s", d.TradeDate, rows[1].TradeDate)
	}
	if d.ForeignPurchases == nil || *d.ForeignPurchases != 2.2576784e7 || *d.ForeignSales != 1.1475914e7 {
		t.Fatalf("foreign %v %v", d.ForeignPurchases, d.ForeignSales)
	}
	// Net foreign flow = 22,576,784 - 11,475,914 = 11,100,870.
	if nf := d.NetForeign(); nf == nil || *nf != 11100870 {
		t.Fatalf("net foreign %v", nf)
	}
	if *d.MarketPE != 10.9 || *d.MarketPBV != 1.3 || *d.MarketDY != 3.2 {
		t.Fatalf("valuation %v %v %v", *d.MarketPE, *d.MarketPBV, *d.MarketDY)
	}
	if *d.Trades != 14049 || *d.TradesForeign != 283 || *d.ListedCompanies != 289 || *d.TradedCompanies != 265 {
		t.Fatalf("counts %v %v %v %v", *d.Trades, *d.TradesForeign, *d.ListedCompanies, *d.TradedCompanies)
	}
	if *d.ShareVolume != 96785952 || *d.MarketCap != 7.623044689937e12 {
		t.Fatalf("volume/cap %v %v", *d.ShareVolume, *d.MarketCap)
	}
	if d.GovernmentDebtValue == nil || *d.GovernmentDebtValue != 0 {
		t.Fatalf("government debt should be a published zero, got %v", d.GovernmentDebtValue)
	}
	if *d.ASPI != 21106.4 || *d.SPSL20 != 6033.93 {
		t.Fatalf("indices %v %v", *d.ASPI, *d.SPSL20)
	}
}

func TestParseDailyMarketSummaryShapes(t *testing.T) {
	flat := `[{"tradeDate":1796322600000,"per":0,"equityForeignPurchase":5,"equityForeignSales":7}]`
	rows, err := ParseDailyMarketSummary([]byte(flat))
	if err != nil || len(rows) != 1 {
		t.Fatalf("flat: %v %d", err, len(rows))
	}
	if rows[0].MarketPE != nil {
		t.Error("a zero P/E is not published data and must be nil")
	}
	if nf := rows[0].NetForeign(); nf == nil || *nf != -2 {
		t.Errorf("net foreign %v", nf)
	}
	one := `{"tradeDate":1796322600000}`
	if rows, err := ParseDailyMarketSummary([]byte(one)); err != nil || len(rows) != 1 || rows[0].NetForeign() != nil {
		t.Fatalf("single: %v %v", err, rows)
	}
	if _, err := ParseDailyMarketSummary([]byte(`"oops"`)); err == nil {
		t.Error("want an error for a non-object body")
	}
}
