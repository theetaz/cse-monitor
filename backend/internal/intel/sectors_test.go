package intel

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

func f(v float64) *float64 { return &v }

func TestAggregateSectorsHandWorked(t *testing.T) {
	rows := []screener.Row{
		// Bank A: price 100, cap 1,000 (10 shares), EPS 20 -> earnings 200;
		// NAVPS 50 -> book 500; DY 5% -> dividends 50.
		{Symbol: "A.N0000", Sector: "Banks", OfficialSector: true, Price: 100, MarketCap: 1000, Pct: 1,
			EPSTTM: f(20), NAVPS: f(50), DividendYield: f(5), Turnover: 10},
		// Bank B: price 10, cap 3,000 (300 shares), EPS -1 -> earnings -300... loss-maker;
		// NAVPS 20 -> book 6,000; no dividend data.
		{Symbol: "B.N0000", Sector: "Banks", OfficialSector: true, Price: 10, MarketCap: 3000, Pct: -2,
			EPSTTM: f(-1), NAVPS: f(20), Turnover: 30},
		// Non-voting line of A: price 80, cap 400 (5 shares), same EPS 20 -> earnings 100.
		{Symbol: "A.X0000", Sector: "Banks", OfficialSector: true, Price: 80, MarketCap: 400,
			EPSTTM: f(20), Turnover: 0},
		// Heuristic sector and a warrant are ignored.
		{Symbol: "C.N0000", Sector: "Banks", OfficialSector: false, Price: 1, MarketCap: 99999},
		{Symbol: "A.W0001", Sector: "Banks", OfficialSector: true, Price: 1, MarketCap: 99999},
		{Symbol: "D.N0000", Sector: "Insurance", OfficialSector: true, Price: 5, MarketCap: 600},
	}
	medians := map[string]screener.SectorStats{"Banks": {PE: &screener.Stat{Median: 7, N: 3}}}
	idx := map[string]SectorIndex{"Banks": {Code: "BNK", Turnover: f(100)}}
	out := AggregateSectors(rows, medians, idx)
	if len(out) != 2 || out[0].Sector != "Banks" {
		t.Fatalf("%+v", out)
	}
	b := out[0]
	// Earnings 200 - 300 + 100 = 0 -> no aggregate P/E (combined earnings not positive).
	if b.PE != nil || b.PENote == "" {
		t.Fatalf("pe = %v note %q", b.PE, b.PENote)
	}
	// Book 500 + 6,000 = 6,500 over cap 4,000 -> P/B 0.62; covers 4,000 / 4,400 = 90.9%.
	if b.PB == nil || *b.PB != 0.62 || *b.PBCoveragePct != 90.9 {
		t.Fatalf("pb %v cov %v", b.PB, b.PBCoveragePct)
	}
	// Dividends 50 over cap 1,000 -> 5%; covers 1,000 / 4,400 = 22.7%.
	if b.DY == nil || *b.DY != 5 || *b.DYCoveragePct != 22.7 {
		t.Fatalf("dy %v cov %v", b.DY, b.DYCoveragePct)
	}
	// ROE uses lines with both: earnings 200 - 300 = -100 over book 6,500 = -1.54%.
	if b.ROE == nil || *b.ROE != -1.54 {
		t.Fatalf("roe %v", b.ROE)
	}
	if b.Issuers != 2 || b.Lines != 3 || b.MarketCap != 4400 || b.Turnover != 100 || b.IndexCode != "BNK" {
		t.Fatalf("counts %+v", b)
	}
	if *b.ProfitablePct != 50 || b.Advancers != 1 || b.Decliners != 1 || *b.PEMedian != 7 {
		t.Fatalf("profitable %v adv %d dec %d", *b.ProfitablePct, b.Advancers, b.Decliners)
	}
	// Market cap share: 4,400 of 5,000.
	if *b.MarketCapPct != 88 {
		t.Fatalf("cap share %v", *b.MarketCapPct)
	}
	if !out[1].ValuationPending {
		t.Fatal("a sector without inputs must be flagged")
	}

	// With positive earnings: drop B's loss -> earnings 300 over cap 1,400 -> P/E 4.67.
	rows[1].EPSTTM = nil
	out = AggregateSectors(rows, nil, nil)
	if out[0].PE == nil || *out[0].PE != 4.67 || out[0].PENote != "" {
		t.Fatalf("pe %v note %q", out[0].PE, out[0].PENote)
	}

	// Earnings barely positive: A at EPS -9.9 (-99) plus A.X (+100) = 1 over
	// cap 1,400 -> P/E 1,400, flagged as not meaningful.
	rows[0].EPSTTM = f(-9.9)
	out = AggregateSectors(rows, nil, nil)
	if out[0].PE == nil || *out[0].PE != 1400 || out[0].PENote == "" {
		t.Fatalf("near-zero earnings pe %v note %q", out[0].PE, out[0].PENote)
	}
}
