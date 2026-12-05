package db

import (
	"context"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
)

// Bulk alert scopes read the named watchlists and the trade ledger, not the
// legacy single-list tables.
func TestAlertScopeMembers(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_a", "gst_legacy"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.AddWatchlist(ctx, "gst_a", "jkh.n0000"); err != nil {
		t.Fatal(err)
	}
	w, err := repo.CreateWatchlist(ctx, "gst_a", "Banks")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"COMB.N0000", "JKH.N0000"} {
		if err := repo.AddToWatchlist(ctx, "gst_a", w.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.SeedDefaultWatchlist(ctx, "gst_legacy"); err != nil {
		t.Fatal(err)
	}
	m, err := repo.WatchlistMembers(ctx, []string{"gst_a", "gst_legacy"})
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, s := range m["gst_a"] {
		count[s]++
	}
	if count["JKH.N0000"] != 1 || count["COMB.N0000"] != 1 {
		t.Fatalf("named watchlist members = %v (each symbol once, from every list)", m["gst_a"])
	}
	if len(m["gst_legacy"]) != len(DefaultWatchlist) {
		t.Fatalf("legacy members = %v", m["gst_legacy"])
	}

	p, err := repo.EnsureDefaultPortfolio(ctx, "gst_a")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range []portfolio.Trade{
		{Date: "2026-01-05", Symbol: "HNB.N0000", Side: portfolio.SideBuy, Shares: 10, Price: 100},
		{Date: "2026-01-05", Symbol: "SAMP.N0000", Side: portfolio.SideBuy, Shares: 10, Price: 50},
		{Date: "2026-02-05", Symbol: "SAMP.N0000", Side: portfolio.SideSell, Shares: 10, Price: 60},
	} {
		if _, err := repo.AddPortfolioTrade(ctx, "gst_a", p.ID, tr); err != nil {
			t.Fatal(err)
		}
	}
	pf, err := repo.PortfolioMembers(ctx, []string{"gst_a"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(pf["gst_a"], ","); got != "HNB.N0000" {
		t.Fatalf("portfolio members = %s (a fully sold position must drop out)", got)
	}
}
