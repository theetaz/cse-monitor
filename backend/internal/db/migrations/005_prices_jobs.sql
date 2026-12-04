-- 005: price history provenance, daily index history, persisted technicals,
-- and scheduler job status. Re-applied on every start, so every statement is
-- idempotent.

-- daily_candles: the open is unknown for history fetched from CSE's chart
-- endpoint (it publishes close, high, low and volume only). Store NULL rather
-- than a synthetic open, and record where each row came from.
ALTER TABLE daily_candles ALTER COLUMN open DROP NOT NULL;
ALTER TABLE daily_candles ALTER COLUMN open DROP DEFAULT;
ALTER TABLE daily_candles ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'pre005';

-- Rows written before 005 by the chart upsert copied the close into open, and
-- the trade-summary upsert wrote 0 for untraded stocks. Neither is a real open.
-- Only rows still tagged 'pre005' are touched, so this is a no-op after the
-- first run (new writes always set source).
UPDATE daily_candles SET open = NULL
WHERE source = 'pre005' AND open IS NOT NULL AND (open <= 0 OR open = close);
UPDATE daily_candles SET source = 'legacy' WHERE source = 'pre005';
ALTER TABLE daily_candles ALTER COLUMN source SET DEFAULT 'unknown';

-- Daily closes for ASPI, S&P SL20 and the 20 GICS industry group indices.
CREATE TABLE IF NOT EXISTS index_daily (
    index_code  TEXT NOT NULL,
    trade_date  DATE NOT NULL,
    close       DOUBLE PRECISION NOT NULL,
    prev_close  DOUBLE PRECISION,
    change      DOUBLE PRECISION,
    pct         DOUBLE PRECISION,
    turnover    DOUBLE PRECISION,
    volume      BIGINT,
    source      TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (index_code, trade_date)
);

CREATE TABLE IF NOT EXISTS market_indices (
    index_code  TEXT PRIMARY KEY,
    chart_id    BIGINT NOT NULL,
    name        TEXT NOT NULL,
    kind        TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
    PERFORM create_hypertable('index_daily', 'trade_date', if_not_exists => TRUE);
EXCEPTION WHEN OTHERS THEN
    NULL;
END $$;

-- Latest technical indicators per stock, recomputed after each close from
-- stored daily candles. NULL means not enough history.
CREATE TABLE IF NOT EXISTS stock_technicals (
    symbol           TEXT PRIMARY KEY,
    as_of_date       DATE NOT NULL,
    bars             INTEGER NOT NULL,
    rsi14            DOUBLE PRECISION,
    rsi_label        TEXT,
    sma20            DOUBLE PRECISION,
    sma50            DOUBLE PRECISION,
    sma50_diff_pct   DOUBLE PRECISION,
    macd             DOUBLE PRECISION,
    macd_signal      DOUBLE PRECISION,
    macd_hist        DOUBLE PRECISION,
    macd_bias        TEXT,
    atr14_pct        DOUBLE PRECISION,
    return_1w        DOUBLE PRECISION,
    return_1m        DOUBLE PRECISION,
    return_3m        DOUBLE PRECISION,
    return_1y        DOUBLE PRECISION,
    turnover_median  DOUBLE PRECISION,
    sparkline_90d    DOUBLE PRECISION[],
    computed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Scheduler: last status per job plus a run log.
CREATE TABLE IF NOT EXISTS job_status (
    name              TEXT PRIMARY KEY,
    last_started_at   TIMESTAMPTZ,
    last_finished_at  TIMESTAMPTZ,
    last_success_at   TIMESTAMPTZ,
    last_status       TEXT NOT NULL DEFAULT '',
    last_error        TEXT NOT NULL DEFAULT '',
    last_duration_ms  BIGINT NOT NULL DEFAULT 0,
    run_count         BIGINT NOT NULL DEFAULT 0,
    fail_count        BIGINT NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS job_runs (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT NOT NULL,
    trigger      TEXT NOT NULL,
    started_at   TIMESTAMPTZ NOT NULL,
    finished_at  TIMESTAMPTZ NOT NULL,
    status       TEXT NOT NULL,
    error        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_job_runs_name_started ON job_runs (name, started_at DESC);
