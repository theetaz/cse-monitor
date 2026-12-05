package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/023_news_store.sql
var newsStoreMigrationSQL string

func (r *Repo) migrateNews(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, newsStoreMigrationSQL); err != nil {
		return fmt.Errorf("apply 023_news_store.sql: %w", err)
	}
	return nil
}

// StoredNewsItem is one row of news_items.
type StoredNewsItem struct {
	ItemKey         string          `json:"itemKey"`
	FeedKind        string          `json:"feedKind"`
	FeedID          string          `json:"feedId"`
	UserFeedID      *int64          `json:"userFeedId,omitempty"`
	Title           string          `json:"title"`
	Link            string          `json:"link"`
	CanonicalLink   string          `json:"canonicalLink"`
	Source          string          `json:"source"`
	Publisher       string          `json:"publisher"`
	Category        string          `json:"category"`
	Topic           string          `json:"topic"`
	Summary         string          `json:"summary"`
	DedupeKey       string          `json:"dedupeKey"`
	Tags            json.RawMessage `json:"tags"`
	Tickers         []string        `json:"tickers"`
	Sentiment       float64         `json:"sentiment"`
	SentimentLabel  string          `json:"sentimentLabel"`
	SentimentMethod string          `json:"sentimentMethod"`
	ClusterKey      string          `json:"clusterKey"`
	PublishedAt     *time.Time      `json:"publishedAt,omitempty"`
	FirstSeenAt     time.Time       `json:"firstSeenAt"`
}

// When is the item's publish time, or when it was first seen when the feed gave none.
func (it StoredNewsItem) When() time.Time {
	if it.PublishedAt != nil {
		return *it.PublishedAt
	}
	return it.FirstSeenAt
}

// UpsertNewsItems inserts items or refreshes them when the same feed carries them again. The
// first publish time and an existing cluster key are kept.
func (r *Repo) UpsertNewsItems(ctx context.Context, items []StoredNewsItem) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		tags := it.Tags
		if len(tags) == 0 {
			tags = json.RawMessage("[]")
		}
		tickers := it.Tickers
		if tickers == nil {
			tickers = []string{}
		}
		batch.Queue(`
			INSERT INTO news_items (item_key, feed_kind, feed_id, user_feed_id, title, link, canonical_link, source,
				publisher, category, topic, summary, dedupe_key, tags, tickers, sentiment, sentiment_label,
				sentiment_method, cluster_key, published_at, first_seen_at, last_seen_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,NOW(),NOW())
			ON CONFLICT (item_key) DO UPDATE SET
				title = EXCLUDED.title,
				link = EXCLUDED.link,
				canonical_link = EXCLUDED.canonical_link,
				source = EXCLUDED.source,
				publisher = EXCLUDED.publisher,
				category = EXCLUDED.category,
				topic = EXCLUDED.topic,
				summary = CASE WHEN EXCLUDED.summary <> '' THEN EXCLUDED.summary ELSE news_items.summary END,
				dedupe_key = EXCLUDED.dedupe_key,
				tags = EXCLUDED.tags,
				tickers = EXCLUDED.tickers,
				sentiment = EXCLUDED.sentiment,
				sentiment_label = EXCLUDED.sentiment_label,
				sentiment_method = EXCLUDED.sentiment_method,
				cluster_key = CASE WHEN news_items.cluster_key <> '' THEN news_items.cluster_key ELSE EXCLUDED.cluster_key END,
				published_at = COALESCE(news_items.published_at, EXCLUDED.published_at),
				last_seen_at = NOW()
		`, it.ItemKey, it.FeedKind, it.FeedID, it.UserFeedID, it.Title, it.Link, it.CanonicalLink, it.Source,
			it.Publisher, it.Category, it.Topic, it.Summary, it.DedupeKey, []byte(tags), tickers, it.Sentiment,
			it.SentimentLabel, it.SentimentMethod, it.ClusterKey, it.PublishedAt)
	}
	return execMacroBatch(ctx, r, batch)
}

const newsItemCols = `item_key, feed_kind, feed_id, user_feed_id, title, link, canonical_link, source, publisher,
	category, topic, summary, dedupe_key, tags, tickers, sentiment, sentiment_label, sentiment_method, cluster_key,
	published_at, first_seen_at`

func scanNewsItems(rows pgx.Rows) ([]StoredNewsItem, error) {
	defer rows.Close()
	var out []StoredNewsItem
	for rows.Next() {
		var it StoredNewsItem
		var tags []byte
		if err := rows.Scan(&it.ItemKey, &it.FeedKind, &it.FeedID, &it.UserFeedID, &it.Title, &it.Link,
			&it.CanonicalLink, &it.Source, &it.Publisher, &it.Category, &it.Topic, &it.Summary, &it.DedupeKey, &tags,
			&it.Tickers, &it.Sentiment, &it.SentimentLabel, &it.SentimentMethod, &it.ClusterKey, &it.PublishedAt,
			&it.FirstSeenAt); err != nil {
			return nil, err
		}
		it.Tags = json.RawMessage(tags)
		out = append(out, it)
	}
	return out, rows.Err()
}

// NewsItemsQuery selects stored items.
type NewsItemsQuery struct {
	Since time.Time
	Until time.Time // zero: no upper bound
	Kinds []string  // feed kinds; empty: wire and policy
	// UserID, with "user" in Kinds, limits user items to that user's feeds.
	UserID string
	// AllUsers returns user items of every user (internal clustering only).
	AllUsers bool
	// Ticker limits to items tagged with this symbol.
	Ticker string
	Limit  int // 0: 20000
}

// NewsItems returns stored items newest first.
func (r *Repo) NewsItems(ctx context.Context, q NewsItemsQuery) ([]StoredNewsItem, error) {
	kinds := q.Kinds
	if len(kinds) == 0 {
		kinds = []string{"wire", "policy"}
	}
	limit := q.Limit
	if limit <= 0 || limit > 20000 {
		limit = 20000
	}
	var until *time.Time
	if !q.Until.IsZero() {
		until = &q.Until
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+newsItemCols+`
		FROM news_items
		WHERE COALESCE(published_at, first_seen_at) >= $1
		  AND ($2::timestamptz IS NULL OR COALESCE(published_at, first_seen_at) <= $2)
		  AND feed_kind = ANY($3)
		  AND (feed_kind <> 'user' OR $7 OR user_feed_id IN (SELECT id FROM news_user_feeds WHERE user_id = $4))
		  AND ($5 = '' OR $5 = ANY(tickers))
		ORDER BY COALESCE(published_at, first_seen_at) DESC, id DESC
		LIMIT $6
	`, q.Since, until, kinds, q.UserID, q.Ticker, limit, q.AllUsers)
	if err != nil {
		return nil, err
	}
	return scanNewsItems(rows)
}

// SetNewsClusterKeys stores cluster keys by item key.
func (r *Repo) SetNewsClusterKeys(ctx context.Context, keys map[string]string) error {
	if len(keys) == 0 {
		return nil
	}
	items := make([]string, 0, len(keys))
	clusters := make([]string, 0, len(keys))
	for k, c := range keys {
		items = append(items, k)
		clusters = append(clusters, c)
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE news_items n SET cluster_key = u.cluster
		FROM unnest($1::text[], $2::text[]) AS u(item, cluster)
		WHERE n.item_key = u.item AND n.cluster_key IS DISTINCT FROM u.cluster`, items, clusters)
	return err
}

// NewsItemsMissingDerivation returns items whose sentiment method differs from method (for
// example rows carried over from the old wire table), oldest first.
func (r *Repo) NewsItemsMissingDerivation(ctx context.Context, method string, limit int) ([]StoredNewsItem, error) {
	if limit <= 0 {
		limit = 2000
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+newsItemCols+` FROM news_items
		WHERE sentiment_method <> $1
		ORDER BY id LIMIT $2`, method, limit)
	if err != nil {
		return nil, err
	}
	return scanNewsItems(rows)
}

// UpdateNewsDerived rewrites the derived fields (tags, topic, sentiment, publisher) of items.
func (r *Repo) UpdateNewsDerived(ctx context.Context, items []StoredNewsItem) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		tags := it.Tags
		if len(tags) == 0 {
			tags = json.RawMessage("[]")
		}
		tickers := it.Tickers
		if tickers == nil {
			tickers = []string{}
		}
		batch.Queue(`UPDATE news_items SET tags = $2, tickers = $3, topic = $4, sentiment = $5, sentiment_label = $6,
			sentiment_method = $7, publisher = $8, canonical_link = $9 WHERE item_key = $1`,
			it.ItemKey, []byte(tags), tickers, it.Topic, it.Sentiment, it.SentimentLabel, it.SentimentMethod,
			it.Publisher, it.CanonicalLink)
	}
	return execMacroBatch(ctx, r, batch)
}

// PruneNewsItems deletes items older than before and returns how many were removed. Each user
// feed also keeps at most perUserFeed items. The legacy wire table (news_articles) is pruned
// with the same window: 023_news_store.sql copies it into news_items on every start, so rows
// left there would bring pruned items back after each restart.
func (r *Repo) PruneNewsItems(ctx context.Context, before time.Time, perUserFeed int) (int64, error) {
	if _, err := r.pool.Exec(ctx, `DELETE FROM news_articles WHERE COALESCE(published_at, fetched_at) < $1`, before); err != nil {
		return 0, err
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM news_items WHERE COALESCE(published_at, first_seen_at) < $1`, before)
	if err != nil {
		return 0, err
	}
	n := tag.RowsAffected()
	if perUserFeed > 0 {
		tag, err = r.pool.Exec(ctx, `
			DELETE FROM news_items WHERE id IN (
				SELECT id FROM (
					SELECT id, row_number() OVER (PARTITION BY user_feed_id
						ORDER BY COALESCE(published_at, first_seen_at) DESC, id DESC) AS rn
					FROM news_items WHERE user_feed_id IS NOT NULL
				) x WHERE rn > $1)`, perUserFeed)
		if err != nil {
			return n, err
		}
		n += tag.RowsAffected()
	}
	return n, nil
}

// NewsHistoryStart returns when the oldest stored public item was first seen (zero when none):
// the start of continuous collection. Publish times can be older (search feeds backfill a
// month), so they do not show how long coverage has been complete.
func (r *Repo) NewsHistoryStart(ctx context.Context) (time.Time, error) {
	var t *time.Time
	err := r.pool.QueryRow(ctx, `SELECT MIN(first_seen_at) FROM news_items
		WHERE feed_kind IN ('wire', 'policy')`).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// ---- user feeds ----

// UserFeed is one user-managed RSS or Atom feed.
type UserFeed struct {
	ID          int64      `json:"id"`
	UserID      string     `json:"-"`
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	SiteURL     string     `json:"siteUrl,omitempty"`
	Format      string     `json:"format"`
	Paused      bool       `json:"paused"`
	LastFetchAt *time.Time `json:"lastFetchAt,omitempty"`
	LastOKAt    *time.Time `json:"lastOkAt,omitempty"`
	LastError   string     `json:"lastError,omitempty"`
	Failures    int        `json:"failures"`
	NextFetchAt time.Time  `json:"nextFetchAt"`
	ItemCount   int        `json:"itemCount"`
	CreatedAt   time.Time  `json:"createdAt"`
}

const userFeedCols = `id, user_id, url, title, site_url, format, paused, last_fetch_at, last_ok_at, last_error,
	failures, next_fetch_at, item_count, created_at`

func scanUserFeeds(rows pgx.Rows) ([]UserFeed, error) {
	defer rows.Close()
	out := []UserFeed{}
	for rows.Next() {
		var f UserFeed
		if err := rows.Scan(&f.ID, &f.UserID, &f.URL, &f.Title, &f.SiteURL, &f.Format, &f.Paused, &f.LastFetchAt,
			&f.LastOKAt, &f.LastError, &f.Failures, &f.NextFetchAt, &f.ItemCount, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListUserFeeds returns a user's feeds, oldest first.
func (r *Repo) ListUserFeeds(ctx context.Context, userID string) ([]UserFeed, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+userFeedCols+` FROM news_user_feeds WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	return scanUserFeeds(rows)
}

// GetUserFeed returns one of a user's feeds.
func (r *Repo) GetUserFeed(ctx context.Context, userID string, id int64) (UserFeed, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+userFeedCols+` FROM news_user_feeds WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return UserFeed{}, err
	}
	list, err := scanUserFeeds(rows)
	if err != nil {
		return UserFeed{}, err
	}
	if len(list) == 0 {
		return UserFeed{}, ErrNotFound
	}
	return list[0], nil
}

// ErrDuplicateFeed is returned when a user adds a feed URL twice.
var ErrDuplicateFeed = fmt.Errorf("feed already added")

// CreateUserFeed adds a validated feed for a user.
func (r *Repo) CreateUserFeed(ctx context.Context, f UserFeed) (UserFeed, error) {
	rows, err := r.pool.Query(ctx, `
		INSERT INTO news_user_feeds (user_id, url, title, site_url, format, last_fetch_at, last_ok_at, next_fetch_at, item_count)
		VALUES ($1, $2, $3, $4, $5, NOW(), NOW(), NOW() + interval '30 minutes', $6)
		ON CONFLICT (user_id, url) DO NOTHING
		RETURNING `+userFeedCols, f.UserID, f.URL, f.Title, f.SiteURL, f.Format, f.ItemCount)
	if err != nil {
		return UserFeed{}, err
	}
	list, err := scanUserFeeds(rows)
	if err != nil {
		return UserFeed{}, err
	}
	if len(list) == 0 {
		return UserFeed{}, ErrDuplicateFeed
	}
	return list[0], nil
}

// SetUserFeedPaused pauses or resumes a feed; resuming makes it due now.
func (r *Repo) SetUserFeedPaused(ctx context.Context, userID string, id int64, paused bool) error {
	tag, err := r.pool.Exec(ctx, `UPDATE news_user_feeds SET paused = $3,
		next_fetch_at = CASE WHEN $3 THEN next_fetch_at ELSE NOW() END, failures = CASE WHEN $3 THEN failures ELSE 0 END
		WHERE user_id = $1 AND id = $2`, userID, id, paused)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUserFeed removes a feed and (by cascade) its items.
func (r *Repo) DeleteUserFeed(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM news_user_feeds WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DueUserFeeds returns active feeds whose next fetch time has passed, most overdue first.
func (r *Repo) DueUserFeeds(ctx context.Context, now time.Time, limit int) ([]UserFeed, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `SELECT `+userFeedCols+` FROM news_user_feeds
		WHERE NOT paused AND next_fetch_at <= $1 ORDER BY next_fetch_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return scanUserFeeds(rows)
}

// RecordUserFeedFetch stores the outcome of a fetch of every feed with this URL (one fetch
// serves all users who added it).
func (r *Repo) RecordUserFeedFetch(ctx context.Context, ids []int64, fetchErr string, next time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	if fetchErr == "" {
		_, err := r.pool.Exec(ctx, `UPDATE news_user_feeds SET last_fetch_at = NOW(), last_ok_at = NOW(), last_error = '',
			failures = 0, next_fetch_at = $2,
			item_count = (SELECT COUNT(*) FROM news_items WHERE user_feed_id = news_user_feeds.id)
			WHERE id = ANY($1)`, ids, next)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE news_user_feeds SET last_fetch_at = NOW(), last_error = $2,
		failures = failures + 1, next_fetch_at = $3 WHERE id = ANY($1)`, ids, truncateErr(fetchErr), next)
	return err
}

func truncateErr(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

// ---- AI story labels ----

// StoryLabel is an LLM label for one story cluster.
type StoryLabel struct {
	ClusterKey string    `json:"clusterKey"`
	Label      string    `json:"label"`
	Score      float64   `json:"score"`
	Rationale  string    `json:"rationale"`
	Model      string    `json:"model"`
	ItemCount  int       `json:"itemCount"`
	LabelledAt time.Time `json:"labelledAt"`
}

// StoryLabels returns stored labels for the given cluster keys.
func (r *Repo) StoryLabels(ctx context.Context, keys []string) (map[string]StoryLabel, error) {
	out := map[string]StoryLabel{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT cluster_key, label, score, rationale, model, item_count, labelled_at
		FROM news_story_labels WHERE cluster_key = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l StoryLabel
		if err := rows.Scan(&l.ClusterKey, &l.Label, &l.Score, &l.Rationale, &l.Model, &l.ItemCount, &l.LabelledAt); err != nil {
			return nil, err
		}
		out[l.ClusterKey] = l
	}
	return out, rows.Err()
}

// UpsertStoryLabel stores an LLM label for a story.
func (r *Repo) UpsertStoryLabel(ctx context.Context, l StoryLabel) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO news_story_labels (cluster_key, label, score, rationale, model, item_count, labelled_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (cluster_key) DO UPDATE SET label = EXCLUDED.label, score = EXCLUDED.score,
			rationale = EXCLUDED.rationale, model = EXCLUDED.model, item_count = EXCLUDED.item_count, labelled_at = NOW()`,
		l.ClusterKey, l.Label, l.Score, l.Rationale, l.Model, l.ItemCount)
	return err
}
