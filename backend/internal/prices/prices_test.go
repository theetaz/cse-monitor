package prices

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

func colombo(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, marketcal.Colombo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestResolveSymbols(t *testing.T) {
	uni := []cse.StockQuote{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH"},
		{Symbol: "HNB.N0000", ShortSymbol: "HNB"},
		{Symbol: "HNB.X0000", ShortSymbol: "HNB.X0000"},
	}
	all, missing := ResolveSymbols(uni, []string{"ALL"})
	if len(all) != 3 || missing != nil {
		t.Fatalf("ALL = %d %v", len(all), missing)
	}
	got, missing := ResolveSymbols(uni, []string{"jkh", "HNB.X0000", "JKH.N0000", "NOPE"})
	if len(got) != 2 || got[0].Symbol != "JKH.N0000" || got[1].Symbol != "HNB.X0000" {
		t.Fatalf("got %+v", got)
	}
	if len(missing) != 1 || missing[0] != "NOPE" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestPeriodForDays(t *testing.T) {
	for days, want := range map[int]string{5: "1W", 7: "1W", 20: "1M", 31: "1M", 90: "3M", 200: "1Y", 2000: "1Y"} {
		if got := PeriodForDays(days); got != want {
			t.Errorf("PeriodForDays(%d) = %s, want %s", days, got, want)
		}
	}
}

func TestNightlyJobsSkipOutsideTradingSessions(t *testing.T) {
	svc := &Service{Cal: marketcal.Default()}
	var skip interface{ Error() string }
	for _, now := range []string{"2026-12-05 16:00", "2026-11-24 16:00", "2026-12-04 13:00"} {
		svc.Now = func() time.Time { return colombo(now) }
		for name, fn := range map[string]func(context.Context) error{
			"candles": svc.AppendDailyCandles, "indices": svc.RecordIndexEOD,
		} {
			err := fn(context.Background())
			if err == nil || !strings.HasPrefix(err.Error(), "skipped:") {
				t.Errorf("%s at %s: err = %v, want skipped", name, now, err)
			}
			skip = err
		}
	}
	_ = skip
}

func TestEstimateRequests(t *testing.T) {
	if EstimateRequests(288) != 289 {
		t.Fatal("estimate should be one request per symbol plus the trade summary")
	}
}

// fakeCSE serves the real response samples in internal/cse/testdata.
func fakeCSE(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile("../cse/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	trade, chart, sectors := read("trade_summary_sample.json"), read("company_chart_jkh_1y.json"), read("all_sectors.json")
	idx := map[string][]byte{"1": read("chartdata_aspi_1y.json"), "40": read("chartdata_sl20_1y.json"), "238": read("chartdata_bnk_1y.json")}
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_ = r.ParseForm()
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "tradeSummary":
			_, _ = w.Write(trade)
		case "companyChartDataByStock":
			_, _ = w.Write(chart)
		case "allSectors":
			_, _ = w.Write(sectors)
		case "chartData":
			if b, ok := idx[r.Form.Get("chartId")]; ok {
				_, _ = w.Write(b)
				return
			}
			_, _ = w.Write([]byte("[]"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// Integration test against a disposable PostgreSQL/TimescaleDB. Set
// CSE_TEST_DATABASE_URL (never a database holding real data).
func TestServiceAgainstPostgres(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_prices")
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
	// Migrations must be re-runnable.
	repo2, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	repo2.Close()

	srv, hits := fakeCSE(t)
	svc := &Service{
		CSE:  cse.NewClientWithBaseURL(srv.URL + "/").WithLimiter(cse.NewLimiter(50)),
		Repo: repo,
		Cal:  marketcal.Default(),
		Now:  func() time.Time { return colombo("2026-12-05 10:00") },
		Logf: t.Logf,
	}

	rep, err := svc.BackfillCandles(ctx, CandleBackfillOptions{Symbols: []string{"JKH", "COMB.N0000", "NOPE"}, Days: 365})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Succeeded != 2 || len(rep.Missing) != 1 || rep.Requests != 3 || int(atomic.LoadInt32(hits)) != 3 {
		t.Fatalf("report = %+v hits=%d", rep, *hits)
	}
	cov, err := repo.CandleCoverageFor(ctx, []string{"JKH.N0000"})
	if err != nil || len(cov) != 1 {
		t.Fatalf("coverage %v %v", cov, err)
	}
	if cov[0].Bars != 243 || cov[0].First != "2025-12-08" || cov[0].Last != "2026-12-04" {
		t.Fatalf("JKH coverage = %+v", cov[0])
	}
	pts, _ := repo.GetCandlesSince(ctx, "JKH.N0000", "2026-12-04")
	if len(pts) != 1 || pts[0].Open != 0 || pts[0].Price != 18.6 || pts[0].High != 18.8 || pts[0].Volume != 1629730 {
		t.Fatalf("chart candle = %+v (open must stay unknown)", pts)
	}

	// The trade summary supplies a real open; a later chart backfill keeps it.
	stocks, err := svc.Universe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := repo.UpsertTradedQuotes(ctx, "2026-12-04", stocks); err != nil || n == 0 {
		t.Fatalf("UpsertTradedQuotes n=%d err=%v", n, err)
	}
	if _, err := svc.BackfillCandles(ctx, CandleBackfillOptions{Symbols: []string{"JKH"}, Days: 7}); err != nil {
		t.Fatal(err)
	}
	pts, _ = repo.GetCandlesSince(ctx, "JKH.N0000", "2026-12-04")
	if pts[0].Open != 18.4 {
		t.Fatalf("open after re-backfill = %v, want 18.4 from the trade summary", pts[0].Open)
	}
	if n, _ := repo.UpsertTradedQuotes(ctx, "2026-12-05", stocks); n != 0 {
		t.Fatalf("quotes not traded on 2026-12-05 were written (%d)", n)
	}

	irep, err := svc.BackfillIndexHistory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if irep.Indices != 22 || irep.Rows["ASPI"] != 239 || irep.Rows["SL20"] != 240 {
		t.Fatalf("index report = %+v", irep)
	}
	hist, _ := repo.GetIndexHistory(ctx, "ASPI", "2026-12-03")
	if len(hist) != 2 || hist[0].Close != 21144.56 || hist[0].Source != cse.IndexSourceChartDerived ||
		hist[1].Close != 21106.4 || hist[1].Source != cse.IndexSourceEOD {
		t.Fatalf("ASPI tail = %+v", hist)
	}
	// A chart value must never overwrite an EOD close.
	if _, err := repo.UpsertIndexCloses(ctx, "ASPI", []cse.IndexDailyClose{{Date: "2026-12-04", Close: 1, Source: cse.IndexSourceChart}}); err != nil {
		t.Fatal(err)
	}
	hist, _ = repo.GetIndexHistory(ctx, "ASPI", "2026-12-04")
	if hist[0].Close != 21106.4 {
		t.Fatalf("EOD close overwritten: %+v", hist[0])
	}

	n, err := svc.RecomputeTechnicals(ctx)
	if err != nil || n < 2 {
		t.Fatalf("RecomputeTechnicals n=%d err=%v", n, err)
	}
	techs, err := repo.LoadTechnicals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	jkh := techs["JKH.N0000"].Summary
	if jkh == nil || jkh.AsOfDate != "2026-12-04" || jkh.Bars < 240 || jkh.RSI14 <= 0 {
		t.Fatalf("JKH technicals = %+v", jkh)
	}
	for _, f := range jkh.Unavailable {
		if f == "return1Y" || f == "sma50" {
			t.Fatalf("%s unavailable with a full year of bars", f)
		}
	}

	// Scheduler persistence and the advisory lock.
	sched := jobs.New(marketcal.Default(), repo, repo)
	sched.MustAdd("it-ok", jobs.Every(time.Hour), func(context.Context) error { return nil })
	sched.MustAdd("it-fail", jobs.Every(time.Hour), func(context.Context) error { return errors.New("boom") })
	_ = sched.RunSync(ctx, "it-ok")
	_ = sched.RunSync(ctx, "it-fail")
	recs, err := repo.LoadJobRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if recs["it-ok"].LastStatus != jobs.StatusOK || recs["it-fail"].LastError != "boom" || recs["it-fail"].FailCount < 1 {
		t.Fatalf("job records = %+v", recs)
	}
	release, ok, err := repo.TryJobLock(ctx, "it-lock")
	if err != nil || !ok {
		t.Fatalf("first lock ok=%v err=%v", ok, err)
	}
	if _, ok2, _ := repo.TryJobLock(ctx, "it-lock"); ok2 {
		t.Fatal("second lock acquired while held")
	}
	release()
	if rel, ok3, _ := repo.TryJobLock(ctx, "it-lock"); !ok3 {
		t.Fatal("lock not released")
	} else {
		rel()
	}
}
