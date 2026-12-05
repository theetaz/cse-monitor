package reports

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func fp(v float64) *float64 { return &v }

var fixedNow = time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)

func tearSheetFixture() TearSheetInputs {
	q := cse.StockQuote{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "John Keells Holdings PLC", Sector: "Capital Goods",
		Price: 18, Pct: 1.234, MarketCap: 3.6e11, Turnover: 5.2e7, PE: fp(11.25), PB: fp(1.2), DividendYield: fp(2.4),
		PEBasis: "price / TTM EPS", PBBasis: "price / NAV per share", DividendYieldBasis: "TTM DPS / price", DividendYieldAsOf: "2026-12-04"}
	candles := []cse.ChartPoint{
		{Date: "2025-11-28", Price: 10, High: 10.5, Low: 9.8},
		{Date: "2025-12-05", Price: 12, High: 13, Low: 11.5},
		{Date: "2026-06-01", Price: 15, High: 16, Low: 14},
		{Date: "2026-12-04", Price: 18, High: 18.5, Low: 17},
	}
	bench := []db.IndexDailyRow{
		{Date: "2025-11-28", Close: 19000}, {Date: "2025-12-05", Close: 20000},
		{Date: "2026-06-01", Close: 22000}, {Date: "2026-12-04", Close: 24000},
	}
	fin := &filings.Financials{Symbol: "JKH.N0000", Entity: "group", RevenueLabel: "Revenue",
		Annual: []filings.PeriodRow{
			{PeriodEnd: "2026-03-31", FiscalYear: "FY2025/26", Values: map[string]float64{filings.MRevenue: 2e11, filings.MPATOwners: 2e10, filings.MEPS: 1.5, filings.MROE: 10}},
			{PeriodEnd: "2025-03-31", FiscalYear: "FY2024/25", Values: map[string]float64{filings.MRevenue: 1.8e11, filings.MPATOwners: 1.5e10, filings.MEPS: 1.1}},
		},
		Quarters: []filings.PeriodRow{
			{PeriodEnd: "2026-09-30", Label: "Q2 FY26/27", Values: map[string]float64{filings.MRevenue: 5.5e10, filings.MEPS: 0.4}, YoY: map[string]float64{filings.MRevenue: 10}},
			{PeriodEnd: "2026-06-30", Label: "Q1 FY26/27", Values: map[string]float64{filings.MRevenue: 5e10, filings.MEPS: 0.35}},
		},
		TTM:      &filings.PeriodRow{PeriodEnd: "2026-09-30", Values: map[string]float64{filings.MEPS: 1.6, filings.MNAVPS: 15, filings.MROE: 10.6666}},
		Coverage: filings.Coverage{Documents: 8, FirstPeriod: "2024-06-30", LastPeriod: "2026-09-30"},
	}
	fv := &store.FinancialsView{Symbol: "JKH.N0000", CompanyName: "John Keells Holdings PLC", Sector: "Capital Goods", Statements: fin,
		Dividends: filings.DividendView{Basis: "As declared in CSE announcements.",
			Years: []filings.DividendYear{
				{FiscalYear: "FY2026/27", DPS: 0.5, Partial: true},
				{FiscalYear: "FY2025/26", DPS: 1.0, PayoutPct: fp(66.67), YieldPct: fp(5.5)},
			},
			Events: []filings.DividendEventRow{{FiscalYear: "FY2026/27", Kind: "cash", DPS: fp(0.5), XDDate: "2026-11-20", PaymentDate: "2026-12-01", YieldPct: fp(2.9)}},
		}}
	vv := &store.ValuationView{Symbol: "JKH.N0000",
		RiskFree: filings.RiskFree{Pct: fp(8.1), Label: "12-month Treasury bill", AsOf: "2026-12-03"},
		Graham:   filings.GrahamView{GrahamNumber: fp(23.24), GrahamNumberMOS: fp(22.55), GrahamNumberFormula: "sqrt(22.5 x EPS x NAVPS)", Growth: filings.GrowthEstimate{Pct: 8, Basis: "EPS CAGR"}, Reasons: []string{"Graham formula needs positive EPS"}},
		DCF: filings.DCFView{BaseLabel: "TTM free cash flow", Formula: "sum of discounted cash flows plus terminal value", ERPBasis: "risk-free plus 6% premium",
			Scenarios: []filings.DCFScenario{
				{Name: "bear", GrowthPct: 4, TerminalGrowthPct: 3, DiscountPct: 16, Years: 5, ValuePerShare: fp(15)},
				{Name: "base", GrowthPct: 8, TerminalGrowthPct: 4, DiscountPct: 14.1, Years: 5, ValuePerShare: fp(25), UpsidePct: fp(38.89)},
			}},
		Snapshot: &filings.ValuationSnapshot{Sector: "Capital Goods", Members: 21, Metrics: []filings.SnapshotMetric{
			{Label: "P/E", Unit: "x", Value: fp(11.25), Median: fp(9), Percentile: fp(70), Position: "above", Peers: 18},
			{Label: "Dividend yield", Unit: "%", Value: fp(2.4), Median: fp(3.1), Peers: 15},
		}},
	}
	own := &store.StockOwnershipPayload{Symbol: "JKH.N0000",
		Matrix: holders.Matrix{Periods: []string{"2026-03-31", "2026-09-30"}, Holders: []holders.MatrixHolder{
			{Name: "Second Holder", InLatest: true, Cells: []*holders.Cell{nil, {Rank: 2, Shares: 100, Pct: 7.5}}},
			{Name: "Foreign Fund", Foreign: true, InLatest: true, Cells: []*holders.Cell{{Rank: 1, Shares: 300, Pct: 12}, {Rank: 1, Shares: 320, Pct: 12.8}}},
			{Name: "Exited Holder", InLatest: false, Cells: []*holders.Cell{{Rank: 3, Shares: 90, Pct: 6}, nil}},
		}},
		Latest:  &holders.Concentration{AsOf: "2026-09-30", Top5Pct: 30.123, Top10Pct: 40, Top20Pct: 51, ForeignPct: 12.8, Label: "Concentrated", LabelRule: holders.ConcentrationRule},
		Capital: store.CapitalLine{FloatPct: fp(48.2), FloatSource: "filing", FloatAsOf: "2026-09-30"},
	}
	var annc []cse.Announcement
	for i := 1; i <= 10; i++ {
		annc = append(annc, cse.Announcement{DateISO: time.Date(2026, 11, i, 0, 0, 0, 0, time.UTC).Format("2006-01-02T15:04:05"), Category: "CATEGORY", Remarks: "  remarks   with   spaces "})
	}
	return TearSheetInputs{Symbol: "jkh.n0000", Now: fixedNow, Quote: &q, QuoteAsOf: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
		Candles: candles, Benchmark: bench, Financials: fv, Valuation: vv, Ownership: own, Announcements: annc}
}

func wrapFixture() WrapInputs {
	idx := func(pairs ...any) []db.IndexDailyRow {
		var out []db.IndexDailyRow
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, db.IndexDailyRow{Date: pairs[i].(string), Close: pairs[i+1].(float64)})
		}
		return out
	}
	bar := func(sym, date string, close, turnover float64) db.CandleRow {
		return db.CandleRow{Symbol: sym, Date: date, Close: close, High: close, Low: close, Turnover: turnover}
	}
	return WrapInputs{
		Now: fixedNow, WeekStart: "2026-11-30", WeekEnd: "2026-12-04", Complete: true,
		Sessions: []string{"2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04"},
		Indices: map[string][]db.IndexDailyRow{
			"ASPI": idx("2025-12-31", 20000.0, "2026-11-27", 21000.0, "2026-11-30", 21100.0, "2026-12-01", 21300.0,
				"2026-12-02", 20900.0, "2026-12-03", 21200.0, "2026-12-04", 21420.0),
			"SL20": idx("2026-11-20", 6000.0),
			"BNK":  idx("2026-11-06", 980.0, "2026-11-27", 1000.0, "2026-12-04", 1050.0),
			"MAT":  idx("2026-11-27", 500.0, "2026-12-04", 490.0),
		},
		IndexNames: map[string]string{"ASPI": "ALL SHARE PRICE INDEX", "SL20": "S&P SL20", "BNK": "Banks", "MAT": "Materials"},
		IndexKinds: map[string]string{"ASPI": "broad", "SL20": "broad", "BNK": "sector", "MAT": "sector"},
		Candles: []db.CandleRow{
			bar("BBB", "2026-11-26", 50, 0), bar("BBB", "2026-12-02", 45, 5e6), bar("BBB", "2026-12-04", 40, 5e6),
			bar("AAA", "2026-11-27", 10, 0), bar("AAA", "2026-12-01", 11, 2e6), bar("AAA", "2026-12-03", 12, 1e6),
			bar("CCC", "2026-11-27", 5, 0), bar("CCC", "2026-12-04", 5.5, 1e5),
			bar("DDD", "2026-12-01", 7, 4e6),
			bar("EEE", "2026-11-27", 3, 1e6),
		},
		Names: map[string]string{"AAA": "Alpha PLC", "BBB": "Beta PLC"},
		Stats: []db.StoredMarketStats{
			{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-11-27", ForeignPurchases: fp(999), ForeignSales: fp(1)}},
			{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-12-02", ForeignPurchases: fp(50), ForeignSales: fp(90)}},
			{DailyMarketStats: cse.DailyMarketStats{TradeDate: "2026-12-01", ForeignPurchases: fp(100), ForeignSales: fp(60)}},
		},
		Announcements: []cse.Announcement{
			{DateISO: "2026-12-01T10:00:00", Category: "CHANGE IN DIRECTORATE", Symbol: "AAA"},
			{DateISO: "2026-12-02T10:00:00", Category: "DIVIDEND ANNOUNCEMENT", Symbol: "AAA"},
			{DateISO: "2026-12-03T10:00:00", Category: "RIGHTS ISSUE", Symbol: "BBB"},
			{DateISO: "2026-12-03T11:00:00", Category: "TRADING HALT", Symbol: "CCC"},
			{DateISO: "2026-11-20T10:00:00", Category: "RIGHTS ISSUE", Symbol: "DDD"},
		},
		Dividends: map[string][]cse.DividendEvent{
			"AAA": {{Kind: "cash", AnnouncedOn: "2026-12-02", XDDate: "2026-12-10", PaymentDate: "2026-12-22", VotingDPS: fp(1.5)}},
			"BBB": {{Kind: "cash", AnnouncedOn: "2026-11-20", XDDate: "2026-12-01", VotingDPS: fp(2)}},
			"CCC": {{Kind: "cash", AnnouncedOn: "2026-10-01", XDDate: "2026-10-10"}},
		},
		Holidays: []UpcomingEvent{
			{Date: "2026-12-15", Kind: "holiday", Text: "Market closed: Test Poya Day"},
			{Date: "2026-12-25", Kind: "holiday", Text: "Market closed: Christmas Day"},
		},
		UpcomingDays: 14,
	}
}
