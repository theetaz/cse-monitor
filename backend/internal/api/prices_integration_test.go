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

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../cse/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestStoredChartsEndToEnd checks that the explorer serves full daily bars (no
// 160-point cap), a stored daily ASPI benchmark instead of today's intraday
// curve, no synthetic opens, and that backtests run on every daily bar.
// Requires CSE_TEST_DATABASE_URL (a disposable database).
func TestStoredChartsEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_api")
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

	chart := fixture(t, "company_chart_jkh_1y.json")
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "companyInfoSummery":
			// Empty name keeps the news lookup offline.
			_, _ = w.Write([]byte(`{"reqSymbolInfo":{"id":297,"symbol":"JKH.N0000","name":"","lastTradedPrice":18.6}}`))
		case "companyChartDataByStock":
			_, _ = w.Write(chart)
		case "getAnnouncementByCompany", "financials":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	// Seed stored history from the real fixtures.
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
	pts := make([]cse.ChartPoint, 0, len(raw.ChartData))
	for _, b := range raw.ChartData {
		pts = append(pts, cse.ChartPoint{Timestamp: b.T, Date: cse.ColomboDate(b.T), Price: b.P, High: b.H, Low: b.L, Volume: b.Q})
	}
	if _, err := repo.UpsertHistoricalCandles(ctx, "JKH.N0000", pts, db.CandleSourceCSEChart); err != nil {
		t.Fatal(err)
	}
	var idx []struct {
		D  int64    `json:"d"`
		V  float64  `json:"v"`
		PC *float64 `json:"pc"`
	}
	_ = json.Unmarshal(fixture(t, "chartdata_aspi_1y.json"), &idx)
	ipts := make([]cse.IndexChartPoint, 0, len(idx))
	for _, p := range idx {
		ip := cse.IndexChartPoint{Timestamp: p.D, Value: p.V}
		if p.PC != nil {
			ip.PctChange, ip.HasPct = *p.PC, true
		}
		ipts = append(ipts, ip)
	}
	if _, err := repo.UpsertIndexCloses(ctx, "ASPI", cse.DailyIndexCloses(ipts, "2026-12-04")); err != nil {
		t.Fatal(err)
	}

	st := store.NewMarketStore(cse.NewClientWithBaseURL(fake.URL+"/"), macro.NewClient())
	st.SetRepo(repo)
	srv := NewServer(st)
	sched := jobs.New(marketcal.Default(), nil, nil)
	sched.MustAdd("noop", jobs.MustCron("0 6 * * 6"), func(context.Context) error { return nil })
	srv.SetScheduler(sched)

	get := func(path string, out any) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}

	var ex cse.StockExplorerPayload
	get("/api/v1/stocks/JKH/explorer?period=1Y", &ex)
	if len(ex.Chart) != 243 {
		t.Fatalf("explorer returned %d bars, want all 243 daily bars", len(ex.Chart))
	}
	if ex.ChartMeta == nil || ex.ChartMeta.Downsampled || ex.ChartMeta.OpenAvailable {
		t.Fatalf("chart meta = %+v", ex.ChartMeta)
	}
	for _, p := range ex.Chart {
		if p.Open != 0 {
			t.Fatalf("synthetic open on %s", p.Date)
		}
	}
	if len(ex.Benchmark) < 200 || ex.BenchmarkLabel != "^ASPI" {
		t.Fatalf("benchmark = %d points (%q)", len(ex.Benchmark), ex.BenchmarkLabel)
	}
	for _, b := range ex.Benchmark {
		if b.Date < ex.Chart[0].Date || b.Date > ex.Chart[len(ex.Chart)-1].Date {
			t.Fatalf("benchmark point %s outside chart range", b.Date)
		}
	}
	if ex.Technicals == nil || ex.Technicals.Bars != 243 {
		t.Fatalf("technicals = %+v", ex.Technicals)
	}

	// Backtests are per-session work: start a guest session first.
	body, _ := json.Marshal(analytics.BacktestRequest{Symbol: "JKH", Strategy: "buy_and_hold", Days: 3650})
	guest := &client{t: t, srv: srv}
	if rec := guest.do(http.MethodPost, "/api/v1/auth/guest", "", nil); rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("guest session = %d %s", rec.Code, rec.Body.String())
	}
	rec := guest.do(http.MethodPost, "/api/v1/backtest", string(body), map[string]string{"Content-Type": "application/json"})
	var bt analytics.BacktestResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &bt) != nil {
		t.Fatalf("backtest = %d %s", rec.Code, rec.Body.String())
	}
	if bt.BarsTested != 243 || bt.FromDate != "2025-12-08" || bt.DataSource == "" {
		t.Fatalf("backtest ran on %d bars from %s (%s), want 243 daily bars", bt.BarsTested, bt.FromDate, bt.DataSource)
	}

	var hist struct {
		Count   int                `json:"count"`
		History []db.IndexDailyRow `json:"history"`
	}
	get("/api/v1/indices/ASPI/history?days=3650", &hist)
	if hist.Count < 239 {
		t.Fatalf("index history count = %d", hist.Count)
	}

	var js struct {
		Enabled  bool             `json:"enabled"`
		Calendar map[string]any   `json:"calendar"`
		Jobs     []jobs.JobStatus `json:"jobs"`
	}
	get("/api/v1/jobs", &js)
	if !js.Enabled || len(js.Jobs) != 1 || js.Calendar["timezone"] != "Asia/Colombo" {
		t.Fatalf("jobs = %+v", js)
	}
}

func TestJobsEndpointWithoutScheduler(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/jobs", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
