-- 015: macro and market internals (Phase 2 item 2.12).
-- Re-applied on every start, so every statement is idempotent.

-- Security master: CSE's own sector label when it was mapped to one of the 20
-- official industry groups, and how it was mapped (exact | alias | legacy).
ALTER TABLE security_master ADD COLUMN IF NOT EXISTS sector_label TEXT;
ALTER TABLE security_master ADD COLUMN IF NOT EXISTS sector_mapping TEXT;

-- Official CSE daily market statistics (POST /api/dailyMarketSummery), one
-- row per trading session. Values are as CSE publishes them: LKR for
-- turnover, purchases, sales, market capitalisation and CDS market values;
-- shares for volumes and CDS holdings.
CREATE TABLE IF NOT EXISTS market_daily_stats (
    trade_date             DATE PRIMARY KEY,
    market_turnover        DOUBLE PRECISION,
    equity_turnover        DOUBLE PRECISION,
    domestic_purchases     DOUBLE PRECISION,
    domestic_sales         DOUBLE PRECISION,
    foreign_purchases      DOUBLE PRECISION,
    foreign_sales          DOUBLE PRECISION,
    share_volume           BIGINT,
    share_volume_domestic  BIGINT,
    share_volume_foreign   BIGINT,
    trades                 INTEGER,
    trades_domestic        INTEGER,
    trades_foreign         INTEGER,
    listed_companies       INTEGER,
    traded_companies       INTEGER,
    market_cap             DOUBLE PRECISION,
    market_pe              DOUBLE PRECISION,
    market_pbv             DOUBLE PRECISION,
    market_dy              DOUBLE PRECISION,
    cds_holdings_total     DOUBLE PRECISION,
    cds_holdings_domestic  DOUBLE PRECISION,
    cds_holdings_foreign   DOUBLE PRECISION,
    cds_value_total        DOUBLE PRECISION,
    cds_value_domestic     DOUBLE PRECISION,
    cds_value_foreign      DOUBLE PRECISION,
    corporate_debt_value   DOUBLE PRECISION,
    government_debt_value  DOUBLE PRECISION,
    aspi                   DOUBLE PRECISION,
    sp_sl20                DOUBLE PRECISION,
    tri_aspi               DOUBLE PRECISION,
    tri_sp_sl20            DOUBLE PRECISION,
    source                 TEXT NOT NULL,
    source_url             TEXT NOT NULL DEFAULT '',
    fetched_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Market breadth per session, derived from stored daily candles.
CREATE TABLE IF NOT EXISTS market_breadth_daily (
    trade_date     DATE PRIMARY KEY,
    advancers      INTEGER NOT NULL,
    decliners      INTEGER NOT NULL,
    unchanged      INTEGER NOT NULL,
    traded         INTEGER NOT NULL,
    above_sma20    INTEGER,
    sma20_n        INTEGER,
    above_sma50    INTEGER,
    sma50_n        INTEGER,
    above_sma200   INTEGER,
    sma200_n       INTEGER,
    new_highs_52w  INTEGER,
    new_lows_52w   INTEGER,
    highs_lows_n   INTEGER,
    computed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
