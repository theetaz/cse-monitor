-- Filing extraction v2: one row per parsed CSE filing, one row per extracted number, and
-- period-dated Top-20 shareholder snapshots with resolved holder identities.
-- Legacy tables (company_quarterly_financials, company_fundamentals.eps_ttm) are left in place
-- but are no longer used for valuation.

CREATE TABLE IF NOT EXISTS filing_documents (
    symbol              TEXT NOT NULL,
    pdf_url             TEXT NOT NULL,
    cse_doc_id          BIGINT NOT NULL DEFAULT 0,
    doc_type            TEXT NOT NULL DEFAULT 'quarterly',
    title               TEXT NOT NULL DEFAULT '',
    uploaded_date       TEXT NOT NULL DEFAULT '',          -- YYYY-MM-DD (Asia/Colombo)
    period_end          DATE,
    fye_month           INT NOT NULL DEFAULT 0,            -- fiscal year end month, 0 = unknown
    layout              TEXT NOT NULL DEFAULT '',          -- corporate | bank | insurance
    status              TEXT NOT NULL,                     -- ok | needs_review | rejected | unsupported | no_text | failed
    status_reason       TEXT NOT NULL DEFAULT '',
    shareholders_status TEXT NOT NULL DEFAULT '',          -- ok | needs_review | none | ''
    pages               INT NOT NULL DEFAULT 0,
    parser_version      INT NOT NULL DEFAULT 0,
    parsed_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, pdf_url)
);

CREATE INDEX IF NOT EXISTS idx_filing_documents_symbol_period
    ON filing_documents (symbol, period_end DESC);
CREATE INDEX IF NOT EXISTS idx_filing_documents_status
    ON filing_documents (status, parsed_at DESC);

CREATE TABLE IF NOT EXISTS filing_facts (
    symbol       TEXT NOT NULL,
    pdf_url      TEXT NOT NULL,
    field        TEXT NOT NULL,                 -- revenue, profit_for_period, eps_basic, nav_per_share, ...
    entity       TEXT NOT NULL,                 -- group | company
    months       INT NOT NULL,                  -- 3/6/9/12 for flows, 0 for point-in-time balances
    period_end   DATE NOT NULL,
    comparative  BOOLEAN NOT NULL DEFAULT FALSE, -- prior-period comparison column of the document
    value        DOUBLE PRECISION NOT NULL,      -- LKR (already multiplied by scale) or LKR per share
    unit         TEXT NOT NULL,                  -- LKR | LKR/share
    scale        DOUBLE PRECISION NOT NULL DEFAULT 1,
    source_label TEXT NOT NULL DEFAULT '',
    page         INT NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'ok',     -- ok | needs_review | rejected
    check_notes  TEXT NOT NULL DEFAULT '',
    as_of        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, pdf_url, field, entity, months, period_end),
    FOREIGN KEY (symbol, pdf_url) REFERENCES filing_documents (symbol, pdf_url) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_filing_facts_symbol_field
    ON filing_facts (symbol, field, period_end DESC);

CREATE TABLE IF NOT EXISTS shareholder_snapshots (
    symbol         TEXT NOT NULL,
    as_of_date     DATE NOT NULL,
    rank           INT NOT NULL,
    share_class    TEXT NOT NULL DEFAULT 'voting',
    holder_name    TEXT NOT NULL,                -- as printed
    holder_key     TEXT NOT NULL,                -- resolved identity used for joins
    holder_display TEXT NOT NULL DEFAULT '',
    holder_type    TEXT NOT NULL DEFAULT '',
    shares         BIGINT NOT NULL,
    pct_holding    DOUBLE PRECISION NOT NULL DEFAULT 0,
    source_pdf_url TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'ok',
    parsed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, as_of_date, rank)
);

CREATE INDEX IF NOT EXISTS idx_shareholder_snapshots_key
    ON shareholder_snapshots (holder_key, as_of_date DESC);

-- The latest snapshot per company stays in company_shareholders for existing readers
-- (investor leaderboard, graph, search); it now carries the resolved holder key and date.
ALTER TABLE company_shareholders
    ADD COLUMN IF NOT EXISTS holder_key  TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS holder_type TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS as_of_date  DATE,
    ADD COLUMN IF NOT EXISTS status      TEXT NOT NULL DEFAULT 'ok';

CREATE INDEX IF NOT EXISTS idx_comp_shareholders_key
    ON company_shareholders (holder_key);
