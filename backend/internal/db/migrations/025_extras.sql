-- Phase 4 extras (roadmap 4.4 and 4.6): annual trade by partner and HS
-- chapter (UN Comtrade) and each user's private notes on broker calls.
--
-- Idempotent: it runs on every server start.

-- Sri Lanka's annual exports (X) and imports (M) by partner area or HS
-- chapter, as reported to UN Comtrade. One row per year, flow, kind, code.
CREATE TABLE IF NOT EXISTS trade_flows (
    year        INT NOT NULL,
    flow        TEXT NOT NULL CHECK (flow IN ('X', 'M')),
    kind        TEXT NOT NULL CHECK (kind IN ('partner', 'product')),
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    iso3        TEXT NOT NULL DEFAULT '',
    value_usd   DOUBLE PRECISION NOT NULL,
    source      TEXT NOT NULL,
    source_url  TEXT NOT NULL DEFAULT '',
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (year, flow, kind, code)
);

-- A user's own record of a broker's research call on a stock. Private to the
-- user: never shown to anyone else and never used in shared views.
CREATE TABLE IF NOT EXISTS broker_calls (
    id            BIGSERIAL PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    symbol        TEXT NOT NULL,
    broker        TEXT NOT NULL,
    rating        TEXT NOT NULL CHECK (rating IN ('buy', 'accumulate', 'hold', 'reduce', 'sell', 'not_rated')),
    target_price  DOUBLE PRECISION CHECK (target_price IS NULL OR target_price > 0),
    price_at_call DOUBLE PRECISION CHECK (price_at_call IS NULL OR price_at_call > 0),
    call_date     DATE NOT NULL,
    horizon       TEXT NOT NULL DEFAULT '',
    source_url    TEXT NOT NULL DEFAULT '',
    note          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_broker_calls_user_symbol ON broker_calls (user_id, symbol, call_date DESC);
