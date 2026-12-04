package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestNetPosition(t *testing.T) {
	shares, cost := NetPosition([]PortfolioTransaction{
		{Side: "BUY", Shares: 100, Price: 10, FeesLKR: 10},
		{Side: "BUY", Shares: 100, Price: 20, FeesLKR: 10},
		{Side: "SELL", Shares: 50, Price: 30},
	})
	if shares != 150 {
		t.Fatalf("shares = %v, want 150", shares)
	}
	// Average cost 15.10 per share after fees; 150 shares remain.
	if got := round2(cost / shares); got != 15.1 {
		t.Fatalf("avg cost = %v, want 15.1", got)
	}
	if s, c := NetPosition([]PortfolioTransaction{{Side: "SELL", Shares: 5, Price: 1}}); s != 0 || c != 0 {
		t.Fatalf("sell without position should be ignored, got %v %v", s, c)
	}
}

func TestAlertHit(t *testing.T) {
	if !AlertHit("above", 100, 100) || AlertHit("above", 100, 99.99) {
		t.Fatal("above condition wrong")
	}
	if !AlertHit("below", 100, 100) || AlertHit("below", 100, 100.01) {
		t.Fatal("below condition wrong")
	}
	if AlertHit("above", 100, 0) || AlertHit("keyword", 1, 2) {
		t.Fatal("zero price or unknown condition must not hit")
	}
}

// isolatedRepo connects to DATABASE_URL using a fresh schema so the test
// never touches existing data. The schema is dropped when the test ends.
func isolatedRepo(t *testing.T, prepare func(ctx context.Context, conn *pgx.Conn)) *Repo {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schema := fmt.Sprintf("cse_test_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	if prepare != nil {
		if _, err := admin.Exec(ctx, "SET search_path TO "+schema); err != nil {
			t.Fatalf("set search_path: %v", err)
		}
		prepare(ctx, admin)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		_, _ = admin.Exec(cctx, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(cctx)
	})

	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	repo, err := Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(repo.Close)
	return repo
}

func TestLegacyRowsMigrateToDefaultOwner(t *testing.T) {
	repo := isolatedRepo(t, func(ctx context.Context, conn *pgx.Conn) {
		// Pre-007 shape: global watchlist and holdings without an owner.
		for _, sql := range []string{
			`CREATE TABLE watchlist_items (symbol TEXT PRIMARY KEY, added_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
			`CREATE TABLE portfolio_holdings (id BIGSERIAL PRIMARY KEY, symbol TEXT NOT NULL, shares DOUBLE PRECISION NOT NULL CHECK (shares > 0), avg_cost DOUBLE PRECISION NOT NULL CHECK (avg_cost > 0), note TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
			`INSERT INTO watchlist_items (symbol) VALUES ('JKH.N0000'), ('DIAL.N0000')`,
			`INSERT INTO portfolio_holdings (symbol, shares, avg_cost, note) VALUES ('JKH.N0000', 100, 20, ''), ('HNB.N0000', 10, 200, 'Imported from ATrad')`,
		} {
			if _, err := conn.Exec(ctx, sql); err != nil {
				t.Fatalf("prepare %q: %v", sql, err)
			}
		}
	})
	ctx := context.Background()

	wl, err := repo.ListWatchlist(ctx, LegacyOwnerID)
	if err != nil || len(wl) != 2 {
		t.Fatalf("legacy watchlist = %v, %v; want 2 rows", wl, err)
	}
	hs, err := repo.ListHoldings(ctx, LegacyOwnerID)
	if err != nil || len(hs) != 2 {
		t.Fatalf("legacy holdings = %v, %v; want 2 rows", hs, err)
	}
	if hs[1].Source != "atrad" {
		t.Fatalf("imported holding should be tagged atrad, got %q", hs[1].Source)
	}

	// Migration is idempotent: connecting again must not fail or duplicate.
	if err := repo.migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if wl2, _ := repo.ListWatchlist(ctx, LegacyOwnerID); len(wl2) != 2 {
		t.Fatalf("watchlist changed after re-migrate: %v", wl2)
	}

	// Two users may now hold the same symbol.
	if _, err := repo.CreateGuestUser(ctx, "gst_a"); err != nil {
		t.Fatalf("CreateGuestUser: %v", err)
	}
	if err := repo.AddWatchlist(ctx, "gst_a", "DIAL.N0000"); err != nil {
		t.Fatalf("AddWatchlist: %v", err)
	}

	// Claim the legacy rows.
	res, err := repo.ReassignUserData(ctx, LegacyOwnerID, "gst_a")
	if err != nil {
		t.Fatalf("ReassignUserData: %v", err)
	}
	if res.Holdings != 2 {
		t.Fatalf("moved holdings = %d, want 2", res.Holdings)
	}
	if wl, _ := repo.ListWatchlist(ctx, LegacyOwnerID); len(wl) != 0 {
		t.Fatalf("legacy watchlist not emptied: %v", wl)
	}
	wlA, _ := repo.ListWatchlist(ctx, "gst_a")
	if len(wlA) != len(DefaultWatchlist)+1 { // defaults + DIAL (JKH merged)
		t.Fatalf("merged watchlist = %v", wlA)
	}
}

func TestPerUserIsolationAndAlerts(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_1", "gst_2"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatalf("CreateGuestUser(%s): %v", id, err)
		}
	}
	if wl, _ := repo.ListWatchlist(ctx, "gst_1"); len(wl) != len(DefaultWatchlist) || wl[0] != DefaultWatchlist[0] {
		t.Fatalf("default watchlist not seeded in order: %v", wl)
	}

	h, err := repo.AddHolding(ctx, "gst_1", Holding{Symbol: "jkh.n0000", Shares: 10, AvgCost: 20})
	if err != nil {
		t.Fatalf("AddHolding: %v", err)
	}
	if hs, _ := repo.ListHoldings(ctx, "gst_2"); len(hs) != 0 {
		t.Fatalf("user 2 sees user 1 holdings: %v", hs)
	}
	if err := repo.DeleteHolding(ctx, "gst_2", h.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user delete should be not found, got %v", err)
	}

	a1, err := repo.AddAlert(ctx, "gst_1", PriceAlert{Symbol: "JKH.N0000", Condition: "above", TargetPrice: 25, WebhookURL: "https://example.com/h"})
	if err != nil {
		t.Fatalf("AddAlert: %v", err)
	}
	if a1.WebhookURL != "https://example.com/h" || a1.UserID != "gst_1" {
		t.Fatalf("webhook/user not persisted: %+v", a1)
	}
	if _, err := repo.AddAlert(ctx, "gst_2", PriceAlert{Symbol: "JKH.N0000", Condition: "below", TargetPrice: 10}); err != nil {
		t.Fatalf("AddAlert 2: %v", err)
	}
	if al, _ := repo.ListAlerts(ctx, "gst_2"); len(al) != 1 {
		t.Fatalf("user 2 alerts = %v", al)
	}

	quotes := map[string]cse.StockQuote{"JKH.N0000": {Symbol: "JKH.N0000", Price: 26}}
	msg := func(a PriceAlert, q cse.StockQuote) string { return fmt.Sprintf("%s %.2f", a.Symbol, q.Price) }

	// Concurrent evaluations must fire the alert exactly once.
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fired, err := repo.EvaluateAlerts(ctx, quotes, msg)
			if err != nil {
				t.Errorf("EvaluateAlerts: %v", err)
				return
			}
			mu.Lock()
			total += len(fired)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if total != 1 {
		t.Fatalf("alert fired %d times, want 1", total)
	}
	if err := repo.RecordWebhookResult(ctx, a1.ID, "delivered (HTTP 204)"); err != nil {
		t.Fatalf("RecordWebhookResult: %v", err)
	}
	al, _ := repo.ListAlerts(ctx, "gst_1")
	if len(al) != 1 || !al[0].Triggered || al[0].TriggerMsg != "JKH.N0000 26.00" || al[0].WebhookStatus == "" {
		t.Fatalf("triggered alert state wrong: %+v", al)
	}
}

func TestPlacePaperOrderAtomic(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	const uid = "gst_paper"

	if _, err := repo.ResetPaperAccount(ctx, uid, 10000); err != nil {
		t.Fatalf("ResetPaperAccount: %v", err)
	}
	order := PaperOrder{UserID: uid, TradeDate: "2026-12-04", Symbol: "JKH.N0000", Side: "BUY", Shares: 100, Price: 20, FeesLKR: 22.4}

	// Ten concurrent 2,022.40 buys against 10,000 cash: exactly four can fill.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, rejected := 0, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := repo.PlacePaperOrder(ctx, order)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrInsufficientCash):
				rejected++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 4 || rejected != 6 {
		t.Fatalf("filled=%d rejected=%d, want 4/6", ok, rejected)
	}
	acct, err := repo.GetOrCreatePaperAccount(ctx, uid)
	if err != nil {
		t.Fatalf("GetOrCreatePaperAccount: %v", err)
	}
	if acct.CashLKR != round2(10000-4*2022.4) {
		t.Fatalf("cash = %v", acct.CashLKR)
	}

	sell := order
	sell.Side, sell.Shares = "SELL", 401
	if _, _, err := repo.PlacePaperOrder(ctx, sell); !errors.Is(err, ErrInsufficientShares) {
		t.Fatalf("oversell should fail, got %v", err)
	}
	sell.Shares = 400
	if _, a, err := repo.PlacePaperOrder(ctx, sell); err != nil || a.CashLKR <= acct.CashLKR {
		t.Fatalf("sell failed: %v %+v", err, a)
	}
}

func TestImportBrokerTransactionsDeduplicates(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	const uid = "gst_import"

	manual, err := repo.AddHolding(ctx, uid, Holding{Symbol: "JKH.N0000", Shares: 5, AvgCost: 19})
	if err != nil {
		t.Fatalf("AddHolding: %v", err)
	}
	rows := []ImportedTransaction{
		{PortfolioTransaction: PortfolioTransaction{TradeDate: "2026-11-02", Symbol: "JKH.N0000", Side: "BUY", Shares: 100, Price: 20, FeesLKR: 22.4}, ExternalRef: "r1"},
		{PortfolioTransaction: PortfolioTransaction{TradeDate: "2026-11-03", Symbol: "JKH.N0000", Side: "BUY", Shares: 100, Price: 22, FeesLKR: 24.64}, ExternalRef: "r2"},
		{PortfolioTransaction: PortfolioTransaction{TradeDate: "2026-11-04", Symbol: "JKH.N0000", Side: "SELL", Shares: 50, Price: 25, FeesLKR: 14}, ExternalRef: "r3"},
	}
	first, err := repo.ImportBrokerTransactions(ctx, uid, "atrad", rows)
	if err != nil {
		t.Fatalf("first import: %v", err)
	}
	if first.Inserted != 3 || first.SyncedHoldings != 1 {
		t.Fatalf("first import = %+v", first)
	}
	second, err := repo.ImportBrokerTransactions(ctx, uid, "atrad", rows)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if second.Inserted != 0 || second.Duplicates != 3 {
		t.Fatalf("second import = %+v", second)
	}
	txs, _ := repo.ListTransactions(ctx, uid, "real")
	if len(txs) != 3 {
		t.Fatalf("transactions after re-import = %d, want 3", len(txs))
	}
	hs, _ := repo.ListHoldings(ctx, uid)
	if len(hs) != 2 {
		t.Fatalf("holdings = %+v, want manual + one imported", hs)
	}
	for _, h := range hs {
		if h.ID == manual.ID {
			continue
		}
		if h.Source != "atrad" || h.Shares != 150 {
			t.Fatalf("imported holding = %+v, want 150 shares", h)
		}
	}
}
