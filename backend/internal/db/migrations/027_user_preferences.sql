-- Phase 3 i18n (roadmap 3.13): per-user interface preferences, starting with
-- the UI language (en, si or ta). Guests have user rows too, so their choice
-- is kept on the server as well as in the browser.
--
-- Idempotent: it runs on every server start.
CREATE TABLE IF NOT EXISTS user_preferences (
    user_id     TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    language    TEXT NOT NULL DEFAULT 'en' CHECK (language IN ('en', 'si', 'ta')),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
