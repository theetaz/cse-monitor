package prices

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

func bar(date string, o, h, l, c, v float64) ta.Bar {
	return ta.Bar{Time: date, Open: o, HasOpen: o > 0, High: h, Low: l, Close: c, Volume: v}
}

// loadJKHChart reads a real CSE companyChartDataByStock (period 5 = 1Y)
// response saved on 2026-12-05: 243 daily bars with no open.
func loadJKHChart(t *testing.T) []cse.ChartPoint {
	t.Helper()
	raw, err := os.ReadFile("testdata/jkh_chart_1y.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ChartData []struct {
			P *float64 `json:"p"`
			H *float64 `json:"h"`
			L *float64 `json:"l"`
			O *float64 `json:"o"`
			Q int64    `json:"q"`
			T int64    `json:"t"`
		} `json:"chartData"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var out []cse.ChartPoint
	for _, r := range doc.ChartData {
		if r.P == nil {
			continue
		}
		pt := cse.ChartPoint{Timestamp: r.T, Date: cse.ColomboDate(r.T), Price: *r.P, Volume: r.Q}
		if r.H != nil {
			pt.High = *r.H
		}
		if r.L != nil {
			pt.Low = *r.L
		}
		if r.O != nil {
			pt.Open = *r.O
		}
		out = append(out, pt)
	}
	return out
}

func TestCSEHistoryHasNoOpen(t *testing.T) {
	pts := loadJKHChart(t)
	if len(pts) < 200 {
		t.Fatalf("sample has %d bars", len(pts))
	}
	bars := BarsFromPoints(pts)
	for _, b := range bars {
		if b.HasOpen {
			t.Fatalf("CSE history unexpectedly carries an open on %s", b.Time)
		}
		if b.High < b.Close || b.Low > b.Close {
			t.Fatalf("bar %s high/low do not bracket the close", b.Time)
		}
	}
	res := BuildChart(bars, "", ChartOptions{Symbol: "JKH.N0000", Range: "MAX", Interval: IntervalDaily})
	if res.Meta.OpenCoverage != "none" || res.Bars[0].O != nil {
		t.Fatalf("open coverage = %s, want none with null opens", res.Meta.OpenCoverage)
	}
	if len(res.Bars) != len(bars) {
		t.Fatalf("bars thinned: %d of %d", len(res.Bars), len(bars))
	}
}

func TestAggregateWeeklyAndMonthly(t *testing.T) {
	daily := []ta.Bar{
		bar("2026-03-30", 10, 11, 9, 10.5, 100), // Mon, ISO week 14
		bar("2026-03-31", 0, 12, 10, 11, 200),   // Tue (no open)
		bar("2026-04-02", 0, 11.5, 8, 9, 300),   // Thu
		bar("2026-04-06", 0, 9.5, 8.5, 9.2, 50), // Mon, week 15
	}
	w := Aggregate(daily, IntervalWeekly)
	if len(w) != 2 {
		t.Fatalf("weekly bars = %d, want 2", len(w))
	}
	// Week 14: open 10 (first day's real open), high 12, low 8, close 9, volume 600.
	got := w[0]
	if got.Time != "2026-03-30" || !got.HasOpen || got.Open != 10 || got.High != 12 || got.Low != 8 || got.Close != 9 || got.Volume != 600 {
		t.Fatalf("week 14 = %+v", got)
	}
	// Week 15 starts on a day without an open: the weekly open stays unknown.
	if w[1].HasOpen {
		t.Fatalf("week 15 must not invent an open: %+v", w[1])
	}
	m := Aggregate(daily, IntervalMonthly)
	if len(m) != 2 || m[0].Time != "2026-03-30" || m[0].Close != 11 || m[0].Volume != 300 || m[1].Time != "2026-04-02" || m[1].High != 11.5 || m[1].Low != 8 || m[1].Volume != 350 {
		t.Fatalf("monthly = %+v", m)
	}
}

func TestBuildChartComputesOnFullHistoryThenTrims(t *testing.T) {
	var daily []ta.Bar
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 120; i++ {
		daily = append(daily, bar(d.AddDate(0, 0, i).Format("2006-01-02"), 0, float64(i+2), float64(i), float64(i+1), 10))
	}
	spec, err := ParseIndicatorSpec("sma:50")
	if err != nil {
		t.Fatal(err)
	}
	res := BuildChart(daily, "", ChartOptions{Range: "1M", Interval: IntervalDaily, Indicators: []IndicatorSpec{spec}})
	// Last date 2026-04-30; 1M starts 2026-03-30.
	if res.From != "2026-03-30" || res.To != "2026-04-30" || len(res.Bars) != 32 {
		t.Fatalf("range = %s..%s (%d bars)", res.From, res.To, len(res.Bars))
	}
	pts := res.Indicators[0].Lines[0].Points
	// The SMA is defined on every visible bar because it warmed up on earlier history.
	if len(pts) != 32 || pts[0].T != "2026-03-30" {
		t.Fatalf("sma points = %d from %s", len(pts), pts[0].T)
	}
	// Bar index 88 (2026-03-30) has close 89; SMA50 = mean(40..89) = 64.5.
	if pts[0].V != 64.5 {
		t.Fatalf("sma50 on first visible bar = %v, want 64.5", pts[0].V)
	}
	covered := map[string]bool{}
	for _, r := range res.Meta.Ranges {
		covered[r.ID] = r.Covered
	}
	if !covered["3M"] || covered["6M"] || !covered["MAX"] {
		t.Fatalf("range coverage = %+v", res.Meta.Ranges)
	}
}

func TestBuildChartMarksProvisionalAndOpenCoverage(t *testing.T) {
	daily := []ta.Bar{bar("2026-12-03", 0, 11, 9, 10, 1), bar("2026-12-04", 10, 12, 9.5, 11, 1)}
	res := BuildChart(daily, "2026-12-04", ChartOptions{Range: "MAX", Interval: IntervalDaily})
	if res.Meta.OpenCoverage != "partial" || res.Meta.BarsWithOpen != 1 {
		t.Fatalf("coverage = %s/%d", res.Meta.OpenCoverage, res.Meta.BarsWithOpen)
	}
	if !res.Bars[1].Provisional || res.Bars[0].Provisional || *res.Bars[1].O != 10 {
		t.Fatalf("bars = %+v", res.Bars)
	}
}

func TestIchimokuSpansProjectIntoFutureTradingDays(t *testing.T) {
	var daily []ta.Bar
	d := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; len(daily) < 80; i++ {
		day := d.AddDate(0, 0, i)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		daily = append(daily, bar(day.Format("2006-01-02"), 0, 11, 9, 10, 1))
	}
	spec, _ := ParseIndicatorSpec("ichimoku")
	res := BuildChart(daily, "", ChartOptions{Range: "MAX", Interval: IntervalDaily, Indicators: []IndicatorSpec{spec}, Calendar: marketcal.Default()})
	var spanA []Point
	for _, l := range res.Indicators[0].Lines {
		if l.Key == "spanA" {
			spanA = l.Points
		}
	}
	last := spanA[len(spanA)-1].T
	if last <= daily[len(daily)-1].Time {
		t.Fatalf("span A should extend beyond the last bar, ends %s", last)
	}
	lt, _ := time.Parse("2006-01-02", last)
	if lt.Weekday() == time.Saturday || lt.Weekday() == time.Sunday {
		t.Fatalf("projected date %s is not a trading day", last)
	}
}

func TestParseIndicatorSpec(t *testing.T) {
	s, err := ParseIndicatorSpec("bb:30")
	if err != nil || s.Key() != "bb:30,2" {
		t.Fatalf("bb:30 -> %v %v", s.Key(), err)
	}
	s, _ = ParseIndicatorSpec("rsi:1000")
	if s.Params[0] != 100 {
		t.Fatalf("period not clamped: %v", s.Params)
	}
	if _, err := ParseIndicatorSpec("nope:1"); err == nil {
		t.Fatal("unknown indicator accepted")
	}
	if _, err := ParseIndicatorSpec("macd:26,12,9"); err == nil {
		t.Fatal("macd fast >= slow accepted")
	}
	list, err := ParseIndicatorList("sma:20;sma:20;ema:50")
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %v %v", list, err)
	}
	if len(Catalog) < 15 {
		t.Fatalf("catalog has %d indicators, want at least 15", len(Catalog))
	}
}

func TestNormaliseCompare(t *testing.T) {
	a := []ta.Bar{bar("2026-01-02", 0, 0, 0, 10, 0), bar("2026-01-05", 0, 0, 0, 11, 0), bar("2026-01-06", 0, 0, 0, 12, 0)}
	// The index starts a day later; the common base date is 2026-01-05.
	b := []ta.Bar{bar("2026-01-05", 0, 0, 0, 200, 0), bar("2026-01-06", 0, 0, 0, 190, 0)}
	res := NormaliseCompare([]CompareInput{{Key: "A", Bars: a}, {Key: "^ASPI", Bars: b}}, "MAX", IntervalDaily)
	if res.BaseDate != "2026-01-05" {
		t.Fatalf("base = %s", res.BaseDate)
	}
	sa, sb := res.Series[0], res.Series[1]
	// A: 11 -> 100, 12 -> 109.0909 (+9.09%); index: 200 -> 100, 190 -> 95 (-5%).
	if len(sa.Points) != 2 || sa.Points[0].V != 100 || math.Abs(sa.Points[1].V-109.0909) > 1e-3 || sa.ChangePct != 9.09 {
		t.Fatalf("A = %+v", sa)
	}
	if sb.Points[1].V != 95 || sb.ChangePct != -5 {
		t.Fatalf("index = %+v", sb)
	}
}

func TestNormaliseCompareUsesLastCloseBeforeBase(t *testing.T) {
	// B did not trade on the base date: it is rebased on its previous close.
	a := []ta.Bar{bar("2026-01-05", 0, 0, 0, 10, 0), bar("2026-01-07", 0, 0, 0, 10, 0)}
	b := []ta.Bar{bar("2026-01-02", 0, 0, 0, 50, 0), bar("2026-01-07", 0, 0, 0, 55, 0)}
	res := NormaliseCompare([]CompareInput{{Key: "A", Bars: a}, {Key: "B", Bars: b}}, "MAX", IntervalDaily)
	if res.BaseDate != "2026-01-05" || res.Series[1].BaseDate != "2026-01-02" || res.Series[1].ChangePct != 10 {
		t.Fatalf("res = %+v", res)
	}
}

func loadJKHAnnouncements(t *testing.T) []cse.Announcement {
	t.Helper()
	raw, err := os.ReadFile("testdata/jkh_announcements.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Items []struct {
			ID                   int64  `json:"id"`
			AnnouncementID       int64  `json:"announcementId"`
			DateOfAnnouncement   string `json:"dateOfAnnouncement"`
			AnnouncementCategory string `json:"announcementCategory"`
		} `json:"reqCompanyAnnouncement"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var out []cse.Announcement
	for _, it := range doc.Items {
		d, err := time.Parse("02 Jan 2006", it.DateOfAnnouncement)
		if err != nil {
			t.Fatalf("date %q: %v", it.DateOfAnnouncement, err)
		}
		out = append(out, cse.Announcement{ID: it.ID, AnnouncementID: it.AnnouncementID, Category: it.AnnouncementCategory, DateISO: d.Format("2006-01-02")})
	}
	return out
}

func TestClassifyAnnouncement(t *testing.T) {
	cases := map[string]string{
		"RIGHTS ISSUE":                                            EventRights,
		"RIGHTS ISSUE (DATES)":                                    EventRights,
		"CAPITALISATION OF RESERVES":                              EventBonus,
		"BONUS ISSUE":                                             EventBonus,
		"SUB-DIVISION OF SHARES":                                  EventSplit,
		"SUB DIVISION OF SHARES":                                  EventSplit,
		"ANNUAL GENERAL MEETING - APPROVED":                       EventAGM,
		"ANNUAL GENERAL MEETING - INITIAL":                        "",
		"ANNUAL GENERAL MEETING 2017/2018":                        EventAGM,
		"EXTRAORDINARY GENERAL MEETING":                           EventEGM,
		"EXTRAORDINARY GENERAL MEETING (RIGHTS / WARRANTS ISSUE)": EventEGM,
		"DIVIDEND ANNOUNCEMENT (ON THE ENHANCED CAPITAL POST THE RIGHTS ISSUE)": "",
		"CASH DIVIDEND":         "",
		"DEALINGS BY DIRECTORS": "",
	}
	for cat, want := range cases {
		if got := classifyAnnouncement(cat); got != want {
			t.Errorf("%q -> %q, want %q", cat, got, want)
		}
	}
}

func TestBuildChartEventsFromRealJKHData(t *testing.T) {
	dps := 0.1
	wht := 15.0
	in := EventInputs{
		ShareClass: "N",
		Dividends: []cse.DividendEvent{{
			CompanyCode: "JKH", EventKey: "2026-first_interim", Kind: "cash", PeriodType: "first_interim",
			VotingDPS: &dps, WHTPct: &wht, AnnouncedOn: "2026-11-03", XDDate: "2026-11-12", PaymentDate: "2026-12-02",
			SourceIDs: []int64{39867},
		}},
		Splits: []cse.ShareSplit{{AnnouncementID: 25617, CompanyCode: "JKH", AnnouncedOn: "2024-07-30", VotingFactor: 10, Proportion: "1:10"}},
		Filings: []FilingRef{{PDFURL: "https://cdn.cse.lk/x.pdf", Title: "Interim Financial Statements for the Quarter ended 30th September 2026",
			UploadedDate: "2026-11-03", PeriodEnd: "2026-09-30"}},
		Announcements: loadJKHAnnouncements(t),
	}
	ev := BuildChartEvents(in, "2024-01-01")
	byKind := map[string][]ChartEvent{}
	for _, e := range ev {
		byKind[e.Kind] = append(byKind[e.Kind], e)
	}
	xd := byKind[EventDividendXD]
	if len(xd) != 1 || xd[0].Date != "2026-11-12" || xd[0].AnnouncementID != 39867 || xd[0].Marker != "XD" {
		t.Fatalf("xd = %+v", xd)
	}
	if xd[0].Title != "First interim cash dividend · LKR 0.1 per share" {
		t.Fatalf("xd title = %q", xd[0].Title)
	}
	if pay := byKind[EventDividendPay]; len(pay) != 1 || pay[0].Date != "2026-12-02" {
		t.Fatalf("pay = %+v", pay)
	}
	// The stored split (announcement 25617) is not duplicated by the list item
	// with the same id; the "(DATES)" follow-up 27482 is charted separately.
	splits := byKind[EventSplit]
	if len(splits) != 2 || splits[0].AnnouncementID != 25617 || splits[1].AnnouncementID != 27482 {
		t.Fatalf("splits = %+v", splits)
	}
	// JKH 2024 rights issue: announced 30 Jul 2024, dates notice 12 Aug, further notice 11 Oct.
	rights := byKind[EventRights]
	if len(rights) != 3 || rights[0].Date != "2024-07-30" {
		t.Fatalf("rights = %+v", rights)
	}
	if f := byKind[EventFiling]; len(f) != 1 || f[0].URL == "" || f[0].Marker != "Q" {
		t.Fatalf("filings = %+v", f)
	}
	agm := byKind[EventAGM]
	if len(agm) == 0 {
		t.Fatal("no AGMs charted")
	}
	for _, a := range agm {
		if a.Date < "2024-01-01" {
			t.Fatalf("event before the from date: %+v", a)
		}
	}
	for i := 1; i < len(ev); i++ {
		if ev[i].Date < ev[i-1].Date {
			t.Fatal("events not sorted by date")
		}
	}
}

func TestSupportResistanceFromSwingPoints(t *testing.T) {
	// A saw-tooth with swing highs at 120 (twice) and 110, swing lows at 90 (twice), last close 100.
	highs := []float64{100, 105, 110, 105, 100, 95, 100, 110, 120, 110, 100, 95, 90, 95, 100, 110, 120, 110, 100, 95, 90, 95, 100, 102, 100, 100}
	var bars []ta.Bar
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, h := range highs {
		bars = append(bars, bar(d.AddDate(0, 0, i).Format("2006-01-02"), 0, h, h-2, h-1, 1))
	}
	bars[len(bars)-1].Close = 100
	levels := SupportResistance(bars, 2, 250, 3)
	// Levels come back highest first.
	// Swing highs (beat 2 bars each side): 110 (i=2), 120 (i=8), 120 (i=16), 102 (i=23).
	// Swing lows: 93 (i=5, low 95-2), 88 (i=12), 88 (i=20).
	var res, sup []Level
	for _, l := range levels {
		if l.Kind == "resistance" {
			res = append(res, l)
		} else {
			sup = append(sup, l)
		}
	}
	if len(res) != 3 || res[0].Price != 120 || res[0].Touches != 2 || res[2].Price != 102 {
		t.Fatalf("resistance = %+v", res)
	}
	if len(sup) == 0 || sup[len(sup)-1].Price != 88 || sup[len(sup)-1].Touches != 2 {
		t.Fatalf("support = %+v", sup)
	}
	for _, l := range levels {
		if (l.Kind == "support") != (l.Price < 100) {
			t.Fatalf("level on the wrong side: %+v", l)
		}
	}
}

func TestBuildSignalsOnRealHistory(t *testing.T) {
	bars := BarsFromPoints(loadJKHChart(t))
	s := BuildSignals("JKH.N0000", bars)
	if len(s.Readings) != 4 {
		t.Fatalf("readings = %d", len(s.Readings))
	}
	for _, r := range s.Readings {
		if r.Tone == ToneNA || r.Summary == "" || len(r.Lines) == 0 {
			t.Fatalf("reading %s incomplete: %+v", r.ID, r)
		}
	}
	// 243 bars: SMA 200 is available.
	if s.Readings[3].Value != "above 0 of 3" && s.Readings[3].Value != "above 1 of 3" &&
		s.Readings[3].Value != "above 2 of 3" && s.Readings[3].Value != "above 3 of 3" {
		t.Fatalf("sma reading = %q", s.Readings[3].Value)
	}
	if s.Heuristic == "" || s.LevelsNote == "" {
		t.Fatal("signals must carry the heuristic label")
	}
}

func TestBuildSignalsShortHistoryIsNA(t *testing.T) {
	s := BuildSignals("NEW", []ta.Bar{bar("2026-12-01", 0, 1, 1, 1, 1), bar("2026-12-02", 0, 1, 1, 1, 1)})
	for _, r := range s.Readings {
		if r.Tone != ToneNA {
			t.Fatalf("%s should be n/a on 2 bars: %+v", r.ID, r)
		}
	}
}
