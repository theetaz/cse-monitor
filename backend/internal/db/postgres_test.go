package db

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestPostgresLifecycle(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	repo, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer repo.Close()

	// Test Watchlist add/list/remove
	const uid = "test_lifecycle_user"
	if err := repo.AddWatchlist(ctx, uid, "TEST.N0000"); err != nil {
		t.Fatalf("AddWatchlist: %v", err)
	}
	wl, err := repo.ListWatchlist(ctx, uid)
	if err != nil || len(wl) == 0 {
		t.Fatalf("ListWatchlist failed: %v, len=%d", err, len(wl))
	}
	if err := repo.RemoveWatchlist(ctx, uid, "TEST.N0000"); err != nil {
		t.Fatalf("RemoveWatchlist: %v", err)
	}

	// Test Portfolio Holding CRUD
	h, err := repo.AddHolding(ctx, uid, Holding{Symbol: "JKH.N0000", Shares: 100, AvgCost: 18.0, Note: "test"})
	if err != nil || h.ID == 0 {
		t.Fatalf("AddHolding: %v", err)
	}
	if err := repo.DeleteHolding(ctx, uid, h.ID); err != nil {
		t.Fatalf("DeleteHolding: %v", err)
	}

	// Test Price Alert CRUD + evaluation
	a, err := repo.AddAlert(ctx, uid, PriceAlert{Symbol: "JKH.N0000", Condition: "below", TargetPrice: 20.0, Note: "test"})
	if err != nil || a.ID == 0 {
		t.Fatalf("AddAlert: %v", err)
	}
	triggered, err := repo.EvaluateAlerts(ctx, map[string]cse.StockQuote{
		"JKH.N0000": {Symbol: "JKH.N0000", Price: 18.6},
	}, func(a PriceAlert, q cse.StockQuote) string { return "hit" })
	if err != nil {
		t.Fatalf("EvaluateAlerts: %v", err)
	}
	found := false
	for _, tr := range triggered {
		if tr.ID == a.ID && tr.Triggered {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected alert %d to trigger", a.ID)
	}
	if err := repo.DeleteAlert(ctx, uid, a.ID); err != nil {
		t.Fatalf("DeleteAlert: %v", err)
	}

	// Test Daily Candle upsert + fetch
	err = repo.UpsertChartCandles(ctx, "TEST.N0000", []cse.ChartPoint{
		{Date: "2026-12-03", Price: 10.5, High: 10.8, Low: 10.2, Volume: 5000},
		{Date: "2026-12-04", Price: 11.0, High: 11.2, Low: 10.6, Volume: 7500},
	})
	if err != nil {
		t.Fatalf("UpsertChartCandles: %v", err)
	}
	candles, err := repo.GetCandles(ctx, "TEST.N0000", 10)
	if err != nil || len(candles) < 2 {
		t.Fatalf("GetCandles failed: %v, len=%d", err, len(candles))
	}
	_, _ = repo.pool.Exec(ctx, `DELETE FROM daily_candles WHERE symbol = 'TEST.N0000'`)
}
