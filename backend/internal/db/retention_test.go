package db

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestStorageRetention checks the Go-side pruning of disposable logs: the job
// run log and the legacy wire table (which 023 copies into news_items on every
// start). Requires CSE_TEST_DATABASE_URL.
func TestStorageRetention(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	url, drop, err := CreateScratchDatabase(ctx, baseURL, "test_retention")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	repo, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	now := time.Now()
	if _, err := repo.pool.Exec(ctx, `INSERT INTO job_runs (name, trigger, started_at, finished_at, status)
		VALUES ('old', 'schedule', $1, $1, 'ok'), ('recent', 'schedule', $2, $2, 'ok')`,
		now.Add(-JobRunRetention-24*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	jobRunPruneMu.Lock()
	jobRunPruned = time.Time{}
	jobRunPruneMu.Unlock()
	if err := repo.pruneJobRuns(ctx); err != nil {
		t.Fatal(err)
	}
	var names []string
	rows, err := repo.pool.Query(ctx, `SELECT name FROM job_runs ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	if len(names) != 1 || names[0] != "recent" {
		t.Fatalf("job_runs after prune: %v", names)
	}

	old := now.AddDate(-2, 0, 0)
	if err := repo.UpsertNewsArticles(ctx, []NewsArticle{
		{DedupeKey: "old wire story", Title: "old", Link: "https://example.com/old", Source: "t", PublishedAt: &old},
		{DedupeKey: "new wire story", Title: "new", Link: "https://example.com/new", Source: "t", PublishedAt: &now},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.PruneNewsItems(ctx, now.AddDate(-1, 0, 0), 0); err != nil {
		t.Fatal(err)
	}
	arts, err := repo.RecentNewsArticles(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 || arts[0].DedupeKey != "new wire story" {
		t.Fatalf("news_articles after prune: %+v", arts)
	}
}
