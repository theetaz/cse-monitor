-- O3: true per-security foreign holding from CSE's daily "Daily Market
-- Movements" report (section 02 Foreign Holding, section 05 listed shares).
-- CSE lists only the latest few reports and has no archive, so history starts
-- when collection starts.
--
-- Idempotent: it runs on every server start.

-- One row per report file seen in cseDailyNew, for idempotent collection.
CREATE TABLE IF NOT EXISTS cse_daily_reports (
    source_path   TEXT PRIMARY KEY,          -- upload_report_file/<file>.pdf
    report_id     BIGINT,
    report_date   DATE NOT NULL,             -- trade date the report covers
    url           TEXT NOT NULL,
    file_text     TEXT NOT NULL DEFAULT '',
    uploaded_at   TIMESTAMPTZ,
    fetched_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status        TEXT NOT NULL,             -- ok | failed
    bytes         BIGINT NOT NULL DEFAULT 0,
    rows_parsed   INTEGER NOT NULL DEFAULT 0,
    rows_matched  INTEGER NOT NULL DEFAULT 0,
    rows_skipped  INTEGER NOT NULL DEFAULT 0,
    unmatched     JSONB NOT NULL DEFAULT '[]'::jsonb,
    error         TEXT NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_cse_daily_reports_date ON cse_daily_reports (report_date DESC);

-- Foreign holding per security per report date. foreign_shares is CSE's
-- figure as printed (it can be negative); the percentage is derived from
-- listed_shares, never from cds_quantity.
CREATE TABLE IF NOT EXISTS foreign_holdings_daily (
    symbol            TEXT NOT NULL,
    trade_date        DATE NOT NULL,
    foreign_shares    BIGINT NOT NULL,
    cds_quantity      BIGINT NOT NULL DEFAULT 0,
    listed_shares     BIGINT NOT NULL DEFAULT 0,
    close             DOUBLE PRECISION NOT NULL DEFAULT 0,
    last_traded_date  DATE,
    turnover          DOUBLE PRECISION NOT NULL DEFAULT 0,
    quality           TEXT NOT NULL DEFAULT 'ok', -- ok | above_cds | negative | exceeds_listed | no_listed
    report_name       TEXT NOT NULL DEFAULT '',   -- short name as printed
    share_type        TEXT NOT NULL DEFAULT '',
    match_method      TEXT NOT NULL DEFAULT '',   -- override | turnover | prior | name_listed | listed | name
    report_path       TEXT NOT NULL DEFAULT '',   -- cse_daily_reports.source_path
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, trade_date)
);
CREATE INDEX IF NOT EXISTS idx_foreign_holdings_daily_date ON foreign_holdings_daily (trade_date DESC);

-- With TimescaleDB: yearly chunks, compressed by symbol after 180 days.
-- Plain PostgreSQL keeps an ordinary table.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
        PERFORM create_hypertable('foreign_holdings_daily', 'trade_date',
            chunk_time_interval => INTERVAL '365 days', if_not_exists => TRUE, migrate_data => TRUE);
        IF NOT EXISTS (
            SELECT 1 FROM timescaledb_information.hypertables
            WHERE hypertable_name = 'foreign_holdings_daily' AND compression_enabled
        ) THEN
            ALTER TABLE foreign_holdings_daily SET (
                timescaledb.compress,
                timescaledb.compress_segmentby = 'symbol',
                timescaledb.compress_orderby = 'trade_date DESC'
            );
        END IF;
        PERFORM add_compression_policy('foreign_holdings_daily', INTERVAL '180 days', if_not_exists => TRUE);
    END IF;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'foreign_holdings_daily: TimescaleDB setup skipped: %', SQLERRM;
END $$;
