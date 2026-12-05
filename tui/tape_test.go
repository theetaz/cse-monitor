package main

import "testing"

func f64(v float64) *float64 { return &v }

func sampleStocks() []stockRow {
	return []stockRow{
		{Symbol: "JKH.N0000", Name: "John Keells Holdings", Sector: "Capital Goods", SectorSource: officialSectorSource, Price: 200, Pct: 1.5, Turnover: 9e8, Volume: 4e6, MarketCap: 3e11, CrossingVolume: 100000, CrossingValue: f64(2e7), CrossingValueSource: "detailedTrades"},
		{Symbol: "COMB.N0000", Name: "Commercial Bank", Sector: "Banks", SectorSource: officialSectorSource, Price: 120, Pct: -0.5, Turnover: 5e8, Volume: 3e6, MarketCap: 2e11},
		{Symbol: "LOLC.N0000", Name: "LOLC Holdings", Sector: "Diversified Financials", SectorSource: officialSectorSource, Price: 400, Pct: 3.2, Turnover: 2e8, Volume: 5e5, MarketCap: 1.9e11, CrossingVolume: 5000},
		{Symbol: "ABC.N0000", Name: "Abc Plc", Sector: "Banks", SectorSource: "heuristic_fallback", Price: 10, Pct: 0, Turnover: 1e6, Volume: 1e5, MarketCap: 1e9},
	}
}

func symbols(rows []stockRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Symbol
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestApplyTapeSorts(t *testing.T) {
	st := sampleStocks()
	if got := symbols(applyTape(st, tapeFilter{})); !eq(got, []string{"JKH.N0000", "COMB.N0000", "LOLC.N0000", "ABC.N0000"}) {
		t.Fatalf("turnover sort = %v", got)
	}
	if got := symbols(applyTape(st, tapeFilter{sortIdx: sortIndex("pct")})); !eq(got, []string{"LOLC.N0000", "JKH.N0000", "ABC.N0000", "COMB.N0000"}) {
		t.Fatalf("pct sort = %v", got)
	}
	if got := symbols(applyTape(st, tapeFilter{sortIdx: sortIndex("pct"), reverse: true})); got[0] != "COMB.N0000" {
		t.Fatalf("reversed pct sort = %v", got)
	}
	if got := symbols(applyTape(st, tapeFilter{sortIdx: sortIndex("symbol")})); got[0] != "ABC.N0000" {
		t.Fatalf("symbol sort = %v", got)
	}
}

func TestApplyTapeFilters(t *testing.T) {
	st := sampleStocks()
	if got := symbols(applyTape(st, tapeFilter{query: "keells"})); !eq(got, []string{"JKH.N0000"}) {
		t.Fatalf("query = %v", got)
	}
	if got := symbols(applyTape(st, tapeFilter{sector: "banks"})); !eq(got, []string{"COMB.N0000", "ABC.N0000"}) {
		t.Fatalf("sector = %v", got)
	}
	// Crossings: only stocks with negotiated trades; the backend value is
	// used as is and a missing value sorts last instead of being estimated.
	got := applyTape(st, tapeFilter{crossings: true, sortIdx: sortIndex("crossing")})
	if !eq(symbols(got), []string{"JKH.N0000", "LOLC.N0000"}) {
		t.Fatalf("crossings = %v", symbols(got))
	}
	if _, ok := crossingValueOf(got[1]); ok {
		t.Fatal("LOLC has no backend crossing value and must not be estimated")
	}
}

func TestSectorListAndCycle(t *testing.T) {
	opts := sectorList(sampleStocks())
	if len(opts) != 3 || opts[0].name != "Banks" || !opts[0].official || opts[0].count != 2 {
		t.Fatalf("sectors = %+v", opts)
	}
	if got := cycleSector(opts, "", true); got != "Banks" {
		t.Fatalf("next from all = %q", got)
	}
	if got := cycleSector(opts, "", false); got != opts[len(opts)-1].name {
		t.Fatalf("prev from all = %q", got)
	}
	if got := cycleSector(opts, opts[len(opts)-1].name, true); got != "" {
		t.Fatalf("wrap to all = %q", got)
	}
}
