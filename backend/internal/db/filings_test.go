package db

import (
	"context"
	"os"
	"testing"
	"time"
)

// Runs against a live PostgreSQL when DATABASE_URL is set (see postgres_test.go).
func TestFilingsPersistence(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repo, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(repo.Close) // runs after the data cleanup below (cleanups are LIFO)
	// Migrations must be idempotent: connect a second time.
	repo2, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("second Connect (re-applied migrations): %v", err)
	}
	repo2.Close()

	sym, url := "ZZTEST.N0000", "https://cdn.cse.lk/test/zz.pdf"
	t.Cleanup(func() {
		c := context.Background()
		repo.pool.Exec(c, `DELETE FROM filing_documents WHERE symbol = $1`, sym)
		repo.pool.Exec(c, `DELETE FROM shareholder_snapshots WHERE symbol = $1`, sym)
		repo.pool.Exec(c, `DELETE FROM company_shareholders WHERE symbol = $1`, sym)
	})
	end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	doc := FilingDocument{Symbol: sym, PDFURL: url, CSEDocID: 9, DocType: "quarterly", Title: "Q2", UploadedDate: "2026-11-10",
		PeriodEnd: &end, FYEMonth: 3, Layout: "corporate", Status: "ok", ShareholdersStatus: "ok", Pages: 12, ParserVersion: 2}
	facts := []FilingFact{
		{Field: "revenue", Entity: "group", Months: 3, PeriodEnd: end, Value: 142_088_699_000, Unit: "LKR", Scale: 1000, SourceLabel: "Total revenue", Page: 1, Status: "ok"},
		{Field: "eps_basic", Entity: "group", Months: 3, PeriodEnd: end, Value: 0.29, Unit: "LKR/share", Scale: 1, Page: 1, Status: "needs_review", CheckNotes: "x"},
	}
	if err := repo.SaveFilingParse(ctx, doc, facts); err != nil {
		t.Fatalf("SaveFilingParse: %v", err)
	}
	// Re-saving replaces facts.
	if err := repo.SaveFilingParse(ctx, doc, facts[:1]); err != nil {
		t.Fatalf("SaveFilingParse again: %v", err)
	}
	got, err := repo.GetFilingDocument(ctx, sym, url)
	if err != nil || got == nil || got.PeriodEnd == nil || !got.PeriodEnd.Equal(end) || got.ParserVersion != 2 {
		t.Fatalf("GetFilingDocument %+v %v", got, err)
	}
	fs, err := repo.ListFilingFacts(ctx, sym)
	if err != nil || len(fs) != 1 || fs[0].Value != 142_088_699_000 || fs[0].UploadedDate != "2026-11-10" || fs[0].SourceLabel != "Total revenue" {
		t.Fatalf("ListFilingFacts %+v %v", fs, err)
	}
	all, err := repo.ListAllFilingFacts(ctx)
	if err != nil || len(all[sym]) != 1 {
		t.Fatalf("ListAllFilingFacts %v", err)
	}
	doc.Status = "needs_review"
	if err := repo.SaveFilingParse(ctx, doc, nil); err != nil {
		t.Fatal(err)
	}
	q, err := repo.ListFilingDocumentsByStatus(ctx, "", 50)
	found := false
	for _, d := range q {
		found = found || d.Symbol == sym
	}
	if err != nil || !found {
		t.Fatalf("review queue %v", err)
	}

	// Shareholder snapshots: a needs_review snapshot is promoted while no verified one exists,
	// then a verified snapshot replaces it, and an older verified one never does.
	row := func(rank int, name, key, status string, asOf time.Time) ShareholderSnapshotRow {
		return ShareholderSnapshotRow{Symbol: sym, AsOfDate: asOf, Rank: rank, ShareClass: "voting", HolderName: name, HolderKey: key,
			HolderType: "pension_fund", Shares: 100, PctHolding: 1.5, SourcePDFURL: url, Status: status}
	}
	jun := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveShareholderSnapshot(ctx, sym, jun, []ShareholderSnapshotRow{row(1, "E.P.F.", "employees provident fund", "needs_review", jun)}); err != nil {
		t.Fatalf("snapshot jun: %v", err)
	}
	cur, _ := repo.ListShareholders(ctx, sym)
	if len(cur) != 1 || cur[0].Status != "needs_review" || cur[0].HolderKey != "employees provident fund" || cur[0].AsOfDate == nil {
		t.Fatalf("after jun %+v", cur)
	}
	if err := repo.SaveShareholderSnapshot(ctx, sym, end, []ShareholderSnapshotRow{row(1, "Employees Provident Fund", "employees provident fund", "ok", end), row(2, "B", "b", "ok", end)}); err != nil {
		t.Fatalf("snapshot sep: %v", err)
	}
	mar := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveShareholderSnapshot(ctx, sym, mar, []ShareholderSnapshotRow{row(1, "Old", "old", "ok", mar)}); err != nil {
		t.Fatalf("snapshot mar: %v", err)
	}
	cur, _ = repo.ListShareholders(ctx, sym)
	if len(cur) != 2 || cur[0].Status != "ok" || !cur[0].AsOfDate.Equal(end) {
		t.Fatalf("latest snapshot %+v", cur)
	}
	periods, err := repo.ListShareholderPeriods(ctx, sym)
	if err != nil || len(periods) != 3 || periods[0] != "2026-09-30" {
		t.Fatalf("periods %v %v", periods, err)
	}
	hits, err := repo.SearchShareholders(ctx, "employees provident", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("search by holder key %v %v", hits, err)
	}
}
