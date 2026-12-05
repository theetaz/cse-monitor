-- 014: alert rules beyond price levels (technical, valuation, filing, crossing,
-- bulk), repeat modes, per-user alert history / notification centre, public
-- topic subscriptions and Web Push subscriptions. Idempotent; applied on every
-- start like the earlier migrations.

ALTER TABLE price_alerts
    ADD COLUMN IF NOT EXISTS kind          TEXT NOT NULL DEFAULT 'price',
    ADD COLUMN IF NOT EXISTS scope         TEXT NOT NULL DEFAULT 'symbol',
    ADD COLUMN IF NOT EXISTS params        JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS repeat_mode   TEXT NOT NULL DEFAULT 'once',
    ADD COLUMN IF NOT EXISTS active        BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS push          BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS fire_count    INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_fired_at TIMESTAMPTZ;

-- Phase 1 alerts were one-shot: the ones that already fired stay inactive.
UPDATE price_alerts SET active = FALSE
WHERE triggered = TRUE AND active = TRUE AND repeat_mode = 'once';

CREATE INDEX IF NOT EXISTS idx_price_alerts_live ON price_alerts (symbol) WHERE active;

-- Per (rule, symbol) evaluation state: whether the condition held on the last
-- pass (edge detection for "every cross"), the last level bucket (round-number
-- levels) and how many times it fired (part of the de-duplication key).
CREATE TABLE IF NOT EXISTS alert_state (
    alert_id   BIGINT NOT NULL REFERENCES price_alerts (id) ON DELETE CASCADE,
    symbol     TEXT NOT NULL,
    hit        BOOLEAN NOT NULL DEFAULT FALSE,
    level      DOUBLE PRECISION,
    seq        INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (alert_id, symbol)
);

-- Delivered notifications: alert history and the in-app notification centre.
-- dedupe_key is unique per user, so a rule can never fire twice for the same
-- occurrence even when evaluations overlap or several servers run.
CREATE TABLE IF NOT EXISTS alert_events (
    id         BIGSERIAL PRIMARY KEY,
    user_id    TEXT NOT NULL,
    alert_id   BIGINT REFERENCES price_alerts (id) ON DELETE SET NULL,
    source     TEXT NOT NULL DEFAULT 'alert', -- alert | topic | test
    kind       TEXT NOT NULL,
    symbol     TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL,
    message    TEXT NOT NULL,
    value      DOUBLE PRECISION,
    link       TEXT NOT NULL DEFAULT '',
    dedupe_key TEXT NOT NULL,
    data       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    read_at    TIMESTAMPTZ,
    UNIQUE (user_id, dedupe_key)
);

CREATE INDEX IF NOT EXISTS idx_alert_events_user ON alert_events (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_events_unread ON alert_events (user_id) WHERE read_at IS NULL;

-- Announcements and filings already seen by the evaluator, so only items that
-- appear after start-up (or after the previous pass) count as new.
CREATE TABLE IF NOT EXISTS alert_seen_items (
    source  TEXT NOT NULL, -- announcement | filing
    item_id BIGINT NOT NULL,
    seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (source, item_id)
);

-- Public event topics (dividends, rights, listings ...) any visitor can follow.
CREATE TABLE IF NOT EXISTS alert_topic_subscriptions (
    user_id    TEXT NOT NULL,
    topic      TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, topic)
);

-- Web Push subscriptions, one row per browser/device. An endpoint belongs to
-- one user at a time: re-subscribing from another account moves it.
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id              BIGSERIAL PRIMARY KEY,
    user_id         TEXT NOT NULL,
    endpoint        TEXT NOT NULL UNIQUE,
    p256dh          TEXT NOT NULL,
    auth            TEXT NOT NULL,
    user_agent      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_success_at TIMESTAMPTZ,
    last_error      TEXT NOT NULL DEFAULT '',
    failures        INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user ON push_subscriptions (user_id);
