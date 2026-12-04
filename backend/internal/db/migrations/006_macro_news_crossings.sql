-- 006: official CBSL macro series, secondary-market Treasury curve,
-- persisted news wire, and corrected crossings.
-- Applied on every start, so every statement must be idempotent.

-- Dated values of official series (policy rates, AWPR, FX, reserves...).
CREATE TABLE IF NOT EXISTS macro_observations (
    series_id   TEXT NOT NULL,
    obs_date    DATE NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    unit        TEXT NOT NULL DEFAULT '',
    label       TEXT NOT NULL DEFAULT '',
    as_of_basis TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL,
    source_url  TEXT NOT NULL DEFAULT '',
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (series_id, obs_date)
);

-- Treasury bill and bond quotes (CBSL WEI two-way quotes), one row per
-- instrument per quote date.
CREATE TABLE IF NOT EXISTS yield_curve_points (
    as_of            DATE NOT NULL,
    market           TEXT NOT NULL,
    instrument       TEXT NOT NULL,
    tenor            TEXT NOT NULL,
    days_to_maturity INT NOT NULL,
    maturity_date    DATE,
    buy_yield_pct    DOUBLE PRECISION,
    sell_yield_pct   DOUBLE PRECISION,
    mid_yield_pct    DOUBLE PRECISION NOT NULL,
    source           TEXT NOT NULL,
    source_url       TEXT NOT NULL DEFAULT '',
    fetched_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (as_of, market, instrument, tenor)
);

-- Market-wide news wire, de-duplicated; also the last-known-good copy
-- used after a restart.
CREATE TABLE IF NOT EXISTS news_articles (
    dedupe_key   TEXT PRIMARY KEY,
    title        TEXT NOT NULL,
    link         TEXT NOT NULL,
    source       TEXT NOT NULL,
    source_id    TEXT NOT NULL DEFAULT '',
    category     TEXT NOT NULL DEFAULT '',
    summary      TEXT NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ,
    fetched_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_news_articles_published
    ON news_articles (published_at DESC NULLS LAST);

-- Crossings: rows written before the fix stored total volume (the upstream
-- crossingVolume field includes on-board volume). New rows always carry a
-- value_source, so rows without one are the old, wrong data and are removed.
ALTER TABLE market_crossings ADD COLUMN IF NOT EXISTS value_source TEXT;
DELETE FROM market_crossings WHERE value_source IS NULL;
