package store

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/research"
)

func weeklyPoints(start time.Time, rets []float64) []research.Point {
	out := []research.Point{{Date: start.Format("2006-01-02"), Value: 100}}
	v := 100.0
	for i, r := range rets {
		v *= 1 + r
		out = append(out, research.Point{Date: start.AddDate(0, 0, 7*(i+1)).Format("2006-01-02"), Value: v})
	}
	return out
}

// A Banks sector index with beta 2 to ASPI; AAA has beta 1.5 to the sector
// (so 3 to ASPI); BBB has too little history and falls back to the sector.
// Brent has no data, so a Brent-only preset is not measured.
func testScenarioEngine() *research.Engine {
	start := time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC)
	n := 40
	m, sec, stk := make([]float64, n), make([]float64, n), make([]float64, n)
	for i := range m {
		m[i] = 0.01 * float64((i%5)-2)
		sec[i] = 2 * m[i]
		stk[i] = 1.5 * sec[i]
	}
	aspi := weeklyPoints(start, m)
	return research.BuildEngine(research.EngineInput{
		ASPI:    aspi,
		Sectors: []research.SeriesInput{{Code: "BNK", Name: "Banks", Closes: weeklyPoints(start, sec)}},
		Stocks: []research.SeriesInput{
			{Code: "AAA.N0000", Name: "Liquid", Sector: "BNK", MarketCap: 2, Closes: weeklyPoints(start, stk)},
			{Code: "BBB.N0000", Name: "Thin", Sector: "BNK", MarketCap: 1, Closes: aspi[:5]},
		},
	})
}

var testPresets = []research.Preset{
	{ID: "drop", Title: "ASPI falls 10%", Summary: "A sell-off.", Shocks: []research.Shock{{Factor: research.FactorASPI, Size: -10}}},
	{ID: "oil", Title: "Brent +30%", Summary: "Oil.", Shocks: []research.Shock{{Factor: research.FactorBrent, Size: 30}}},
}

func TestEngineScenarioSourceUsesMeasuredPresets(t *testing.T) {
	e := testScenarioEngine()
	src := &EngineScenarioSource{engine: func(context.Context) (*research.Engine, error) { return e, nil },
		presets: testPresets, fallback: quant.BuiltinScenarios{}}
	scs, err := src.Scenarios(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The Brent preset has no measured factor and is dropped.
	if len(scs) != 1 || scs[0].ID != "engine:drop" || !scs[0].Hypothetical {
		t.Fatalf("scenarios = %+v", scs)
	}
	sc := scs[0]
	if math.Abs(sc.Shock.MarketPct+10) > 0.01 {
		t.Fatalf("ASPI estimate %v, want -10", sc.Shock.MarketPct)
	}
	aaa, bbb := sc.Estimates["AAA.N0000"], sc.Estimates["BBB.N0000"]
	if math.Abs(aaa.MovePct+30) > 0.05 || strings.Contains(aaa.Basis, "sector-level") {
		t.Fatalf("AAA estimate %+v, want -30 from its own history", aaa)
	}
	if math.Abs(bbb.MovePct+20) > 0.05 || !strings.Contains(bbb.Basis, "sector-level") {
		t.Fatalf("BBB estimate %+v, want -20 at sector level", bbb)
	}

	// Applied to holdings: AAA −30% of 100,000; ZZZ has no estimate and no
	// beta, so it moves by the −10% ASPI estimate (beta 1).
	res := quant.ApplyShock([]quant.StressHolding{{Symbol: "AAA.N0000", Value: 100_000}, {Symbol: "ZZZ.N0000", Value: 50_000}}, nil, sc)
	if math.Abs(res.ImpactLKR+35_000) > 50 {
		t.Fatalf("impact %v, want about -35,000", res.ImpactLKR)
	}
}

func TestEngineScenarioSourceFallsBackToTemplates(t *testing.T) {
	builtin, _ := quant.BuiltinScenarios{}.Scenarios(context.Background())
	cases := map[string]*EngineScenarioSource{
		"engine error": {engine: func(context.Context) (*research.Engine, error) { return nil, errors.New("no database") },
			presets: testPresets, fallback: quant.BuiltinScenarios{}},
		"nothing measured": {engine: func(context.Context) (*research.Engine, error) { return testScenarioEngine(), nil },
			presets: testPresets[1:], fallback: quant.BuiltinScenarios{}},
	}
	for name, src := range cases {
		scs, err := src.Scenarios(context.Background())
		if err != nil || len(scs) != len(builtin) || scs[0].ID != builtin[0].ID {
			t.Fatalf("%s: got %d scenarios (%v), want the %d built-in templates", name, len(scs), err, len(builtin))
		}
	}
}
