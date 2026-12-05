package reports

import (
	"math"
	"strings"
	"testing"
)

func near(t *testing.T, what string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-6 {
		g := "nil"
		if got != nil {
			g = FormatValue(got, "")
		}
		t.Errorf("%s = %s, want %v", what, g, want)
	}
}

func metric(ts TearSheet, label string) Value {
	for _, v := range ts.KeyMetrics {
		if v.Label == label {
			return v
		}
	}
	return Value{}
}

func TestBuildTearSheetKeyMetrics(t *testing.T) {
	ts := BuildTearSheet(tearSheetFixture())
	if ts.Symbol != "JKH.N0000" || ts.Name != "John Keells Holdings PLC" || ts.Sector != "Capital Goods" {
		t.Fatalf("header = %s %s %s", ts.Symbol, ts.Name, ts.Sector)
	}
	near(t, "price", ts.Price.Value, 18)
	near(t, "change", ts.Change.Value, 1.23)
	if ts.Price.AsOf != "2026-12-04 14:30" {
		t.Errorf("price as of = %q (Colombo time)", ts.Price.AsOf)
	}
	// 52-week range over bars after 2025-12-04, the base close is 2025-11-28.
	near(t, "52w high", metric(ts, "52-week high").Value, 18.5)
	near(t, "52w low", metric(ts, "52-week low").Value, 11.5)
	near(t, "1y return", metric(ts, "1-year price return").Value, 80) // 18 / 10 - 1
	near(t, "P/E", metric(ts, "P/E").Value, 11.25)
	near(t, "EPS", metric(ts, "EPS (TTM)").Value, 1.6)
	near(t, "NAVPS", metric(ts, "NAV per share").Value, 15)
	near(t, "ROE", metric(ts, "Return on equity (TTM)").Value, 10.67)
	if m := metric(ts, "EPS (TTM)"); m.AsOf != "2026-09-30" {
		t.Errorf("EPS as of = %q", m.AsOf)
	}
}

func TestBuildTearSheetChartRebasesBenchmark(t *testing.T) {
	ts := BuildTearSheet(tearSheetFixture())
	if len(ts.Chart) != 2 {
		t.Fatalf("want stock and ASPI series, got %d", len(ts.Chart))
	}
	stock, bench := ts.Chart[0].Points, ts.Chart[1].Points
	if len(stock) != 3 || stock[0].Date != "2025-12-05" {
		t.Fatalf("stock series = %+v (one-year window from the last bar)", stock)
	}
	// ASPI 20000 -> 12 (the first close); 24000 -> 14.4.
	if bench[0].Value != 12 || bench[2].Value != 14.4 {
		t.Fatalf("rebased ASPI = %+v", bench)
	}
}

func TestBuildTearSheetValuationAndTables(t *testing.T) {
	ts := BuildTearSheet(tearSheetFixture())
	v := ts.Valuation
	if !v.Available || len(v.Graham) == 0 || len(v.DCF) == 0 {
		t.Fatalf("valuation = %+v", v)
	}
	near(t, "Graham number", v.Graham[0].Value, 23.24)
	if v.Graham[2].Value != nil || !strings.Contains(v.Graham[2].Reason, "positive EPS") {
		t.Errorf("missing intrinsic value should carry the reason: %+v", v.Graham[2])
	}
	near(t, "DCF base value", v.DCF[0].Value, 25)
	near(t, "DCF upside", v.DCF[1].Value, 38.89)
	if len(v.SectorRows) != 2 || v.SectorRows[1].Unit != "pct" || v.SectorPeers != 21 {
		t.Errorf("sector rows = %+v", v.SectorRows)
	}

	if len(ts.Financials) != 2 {
		t.Fatalf("want annual and quarterly tables, got %d", len(ts.Financials))
	}
	an := ts.Financials[0]
	if strings.Join(an.Columns, ",") != "FY2024/25,FY2025/26" {
		t.Errorf("annual columns = %v (oldest first)", an.Columns)
	}
	if an.Rows[0].Label != "Revenue" || *an.Rows[0].Cells[0] != 1.8e11 || *an.Rows[0].Cells[1] != 2e11 {
		t.Errorf("revenue row = %+v", an.Rows[0])
	}
	for _, r := range an.Rows {
		if r.Label == "Operating profit" {
			t.Error("a metric with no values should be dropped")
		}
		if r.Label == "ROE" && (r.Cells[0] != nil || *r.Cells[1] != 10) {
			t.Errorf("ROE row = %+v", r.Cells)
		}
	}
	q := ts.Financials[1]
	if q.Columns[0] != "Q1 FY26/27" {
		t.Errorf("quarter columns = %v", q.Columns)
	}
	var yoy *TableRow
	for i := range q.Rows {
		if q.Rows[i].Label == "Revenue YoY" {
			yoy = &q.Rows[i]
		}
	}
	if yoy == nil || yoy.Cells[0] != nil || *yoy.Cells[1] != 10 {
		t.Errorf("revenue YoY row = %+v", yoy)
	}

	d := ts.Dividends
	if d.Years == nil || strings.Join(d.Years.Columns, ",") != "FY2025/26,FY2026/27*" || d.Years.Note == "" {
		t.Errorf("dividend years = %+v", d.Years)
	}
	if len(d.Events) != 1 || d.Events[0].XDDate != "2026-11-20" {
		t.Errorf("dividend events = %+v", d.Events)
	}
}

func TestBuildTearSheetOwnershipAndAnnouncements(t *testing.T) {
	ts := BuildTearSheet(tearSheetFixture())
	o := ts.Ownership
	if o.AsOf != "2026-09-30" || len(o.Top) != 2 {
		t.Fatalf("ownership = %+v", o)
	}
	if o.Top[0].Name != "Foreign Fund" || !o.Top[0].Foreign || o.Top[0].Shares != 320 || o.Top[1].Rank != 2 {
		t.Errorf("top holders = %+v (latest period, by rank, exited holders dropped)", o.Top)
	}
	near(t, "top 5", o.Summary[0].Value, 30.12)
	if o.Label != "Concentrated" {
		t.Errorf("label = %q", o.Label)
	}
	if len(ts.Announcements) != 8 || ts.Announcements[0].Date != "2026-11-10" || ts.Announcements[0].Remarks != "remarks with spaces" {
		t.Errorf("announcements = %+v (newest 8, whitespace collapsed)", ts.Announcements)
	}
	if len(ts.Sources) < 5 {
		t.Errorf("sources = %+v", ts.Sources)
	}
}

func TestBuildTearSheetWithoutData(t *testing.T) {
	ts := BuildTearSheet(TearSheetInputs{Symbol: "XYZ.N0000", Now: fixedNow, FinancialsErr: "no filings", ValuationErr: "no filings",
		OwnershipErr: "no tables", AnnouncementsErr: "upstream down"})
	if ts.Price.Value != nil || ts.Price.Reason == "" {
		t.Errorf("price should be n/a with a reason: %+v", ts.Price)
	}
	if ts.Valuation.Available || len(ts.Valuation.Reasons) == 0 {
		t.Error("valuation should be unavailable with a reason")
	}
	if ts.FinancialNote != "no filings" || ts.Ownership.Reason != "no tables" || ts.AnncReason != "upstream down" {
		t.Errorf("reasons = %q %q %q", ts.FinancialNote, ts.Ownership.Reason, ts.AnncReason)
	}
	for _, m := range ts.KeyMetrics {
		if m.Value == nil && m.Reason == "" {
			t.Errorf("%s is n/a without a reason", m.Label)
		}
	}
}

func TestBuildMarketWrapIndicesAndRotation(t *testing.T) {
	w := BuildMarketWrap(wrapFixture())
	aspi := w.Indices[0]
	near(t, "ASPI close", aspi.Close, 21420)
	near(t, "ASPI week", aspi.WeekPct, 2)      // 21420 / 21000 - 1
	near(t, "ASPI YTD", aspi.YTDPct, 7.1)      // 21420 / 20000 - 1
	near(t, "ASPI week high", aspi.High, 21420)
	near(t, "ASPI week low", aspi.Low, 20900)
	if sl := w.Indices[1]; sl.Close != nil || sl.Reason == "" {
		t.Errorf("SL20 has no closes in the week: %+v", sl)
	}
	if len(w.Rotation) != 2 || w.Rotation[0].Code != "BNK" {
		t.Fatalf("rotation = %+v", w.Rotation)
	}
	near(t, "banks week", w.Rotation[0].WeekPct, 5)
	near(t, "banks vs ASPI", w.Rotation[0].RelPP, 3)
	near(t, "banks four weeks", w.Rotation[0].FourWk, 7.14) // 1050 / 980 - 1
	near(t, "materials vs ASPI", w.Rotation[1].RelPP, -4)
	if len(w.ASPIChart) != 6 {
		t.Errorf("ASPI chart should span four weeks before the week: %d points", len(w.ASPIChart))
	}
}

func TestBuildMarketWrapBreadthMoversFlows(t *testing.T) {
	w := BuildMarketWrap(wrapFixture())
	b := w.Breadth
	if b.Traded != 4 || b.WeekAdvancers != 2 || b.WeekDecliners != 1 {
		t.Errorf("weekly breadth = %+v", b)
	}
	want := map[string][2]int{"2026-11-30": {0, 0}, "2026-12-01": {1, 0}, "2026-12-02": {0, 1}, "2026-12-03": {1, 0}, "2026-12-04": {1, 1}}
	for _, d := range b.Days {
		if w := want[d.Date]; d.Advancers != w[0] || d.Decliners != w[1] {
			t.Errorf("%s breadth = %d/%d, want %d/%d", d.Date, d.Advancers, d.Decliners, w[0], w[1])
		}
	}
	m := w.Movers
	if len(m.Gainers) != 1 || m.Gainers[0].Symbol != "AAA" || m.Gainers[0].WeekPct != 20 || m.Gainers[0].Name != "Alpha PLC" {
		t.Errorf("gainers = %+v (CCC is below the turnover floor)", m.Gainers)
	}
	if len(m.Losers) != 1 || m.Losers[0].Symbol != "BBB" || m.Losers[0].WeekPct != -20 {
		t.Errorf("losers = %+v", m.Losers)
	}
	var active []string
	for _, a := range m.Active {
		active = append(active, a.Symbol)
	}
	if strings.Join(active, ",") != "BBB,AAA,CCC" || m.Universe != 2 {
		t.Errorf("most traded = %v, universe %d", active, m.Universe)
	}
	f := w.Foreign
	near(t, "foreign purchases", f.Purchases, 150)
	near(t, "foreign sales", f.Sales, 150)
	near(t, "net foreign", f.Net, 0)
	if f.Sessions != 2 || len(f.Days) != 2 || f.Days[0].Date != "2026-12-01" || !strings.Contains(f.Reason, "2 of 5") {
		t.Errorf("foreign flow = %+v", f)
	}
}

func TestBuildMarketWrapNotableAndUpcoming(t *testing.T) {
	w := BuildMarketWrap(wrapFixture())
	var cats []string
	for _, a := range w.Announcements {
		cats = append(cats, a.Category)
	}
	if strings.Join(cats, "|") != "RIGHTS ISSUE|DIVIDEND ANNOUNCEMENT|CHANGE IN DIRECTORATE" {
		t.Errorf("notable = %v (ranked, in-week, routine categories dropped)", cats)
	}
	if len(w.Dividends) != 2 || w.Dividends[0].Symbol != "BBB" || w.Dividends[1].Symbol != "AAA" {
		t.Errorf("dividends = %+v", w.Dividends)
	}
	var up []string
	for _, u := range w.Upcoming {
		up = append(up, u.Date+" "+u.Kind)
	}
	if strings.Join(up, ",") != "2026-12-10 xd,2026-12-15 holiday" {
		t.Errorf("upcoming = %v (two-week window)", up)
	}
	if !w.Complete || len(w.Notes) != 0 {
		t.Errorf("complete week should carry no in-progress note: %v", w.Notes)
	}
}

func TestBuildMarketWrapEmptyWeek(t *testing.T) {
	w := BuildMarketWrap(WrapInputs{Now: fixedNow, WeekStart: "2026-12-07", WeekEnd: "2026-12-11"})
	if len(w.Notes) == 0 || w.Foreign.Reason == "" || w.Indices[0].Reason == "" {
		t.Errorf("empty week should explain itself: %+v", w)
	}
}

func TestFormatValue(t *testing.T) {
	cases := []struct {
		v    *float64
		unit string
		want string
	}{
		{nil, "lkr", "n/a"},
		{fp(1234.5), "lkr", "1,234.50"},
		{fp(3.6e11), "lkrBig", "360.00 bn"},
		{fp(-52_340_000), "lkrBig", "-52.3 m"},
		{fp(1.234), "spct", "+1.23%"},
		{fp(-0.5), "spct", "-0.50%"},
		{fp(3), "pp", "+3.00 pp"},
		{fp(11.25), "x", "11.25x"},
		{fp(1234567), "int", "1,234,567"},
	}
	for _, c := range cases {
		if got := FormatValue(c.v, c.unit); got != c.want {
			t.Errorf("FormatValue(%v, %s) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
	if FormatDate("2026-12-05") != "05 Dec 2026" || FormatDate("soon") != "soon" {
		t.Error("FormatDate")
	}
}
