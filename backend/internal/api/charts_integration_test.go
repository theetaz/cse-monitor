package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// TestChartAPIEndToEnd exercises the chart routes against a scratch database
// seeded with a real JKH year of CSE bars, an index series, a dividend, a
// filing and JKH's real announcement list (served by a fake CSE).
// Requires CSE_TEST_DATABASE_URL (a disposable database server).
func TestChartAPIEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_charts")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	chart, err := os.ReadFile("../prices/testdata/jkh_chart_1y.json")
	if err != nil {
		t.Fatal(err)
	}
	annc, err := os.ReadFile("../prices/testdata/jkh_announcements.json")
	if err != nil {
		t.Fatal(err)
	}
	upstream := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstream++
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "getAnnouncementByCompany":
			_, _ = w.Write(annc)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	var raw struct {
		ChartData []struct {
			P float64 `json:"p"`
			H float64 `json:"h"`
			L float64 `json:"l"`
			Q int64   `json:"q"`
			T int64   `json:"t"`
		} `json:"chartData"`
	}
	if err := json.Unmarshal(chart, &raw); err != nil {
		t.Fatal(err)
	}
	var pts []cse.ChartPoint
	var closes []cse.IndexDailyClose
	for i, b := range raw.ChartData {
		d := cse.ColomboDate(b.T)
		pts = append(pts, cse.ChartPoint{Timestamp: b.T, Date: d, Price: b.P, High: b.H, Low: b.L, Volume: b.Q})
		closes = append(closes, cse.IndexDailyClose{Date: d, Close: 20000 + float64(i), Source: cse.IndexSourceEOD})
	}
	if _, err := repo.UpsertHistoricalCandles(ctx, "JKH.N0000", pts, db.CandleSourceCSEChart); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertMarketIndices(ctx, []db.IndexInfo{{Code: "ASPI", ChartID: 1, Name: "All Share Price Index", Kind: "market"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpsertIndexCloses(ctx, "ASPI", closes); err != nil {
		t.Fatal(err)
	}
	dps := 0.1
	if err := repo.ReplaceDividendHistory(ctx, "JKH", []cse.DividendEvent{{
		CompanyCode: "JKH", EventKey: "k1", Kind: "cash", PeriodType: "first_interim", VotingDPS: &dps,
		XDDate: "2026-11-12", PaymentDate: "2026-12-02", Method: "test", SourceIDs: []int64{39867},
	}}); err != nil {
		t.Fatal(err)
	}
	pe := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveFilingParse(ctx, db.FilingDocument{Symbol: "JKH.N0000", PDFURL: "https://cdn.cse.lk/q3.pdf", DocType: "quarterly",
		Title: "Interim Financial Statements Q3", UploadedDate: "2026-11-03", PeriodEnd: &pe, Status: "ok"}, nil); err != nil {
		t.Fatal(err)
	}

	st := store.NewMarketStore(cse.NewClientWithBaseURL(fake.URL+"/"), macro.NewClient())
	st.SetRepo(repo)
	srv := NewServer(st)
	anon := &client{t: t, srv: srv}
	get := func(c *client, path string, out any) {
		t.Helper()
		rec := c.do("GET", path, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}

	// Bars and indicators.
	var ch prices.ChartResponse
	get(anon, "/api/v1/charts/JKH?range=MAX&interval=D&ind=sma:20&ind=rsi&ind=ichimoku", &ch)
	if ch.Symbol != "JKH.N0000" || len(ch.Bars) != 243 || len(ch.Indicators) != 3 {
		t.Fatalf("chart = %s %d bars %d indicators", ch.Symbol, len(ch.Bars), len(ch.Indicators))
	}
	if ch.Meta.OpenCoverage != "none" || ch.Bars[0].O != nil || len(ch.Meta.Notes) < 2 {
		t.Fatalf("meta = %+v", ch.Meta)
	}
	if got := len(ch.Indicators[0].Lines[0].Points); got != 243-19 {
		t.Fatalf("sma20 points = %d, want %d", got, 243-19)
	}
	var wk prices.ChartResponse
	get(anon, "/api/v1/charts/JKH?range=MAX&interval=W", &wk)
	if len(wk.Bars) < 50 || len(wk.Bars) > 54 {
		t.Fatalf("weekly bars = %d", len(wk.Bars))
	}
	// 1D: the latest stored session as 5-minute bars from the per-minute samples.
	day := time.Now().In(marketcal.Colombo)
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, marketcal.Colombo)
	for i, q := range []cse.StockQuote{
		{Symbol: "JKH.N0000", Price: 20.1, Volume: 1000, Open: 20, High: 20.2, Low: 20},
		{Symbol: "JKH.N0000", Price: 20.4, Volume: 1500, Open: 20, High: 20.4, Low: 20},
	} {
		if err := repo.RecordStockIntraday(ctx, start.Add(10*time.Hour+time.Duration(i)*6*time.Minute), start, []cse.StockQuote{q}); err != nil {
			t.Fatal(err)
		}
	}
	var id prices.ChartResponse
	get(anon, "/api/v1/charts/JKH?range=1D&ind=sma:2", &id)
	if id.Range != "1D" || id.Interval != "5m" || len(id.Bars) != 2 || id.Bars[1].V != 500 || len(id.Indicators) != 1 {
		t.Fatalf("1D chart = %+v", id)
	}
	if rec := anon.do("GET", "/api/v1/charts/compare?symbols=JKH,^ASPI&range=1D", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("1D compare = %d, want 400", rec.Code)
	}
	if rec := anon.do("GET", "/api/v1/charts/JKH?ind=bogus", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad indicator = %d", rec.Code)
	}

	// Comparison.
	var cmp prices.CompareResponse
	get(anon, "/api/v1/charts/compare?symbols=JKH,^ASPI&range=6M", &cmp)
	if len(cmp.Series) != 2 || cmp.Series[1].Label != "All Share Price Index" {
		t.Fatalf("compare = %+v", cmp.Series)
	}
	for _, s := range cmp.Series {
		if len(s.Points) < 100 || s.Points[0].V != 100 || s.Points[0].T != cmp.BaseDate {
			t.Fatalf("series %s not rebased at %s: %d points", s.Key, cmp.BaseDate, len(s.Points))
		}
	}

	// Corporate-action events: stored dividend and filing, rights and AGMs from the list.
	var ev struct {
		Events []prices.ChartEvent `json:"events"`
	}
	get(anon, "/api/v1/charts/JKH/events?from=2024-01-01", &ev)
	kinds := map[string]int{}
	for _, e := range ev.Events {
		kinds[e.Kind]++
	}
	if kinds[prices.EventDividendXD] != 1 || kinds[prices.EventDividendPay] != 1 || kinds[prices.EventFiling] != 1 ||
		kinds[prices.EventRights] == 0 || kinds[prices.EventAGM] == 0 {
		t.Fatalf("event kinds = %v", kinds)
	}
	calls := upstream
	get(anon, "/api/v1/charts/JKH/events", &ev)
	if upstream != calls {
		t.Fatalf("announcement list not cached: %d upstream calls", upstream)
	}

	// Signals.
	var sig prices.SignalsResponse
	get(anon, "/api/v1/charts/JKH/signals", &sig)
	if sig.Bars != 243 || len(sig.Readings) != 4 || sig.Heuristic == "" {
		t.Fatalf("signals = %d bars, %d readings", sig.Bars, len(sig.Readings))
	}

	// Settings: defaults without a session, writes need one.
	var settings struct {
		Settings prices.ChartSettings `json:"settings"`
		Personal bool                 `json:"personal"`
	}
	get(anon, "/api/v1/charts/settings", &settings)
	if settings.Personal || len(settings.Settings.Indicators) != 2 {
		t.Fatalf("anonymous settings = %+v", settings)
	}
	if rec := anon.do("POST", "/api/v1/charts/settings", `{"indicators":["bb:30"]}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("settings write without session = %d", rec.Code)
	}
	a := &client{t: t, srv: srv}
	a.do("POST", "/api/v1/auth/guest", "", nil)
	if rec := a.do("POST", "/api/v1/charts/settings", `{"indicators":["bb:30","macd"],"style":"area","interval":"W","range":"2Y","showVolume":true,"compare":["^aspi"]}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("save settings = %d %s", rec.Code, rec.Body.String())
	}
	get(a, "/api/v1/charts/settings", &settings)
	if !settings.Personal || strings.Join(settings.Settings.Indicators, ";") != "bb:30,2;macd:12,26,9" ||
		settings.Settings.Interval != "W" || settings.Settings.Compare[0] != "^ASPI" {
		t.Fatalf("saved settings = %+v", settings.Settings)
	}
	if rec := a.do("POST", "/api/v1/charts/settings", `{"indicators":["nope"]}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid settings = %d", rec.Code)
	}

	// Drawings are per user and per symbol.
	rec := a.do("POST", "/api/v1/charts/JKH/drawings", `{"kind":"trend","points":[{"t":"2026-01-05","p":20.5},{"t":"2026-06-01","p":22}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("save drawing = %d %s", rec.Code, rec.Body.String())
	}
	var d db.ChartDrawing
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.ID == 0 || d.Symbol != "JKH.N0000" {
		t.Fatalf("drawing = %+v", d)
	}
	if rec := a.do("POST", "/api/v1/charts/JKH/drawings", `{"kind":"trend","points":[{"t":"2026-01-05","p":20.5}]}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("trend with one anchor = %d", rec.Code)
	}
	if rec := a.do("POST", "/api/v1/charts/JKH/drawings", `{"kind":"text","points":[{"t":"2026-01-05","p":20.5}],"text":"earnings gap","color":"#f59e0b"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("text note = %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Drawings []db.ChartDrawing `json:"drawings"`
	}
	get(a, "/api/v1/charts/JKH/drawings", &list)
	if len(list.Drawings) != 2 {
		t.Fatalf("drawings = %d", len(list.Drawings))
	}
	b := &client{t: t, srv: srv}
	b.do("POST", "/api/v1/auth/guest", "", nil)
	get(b, "/api/v1/charts/JKH/drawings", &list)
	if len(list.Drawings) != 0 {
		t.Fatalf("other user sees %d drawings", len(list.Drawings))
	}
	path := "/api/v1/charts/JKH/drawings/" + jsonNumber(d.ID)
	if rec := b.do("DELETE", path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other user delete = %d", rec.Code)
	}
	if rec := a.do("DELETE", path, "", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := a.do("DELETE", "/api/v1/charts/JKH/drawings", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"deleted":1`) {
		t.Fatalf("clear = %d %s", rec.Code, rec.Body.String())
	}

	// A guest's chart data follows them to their Google account.
	a.do("POST", "/api/v1/charts/JKH/drawings", `{"kind":"hline","points":[{"t":"2026-01-05","p":21}]}`, nil)
	ua := srv.sessionUser(withCookie(a))
	if err := repo.ReassignChartData(ctx, ua.ID, "someone-else"); err != nil {
		t.Fatal(err)
	}
	if moved, _ := repo.ListChartDrawings(ctx, "someone-else", "JKH.N0000"); len(moved) != 1 {
		t.Fatalf("reassigned drawings = %d", len(moved))
	}
	if s, _ := repo.GetChartSettings(ctx, "someone-else"); s == nil {
		t.Fatal("settings not reassigned")
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func withCookie(c *client) *http.Request {
	req := httptest.NewRequest("GET", "/api/v1/charts/settings", nil)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	return req
}
