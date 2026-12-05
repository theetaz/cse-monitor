-- 012: per-user chart settings and drawings (Phase 2 item 2.7).
-- Idempotent: safe to run on every start.

-- One settings document per user: selected indicators with parameters,
-- chart style, interval, range and overlay toggles. Validated by the API.
CREATE TABLE IF NOT EXISTS chart_settings (
    user_id    TEXT PRIMARY KEY,
    settings   JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Drawings a user placed on a symbol's chart. Anchor points are
-- [{"t": "YYYY-MM-DD", "p": price}, ...]: one for horizontal lines and text
-- notes, two for trend lines and rectangles.
CREATE TABLE IF NOT EXISTS chart_drawings (
    id         BIGSERIAL PRIMARY KEY,
    user_id    TEXT NOT NULL,
    symbol     TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('hline', 'trend', 'rect', 'text')),
    points     JSONB NOT NULL,
    text       TEXT NOT NULL DEFAULT '',
    color      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chart_drawings_user_symbol ON chart_drawings (user_id, symbol);
