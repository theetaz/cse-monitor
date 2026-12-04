package store

import (
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func f64(v float64) *float64 { return &v }

func TestBuildYieldsViewUnavailableIsNull(t *testing.T) {
	stocks := []cse.StockQuote{{Symbol: "A.N0000", DividendYield: f64(6)}, {Symbol: "B.N0000"}}
	v := BuildYieldsView(nil, nil, nil, nil, "", stocks, time.Time{}, nil)
	if v.Available || v.Reason == "" {
		t.Fatalf("expected unavailable with reason: %+v", v)
	}
	if v.RiskFree364DPct != nil || v.PolicyRates.OPRPct != nil || len(v.Curve) != 0 {
		t.Fatalf("no fabricated numbers allowed: %+v", v)
	}
	if len(v.EquitySpreads) != 1 || v.EquitySpreads[0].SpreadPct != nil {
		t.Fatalf("spread must be null without a risk-free rate: %+v", v.EquitySpreads)
	}
	if v.SpreadCoverage.WithDividendYield != 1 || v.SpreadCoverage.Total != 2 {
		t.Fatalf("coverage %+v", v.SpreadCoverage)
	}
}

func TestBuildYieldsViewFromWEI(t *testing.T) {
	raw, err := os.ReadFile("../cbsl/testdata/wei_20261204_excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := cbsl.ParseWEIText(string(raw), "2026-12-04", "https://example/wei.pdf")
	if err != nil {
		t.Fatal(err)
	}
	policy := []cbsl.Observation{
		{SeriesID: cbsl.SeriesOPR, Value: 9, AsOf: "2026-11-20"},
		{SeriesID: cbsl.SeriesSDFR, Value: 8.5, AsOf: "2026-11-20"},
	}
	prev := map[string]float64{"T-Bill|12M": 10.00}
	stocks := []cse.StockQuote{{Symbol: "A.N0000", DividendYield: f64(12.07)}}
	v := BuildYieldsView(policy, rep.Indicators, rep, prev, "2026-11-27", stocks, time.Now(), nil)
	if !v.Available || v.AsOf != "2026-12-04" {
		t.Fatalf("view %+v", v)
	}
	if v.RiskFree364DPct == nil || *v.RiskFree364DPct != 10.07 {
		t.Fatalf("risk free %v", v.RiskFree364DPct)
	}
	if v.PolicyRates.OPRPct == nil || *v.PolicyRates.OPRPct != 9 || v.PolicyRates.AWPRPct == nil || *v.PolicyRates.AWPRPct != 11.04 {
		t.Fatalf("policy %+v", v.PolicyRates)
	}
	var twelve *YieldPointView
	for i := range v.Curve {
		if v.Curve[i].Series == "12M" {
			twelve = &v.Curve[i]
		}
	}
	if twelve == nil || twelve.ChangeBps == nil || *twelve.ChangeBps != 7 {
		t.Fatalf("12M change: %+v", twelve)
	}
	if v.Curve[len(v.Curve)-1].Instrument != "T-Bond" || v.Curve[len(v.Curve)-1].PrevPct != nil {
		t.Fatalf("bond without previous quote must have null change: %+v", v.Curve[len(v.Curve)-1])
	}
	if sp := v.EquitySpreads[0].SpreadPct; sp == nil || *sp != 2 {
		t.Fatalf("spread %v", sp)
	}
}

func TestBuildCoverage(t *testing.T) {
	stocks := []cse.StockQuote{
		{Symbol: "A", PE: f64(10), RSI14: f64(50), CrossingVolume: 100},
		{Symbol: "B", PB: f64(1)},
		{Symbol: "C"},
	}
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	v := BuildCoverage(stocks, cse.MarketOverview{}, day, day.AddDate(0, 0, 3))
	by := map[string]FieldCoverage{}
	for _, f := range v.Fields {
		by[f.Field] = f
	}
	if v.Total != 3 || by["pe"].Count != 1 || by["pb"].Count != 1 || by["dividendYield"].Count != 0 || by["rsi14"].Count != 1 || by["crossingVolume"].Count != 1 {
		t.Fatalf("coverage %+v", v)
	}
	if by["pe"].OldestAsOf != "2026-12-01" || by["pe"].NewestAsOf != "2026-12-04" || by["dividendYield"].NewestAsOf != "" {
		t.Fatalf("as-of %+v", by)
	}
}
