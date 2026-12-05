-- 016: forward corporate events calendar, per-user calendar feed tokens,
-- cached AI summaries and per-user AI chat history (roadmap 2.6, 2.13).
-- Idempotent: it runs on every server start.

-- Fetch log of CSE announcements that announce dated corporate events
-- (rights issues, sub-divisions, bonus issues, AGM/EGM, IPOs, listings,
-- debenture issues). One row per announcement, fetched once; raw keeps the
-- getAnnouncementById payload so dates can be re-extracted without a refetch.
CREATE TABLE IF NOT EXISTS corporate_event_notices (
    announcement_id BIGINT PRIMARY KEY,
    company_code    TEXT NOT NULL DEFAULT '',
    symbol          TEXT NOT NULL DEFAULT '',
    company         TEXT NOT NULL DEFAULT '',
    category        TEXT NOT NULL,
    event_type      TEXT NOT NULL,
    announced_on    DATE,
    detail_type     TEXT NOT NULL DEFAULT '',   -- CSE dType, e.g. RightsIssue
    raw             JSONB,
    fetch_error     TEXT NOT NULL DEFAULT '',
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_corporate_event_notices_code
    ON corporate_event_notices (company_code, announced_on DESC);

-- Dated events extracted from those notices: one row per date the notice
-- names (EGM date, XR date, record date, trading commencement ...).
CREATE TABLE IF NOT EXISTS corporate_events (
    announcement_id BIGINT NOT NULL REFERENCES corporate_event_notices (announcement_id) ON DELETE CASCADE,
    date_kind       TEXT NOT NULL,
    event_date      DATE NOT NULL,
    event_type      TEXT NOT NULL,
    company_code    TEXT NOT NULL DEFAULT '',
    symbol          TEXT NOT NULL DEFAULT '',
    company         TEXT NOT NULL DEFAULT '',
    title           TEXT NOT NULL DEFAULT '',
    details         JSONB NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (announcement_id, date_kind)
);

-- Display label of the date ("XR date", "Date of EGM"), kept so generic
-- date keys read the same as when they were extracted.
ALTER TABLE corporate_events ADD COLUMN IF NOT EXISTS date_label TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_corporate_events_date ON corporate_events (event_date);

-- Secret per-user token for the subscribable .ics feed URL (calendar apps
-- cannot send the session cookie).
CREATE TABLE IF NOT EXISTS calendar_feed_tokens (
    user_id    TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token      TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Cached summaries: kind 'stock' (subject = symbol) or 'filing'
-- (subject = PDF URL). facts_hash changes when the underlying facts change
-- (for example a new filing is parsed), which invalidates the cache.
CREATE TABLE IF NOT EXISTS ai_summaries (
    kind         TEXT NOT NULL,
    subject      TEXT NOT NULL,
    facts_hash   TEXT NOT NULL,
    payload      JSONB NOT NULL,
    used_llm     BOOLEAN NOT NULL DEFAULT FALSE,
    model        TEXT NOT NULL DEFAULT '',
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (kind, subject)
);

-- Per-user stock chat threads (one or two symbols) and their messages.
CREATE TABLE IF NOT EXISTS ai_chat_threads (
    id         BIGSERIAL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title      TEXT NOT NULL DEFAULT '',
    symbols    TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_chat_threads_user ON ai_chat_threads (user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS ai_chat_messages (
    id         BIGSERIAL PRIMARY KEY,
    thread_id  BIGINT NOT NULL REFERENCES ai_chat_threads (id) ON DELETE CASCADE,
    role       TEXT NOT NULL,                 -- user | assistant
    content    TEXT NOT NULL,
    citations  JSONB NOT NULL DEFAULT '[]'::jsonb,
    used_llm   BOOLEAN NOT NULL DEFAULT FALSE,
    model      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_chat_messages_thread ON ai_chat_messages (thread_id, id);
