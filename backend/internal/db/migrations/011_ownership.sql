-- 011: ownership and insider data (Phase 2 items 2.4 and 2.5).
-- Idempotent: safe to run on every start.

-- Public-holding disclosure (CSE listing rule 7.13) read from each interim filing:
-- percentage of shares held by the public, number of public shareholders and the
-- float-adjusted market capitalisation, dated by the filing's period end.
CREATE TABLE IF NOT EXISTS public_holdings (
    symbol             TEXT NOT NULL,
    as_of_date         DATE NOT NULL,
    public_pct         DOUBLE PRECISION NOT NULL,
    public_holders     INT,
    float_adj_mcap_lkr DOUBLE PRECISION,
    source_line        TEXT NOT NULL DEFAULT '',
    source_pdf_url     TEXT NOT NULL DEFAULT '',
    parsed_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, as_of_date)
);

-- Filings read by the ownership backfill (cmd/backfill ownership), so reruns skip them.
CREATE TABLE IF NOT EXISTS ownership_docs (
    symbol         TEXT NOT NULL,
    pdf_url        TEXT NOT NULL,
    period_end     DATE,
    shareholders   TEXT NOT NULL DEFAULT '',  -- stored | exists | none | needs_review | failed
    public_holding TEXT NOT NULL DEFAULT '',  -- stored | none | failed
    reason         TEXT NOT NULL DEFAULT '',
    parsed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, pdf_url)
);

-- One row per transaction line of a CSE "Dealings by Directors" notice.
CREATE TABLE IF NOT EXISTS director_dealings (
    announcement_id BIGINT NOT NULL,
    line_id         BIGINT NOT NULL,
    symbol          TEXT NOT NULL,               -- resolved listed symbol, e.g. JKH.N0000 ('' if unresolved)
    company_code    TEXT NOT NULL DEFAULT '',    -- as published, e.g. JKH
    company         TEXT NOT NULL DEFAULT '',
    director        TEXT NOT NULL,
    nature          TEXT NOT NULL DEFAULT '',
    account         TEXT NOT NULL DEFAULT '',    -- own | related
    related_party   TEXT NOT NULL DEFAULT '',
    trans_type      TEXT NOT NULL DEFAULT '',
    side            TEXT NOT NULL,               -- buy | sell | other
    trade_date      DATE,
    quantity        DOUBLE PRECISION NOT NULL DEFAULT 0,
    price           DOUBLE PRECISION NOT NULL DEFAULT 0,
    value_lkr       DOUBLE PRECISION NOT NULL DEFAULT 0,
    announced_date  DATE,
    document_url    TEXT NOT NULL DEFAULT '',
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (announcement_id, line_id)
);

CREATE INDEX IF NOT EXISTS idx_director_dealings_symbol
    ON director_dealings (symbol, trade_date DESC);
CREATE INDEX IF NOT EXISTS idx_director_dealings_date
    ON director_dealings (announced_date DESC, trade_date DESC);

-- Every director dealing notice the sync has looked at, including those that failed or carried
-- no transaction lines, so the sync does not fetch them again.
CREATE TABLE IF NOT EXISTS director_dealing_notices (
    announcement_id BIGINT PRIMARY KEY,
    company         TEXT NOT NULL DEFAULT '',
    announced_date  DATE,
    status          TEXT NOT NULL,               -- ok | empty | failed
    reason          TEXT NOT NULL DEFAULT '',
    attempts        INT NOT NULL DEFAULT 1,
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
