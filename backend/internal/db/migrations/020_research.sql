-- 020: research views (roadmap 3.12 and 3.14).
-- Idempotent: applied on every start.

-- Economic calendar dates read from published schedules (CBSL advance
-- release calendar and monetary policy page, DCS advance release calendar,
-- PDMO tentative auction calendar). Each source is replaced as a whole after
-- a successful fetch. Rule-based and estimated dates are derived at read time.
CREATE TABLE IF NOT EXISTS econ_calendar_events (
    source      TEXT NOT NULL,
    id          TEXT NOT NULL,
    kind        TEXT NOT NULL,
    title       TEXT NOT NULL,
    event_date  DATE NOT NULL,
    ref_period  TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL,
    basis       TEXT NOT NULL DEFAULT '',
    detail      TEXT NOT NULL DEFAULT '',
    importance  TEXT NOT NULL DEFAULT 'low',
    agency      TEXT NOT NULL DEFAULT '',
    source_url  TEXT NOT NULL DEFAULT '',
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (source, id)
);

CREATE INDEX IF NOT EXISTS idx_econ_calendar_events_date ON econ_calendar_events (event_date);

-- Last fetch of each calendar source, with what it contributed beyond dated
-- events (CBSL "To be announced" meeting slots, DCS release rules).
CREATE TABLE IF NOT EXISTS econ_calendar_sources (
    source       TEXT PRIMARY KEY,
    urls         TEXT[] NOT NULL DEFAULT '{}',
    meta         JSONB,
    event_count  INT NOT NULL DEFAULT 0,
    error        TEXT NOT NULL DEFAULT '',
    fetched_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ok_at        TIMESTAMPTZ
);

-- Registered office of each listed company (CSE companyProfile), placed in a
-- district and a map hub by the gazetteer in internal/research.
CREATE TABLE IF NOT EXISTS company_offices (
    company_code       TEXT PRIMARY KEY,
    registered_office  TEXT NOT NULL,
    district           TEXT NOT NULL DEFAULT '',
    province           TEXT NOT NULL DEFAULT '',
    hub                TEXT NOT NULL DEFAULT '',
    matched            TEXT NOT NULL DEFAULT '',
    source             TEXT NOT NULL DEFAULT 'cse_company_profile',
    fetched_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
