-- 022: AI agents (roadmap 3.1, 3.2, 3.5): personal API tokens for the MCP
-- endpoint, tool calls on chat messages, market-wide chat threads, and the
-- scheduled morning brief and news digest (settings and history).
-- Idempotent: it runs on every server start.

-- Personal API tokens. Only the SHA-256 of the token is stored; the token is
-- shown once when created. Scopes are read-only: 'read' (market data) and
-- optionally 'portfolio:read' (the owner's portfolios and watchlists).
CREATE TABLE IF NOT EXISTS api_tokens (
    id           BIGSERIAL PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT NOT NULL DEFAULT '',
    token_hash   TEXT NOT NULL UNIQUE,
    prefix       TEXT NOT NULL DEFAULT '',
    scopes       TEXT[] NOT NULL DEFAULT '{read}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_user ON api_tokens (user_id, created_at DESC);

-- Tool calls an assistant turn made (name, arguments, result summary, error),
-- shown under the answer and cited as [T#].
ALTER TABLE ai_chat_messages ADD COLUMN IF NOT EXISTS tool_calls JSONB NOT NULL DEFAULT '[]'::jsonb;

-- 'stock' threads are about one or two symbols; 'market' threads are the
-- market-wide chat on the AI desk.
ALTER TABLE ai_chat_threads ADD COLUMN IF NOT EXISTS scope TEXT NOT NULL DEFAULT 'stock';

-- Per-user opt-in and schedule (Asia/Colombo HH:MM) of the briefs.
CREATE TABLE IF NOT EXISTS ai_brief_settings (
    user_id            TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    morning_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    morning_time       TEXT NOT NULL DEFAULT '08:45',
    digest_enabled     BOOLEAN NOT NULL DEFAULT FALSE,
    digest_time        TEXT NOT NULL DEFAULT '16:00',
    push               BOOLEAN NOT NULL DEFAULT TRUE,
    last_morning_date  DATE,
    last_digest_date   DATE,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Generated briefs, one per user, kind and Colombo date (a manual
-- regeneration replaces the day's brief). payload is the llm.Summary.
CREATE TABLE IF NOT EXISTS ai_briefs (
    id         BIGSERIAL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,              -- morning | digest
    for_date   DATE NOT NULL,
    title      TEXT NOT NULL DEFAULT '',
    payload    JSONB NOT NULL,
    used_llm   BOOLEAN NOT NULL DEFAULT FALSE,
    model      TEXT NOT NULL DEFAULT '',
    trigger    TEXT NOT NULL DEFAULT 'schedule', -- schedule | manual
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, kind, for_date)
);

CREATE INDEX IF NOT EXISTS idx_ai_briefs_user ON ai_briefs (user_id, for_date DESC, id DESC);
