package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
)

func TestPortfolioMigrationAndCRUD(t *testing.T) {
	repo := isolatedRepo(t, func(ctx context.Context, conn *pgx.Conn) {
		for _, sql := range []string{
			`CREATE TABLE portfolio_holdings (id BIGSERIAL PRIMARY KEY, symbol TEXT NOT NULL, shares DOUBLE PRECISION NOT NULL CHECK (shares > 0), avg_cost DOUBLE PRECISION NOT NULL CHECK (avg_cost > 0), note TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT '2025-02-03 10:00+05:30')`,
			`INSERT INTO portfolio_holdings (symbol, shares, avg_cost) VALUES ('JKH.N0000', 100, 20)`,
		} {
			if _, err := conn.Exec(ctx, sql); err != nil {
				t.Fatalf("prepare %q: %v", sql, err)
			}
		}
	})
	ctx := context.Background()

	ps, err := repo.ListPortfolios(ctx, LegacyOwnerID)
	if err != nil || len(ps) != 1 || !ps[0].IsDefault || ps[0].Name != "Main" {
		t.Fatalf("portfolios = %+v, %v", ps, err)
	}
	main := ps[0]
	trades, err := repo.ListPortfolioTrades(ctx, LegacyOwnerID, main.ID)
	if err != nil || len(trades) != 1 || trades[0].Source != "opening" || trades[0].Date != "2025-02-03" || trades[0].Price != 20 {
		t.Fatalf("opening trade = %+v, %v", trades, err)
	}
	// Re-running the migration does not duplicate, and a deleted opening
	// entry does not come back.
	if err := repo.migratePortfolios(ctx); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeletePortfolioTrade(ctx, LegacyOwnerID, main.ID, trades[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.migratePortfolios(ctx); err != nil {
		t.Fatal(err)
	}
	if trades, _ = repo.ListPortfolioTrades(ctx, LegacyOwnerID, main.ID); len(trades) != 0 {
		t.Fatalf("opening entry came back: %+v", trades)
	}

	uid := "gst_p"
	second, err := repo.CreatePortfolio(ctx, uid, "Dividend")
	if err != nil || second.IsDefault {
		t.Fatalf("create = %+v, %v", second, err)
	}
	if _, err := repo.CreatePortfolio(ctx, uid, "dividend"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name err = %v", err)
	}
	if _, err := repo.GetPortfolio(ctx, "someone_else", second.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user's portfolio visible: %v", err)
	}
	wht := 0.0
	up, err := repo.UpdatePortfolio(ctx, uid, second.ID, PortfolioUpdate{MakeDefault: true, SetWHT: true, WHTPct: &wht})
	if err != nil || !up.IsDefault || up.EffectiveWHT() != 0 {
		t.Fatalf("update = %+v, %v", up, err)
	}
	ps, _ = repo.ListPortfolios(ctx, uid)
	if len(ps) != 2 || ps[0].ID != second.ID || ps[1].IsDefault {
		t.Fatalf("after default switch = %+v", ps)
	}

	// Imports: insert, duplicate, update of a merged order.
	rows := []portfolio.ImportedTrade{
		{Date: "2026-11-14", Symbol: "JKH.N0000", Side: "BUY", Shares: 400, Price: 19.8, Fees: 88.7, Ref: "atrad:order:A1"},
		{Date: "2026-11-14", Symbol: "COMB.N0000", Side: "BUY", Shares: 10, Price: 100, Fees: 11.2, Ref: "atrad:exec:E9"},
	}
	out, err := repo.ApplyImportedTrades(ctx, uid, second.ID, "atrad", rows)
	if err != nil || out.Inserted != 2 {
		t.Fatalf("first import = %+v, %v", out, err)
	}
	rows[0].Shares, rows[0].Price = 1000, 19.85
	out, err = repo.ApplyImportedTrades(ctx, uid, second.ID, "atrad", rows)
	if err != nil || out.Updated != 1 || out.Duplicates != 1 || out.Inserted != 0 {
		t.Fatalf("second import = %+v, %v", out, err)
	}
	refs, _ := repo.ImportRefs(ctx, uid, second.ID)
	if refs["atrad:order:A1"].Shares != 1000 {
		t.Fatalf("refs = %+v", refs)
	}
	// The same file imports separately into another portfolio.
	out, err = repo.ApplyImportedTrades(ctx, uid, ps[1].ID, "atrad", rows)
	if err != nil || out.Inserted != 2 {
		t.Fatalf("import into second portfolio = %+v, %v", out, err)
	}

	// Corporate actions are applied once and can be reversed.
	dps := 1.5
	acts := []portfolio.Action{{Symbol: "JKH.N0000", Kind: portfolio.KindCashDividend, ExDate: "2026-11-20", DPS: &dps, Auto: true, SourceKey: "div:JKH:x:N"}}
	ins, err := repo.InsertPortfolioActions(ctx, uid, second.ID, acts)
	if err != nil || len(ins) != 1 {
		t.Fatalf("insert actions = %+v, %v", ins, err)
	}
	if ins, _ = repo.InsertPortfolioActions(ctx, uid, second.ID, acts); len(ins) != 0 {
		t.Fatal("automatic action applied twice")
	}
	a, err := repo.SetPortfolioActionStatus(ctx, uid, second.ID, acts0ID(t, repo, uid, second.ID), portfolio.StatusReversed)
	if err != nil || a.Status != portfolio.StatusReversed {
		t.Fatalf("reverse = %+v, %v", a, err)
	}
	if err := repo.DeletePortfolioAction(ctx, uid, second.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("automatic action must not be deletable: %v", err)
	}

	// Moving a symbol carries its trades.
	n, err := repo.MoveSymbol(ctx, uid, second.ID, ps[1].ID, "COMB.N0000")
	if err != nil || n != 1 {
		t.Fatalf("move = %d, %v", n, err)
	}

	// Deleting the default promotes the other portfolio.
	if err := repo.DeletePortfolio(ctx, uid, second.ID); err != nil {
		t.Fatal(err)
	}
	ps, _ = repo.ListPortfolios(ctx, uid)
	if len(ps) != 1 || !ps[0].IsDefault {
		t.Fatalf("after delete = %+v", ps)
	}
}

func acts0ID(t *testing.T, repo *Repo, uid string, pid int64) int64 {
	t.Helper()
	as, err := repo.ListPortfolioActions(context.Background(), uid, pid)
	if err != nil || len(as) == 0 {
		t.Fatalf("actions = %+v, %v", as, err)
	}
	return as[0].ID
}

func TestWatchlistsNotesAndReassign(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	guest, acct := "gst_w", "acct_w"
	for _, id := range []string{guest, acct} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	// The seeded single list becomes the default named list.
	lists, err := repo.ListWatchlists(ctx, guest)
	if err != nil || len(lists) != 1 || !lists[0].IsDefault || len(lists[0].Symbols) != len(DefaultWatchlist) {
		t.Fatalf("lists = %+v, %v", lists, err)
	}
	banks, err := repo.CreateWatchlist(ctx, guest, "Banks")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.AddToWatchlist(ctx, guest, banks.ID, "comb.n0000"); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddToWatchlist(ctx, acct, banks.ID, "HNB.N0000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("adding to another user's list: %v", err)
	}
	// Legacy single-list API acts on the default list.
	if err := repo.AddWatchlist(ctx, guest, "DIAL.N0000"); err != nil {
		t.Fatal(err)
	}
	syms, _ := repo.ListWatchlist(ctx, guest)
	if syms[len(syms)-1] != "DIAL.N0000" {
		t.Fatalf("legacy list = %v", syms)
	}
	if err := repo.UpdateWatchlist(ctx, guest, banks.ID, nil, true); err != nil {
		t.Fatal(err)
	}
	lists, _ = repo.ListWatchlists(ctx, guest)
	if lists[0].ID != banks.ID || len(lists[0].Symbols) != 1 {
		t.Fatalf("after default switch = %+v", lists)
	}
	if err := repo.DeleteWatchlist(ctx, guest, lists[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteWatchlist(ctx, guest, banks.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("deleting the last list: %v", err)
	}

	if _, err := repo.SaveStockNote(ctx, guest, "jkh.n0000", "Watch the port city earnings"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveStockNote(ctx, acct, "JKH.N0000", "account note"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveStockNote(ctx, guest, "HNB.N0000", "guest only"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreatePortfolio(ctx, guest, "Main"); !errors.Is(err, ErrConflict) {
		t.Fatalf("guest Main portfolio exists by default: %v", err)
	}
	if _, err := repo.ListPortfolios(ctx, acct); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ListWatchlists(ctx, acct); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.ReassignUserData(ctx, guest, acct); err != nil {
		t.Fatal(err)
	}
	ps, _ := repo.ListPortfolios(ctx, acct)
	if len(ps) != 2 || ps[0].Name != "Main" || !ps[0].IsDefault || ps[1].IsDefault {
		t.Fatalf("portfolios after hand-over = %+v", ps)
	}
	n, _ := repo.GetStockNote(ctx, acct, "JKH.N0000")
	if n.Body != "account note" {
		t.Fatalf("account note overwritten: %q", n.Body)
	}
	if n, err := repo.GetStockNote(ctx, acct, "HNB.N0000"); err != nil || n.Body != "guest only" {
		t.Fatalf("guest note not moved: %+v %v", n, err)
	}
	lists, _ = repo.ListWatchlists(ctx, acct)
	defaults := 0
	for _, l := range lists {
		if l.IsDefault {
			defaults++
		}
	}
	if len(lists) != 2 || defaults != 1 {
		t.Fatalf("watchlists after hand-over = %+v", lists)
	}
	if _, err := repo.SaveStockNote(ctx, acct, "HNB.N0000", "  "); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetStockNote(ctx, acct, "HNB.N0000"); !errors.Is(err, ErrNotFound) {
		t.Fatal("empty note should delete")
	}
}
