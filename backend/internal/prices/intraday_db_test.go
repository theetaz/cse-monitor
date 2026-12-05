package prices

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Integration test for the per-minute recorder. Set CSE_TEST_DATABASE_URL (never a database
// holding real data).
func TestRecordStockIntradayAgainstPostgres(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_intraday")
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

	now := time.Now().In(marketcal.Colombo)
	y, m, d := now.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, marketcal.Colombo)
	t0 := start.Add(10 * time.Hour)
	q := func(price float64, vol int64, hi, lo float64) cse.StockQuote {
		return cse.StockQuote{Symbol: "JKH.N0000", Price: price, Volume: vol, Open: 20, High: hi, Low: lo, Turnover: price * float64(vol), Trades: vol / 10}
	}
	steps := []struct {
		at time.Time
		q  cse.StockQuote
	}{
		{t0, q(20.5, 1000, 20.5, 20)},
		{t0.Add(15 * time.Second), q(20.8, 1200, 20.9, 20)}, // same minute: high/close/volume update
		{t0.Add(30 * time.Second), q(20.1, 1300, 20.9, 20)}, // same minute: low falls to 20.1
		{t0.Add(75 * time.Second), q(20.1, 1300, 20.9, 20)}, // volume unchanged: no new row
		{t0.Add(135 * time.Second), q(20.4, 1400, 20.9, 20)},
	}
	for _, s := range steps {
		if err := repo.RecordStockIntraday(ctx, s.at, start, []cse.StockQuote{s.q}); err != nil {
			t.Fatal(err)
		}
	}
	mins, err := repo.IntradayMinutes(ctx, "JKH.N0000", start)
	if err != nil {
		t.Fatal(err)
	}
	if len(mins) != 2 {
		t.Fatalf("rows = %d, want 2: %+v", len(mins), mins)
	}
	a := mins[0]
	if a.Open != 20.5 || a.High != 20.8 || a.Low != 20.1 || a.Close != 20.1 || a.Volume != 1300 || a.SessHigh != 20.9 || a.SessOpen != 20 {
		t.Fatalf("first minute %+v", a)
	}
	if mins[1].Volume != 1400 || !mins[1].Minute.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("second minute %+v", mins[1])
	}
	// A summary still showing a previous session's cumulative volume adds nothing once today
	// already has a higher total.
	if err := repo.RecordStockIntraday(ctx, t0.Add(4*time.Minute), start, []cse.StockQuote{q(19, 900, 20.9, 19)}); err != nil {
		t.Fatal(err)
	}
	if mins, _ = repo.IntradayMinutes(ctx, "JKH.N0000", start); len(mins) != 2 {
		t.Fatalf("lower cumulative volume must not add a row: %d", len(mins))
	}
}
