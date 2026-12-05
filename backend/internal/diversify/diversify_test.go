package diversify

import (
	"strings"
	"testing"
)

func f(v float64) *float64 { return &v }

// Hand-worked example. Holdings (LKR): JKH 40,000, COMB 30,000, HNB 5,000 + 15,000 (two
// portfolios), XYZ 10,000 without an official sector, ZERO without a price.
//
//	weights 40 / 30 / 20 / 10           HHI = 1600 + 900 + 400 + 100 = 3000, effective N = 3.33
//	sectors Banks 50, Capital Goods 40, Not classified 10   sector HHI = 4200, effective 2.38
//	FX (USD/LKR +10%): JKH -2.0, COMB +1.0 (sector level), HNB +0.3, XYZ not measured
//	impact = 40,000×-2% + 30,000×1% + 20,000×0.3% = -800 + 300 + 60 = -440 LKR on 90,000 covered
//	        = -0.49%
func TestAnalyseHandWorked(t *testing.T) {
	r := Analyse(Input{Title: "All portfolios", AsOf: "2026-12-04", FXShockPct: 10, Positions: []Position{
		{Symbol: "jkh.n0000", Name: "John Keells", MarketValue: 40000, Sector: "Capital Goods", Official: true, FX: f(-2),
			Activities: "Transportation, consumer foods, retail, leisure, property and financial services.", ActivitiesSource: "CSE company profile"},
		{Symbol: "COMB.N0000", MarketValue: 30000, Sector: "Banks", Official: true, FX: f(1), FXSector: true},
		{Symbol: "HNB.N0000", MarketValue: 5000, Sector: "Banks", Official: true, FX: f(0.3)},
		{Symbol: "XYZ.N0000", MarketValue: 10000, Sector: "Diversified", Official: false},
		{Symbol: "HNB.N0000", MarketValue: 15000, Sector: "Banks", Official: true, FX: f(0.3)},
		{Symbol: "ZERO.N0000", MarketValue: 0},
	}})
	if r.MarketValue != 100000 || len(r.Holdings) != 4 || r.Holdings[0].Symbol != "JKH.N0000" || r.Holdings[2].MarketValue != 20000 {
		t.Fatalf("holdings = %+v (value %v)", r.Holdings, r.MarketValue)
	}
	if r.Holdings[0].Weight != 40 || r.Holdings[3].Weight != 10 {
		t.Errorf("weights = %v, %v", r.Holdings[0].Weight, r.Holdings[3].Weight)
	}
	if len(r.Excluded) != 1 || r.Excluded[0] != "ZERO.N0000" {
		t.Errorf("excluded = %v", r.Excluded)
	}
	c := r.Concentration
	if c.Top1 != 40 || c.Top3 != 90 || c.Top5 != 100 || c.HHI != 3000 || c.EffectiveN != 3.33 || c.Largest != "JKH.N0000" {
		t.Errorf("concentration = %+v", c)
	}
	if c.Sectors != 2 || c.LargestSector != "Banks" || c.TopSector != 50 || c.SectorHHI != 4200 || c.EffectiveSectors != 2.38 {
		t.Errorf("sector concentration = %+v", c)
	}
	if len(r.Sectors) != 3 || r.Sectors[0].Key != "Banks" || r.Sectors[0].Count != 2 || r.Sectors[2].Key != Unclassified || r.Sectors[2].Weight != 10 {
		t.Errorf("sectors = %+v", r.Sectors)
	}
	fx := r.FX
	if !fx.Measured || fx.ImpactLKR == nil || *fx.ImpactLKR != -440 || *fx.ImpactPct != -0.49 || fx.CoveredPct != 90 || fx.SectorPct != 30 {
		t.Errorf("fx = %+v", fx)
	}
	want := map[string]float64{"gain": 30, "flat": 20, "fall": 40, "none": 10}
	for _, b := range fx.Buckets {
		if b.Weight != want[b.Key] {
			t.Errorf("fx bucket %s = %v, want %v", b.Key, b.Weight, want[b.Key])
		}
	}
	if fx.Positions[0].Symbol != "JKH.N0000" || fx.Positions[3].Symbol != "XYZ.N0000" {
		t.Errorf("fx order = %v", fx.Positions)
	}
	if r.Segments.Basis != "sector_and_activities" || r.Segments.Covered != 40 || r.Segments.Lines[1].Missing == "" ||
		!strings.Contains(r.Segments.Lines[0].Activities, "leisure") {
		t.Errorf("segments = %+v", r.Segments)
	}
	got := map[string]string{}
	for _, fl := range r.Flags {
		got[fl.Code] = fl.Level
	}
	for code, level := range map[string]string{"single_holding": "high", "sector": "watch", "effective_n": "high", "unclassified": "info", "activities": "info"} {
		if got[code] != level {
			t.Errorf("flag %s = %q, want %q (all %v)", code, got[code], level, got)
		}
	}
	if _, ok := got["fx"]; ok {
		t.Errorf("fx flag raised for a 0.49%% estimate")
	}
}

func TestAnalyseFXUnavailableAndEmpty(t *testing.T) {
	r := Analyse(Input{FXShockPct: 10, FXReason: "no stored USD/LKR history", Positions: []Position{
		{Symbol: "A", MarketValue: 100, FX: f(-9), Sector: "Banks", Official: true},
		{Symbol: "B", MarketValue: 100, FX: f(-9), Sector: "Energy", Official: true},
	}})
	if r.FX.Measured || r.FX.ImpactPct != nil || r.FX.Reason != "no stored USD/LKR history" || r.FX.Buckets[3].Weight != 100 {
		t.Errorf("fx without an engine = %+v", r.FX)
	}
	// Two equal holdings: HHI 5000, effective N 2.
	if r.Concentration.HHI != 5000 || r.Concentration.EffectiveN != 2 {
		t.Errorf("concentration = %+v", r.Concentration)
	}

	big := Analyse(Input{FXShockPct: 10, Positions: []Position{{Symbol: "A", MarketValue: 100, FX: f(-7)}}})
	var fx string
	for _, fl := range big.Flags {
		if fl.Code == "fx" {
			fx = fl.Level + " " + fl.Message
		}
	}
	if !strings.HasPrefix(fx, "high") || !strings.Contains(fx, "fall 7.0%") {
		t.Errorf("fx flag = %q", fx)
	}

	empty := Analyse(Input{})
	if empty.MarketValue != 0 || len(empty.Flags) != 1 || empty.Flags[0].Code != "empty" || len(empty.Sectors) != 0 {
		t.Errorf("empty = %+v", empty)
	}
}
