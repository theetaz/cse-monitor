package screener

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func row(sym, name, sector string, pe, pb, dy *float64) Row {
	short := issuerOf(sym)
	return Row{Symbol: sym, ShortSymbol: short, Name: name, Sector: sector, OfficialSector: sector != "",
		Price: 10, MarketCap: 1e9, Turnover: 1e6, PE: pe, PB: pb, DividendYield: dy}
}

func eq(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %v", name, want)
	}
	if math.Abs(*got-want) > 0.01 {
		t.Fatalf("%s = %v, want %v", name, *got, want)
	}
}

func TestSectorMediansOneLinePerIssuer(t *testing.T) {
	rows := []Row{
		row("AAA.N0000", "Alpha", "Banks", f(4), f(0.5), f(8)),
		row("AAA.X0000", "Alpha", "Banks", f(3), f(0.4), f(9)), // same issuer: ignored
		row("BBB.N0000", "Beta", "Banks", f(6), f(1.0), f(4)),
		row("CCC.N0000", "Gamma", "Banks", f(10), f(1.5), nil),
		row("DDD.N0000", "Delta", "Banks", f(-5), nil, f(2)), // loss-maker: no positive P/E
		row("EEE.N0000", "Eps", "Banks", nil, f(2.0), f(0)),
		row("FFF.N0000", "Phi", "", f(1), f(1), f(1)), // heuristic sector: ignored
	}
	m := SectorMedians(rows)
	b := m["Banks"]
	if b.Issuers != 5 {
		t.Fatalf("issuers = %d", b.Issuers)
	}
	eq(t, "PE median", f(b.PE.Median), 6)    // 4, 6, 10
	eq(t, "PB median", f(b.PB.Median), 1.25) // 0.5, 1.0, 1.5, 2.0
	eq(t, "DY median", f(b.DY.Median), 3)    // 0, 2, 4, 8
	if b.PE.N != 3 || b.PEPositive != 3 {
		t.Fatalf("PE n = %d", b.PE.N)
	}
	if _, ok := m[""]; ok {
		t.Fatal("rows without an official sector must not form a group")
	}
	small := SectorMedians([]Row{row("A.N0000", "a", "Tiny", f(5), nil, nil), row("B.N0000", "b", "Tiny", f(7), nil, nil)})
	if small["Tiny"].PE != nil {
		t.Fatal("fewer than 3 issuers must not give a median")
	}
}

func TestVerdicts(t *testing.T) {
	st := &Stat{Median: 10, N: 5}
	cases := []struct {
		v    float64
		want string
		rel  float64
	}{{8, "cheap", -20}, {8.1, "fair", -19}, {12.4, "fair", 24}, {12.5, "high", 25}, {20, "high", 100}}
	for _, c := range cases {
		got := MultipleVerdict(f(c.v), st, "Banks")
		if got.Label != c.want || math.Abs(got.RelPct-c.rel) > 0.01 {
			t.Fatalf("P/E %v: %s %.1f, want %s %.1f", c.v, got.Label, got.RelPct, c.want, c.rel)
		}
	}
	if MultipleVerdict(f(-3), st, "x") != nil || MultipleVerdict(nil, st, "x") != nil || MultipleVerdict(f(5), nil, "x") != nil {
		t.Fatal("verdicts need a positive value and a median")
	}
	// Yield: higher is the cheap side.
	if v := YieldVerdict(f(6), &Stat{Median: 4, N: 3}, "x"); v.Label != "cheap" {
		t.Fatalf("yield 6 vs 4 = %s", v.Label)
	}
	if v := YieldVerdict(f(3), &Stat{Median: 4, N: 3}, "x"); v.Label != "high" {
		t.Fatalf("yield 3 vs 4 = %s", v.Label)
	}
}

func TestQueryRangeFiltersCountMissing(t *testing.T) {
	rows := []Row{
		row("AAA.N0000", "Alpha", "Banks", f(4), nil, nil),
		row("BBB.N0000", "Beta", "Banks", f(15), nil, nil),
		row("CCC.N0000", "Gamma", "Banks", nil, nil, nil),
		row("DDD.N0000", "Delta", "Banks", nil, nil, nil),
	}
	res := Query(rows, Spec{Ranges: []Range{{Metric: "pe", Max: f(10)}}}, Context{})
	if res.Matched != 1 || res.Rows[0].Symbol != "AAA.N0000" {
		t.Fatalf("matched %d", res.Matched)
	}
	if res.Excluded.Total != 2 || res.Excluded.ByMetric["pe"] != 2 || res.Failed != 1 {
		t.Fatalf("excluded %+v failed %d", res.Excluded, res.Failed)
	}
	if len(res.Notes) == 0 || !strings.Contains(res.Notes[len(res.Notes)-1], "2 stocks excluded") {
		t.Fatalf("notes %v", res.Notes)
	}
	inc := Query(rows, Spec{Ranges: []Range{{Metric: "pe", Max: f(10)}}, IncludeNA: true}, Context{})
	if inc.Matched != 3 || inc.Excluded.Total != 0 || inc.Excluded.ByMetric["pe"] != 2 {
		t.Fatalf("include n/a: matched %d excluded %+v", inc.Matched, inc.Excluded)
	}
	// n/a rows sort last.
	if inc.Rows[0].Symbol != "AAA.N0000" || len(inc.Rows[2].MissingFilterFields) != 1 {
		t.Fatalf("rows %+v", inc.Rows)
	}
}

func TestQueryPresetCountsMissing(t *testing.T) {
	rows := []Row{
		row("AAA.N0000", "Alpha", "Banks", f(4), nil, nil),
		row("BBB.N0000", "Beta", "Banks", f(2), nil, nil),
		row("CCC.N0000", "Gamma", "Banks", nil, nil, nil),
	}
	res := Query(rows, Spec{Preset: "best_pe"}, Context{})
	if res.Matched != 2 || res.Rows[0].Symbol != "BBB.N0000" || res.Excluded.ByMetric["pe"] != 1 {
		t.Fatalf("best_pe: %+v", res)
	}
	sl := Query(rows, Spec{Preset: "sl20"}, Context{SL20Reason: "upstream down"})
	if sl.Preset == nil || sl.Preset.Available || len(sl.Rows) != 0 {
		t.Fatalf("unavailable SL20 preset must say so: %+v", sl.Preset)
	}
}

func TestQueryRecentAnnouncementsPreset(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	a := row("AAA.N0000", "Alpha", "Banks", nil, nil, nil)
	a.LastAnnouncement = "2026-12-01"
	b := row("BBB.N0000", "Beta", "Banks", nil, nil, nil)
	b.LastAnnouncement = "2026-11-20"
	res := Query([]Row{a, b}, Spec{Preset: "announcements"}, Context{Now: now})
	if res.Matched != 1 || res.Rows[0].Symbol != "AAA.N0000" {
		t.Fatalf("announcements preset: %+v", res.Rows)
	}
}

func TestSmartSortPercentiles(t *testing.T) {
	// P/E (lower better) and DY (higher better), equal weights.
	rows := []Row{
		row("AAA.N0000", "A", "S", f(5), nil, f(2)),  // PE pct 100, DY pct 0   → 50
		row("BBB.N0000", "B", "S", f(10), nil, f(6)), // PE pct 50,  DY pct 100 → 75
		row("CCC.N0000", "C", "S", f(20), nil, f(4)), // PE pct 0,   DY pct 50  → 25
		row("DDD.N0000", "D", "S", nil, nil, f(4)),   // only DY: pct 50 (tie mid-rank) → 50
	}
	res := Query(rows, Spec{Smart: &SmartSort{Weights: map[string]float64{"pe": 1, "dividendYield": 1, "rsi14": 1}}}, Context{})
	if res.Sort != "score" || res.Rows[0].Symbol != "BBB.N0000" {
		t.Fatalf("order %v", res.Rows)
	}
	got := map[string]float64{}
	cov := map[string]int{}
	for _, r := range res.Rows {
		got[r.Symbol] = *r.Score
		cov[r.Symbol] = r.ScoreCoverage
	}
	// DY values 2, 4, 4, 6: ranks 0, 1.5, 1.5, 3 of 3 → 0, 50, 50, 100.
	want := map[string]float64{"AAA.N0000": 50, "BBB.N0000": 75, "CCC.N0000": 25, "DDD.N0000": 50}
	for k, w := range want {
		if math.Abs(got[k]-w) > 0.05 {
			t.Fatalf("%s score %v, want %v", k, got[k], w)
		}
	}
	if cov["DDD.N0000"] != 1 || cov["AAA.N0000"] != 2 {
		t.Fatalf("coverage %v", cov)
	}
	if len(res.Smart.Ignored) != 1 || res.Smart.Ignored[0] != "rsi14" {
		t.Fatalf("neutral metric must be ignored: %v", res.Smart.Ignored)
	}
}

func TestFuzzySearchAndPaste(t *testing.T) {
	rows := []Row{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC"},
		{Symbol: "CIC.N0000", ShortSymbol: "CIC", Name: "C I C HOLDINGS PLC"},
		{Symbol: "CIC.X0000", ShortSymbol: "CIC", Name: "C I C HOLDINGS PLC"},
		{Symbol: "COMB.N0000", ShortSymbol: "COMB", Name: "COMMERCIAL BANK OF CEYLON PLC"},
		{Symbol: "HNB.N0000", ShortSymbol: "HNB", Name: "HATTON NATIONAL BANK PLC"},
	}
	for q, want := range map[string]string{
		"jkh": "JKH.N0000", "keells": "JKH.N0000", "john keels": "", "commercial bank": "COMB.N0000",
		"hatton": "HNB.N0000", "cic holdings": "CIC.N0000", "JHK": "JKH.N0000",
	} {
		res := Query(rows, Spec{Query: q}, Context{})
		if want == "" {
			continue
		}
		if res.Mode != "fuzzy" || len(res.Rows) == 0 || res.Rows[0].Symbol != want {
			t.Fatalf("query %q: mode %s rows %v", q, res.Mode, res.Rows)
		}
	}
	if FuzzyScore("john keels", &rows[0]) < MinFuzzyScore {
		t.Fatal("one-letter typo in a name word should still match by subsequence")
	}

	res := Query(rows, Spec{Query: "HNB, jkh\nCIC.X0000 NOPE"}, Context{})
	if res.Mode != "symbols" || len(res.Rows) != 3 {
		t.Fatalf("paste: %s %v", res.Mode, res.Rows)
	}
	if res.Rows[0].Symbol != "HNB.N0000" || res.Rows[1].Symbol != "JKH.N0000" || res.Rows[2].Symbol != "CIC.X0000" {
		t.Fatalf("paste order %v", res.Rows)
	}
	if len(res.Unresolved) != 1 || res.Unresolved[0] != "NOPE" {
		t.Fatalf("unresolved %v", res.Unresolved)
	}
	if !LooksLikeSymbolList("JKH COMB HNB") || LooksLikeSymbolList("john keells") || LooksLikeSymbolList("JKH") {
		t.Fatal("symbol list detection")
	}
}

func TestSignals(t *testing.T) {
	r := Row{Price: 120, Turnover: 5e6, TurnoverSurge: f(4.2), VolumeZ: f(3.5), High52W: f(118), Low52W: f(80),
		CrossState: "golden_cross", CrossDate: "2026-11-30", BollingerPctB: f(105), RSI14: f(72), CrossingVolume: 10}
	got := map[string]bool{}
	for _, s := range ComputeSignals(&r) {
		got[s.Code] = true
	}
	for _, c := range []string{"turnover_surge", "volume_spike", "new_52w_high", "golden_cross", "bollinger_upper", "rsi_overbought", "crossing"} {
		if !got[c] {
			t.Fatalf("missing %s in %v", c, got)
		}
	}
	small := Row{Turnover: 2e5, TurnoverSurge: f(9)}
	if len(ComputeSignals(&small)) != 0 {
		t.Fatal("a surge on under LKR 1M turnover must not fire")
	}
}

func TestSortNilLast(t *testing.T) {
	rows := []Row{{Symbol: "A", PE: nil}, {Symbol: "B", PE: f(3)}, {Symbol: "C", PE: f(1)}}
	SortRows(rows, "pe", "asc")
	if rows[0].Symbol != "C" || rows[2].Symbol != "A" {
		t.Fatalf("asc %v", rows)
	}
	SortRows(rows, "pe", "desc")
	if rows[0].Symbol != "B" || rows[2].Symbol != "A" {
		t.Fatalf("desc %v", rows)
	}
}

func TestCanonicalSector(t *testing.T) {
	for in, want := range map[string]string{
		"FOOD BEVERAGE & TOBACCO":              "Food, Beverage & Tobacco",
		"Food Beverage & Tobacco":              "Food, Beverage & Tobacco",
		"Capital Goods.":                       "Capital Goods",
		"Materials (1510)":                     "Materials",
		"HealthCare Equipment & Services":      "Health Care Equipment & Services",
		"- Property & Casualty Insurance":      "Insurance",
		"45103010 - Application Software":      "Software & Services",
		"Real Estate Management & Development": "Real Estate Management&Development",
		"Diversified Financial Services":       "Diversified Financials",
	} {
		got, ok := CanonicalSector(in)
		if !ok || got != want {
			t.Fatalf("%q → %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"Banks Finance & Insurance", "Trading", "Services", "Industrials", "Unclassified", ""} {
		if g, ok := CanonicalSector(in); ok {
			t.Fatalf("%q must not map to one group, got %q", in, g)
		}
	}
}

func TestSignalParamsForTranslation(t *testing.T) {
	r := Row{Price: 120, Turnover: 5e6, TurnoverSurge: f(4.2), High52W: f(118), Low52W: f(80),
		CrossState: "golden_cross", CrossDate: "2026-11-30", RSI14: f(72), CrossingVolume: 10}
	got := map[string]map[string]string{}
	for _, s := range ComputeSignals(&r) {
		got[s.Code] = s.Params
	}
	if got["turnover_surge"]["x"] != "4.2" || got["turnover_surge"]["turnoverM"] != "5.0" {
		t.Fatalf("surge params %v", got["turnover_surge"])
	}
	if got["new_52w_high"]["level"] != "118.00" || got["golden_cross"]["date"] != "2026-11-30" ||
		got["rsi_overbought"]["v"] != "72" || got["crossing"]["shares"] != "10" {
		t.Fatalf("params %v", got)
	}
	b, _ := json.Marshal(Signal{Code: "x", Label: "X"})
	if strings.Contains(string(b), "params") {
		t.Fatalf("params must be omitted when empty: %s", b)
	}
}
