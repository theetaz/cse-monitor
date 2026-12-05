-- 017: data clean-up from the Phase 2 data-quality pass.
-- Idempotent: safe to run on every start.

-- The filings sync used to parse a company's filings again under its rights and warrant lines
-- (NTB.R0000, …) and stored copies of the ordinary Top-20 table under them. Those lines have no
-- statements or shareholder register of their own; the sync now skips them.
DELETE FROM shareholder_snapshots WHERE symbol ~ '\.[RW][0-9]{4}$';
DELETE FROM filing_documents WHERE symbol ~ '\.[RW][0-9]{4}$';

-- Per-minute samples of each traded line, taken from the live trade summary poll (every 15 s
-- while the market is open). open/high/low/close are the sampled last-traded prices within the
-- minute; volume, turnover and trades are the session's cumulative totals at the last sample;
-- sess_* are the session open/high/low the trade summary reported at that sample. Rows are kept
-- for 14 days and serve the chart workspace's 1D range.
CREATE TABLE IF NOT EXISTS stock_intraday (
    symbol    TEXT NOT NULL,
    minute    TIMESTAMPTZ NOT NULL,
    open      DOUBLE PRECISION NOT NULL,
    high      DOUBLE PRECISION NOT NULL,
    low       DOUBLE PRECISION NOT NULL,
    close     DOUBLE PRECISION NOT NULL,
    volume    BIGINT NOT NULL DEFAULT 0,
    turnover  DOUBLE PRECISION NOT NULL DEFAULT 0,
    trades    BIGINT NOT NULL DEFAULT 0,
    sess_open DOUBLE PRECISION NOT NULL DEFAULT 0,
    sess_high DOUBLE PRECISION NOT NULL DEFAULT 0,
    sess_low  DOUBLE PRECISION NOT NULL DEFAULT 0,
    PRIMARY KEY (symbol, minute)
);
CREATE INDEX IF NOT EXISTS idx_stock_intraday_minute ON stock_intraday (minute);
