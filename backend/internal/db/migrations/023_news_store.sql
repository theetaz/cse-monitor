-- News store (roadmap 3.9 and 4.7): every fetched item per feed with its tags, sentiment and
-- story cluster, user-managed RSS/Atom feeds, and optional AI labels per story.

CREATE TABLE IF NOT EXISTS news_user_feeds (
    id           BIGSERIAL PRIMARY KEY,
    user_id      TEXT NOT NULL,
    url          TEXT NOT NULL,
    title        TEXT NOT NULL DEFAULT '',
    site_url     TEXT NOT NULL DEFAULT '',
    format       TEXT NOT NULL DEFAULT '',          -- rss | atom
    paused       BOOLEAN NOT NULL DEFAULT FALSE,
    last_fetch_at TIMESTAMPTZ,
    last_ok_at   TIMESTAMPTZ,
    last_error   TEXT NOT NULL DEFAULT '',
    failures     INT NOT NULL DEFAULT 0,
    next_fetch_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    item_count   INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, url)
);
CREATE INDEX IF NOT EXISTS idx_news_user_feeds_due ON news_user_feeds (next_fetch_at) WHERE NOT paused;

CREATE TABLE IF NOT EXISTS news_items (
    id              BIGSERIAL PRIMARY KEY,
    item_key        TEXT NOT NULL UNIQUE,               -- feed id + canonical link (or headline)
    feed_kind       TEXT NOT NULL DEFAULT 'wire',       -- wire | policy | user
    feed_id         TEXT NOT NULL,                      -- configured source id, or user:<feed id>
    user_feed_id    BIGINT REFERENCES news_user_feeds (id) ON DELETE CASCADE,
    title           TEXT NOT NULL,
    link            TEXT NOT NULL,
    canonical_link  TEXT NOT NULL DEFAULT '',
    source          TEXT NOT NULL,                      -- display name
    publisher       TEXT NOT NULL DEFAULT '',           -- independent outlet, for triangulation
    category        TEXT NOT NULL DEFAULT '',           -- feed category
    topic           TEXT NOT NULL DEFAULT '',           -- classified topic
    summary         TEXT NOT NULL DEFAULT '',
    dedupe_key      TEXT NOT NULL,                      -- normalised headline
    tags            JSONB NOT NULL DEFAULT '[]'::jsonb, -- company tags with match details
    tickers         TEXT[] NOT NULL DEFAULT '{}',
    sentiment       DOUBLE PRECISION NOT NULL DEFAULT 0,
    sentiment_label TEXT NOT NULL DEFAULT 'neutral',
    sentiment_method TEXT NOT NULL DEFAULT '',
    cluster_key     TEXT NOT NULL DEFAULT '',
    published_at    TIMESTAMPTZ,
    first_seen_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_news_items_time ON news_items ((COALESCE(published_at, first_seen_at)) DESC);
CREATE INDEX IF NOT EXISTS idx_news_items_cluster ON news_items (cluster_key);
CREATE INDEX IF NOT EXISTS idx_news_items_dedupe ON news_items (dedupe_key);
CREATE INDEX IF NOT EXISTS idx_news_items_user_feed ON news_items (user_feed_id) WHERE user_feed_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_news_items_tickers ON news_items USING GIN (tickers);

CREATE TABLE IF NOT EXISTS news_story_labels (
    cluster_key TEXT PRIMARY KEY,
    label       TEXT NOT NULL,            -- positive | neutral | negative
    score       DOUBLE PRECISION NOT NULL,
    rationale   TEXT NOT NULL DEFAULT '',
    model       TEXT NOT NULL,
    item_count  INT NOT NULL DEFAULT 0,
    labelled_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Carry the existing wire history over once. The item key matches the one the backend builds
-- (feed id, "|", host without www and path without a trailing slash) so a re-fetched item
-- updates this row. The backend tags, scores and clusters these rows on its next news sync
-- (rows with an empty sentiment_method are re-derived).
INSERT INTO news_items (item_key, feed_kind, feed_id, title, link, canonical_link, source, category, summary,
                        dedupe_key, published_at, first_seen_at, last_seen_at)
SELECT k.feed_id || '|' || k.canon, 'wire', k.feed_id, a.title, a.link, k.canon, a.source, a.category, a.summary,
       a.dedupe_key, a.published_at, a.fetched_at, a.fetched_at
FROM news_articles a
CROSS JOIN LATERAL (
    SELECT COALESCE(NULLIF(a.source_id, ''), 'legacy') AS feed_id,
           regexp_replace(lower(COALESCE(substring(a.link FROM '^[A-Za-z]+://([^/?#]+)'), '')), '^www\.', '')
             || regexp_replace(COALESCE(substring(a.link FROM '^[A-Za-z]+://[^/?#]+([^?#]*)'), ''), '/$', '') AS canon
) k
WHERE a.link <> ''
ON CONFLICT (item_key) DO NOTHING;
