package db

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// TestStorageLayout exercises 028_storage.sql against a scratch database. On
// TimescaleDB it checks the one-time re-chunking, compression and retention
// policies, and that the upserts used by the nightly append, the reconcile and
// the CSV importer still work once history is compressed. On plain PostgreSQL
// it checks the fallback. Requires CSE_TEST_DATABASE_URL (a disposable server).
func TestStorageLayout(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	url, drop, err := CreateScratchDatabase(ctx, baseURL, "test_storage")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	repo, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	// A second start applies every migration again without error.
	again, err := Connect(ctx, url)
	if err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	again.Close()

	ts, err := repo.hasTimescale(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := repo.StorageReport(ctx)
	if err != nil {
		t.Fatalf("StorageReport: %v", err)
	}
	if rep.DatabaseBytes <= 0 || len(rep.Tables) == 0 {
		t.Fatalf("empty report: %+v", rep)
	}
	if !ts {
		if repo.intradayDroppedByPolicy || len(rep.Hypertables) != 0 {
			t.Fatalf("plain PostgreSQL: policy=%v hypertables=%d", repo.intradayDroppedByPolicy, len(rep.Hypertables))
		}
		t.Log("TimescaleDB not installed: fallback checked")
		return
	}
	if !repo.intradayDroppedByPolicy {
		t.Fatal("stock_intraday has no retention policy")
	}
	want := map[string]struct{ interval, after, drop string }{
		"daily_candles":   {"364 days", "60 days", ""},
		"index_daily":     {"364 days", "400 days", ""},
		"index_snapshots": {"91 days", "7 days", ""},
		"stock_intraday":  {"1 day", "2 days", "14 days"},
	}
	for _, h := range rep.Hypertables {
		w, ok := want[h.Name]
		if !ok {
			continue
		}
		if h.ChunkInterval != w.interval || h.CompressAfter != w.after || h.DropAfter != w.drop {
			t.Errorf("%s: interval %q compress_after %q drop_after %q, want %+v", h.Name, h.ChunkInterval, h.CompressAfter, h.DropAfter, w)
		}
		delete(want, h.Name)
	}
	if len(want) > 0 {
		t.Fatalf("hypertables missing from the report: %v", want)
	}

	// Simulate a database laid out before 028: weekly chunks with history.
	if _, err := repo.pool.Exec(ctx, `SELECT set_chunk_time_interval('daily_candles', INTERVAL '7 days')`); err != nil {
		t.Fatal(err)
	}
	const sym = "STORAGE.N0000"
	start := time.Now().UTC().AddDate(-2, 0, 0)
	var pts []cse.ChartPoint
	for d := start; d.Before(time.Now().UTC().AddDate(0, 0, -1)); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		pts = append(pts, cse.ChartPoint{Date: d.Format("2006-01-02"), Price: 10, High: 11, Low: 9, Volume: 100})
	}
	if _, err := repo.UpsertHistoricalCandles(ctx, sym, pts, CandleSourceCSVImport); err != nil {
		t.Fatal(err)
	}
	countChunks := func() int {
		var n int
		if err := repo.pool.QueryRow(ctx, `SELECT COUNT(*) FROM show_chunks('daily_candles')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	weekly := countChunks()
	if weekly < 100 {
		t.Fatalf("expected weekly chunks, got %d", weekly)
	}
	if err := repo.migrateStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if merged := countChunks(); merged > 4 {
		t.Fatalf("chunks after re-chunking: %d (from %d), want at most 4", merged, weekly)
	}
	stored, err := repo.GetAllCandles(ctx, sym)
	if err != nil || len(stored) != len(pts) {
		t.Fatalf("rows after re-chunking: %d (want %d), err %v", len(stored), len(pts), err)
	}

	// Compress everything older than the policy window, then write into it the
	// way the reconcile (chart bars), the nightly append (trade summary) and the
	// index refresh do.
	if _, err := repo.pool.Exec(ctx, `SELECT compress_chunk(c) FROM show_chunks('daily_candles', older_than => INTERVAL '60 days') c`); err != nil {
		t.Fatal(err)
	}
	var compressed int
	if err := repo.pool.QueryRow(ctx, `SELECT COUNT(*) FROM timescaledb_information.chunks
		WHERE hypertable_name = 'daily_candles' AND is_compressed`).Scan(&compressed); err != nil || compressed == 0 {
		t.Fatalf("no compressed chunk (err %v)", err)
	}
	old := pts[10]
	if _, err := repo.UpsertHistoricalCandles(ctx, sym, []cse.ChartPoint{{Date: old.Date, Price: 12, High: 13, Low: 8, Volume: 200}}, CandleSourceCSEChart); err != nil {
		t.Fatalf("upsert into compressed chunk: %v", err)
	}
	colombo, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		t.Fatal(err)
	}
	day, _ := time.ParseInLocation("2006-01-02", pts[11].Date, colombo)
	traded := cse.StockQuote{Symbol: sym, Price: 14, Open: 13.5, High: 14.5, Low: 13, Volume: 300, Turnover: 4200,
		LastTradedTime: day.Add(14 * time.Hour).UnixMilli()}
	if n, err := repo.UpsertTradedQuotes(ctx, pts[11].Date, []cse.StockQuote{traded}); err != nil || n != 1 {
		t.Fatalf("trade-summary upsert into compressed chunk: n=%d err=%v", n, err)
	}
	stored, err = repo.GetAllCandles(ctx, sym)
	if err != nil || len(stored) != len(pts) {
		t.Fatalf("rows after upserts: %d (want %d), err %v", len(stored), len(pts), err)
	}
	if b := stored[10]; b.Price != 12 || b.High != 13 || b.Volume != 200 {
		t.Fatalf("chart upsert not applied: %+v", b)
	}
	if b := stored[11]; b.Price != 14 || b.Open != 13.5 || b.Volume != 300 {
		t.Fatalf("trade-summary upsert not applied: %+v", b)
	}
	if _, err := repo.UpsertIndexCloses(ctx, "ASPI", []cse.IndexDailyClose{{Date: old.Date, Close: 15000, Source: "cse_chart"}}); err != nil {
		t.Fatalf("index upsert: %v", err)
	}
}
