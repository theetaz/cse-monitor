-- Deep Equity Profile, Quarterly Financials, Shareholders, Crossings, Custom Screeners,
-- Portfolio Transactions / Paper Trading, Saved Workflows, and Google OAuth Users.

CREATE TABLE IF NOT EXISTS company_quarterly_financials (
    symbol           TEXT NOT NULL,
    pdf_url          TEXT NOT NULL,
    doc_type         TEXT NOT NULL DEFAULT 'quarterly', -- 'quarterly' | 'annual' | 'other'
    title            TEXT NOT NULL DEFAULT '',
    filing_date      TEXT NOT NULL DEFAULT '',
    uploaded_date    TEXT NOT NULL DEFAULT '',
    revenue_lkr      DOUBLE PRECISION,
    gross_profit_lkr DOUBLE PRECISION,
    pbt_lkr          DOUBLE PRECISION,
    net_profit_lkr   DOUBLE PRECISION,
    gp_margin_pct    DOUBLE PRECISION,
    np_margin_pct    DOUBLE PRECISION,
    eps              DOUBLE PRECISION,
    nav              DOUBLE PRECISION,
    roe_pct          DOUBLE PRECISION,
    rev_yoy_pct      DOUBLE PRECISION,
    pbt_yoy_pct      DOUBLE PRECISION,
    np_yoy_pct       DOUBLE PRECISION,
    eps_yoy_pct      DOUBLE PRECISION,
    summary_text     TEXT NOT NULL DEFAULT '',
    parsed_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, pdf_url)
);

CREATE INDEX IF NOT EXISTS idx_comp_qfin_symbol_date
    ON company_quarterly_financials (symbol, filing_date DESC);

CREATE TABLE IF NOT EXISTS company_shareholders (
    symbol           TEXT NOT NULL,
    as_of_label      TEXT NOT NULL DEFAULT '',
    rank             INT NOT NULL,
    shareholder_name TEXT NOT NULL,
    shares           BIGINT NOT NULL DEFAULT 0,
    pct_holding      DOUBLE PRECISION NOT NULL DEFAULT 0,
    source_pdf_url   TEXT NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, rank)
);

CREATE INDEX IF NOT EXISTS idx_comp_shareholders_name
    ON company_shareholders (LOWER(shareholder_name));

CREATE TABLE IF NOT EXISTS market_crossings (
    trade_date      DATE NOT NULL,
    symbol          TEXT NOT NULL,
    name            TEXT NOT NULL DEFAULT '',
    sector          TEXT NOT NULL DEFAULT '',
    price           DOUBLE PRECISION NOT NULL DEFAULT 0,
    crossing_volume BIGINT NOT NULL DEFAULT 0,
    crossing_trades BIGINT NOT NULL DEFAULT 0,
    crossing_value  DOUBLE PRECISION NOT NULL DEFAULT 0,
    captured_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (trade_date, symbol)
);

CREATE INDEX IF NOT EXISTS idx_market_crossings_date_val
    ON market_crossings (trade_date DESC, crossing_value DESC);

CREATE TABLE IF NOT EXISTS screener_sections (
    id           BIGSERIAL PRIMARY KEY,
    user_id      TEXT NOT NULL DEFAULT 'default',
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    filters_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_by      TEXT NOT NULL DEFAULT 'turnover',
    sort_dir     TEXT NOT NULL DEFAULT 'desc',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_screener_sections_user
    ON screener_sections (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS portfolio_transactions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      TEXT NOT NULL DEFAULT 'default',
    account_type TEXT NOT NULL DEFAULT 'real', -- 'real' | 'paper'
    trade_date   DATE NOT NULL,
    symbol       TEXT NOT NULL,
    side         TEXT NOT NULL CHECK (side IN ('BUY', 'SELL')),
    shares       DOUBLE PRECISION NOT NULL CHECK (shares > 0),
    price        DOUBLE PRECISION NOT NULL CHECK (price > 0),
    fees_lkr     DOUBLE PRECISION NOT NULL DEFAULT 0,
    source       TEXT NOT NULL DEFAULT 'manual', -- 'manual' | 'atrad' | 'paper'
    note         TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_portfolio_tx_user_acct
    ON portfolio_transactions (user_id, account_type, trade_date ASC);

CREATE TABLE IF NOT EXISTS paper_accounts (
    user_id          TEXT PRIMARY KEY DEFAULT 'default',
    cash_lkr         DOUBLE PRECISION NOT NULL DEFAULT 1000000,
    initial_cash_lkr DOUBLE PRECISION NOT NULL DEFAULT 1000000,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS saved_workflows (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL DEFAULT 'default',
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    graph_json  JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_run_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_saved_workflows_user
    ON saved_workflows (user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    google_sub    TEXT UNIQUE,
    email         TEXT UNIQUE NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    avatar_url    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_login_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_sessions_expires
    ON user_sessions (expires_at);

-- Extend price_alerts with advanced trigger types & webhook delivery while preserving compatibility.
ALTER TABLE price_alerts DROP CONSTRAINT IF EXISTS price_alerts_condition_check;
ALTER TABLE price_alerts DROP CONSTRAINT IF EXISTS price_alerts_target_price_check;
ALTER TABLE price_alerts
    ADD COLUMN IF NOT EXISTS keyword     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS webhook_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS user_id     TEXT NOT NULL DEFAULT 'default',
    ADD COLUMN IF NOT EXISTS trigger_msg TEXT NOT NULL DEFAULT '';
