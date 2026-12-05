package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/econcal"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Without PostgreSQL the research routes say why instead of returning empty
// figures, and bad parameters are rejected before any work.
func TestResearchRoutesWithoutDatabase(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClientWithBaseURL("http://127.0.0.1:1/api/"), macro.NewClient()))
	cases := []struct {
		path string
		code int
		body string
	}{
		{"/api/v1/research/seasonality", http.StatusServiceUnavailable, "PostgreSQL"},
		{"/api/v1/research/reactions/JKH", http.StatusServiceUnavailable, "PostgreSQL"},
		{"/api/v1/research/results-reactions", http.StatusServiceUnavailable, "PostgreSQL"},
		{"/api/v1/research/scenario?preset=oil-spike", http.StatusServiceUnavailable, "PostgreSQL"},
		{"/api/v1/research/scenario?shock=gold:5", http.StatusBadRequest, "gold"},
		{"/api/v1/research/company-locations", http.StatusServiceUnavailable, "database"},
		{"/api/v1/macro/calendar", http.StatusServiceUnavailable, "database"},
		{"/api/v1/macro/calendar?from=2026-13-01", http.StatusBadRequest, "YYYY-MM-DD"},
		{"/api/v1/macro/calendar?from=2026-06-01&to=2026-01-01", http.StatusBadRequest, "to after from"},
		{"/api/v1/macro/calendar.ics", http.StatusServiceUnavailable, "database"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: %d %s, want %d containing %q", c.path, rec.Code, rec.Body.String(), c.code, c.body)
		}
	}
	// Regimes need no database: with no sectors the list is empty and the rule is still shown.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/research/sector-regimes", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sectors":[]`) || !strings.Contains(rec.Body.String(), "Heuristic") {
		t.Errorf("sector-regimes: %d %s", rec.Code, rec.Body.String())
	}
}

// TestResearchAPIEndToEnd seeds a scratch database with a real JKH year of
// CSE bars, a synthetic ASPI, a filing, a dividend, an office and the CBSL
// calendar fixture, then exercises every research route.
// Requires CSE_TEST_DATABASE_URL (a disposable database server).
func TestResearchAPIEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_research")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
		// A synthetic ASPI that wanders so weekly returns are not constant.
		closes = append(closes, cse.IndexDailyClose{Date: d, Close: 20000 * (1 + 0.05*math.Sin(float64(i)/7)), Source: cse.IndexSourceEOD})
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
		AnnouncedOn: "2026-11-03", XDDate: "2026-11-12", PaymentDate: "2026-12-02", Method: "test", SourceIDs: []int64{39867},
	}}); err != nil {
		t.Fatal(err)
	}
	pe := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveFilingParse(ctx, db.FilingDocument{Symbol: "JKH.N0000", PDFURL: "https://cdn.cse.lk/q3.pdf", DocType: "quarterly",
		Title: "Interim Financial Statements Q3", UploadedDate: "2026-11-03", PeriodEnd: &pe, Status: "ok"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertCompanyOffices(ctx, []db.CompanyOffice{{CompanyCode: "JKH", RegisteredOffice: "No. 117, Sir Chittampalam A Gardiner Mawatha, Colombo 02",
		District: "Colombo", Province: "Western", Hub: "colombo", Matched: "colombo 02", Source: "cse_company_profile"}}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("../econcal/testdata/cbsl_monetary_policy_2026.html")
	if err != nil {
		t.Fatal(err)
	}
	mpURL := "https://www.cbsl.gov.lk/en/monetary-policy-2026"
	ev, slots, err := econcal.ParseCBSLMonetaryPolicy(string(page), mpURL)
	if err != nil || len(ev) == 0 {
		t.Fatalf("parse fixture: %d events %v", len(ev), err)
	}
	if err := repo.ReplaceEconEvents(ctx, econcal.SourceCBSLMP, ev, []string{mpURL}, map[string]any{"slots": slots}); err != nil {
		t.Fatal(err)
	}

	st := store.NewMarketStore(cse.NewClientWithBaseURL("http://127.0.0.1:1/api/"), macro.NewClient())
	st.SetRepo(repo)
	srv := NewServer(st)
	get := func(path string, out any) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}

	// C9: seasonality of a stock by company code, with the sample stated.
	var season store.SeasonalityView
	get("/api/v1/research/seasonality?target=JKH", &season)
	if season.Kind != "stock" || season.Code != "JKH.N0000" || season.Seasonality.Sessions < 200 || !strings.Contains(season.SampleNote, "Sample:") {
		t.Fatalf("seasonality = %+v", season)
	}
	for _, b := range season.Seasonality.MonthOfYear {
		if !b.Hidden || b.Mean != nil {
			t.Fatalf("a single year must not show month-of-year averages: %+v", b)
		}
	}
	if rec := httptest.NewRecorder(); true {
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/research/seasonality?target=NOPE", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unknown target = %d", rec.Code)
		}
	}

	// F8: the filing and the dividend announcement both get a reaction.
	var react store.StockReactionsView
	get("/api/v1/research/reactions/JKH", &react)
	if len(react.Events) != 2 || react.ResultsCount != 1 || react.DividendCount != 1 {
		t.Fatalf("reactions = %+v", react)
	}
	for _, e := range react.Events {
		r := e.Reaction
		if r.Day0 != "2026-11-03" || r.CAR01 == nil || r.CAR05 == nil || r.CAR020 == nil || !r.Complete {
			t.Fatalf("%s reaction = %+v", e.Kind, r)
		}
	}
	var market store.ResultsReactionsView
	get("/api/v1/research/results-reactions?days=400&window=car05", &market)
	if market.Window != "car05" || market.Total != 1 || len(market.Rows) != 1 || market.Rows[0].Symbol != "JKH.N0000" {
		t.Fatalf("results reactions = %+v", market)
	}

	// MA16: a 15% ASPI drawdown moves the index by exactly -15%; custom
	// shocks validate; the policy factor without history is labelled.
	var scen store.ScenarioView
	get("/api/v1/research/scenario?preset=market-drawdown", &scen)
	if scen.Preset == nil || scen.ASPI.Impact == nil || *scen.ASPI.Impact != -15 || len(scen.Presets) < 5 {
		t.Fatalf("scenario = %+v", scen.Result.ASPI)
	}
	var jkh *float64
	for _, x := range scen.Stocks {
		if x.Code == "JKH.N0000" {
			jkh = x.Impact
		}
	}
	if jkh == nil {
		t.Fatal("JKH has 50 weeks of history and should have a measured impact")
	}
	var opr store.ScenarioView
	get("/api/v1/research/scenario?shock=opr:100", &opr)
	if opr.ASPI.Impact != nil || len(opr.Notes) == 0 || !strings.Contains(opr.Notes[0], "not measured") {
		t.Fatalf("policy shock without history = %+v %q", opr.ASPI, opr.Notes)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/research/scenario?shock=sector:ZZZ:5", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown sector shock = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/research/scenario?portfolio=1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("portfolio impact without a session = %d", rec.Code)
	}

	// MA17: offices.
	var loc store.CompanyLocationsView
	get("/api/v1/research/company-locations", &loc)
	if loc.Located != 1 || len(loc.Hubs) != 1 || loc.Hubs[0].Hub != "colombo" {
		t.Fatalf("locations = %+v", loc)
	}

	// MA13: the stored MPC dates come back as official events, plus the feed.
	var cal store.EconCalendarView
	get("/api/v1/macro/calendar?from=2026-01-01&to=2026-12-31&kind=mpc", &cal)
	if len(cal.Events) < 6 || cal.Summary[econcal.StatusOfficial] != len(cal.Events) {
		t.Fatalf("calendar = %d events %v", len(cal.Events), cal.Summary)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/macro/calendar.ics?from=2026-01-01&to=2026-12-31&kind=mpc", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/calendar") ||
		!strings.HasPrefix(body, "BEGIN:VCALENDAR") || strings.Count(body, "BEGIN:VEVENT") != len(cal.Events) {
		t.Fatalf("ics = %d %s", rec.Code, body[:min(len(body), 300)])
	}
}
