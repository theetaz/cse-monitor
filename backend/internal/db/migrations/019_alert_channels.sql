-- 019: external alert channels (Telegram, e-mail, WhatsApp, webhook) with a
-- persistent delivery queue, and keyword monitors over news headlines and
-- CSE announcements (roadmap items 3.3 and 3.4). Idempotent; applied on every
-- start like the earlier migrations.

-- Which external channels a rule delivers to (in-app and Web Push are
-- controlled by the existing push flag).
ALTER TABLE price_alerts
    ADD COLUMN IF NOT EXISTS channels TEXT[] NOT NULL DEFAULT '{}';

-- One row per user and channel. target is the chat id, e-mail address, phone
-- number (E.164) or webhook URL; it is never returned to the browser in full.
-- A channel is usable once verified (Telegram: linked via /start code; e-mail
-- and WhatsApp: a code sent to the address was entered; webhook: validated).
CREATE TABLE IF NOT EXISTS notification_channels (
    user_id         TEXT NOT NULL,
    channel         TEXT NOT NULL, -- telegram | email | whatsapp | webhook
    target          TEXT NOT NULL DEFAULT '',
    label           TEXT NOT NULL DEFAULT '', -- display name (Telegram @username, masked address)
    verified        BOOLEAN NOT NULL DEFAULT FALSE,
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    pending_target  TEXT NOT NULL DEFAULT '', -- address awaiting verification
    code_hash       TEXT NOT NULL DEFAULT '', -- sha256 of the one-time link / verification code
    code_expires_at TIMESTAMPTZ,
    code_attempts   INTEGER NOT NULL DEFAULT 0,
    last_status     TEXT NOT NULL DEFAULT '',
    last_success_at TIMESTAMPTZ,
    last_error      TEXT NOT NULL DEFAULT '',
    failures        INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, channel)
);

CREATE INDEX IF NOT EXISTS idx_notification_channels_code ON notification_channels (channel, code_hash) WHERE code_hash <> '';

-- Delivery queue and log: one row per (notification, channel). The worker
-- claims due rows with FOR UPDATE SKIP LOCKED, retries transient failures
-- with backoff and records the final status, which the notification centre
-- shows next to each notification.
CREATE TABLE IF NOT EXISTS notification_deliveries (
    id              BIGSERIAL PRIMARY KEY,
    event_id        BIGINT NOT NULL REFERENCES alert_events (id) ON DELETE CASCADE,
    user_id         TEXT NOT NULL,
    channel         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending', -- pending | sending | delivered | failed | skipped
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_error      TEXT NOT NULL DEFAULT '',
    detail          TEXT NOT NULL DEFAULT '',
    delivered_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (event_id, channel)
);

CREATE INDEX IF NOT EXISTS idx_notification_deliveries_due ON notification_deliveries (next_attempt_at)
    WHERE status IN ('pending', 'sending');
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_user ON notification_deliveries (user_id, channel, created_at DESC);

-- Keyword monitors: words, phrases, tickers or preset categories matched
-- against news headlines, CSE announcements and financial filings.
CREATE TABLE IF NOT EXISTS keyword_monitors (
    id            BIGSERIAL PRIMARY KEY,
    user_id       TEXT NOT NULL,
    name          TEXT NOT NULL,
    terms         TEXT[] NOT NULL DEFAULT '{}',
    exclude_terms TEXT[] NOT NULL DEFAULT '{}',
    symbols       TEXT[] NOT NULL DEFAULT '{}',
    categories    TEXT[] NOT NULL DEFAULT '{}',
    match_mode    TEXT NOT NULL DEFAULT 'any', -- any | all
    sources       TEXT[] NOT NULL DEFAULT '{news,announcement,filing}',
    channels      TEXT[] NOT NULL DEFAULT '{}',
    push          BOOLEAN NOT NULL DEFAULT TRUE,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    match_count   INTEGER NOT NULL DEFAULT 0,
    last_match_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_keyword_monitors_user ON keyword_monitors (user_id);

-- Matches (the monitor results feed). item_key is unique per monitor, so an
-- item is recorded and notified at most once. backfill marks matches found
-- when the monitor was created or edited; those are not notified.
CREATE TABLE IF NOT EXISTS keyword_monitor_hits (
    id            BIGSERIAL PRIMARY KEY,
    monitor_id    BIGINT NOT NULL REFERENCES keyword_monitors (id) ON DELETE CASCADE,
    user_id       TEXT NOT NULL,
    source        TEXT NOT NULL, -- news | announcement | filing
    item_key      TEXT NOT NULL,
    title         TEXT NOT NULL,
    summary       TEXT NOT NULL DEFAULT '',
    link          TEXT NOT NULL DEFAULT '',
    symbol        TEXT NOT NULL DEFAULT '',
    publisher     TEXT NOT NULL DEFAULT '',
    matched       TEXT[] NOT NULL DEFAULT '{}',
    spans         JSONB NOT NULL DEFAULT '[]'::jsonb,
    published_at  TIMESTAMPTZ,
    backfill      BOOLEAN NOT NULL DEFAULT FALSE,
    event_id      BIGINT REFERENCES alert_events (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (monitor_id, item_key)
);

CREATE INDEX IF NOT EXISTS idx_keyword_monitor_hits_user ON keyword_monitor_hits (user_id, id DESC);
