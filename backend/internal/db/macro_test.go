package db

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestMacroNewsCrossingsIntegration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	repo, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer repo.Close()

	// A legacy crossings row (no value_source) is purged by migration 006.
	if _, err := repo.pool.Exec(ctx, `INSERT INTO market_crossings (trade_date, symbol, crossing_volume) VALUES ('2000-01-03', 'LEGACY.N0000', 5) ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if err := repo.migrate(ctx); err != nil {
		t.Fatalf("re-run migrations: %v", err)
	}
	var legacy int
	_ = repo.pool.QueryRow(ctx, `SELECT COUNT(*) FROM market_crossings WHERE symbol = 'LEGACY.N0000'`).Scan(&legacy)
	if legacy != 0 {
		t.Fatalf("legacy crossing row not purged")
	}

	if err := repo.UpsertMacroObservations(ctx, []MacroObservation{
		{SeriesID: "test.opr", ObsDate: "2026-11-20", Value: 9, Unit: "pct", Source: "test"},
		{SeriesID: "test.opr", ObsDate: "2026-05-26", Value: 8.75, Unit: "pct", Source: "test"},
	}); err != nil {
		t.Fatal(err)
	}
	series, err := repo.MacroSeries(ctx, "test.opr", 5)
	if err != nil || len(series) != 2 || series[0].ObsDate != "2026-11-20" {
		t.Fatalf("series %+v err %v", series, err)
	}
	latest, err := repo.LatestMacroObservations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range latest {
		if o.SeriesID == "test.opr" && o.Value == 9 {
			found = true
		}
	}
	if !found {
		t.Fatalf("latest %+v", latest)
	}

	buy, sell := 10.15, 9.98
	if err := repo.UpsertYieldCurve(ctx, []YieldCurveRow{
		{AsOf: "2099-12-04", Market: "secondary", Instrument: "T-Bill", Tenor: "12M", Days: 364, BuyYieldPct: &buy, SellYieldPct: &sell, MidYieldPct: 10.07, Source: "test"},
		{AsOf: "2099-12-04", Market: "secondary", Instrument: "T-Bond", Tenor: "11.25%2026A", Days: 11, MaturityDate: "2026-12-15", MidYieldPct: 9.29, Source: "test"},
	}); err != nil {
		t.Fatal(err)
	}
	dates, err := repo.YieldCurveDates(ctx, 1)
	if err != nil || len(dates) != 1 || dates[0] != "2099-12-04" {
		t.Fatalf("dates %v err %v", dates, err)
	}
	rows, err := repo.YieldCurveOn(ctx, "2099-12-04")
	if err != nil || len(rows) != 2 || rows[0].Tenor != "11.25%2026A" || rows[1].BuyYieldPct == nil {
		t.Fatalf("rows %+v err %v", rows, err)
	}

	pub := time.Date(2099, 12, 4, 8, 0, 0, 0, time.UTC)
	if err := repo.UpsertNewsArticles(ctx, []NewsArticle{{DedupeKey: "test story 2099", Title: "Test story", Link: "https://x.test/a", Source: "Test", SourceID: "test", PublishedAt: &pub}}); err != nil {
		t.Fatal(err)
	}
	arts, err := repo.RecentNewsArticles(ctx, 1)
	if err != nil || len(arts) != 1 || arts[0].DedupeKey != "test story 2099" {
		t.Fatalf("news %+v err %v", arts, err)
	}

	if err := repo.UpsertMarketCrossings(ctx, "2099-12-04", []cse.StockQuote{
		{Symbol: "PKME.N0000", Price: 184, CrossingVolume: 179396, CrossingTrades: 1, CrossingValue: 32650072, CrossingValueSource: "detailedTrades"},
		{Symbol: "ABAN.N0000", Price: 981.25, Volume: 363},
	}); err != nil {
		t.Fatal(err)
	}
	// A later estimate must not overwrite the exact value.
	if err := repo.UpsertMarketCrossings(ctx, "2099-12-04", []cse.StockQuote{
		{Symbol: "PKME.N0000", Price: 184, CrossingVolume: 179396, CrossingTrades: 1},
	}); err != nil {
		t.Fatal(err)
	}
	cr, err := repo.ListMarketCrossings(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	var pk *CrossingRecord
	for i := range cr {
		if cr[i].TradeDate == "2099-12-04" && cr[i].Symbol == "PKME.N0000" {
			pk = &cr[i]
		}
		if cr[i].TradeDate == "2099-12-04" && cr[i].Symbol == "ABAN.N0000" {
			t.Fatal("stock without crossings must not be stored")
		}
	}
	if pk == nil || pk.CrossingValue != 32650072 || pk.ValueSource != "detailedTrades" {
		t.Fatalf("PKME crossing %+v", pk)
	}

	_, _ = repo.pool.Exec(ctx, `DELETE FROM macro_observations WHERE series_id = 'test.opr'`)
	_, _ = repo.pool.Exec(ctx, `DELETE FROM yield_curve_points WHERE as_of = '2099-12-04'`)
	_, _ = repo.pool.Exec(ctx, `DELETE FROM news_articles WHERE dedupe_key = 'test story 2099'`)
	_, _ = repo.pool.Exec(ctx, `DELETE FROM market_crossings WHERE trade_date = '2099-12-04'`)
}
