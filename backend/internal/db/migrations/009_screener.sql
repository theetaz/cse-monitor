-- 009: screener parity. Extended technicals persisted by the technicals job
-- (one JSON document per symbol, recomputed from stored daily candles) and
-- per-user screener preferences (view mode, column packs, Smart Sort weights).
-- Re-applied on every start, so every statement is idempotent.

CREATE TABLE IF NOT EXISTS stock_screener_metrics (
    symbol       TEXT PRIMARY KEY,
    as_of_date   DATE NOT NULL,
    bars         INTEGER NOT NULL,
    metrics      JSONB NOT NULL,
    computed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS screener_prefs (
    user_id     TEXT PRIMARY KEY,
    prefs       JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
