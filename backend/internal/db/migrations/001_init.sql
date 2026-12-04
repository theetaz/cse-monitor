-- CSE Monitor PostgreSQL / TimescaleDB Schema

CREATE TABLE IF NOT EXISTS daily_candles (
    symbol      TEXT NOT NULL,
    trade_date  DATE NOT NULL,
    open        DOUBLE PRECISION NOT NULL DEFAULT 0,
    high        DOUBLE PRECISION NOT NULL DEFAULT 0,
    low         DOUBLE PRECISION NOT NULL DEFAULT 0,
    close       DOUBLE PRECISION NOT NULL,
    volume      BIGINT NOT NULL DEFAULT 0,
    turnover    DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, trade_date)
);

CREATE INDEX IF NOT EXISTS idx_daily_candles_date ON daily_candles (trade_date DESC);

CREATE TABLE IF NOT EXISTS index_snapshots (
    index_code  TEXT NOT NULL,
    captured_at TIMESTAMPTZ NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    change      DOUBLE PRECISION NOT NULL DEFAULT 0,
    pct         DOUBLE PRECISION NOT NULL DEFAULT 0,
    turnover    DOUBLE PRECISION NOT NULL DEFAULT 0,
    PRIMARY KEY (index_code, captured_at)
);

-- Enable TimescaleDB hypertables automatically when extension is available.
DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS timescaledb;
    PERFORM create_hypertable('daily_candles', 'trade_date', if_not_exists => TRUE);
    PERFORM create_hypertable('index_snapshots', 'captured_at', if_not_exists => TRUE);
EXCEPTION WHEN OTHERS THEN
    NULL;
END $$;

CREATE TABLE IF NOT EXISTS watchlist_items (
    symbol    TEXT PRIMARY KEY,
    added_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS portfolio_holdings (
    id         BIGSERIAL PRIMARY KEY,
    symbol     TEXT NOT NULL,
    shares     DOUBLE PRECISION NOT NULL CHECK (shares > 0),
    avg_cost   DOUBLE PRECISION NOT NULL CHECK (avg_cost > 0),
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_portfolio_symbol ON portfolio_holdings (symbol);

CREATE TABLE IF NOT EXISTS price_alerts (
    id           BIGSERIAL PRIMARY KEY,
    symbol       TEXT NOT NULL,
    condition    TEXT NOT NULL CHECK (condition IN ('above', 'below')),
    target_price DOUBLE PRECISION NOT NULL CHECK (target_price > 0),
    note         TEXT NOT NULL DEFAULT '',
    triggered    BOOLEAN NOT NULL DEFAULT FALSE,
    triggered_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_price_alerts_active ON price_alerts (triggered, symbol);

CREATE TABLE IF NOT EXISTS company_fundamentals (
    symbol             TEXT NOT NULL,
    period_label       TEXT NOT NULL,
    revenue_lkr        DOUBLE PRECISION,
    net_profit_lkr     DOUBLE PRECISION,
    eps_ttm            DOUBLE PRECISION,
    nav_per_share      DOUBLE PRECISION,
    roe_pct            DOUBLE PRECISION,
    dividend_per_share DOUBLE PRECISION,
    summary            TEXT NOT NULL DEFAULT '',
    source_pdf_url     TEXT NOT NULL DEFAULT '',
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, period_label)
);
