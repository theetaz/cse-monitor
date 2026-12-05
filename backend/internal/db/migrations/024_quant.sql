-- Phase 4 quant and automation (roadmap 4.2 and 4.3): custom index baskets,
-- saved end-of-day scanner rules with their run history, and server-side
-- workflow runs.
--
-- Idempotent: it runs on every server start.

-- A user's custom index: a basket of symbols weighted equally, by market
-- cap or by free-float market cap, computed from stored candles (base 1000).
CREATE TABLE IF NOT EXISTS custom_baskets (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL,
    name        TEXT NOT NULL,
    weighting   TEXT NOT NULL DEFAULT 'equal' CHECK (weighting IN ('equal', 'mcap', 'float')),
    rebalance   TEXT NOT NULL DEFAULT 'quarterly' CHECK (rebalance IN ('none', 'monthly', 'quarterly')),
    base_date   DATE,
    symbols     TEXT[] NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_custom_baskets_user ON custom_baskets (user_id, updated_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_custom_baskets_user_name ON custom_baskets (user_id, lower(name));

-- Saved scanner rules (internal/scanner Rule JSON). Rules scheduled
-- 'after_close' run once per trading day after the end-of-day candles; with
-- alert set, symbols that newly match raise a notification.
CREATE TABLE IF NOT EXISTS scanner_rules (
    id            BIGSERIAL PRIMARY KEY,
    user_id       TEXT NOT NULL,
    name          TEXT NOT NULL,
    rule          JSONB NOT NULL,
    universe      JSONB NOT NULL DEFAULT '{"scope":"all"}'::jsonb,
    schedule      TEXT NOT NULL DEFAULT 'manual' CHECK (schedule IN ('manual', 'after_close')),
    alert         BOOLEAN NOT NULL DEFAULT FALSE,
    push          BOOLEAN NOT NULL DEFAULT TRUE,
    channels      TEXT[] NOT NULL DEFAULT '{}',
    last_run_at   TIMESTAMPTZ,
    last_matched  INT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_scanner_rules_user ON scanner_rules (user_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_scanner_rules_scheduled ON scanner_rules (schedule) WHERE schedule <> 'manual';

-- One row per scan. session_date is the trading day a scheduled run was for,
-- so a re-run job does not scan (or alert) twice for the same day.
CREATE TABLE IF NOT EXISTS scanner_runs (
    id            BIGSERIAL PRIMARY KEY,
    rule_id       BIGINT NOT NULL REFERENCES scanner_rules(id) ON DELETE CASCADE,
    user_id       TEXT NOT NULL,
    trigger       TEXT NOT NULL CHECK (trigger IN ('manual', 'schedule')),
    session_date  DATE,
    as_of         DATE,
    matched       INT NOT NULL DEFAULT 0,
    evaluated     INT NOT NULL DEFAULT 0,
    new_symbols   TEXT[] NOT NULL DEFAULT '{}',
    alerted       INT NOT NULL DEFAULT 0,
    result        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_scanner_runs_rule ON scanner_runs (rule_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_scanner_runs_session ON scanner_runs (rule_id, session_date) WHERE trigger = 'schedule';

-- Workflows (saved_workflows, migration 003) gain a schedule and the status
-- of their last run; graph_json now holds a runnable internal/workflow Graph.
ALTER TABLE saved_workflows ADD COLUMN IF NOT EXISTS schedule TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE saved_workflows ADD COLUMN IF NOT EXISTS last_status TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS workflow_runs (
    id            BIGSERIAL PRIMARY KEY,
    workflow_id   BIGINT NOT NULL REFERENCES saved_workflows(id) ON DELETE CASCADE,
    user_id       TEXT NOT NULL,
    trigger       TEXT NOT NULL CHECK (trigger IN ('manual', 'schedule', 'test')),
    session_date  DATE,
    status        TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'ok', 'failed')),
    dry_run       BOOLEAN NOT NULL DEFAULT FALSE,
    as_of         DATE,
    error         TEXT NOT NULL DEFAULT '',
    log           JSONB NOT NULL DEFAULT '[]'::jsonb,
    outputs       JSONB NOT NULL DEFAULT '[]'::jsonb,
    started_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow ON workflow_runs (workflow_id, started_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_workflow_runs_session ON workflow_runs (workflow_id, session_date) WHERE trigger = 'schedule';
