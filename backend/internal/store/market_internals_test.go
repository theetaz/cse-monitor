package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

func i64(v int64) *int64 { return &v }

func TestBuildMacroTickerNullsWithReasons(t *testing.T) {
	v := BuildMacroTicker(nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if len(v.Items) != 13 {
		t.Fatalf("items = %d", len(v.Items))
	}
	for _, it := range v.Items {
		if it.Value != nil || it.Reason == "" || it.Source == "" {
			t.Errorf("%s: unsourced values must be null with a reason: %+v", it.ID, it)
		}
	}
}

func TestBuildMacroTickerValues(t *testing.T) {
	fx := []cbsl.Observation{
		{SeriesID: cbsl.SeriesUSDLKRSpot, Value: 300.5, AsOf: "2026-12-04", Unit: "lkr_per_usd", Source: "CBSL"},
		{SeriesID: cbsl.SeriesUSDLKRSpot, Value: 300.25, AsOf: "2026-12-03"},
	}
	policy := []cbsl.Observation{{SeriesID: cbsl.SeriesOPR, Value: 7.75, AsOf: "2026-11-20", Unit: "pct"}}
	ind := []cbsl.Observation{{SeriesID: cbsl.SeriesCCPI, Value: 9.4, AsOf: "2026-11-30", Unit: "pct"}}
	wei := &weiQuotes{asOf: "2026-12-04", report: "2026-12-04", bills: map[string]float64{"3M": 9.39, "12M": 10.07}}
	prev := map[string]float64{"T-Bill|3M": 9.30}
	brent := []macro.Point{{Date: "2026-11-30", Value: 99.13}, {Date: "2026-12-01", Value: 98.28}}
	ncpi := &db.MacroObservation{SeriesID: macro.SeriesNCPI, ObsDate: "2026-10-31", Value: 8.5}
	stats := &db.StoredMarketStats{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-12-04",
		ForeignPurchases: f64(2.2576784e7), ForeignSales: f64(1.1475914e7), MarketPE: f64(10.9)}}
	v := BuildMacroTicker(fx, policy, ind, wei, prev, brent, ncpi, stats, nil)
	by := map[string]MacroTickerItem{}
	for _, it := range v.Items {
		by[it.ID] = it
	}
	check := func(id string, want float64) MacroTickerItem {
		t.Helper()
		it := by[id]
		if it.Value == nil || *it.Value != want {
			t.Fatalf("%s = %v, want %v", id, it.Value, want)
		}
		if it.AsOf == "" {
			t.Fatalf("%s has no as-of date", id)
		}
		return it
	}
	if it := check("usd_lkr", 300.5); *it.Change != 0.25 {
		t.Errorf("fx change %v", *it.Change)
	}
	check("opr", 7.75)
	check("ccpi", 9.4)
	if it := check("tbill_3m", 9.39); it.ChangeUnit != "bps" || *it.Change != 9 {
		t.Errorf("3M change %v %s", *it.Change, it.ChangeUnit)
	}
	if by["tbill_6m"].Value != nil || by["tbill_6m"].Reason == "" {
		t.Error("missing 6M bucket must be null")
	}
	check("tbill_12m", 10.07)
	check("ncpi", 8.5)
	if it := check("brent", 98.28); *it.Change != -0.85 {
		t.Errorf("brent change %v", *it.Change)
	}
	check("net_foreign", 11100870)
	check("market_pe", 10.9)
	if by["reserves"].Value != nil {
		t.Error("reserves not supplied")
	}
}

func TestBuildMarketStatsView(t *testing.T) {
	rows := []db.StoredMarketStats{
		{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-12-03"}},
		{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-12-04", EquityTurnover: f64(1000),
			ForeignPurchases: f64(150), ForeignSales: f64(50), CDSValueForeign: f64(25), CDSValueTotal: f64(200)}},
	}
	v := BuildMarketStatsView(rows, 60, time.Time{}, "")
	if !v.Available || v.Latest == nil || v.Latest.TradeDate != "2026-12-04" || len(v.History) != 2 {
		t.Fatalf("%+v", v)
	}
	// Net foreign 150 - 50 = 100; foreign share (150 + 50) / (2 × 1000) = 10%; CDS 25 / 200 = 12.5%.
	l := v.Latest
	if *l.NetForeign != 100 || *l.ForeignSharePct != 10 || *l.CDSForeignPct != 12.5 {
		t.Fatalf("derived %v %v %v", *l.NetForeign, *l.ForeignSharePct, *l.CDSForeignPct)
	}
	if v.History[0].NetForeign != nil {
		t.Fatal("missing values must stay null")
	}
	if e := BuildMarketStatsView(nil, 60, time.Time{}, "boom"); e.Available || e.Reason == "" || e.Error != "boom" {
		t.Fatalf("empty %+v", e)
	}
	if one := BuildMarketStatsView(rows, 1, time.Time{}, ""); len(one.History) != 1 {
		t.Fatal("days limit")
	}
}

func TestBucketIntraday(t *testing.T) {
	loc := colomboLoc()
	day := time.Date(2026, 12, 4, 0, 0, 0, 0, loc)
	at := func(hm string) time.Time {
		var h, m int
		fmt.Sscanf(hm, "%d:%d", &h, &m)
		return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	snaps := []db.IndexSnapshotRow{
		{CapturedAt: at("09:31"), Value: 100, Turnover: f64(10)},
		{CapturedAt: at("09:44"), Value: 101, Turnover: f64(40)},
		{CapturedAt: at("10:10"), Value: 102, Turnover: f64(100)},
		{CapturedAt: at("14:29"), Value: 103, Turnover: f64(500)},
		{CapturedAt: at("14:40"), Value: 104, Turnover: f64(520)}, // after the close: ignored
	}
	b := BucketIntraday(snaps, day, 15, loc)
	// Buckets end 09:45 (cum 40), 10:00 (no new snapshot: cum 40, 0), 10:15 (100, 60), ..., 14:30 (500).
	if len(b) != 20 {
		t.Fatalf("buckets = %d", len(b))
	}
	if b[0].Time != "09:45" || b[0].Turnover != 40 || b[1].Turnover != 0 || b[2].Turnover != 60 {
		t.Fatalf("first buckets %+v", b[:3])
	}
	last := b[len(b)-1]
	if last.Time != "14:30" || last.Cumulative != 500 || last.Turnover != 400 || *last.ASPI != 103 {
		t.Fatalf("last %+v", last)
	}
	total := 0.0
	for _, x := range b {
		total += x.Turnover
	}
	if total != 500 {
		t.Fatalf("buckets must sum to the session turnover, got %v", total)
	}
	if b[0].Carried {
		t.Fatal("first bucket starts at the open and must not be flagged")
	}

	// Monitoring started at 11:02: the 11:15 bucket carries the morning.
	late := BucketIntraday([]db.IndexSnapshotRow{
		{CapturedAt: at("11:02"), Value: 100, Turnover: f64(300)},
		{CapturedAt: at("11:20"), Value: 100, Turnover: f64(350)},
	}, day, 15, loc)
	if len(late) == 0 || late[0].Time != "11:15" || !late[0].Carried || late[0].Turnover != 300 || late[1].Carried {
		t.Fatalf("late start %+v", late[:2])
	}
}

func TestYieldsViewListsEveryDividendPayer(t *testing.T) {
	var stocks []cse.StockQuote
	for i := 0; i < 40; i++ {
		stocks = append(stocks, cse.StockQuote{Symbol: fmt.Sprintf("S%02d.N0000", i), DividendYield: f64(float64(i%9) + 1), Sector: "Banks"})
	}
	v := BuildYieldsView(nil, nil, nil, nil, "", stocks, time.Time{}, nil)
	if len(v.EquitySpreads) != 40 || v.EquitySpreads[0].DividendYield != 9 || v.EquitySpreads[0].Sector != "Banks" {
		t.Fatalf("spreads = %d first %+v", len(v.EquitySpreads), v.EquitySpreads[0])
	}
}

func TestIsOrdinaryLine(t *testing.T) {
	for sym, want := range map[string]bool{"JKH.N0000": true, "COMB.X0000": true, "LOLC.R0000": false, "JKH": false, "A.": false} {
		if isOrdinaryLine(sym) != want {
			t.Errorf("%s", sym)
		}
	}
}
