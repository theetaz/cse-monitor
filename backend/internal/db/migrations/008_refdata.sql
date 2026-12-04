-- 008: security master and dividend history (Phase 1 items 1.3 and 1.9).
-- Idempotent: safe to run on every start.

-- One row per listed CSE security (all share classes), from
-- GET /api/allSecurityCode, enriched with companyProfile (official GICS
-- industry group and board) and companyInfoSummery (shares in issue, ISIN).
CREATE TABLE IF NOT EXISTS security_master (
    symbol             TEXT PRIMARY KEY,            -- e.g. JKH.N0000
    company_code       TEXT NOT NULL,               -- e.g. JKH
    stock_id           BIGINT,                      -- CSE stock id (chart id)
    security_id        BIGINT,
    company_name       TEXT NOT NULL,
    name_key           TEXT NOT NULL,               -- normalised name used by the resolver
    share_class        TEXT NOT NULL DEFAULT '',    -- N, X, R, P, U, W, D or ''
    share_class_label  TEXT NOT NULL DEFAULT '',
    voting             BOOLEAN,
    board              TEXT,
    sector             TEXT,                        -- CSE-published GICS industry group
    sector_source      TEXT,                        -- cse_company_profile | heuristic_fallback
    isin               TEXT,
    shares_in_issue    BIGINT,
    par_value          DOUBLE PRECISION,
    issue_date         TEXT,
    fin_year_end       TEXT,
    listing_status     TEXT NOT NULL DEFAULT 'active',
    first_seen_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    details_updated_at TIMESTAMPTZ,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_security_master_company ON security_master (company_code);
CREATE INDEX IF NOT EXISTS idx_security_master_name_key ON security_master (name_key);
CREATE INDEX IF NOT EXISTS idx_security_master_sector ON security_master (sector);

-- Fetch log of every dividend announcement detail requested from CSE, parsed
-- or not, so announcements are fetched once.
CREATE TABLE IF NOT EXISTS dividend_announcements (
    announcement_id BIGINT NOT NULL,
    legacy          BOOLEAN NOT NULL DEFAULT FALSE,  -- "old" store (announcementById)
    company_code    TEXT NOT NULL,
    category        TEXT,
    announced_on    DATE,
    parsed          BOOLEAN NOT NULL DEFAULT FALSE,
    parse_note      TEXT,
    record          JSONB,                           -- cse.DividendRecord when parsed
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (legacy, announcement_id)
);

CREATE INDEX IF NOT EXISTS idx_dividend_announcements_company ON dividend_announcements (company_code);

-- Per-company dividend history: one row per declared dividend (cash or
-- scrip), merged from the announcements that describe it.
CREATE TABLE IF NOT EXISTS dividend_history (
    company_code            TEXT NOT NULL,
    event_key               TEXT NOT NULL,
    kind                    TEXT NOT NULL,           -- cash | scrip
    period_type             TEXT NOT NULL,           -- first_interim, final, first_and_final, ...
    financial_year          TEXT,
    voting_dps              DOUBLE PRECISION,        -- LKR per voting share
    non_voting_dps          DOUBLE PRECISION,        -- LKR per non-voting share
    announced_on            DATE,
    xd_date                 DATE,
    payment_date            DATE,
    record_date             DATE,
    agm_date                DATE,
    wht_pct                 DOUBLE PRECISION,
    wht_note                TEXT,
    scrip_voting_ratio      DOUBLE PRECISION,
    scrip_non_voting_ratio  DOUBLE PRECISION,
    scrip_voting_price      DOUBLE PRECISION,
    scrip_non_voting_price  DOUBLE PRECISION,
    remarks                 TEXT,
    parse_method            TEXT NOT NULL,
    source_announcement_ids BIGINT[] NOT NULL DEFAULT '{}',
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (company_code, event_key)
);

CREATE INDEX IF NOT EXISTS idx_dividend_history_xd ON dividend_history (xd_date DESC);

-- Trailing-twelve-month dividend per share by security, recomputed after
-- every dividend sync. Yield is derived from the live price at read time.
CREATE TABLE IF NOT EXISTS dividend_metrics (
    symbol         TEXT PRIMARY KEY,
    dps_ttm        DOUBLE PRECISION NOT NULL,
    cash_dps_ttm   DOUBLE PRECISION NOT NULL,
    scrip_dps_ttm  DOUBLE PRECISION NOT NULL,
    events_ttm     INT NOT NULL,
    last_xd_date   DATE,
    as_of          DATE NOT NULL,
    basis          TEXT NOT NULL,
    partial        BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Per-company dividend sync status. A company with a row and no error has a
-- complete announcement list, so a zero TTM dividend is a real zero rather
-- than missing data.
CREATE TABLE IF NOT EXISTS dividend_sync_status (
    company_code        TEXT PRIMARY KEY,
    synced_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    since_date          DATE,
    dividend_notices    INT NOT NULL DEFAULT 0,
    error               TEXT
);
