package db

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// TestExtrasRepo exercises migration 025 against a scratch database.
// Requires CSE_TEST_DATABASE_URL (a disposable database server).
func TestExtrasRepo(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	url, drop, err := CreateScratchDatabase(ctx, baseURL, "test_extras")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	repo, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	// Prefix reads: "_" in the prefix is literal, not a LIKE wildcard.
	if err := repo.UpsertMacroObservations(ctx, []MacroObservation{
		{SeriesID: "wm.fx.usd_lkr", ObsDate: "2026-12-03", Value: 333, Source: "t"},
		{SeriesID: "wm.fx.usd_lkr", ObsDate: "2026-12-04", Value: 334, Source: "t"},
		{SeriesID: "wm.fx.usd_lkr", ObsDate: "2026-12-02", Value: 332, Source: "t"},
		{SeriesID: "wmXfx.other", ObsDate: "2026-12-04", Value: 1, Source: "t"},
		{SeriesID: "wb.gold_usd_oz", ObsDate: "2026-11-30", Value: 4000, Source: "t"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.MacroSeriesByPrefix(ctx, "wm.", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got["wm.fx.usd_lkr"]) != 2 || got["wm.fx.usd_lkr"][0].Value != 334 {
		t.Fatalf("prefix read = %+v", got)
	}

	// Trade flows: replace one slice, keep the others.
	rows := []TradeFlow{{Code: "0", Name: "World", ValueUSD: 100, Source: "s"}, {Code: "842", Name: "USA", ISO3: "USA", ValueUSD: 30, Source: "s"}}
	if err := repo.ReplaceTradeFlows(ctx, 2025, "X", "partner", rows); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReplaceTradeFlows(ctx, 2025, "M", "partner", rows[:1]); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReplaceTradeFlows(ctx, 2025, "X", "partner", rows[:1]); err != nil {
		t.Fatal(err)
	}
	flows, err := repo.ListTradeFlows(ctx, 2025)
	if err != nil || len(flows) != 2 {
		t.Fatalf("flows = %+v err=%v", flows, err)
	}
	if years, _ := repo.TradeYears(ctx); len(years) != 1 || years[0] != 2025 {
		t.Fatalf("years = %v", years)
	}

	// Broker calls are private to their owner.
	for _, id := range []string{"gst_extras_a", "gst_extras_b"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	target := 25.0
	c, err := repo.CreateBrokerCall(ctx, "gst_extras_a", BrokerCall{Symbol: "JKH.N0000", Broker: "Desk", Rating: "buy", TargetPrice: &target, CallDate: "2026-11-30"})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 || c.CallDate != "2026-11-30" || c.TargetPrice == nil || *c.TargetPrice != 25 {
		t.Fatalf("created = %+v", c)
	}
	if list, _ := repo.ListBrokerCalls(ctx, "gst_extras_b", ""); len(list) != 0 {
		t.Fatal("another user must not see the call")
	}
	if _, err := repo.UpdateBrokerCall(ctx, "gst_extras_b", c.ID, c); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign update: %v", err)
	}
	if err := repo.DeleteBrokerCall(ctx, "gst_extras_b", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign delete: %v", err)
	}
	c.Rating = "hold"
	if u, err := repo.UpdateBrokerCall(ctx, "gst_extras_a", c.ID, c); err != nil || u.Rating != "hold" {
		t.Fatalf("update: %+v %v", u, err)
	}
	if list, _ := repo.ListBrokerCalls(ctx, "gst_extras_a", "JKH.N0000"); len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if list, _ := repo.ListBrokerCalls(ctx, "gst_extras_a", "COMB.N0000"); len(list) != 0 {
		t.Fatal("symbol filter")
	}
	if err := repo.DeleteBrokerCall(ctx, "gst_extras_a", c.ID); err != nil {
		t.Fatal(err)
	}
	// The rating check constraint rejects unknown values.
	if _, err := repo.CreateBrokerCall(ctx, "gst_extras_a", BrokerCall{Symbol: "JKH.N0000", Broker: "Desk", Rating: "strong", CallDate: "2026-11-30"}); err == nil {
		t.Fatal("want constraint error")
	}
}
