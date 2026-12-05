-- Phase 3 analytics (roadmap 3.6 to 3.8): company boards for the ownership
-- graph, per-watchlist analytics columns, and resting paper orders.
--
-- Idempotent: it runs on every server start.

-- Board members listed on each company's CSE profile page. CSE's director id
-- is per board seat, so people are linked across companies by person_key
-- (initials plus surname, see internal/ownergraph).
CREATE TABLE IF NOT EXISTS company_directors (
    symbol       TEXT NOT NULL,
    director_id  BIGINT NOT NULL,
    name         TEXT NOT NULL,
    role         TEXT NOT NULL DEFAULT '',
    person_key   TEXT NOT NULL,
    fetched_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, director_id)
);

CREATE INDEX IF NOT EXISTS idx_company_directors_person ON company_directors (person_key);

-- When each company's board was last read (also for companies with no board listed).
CREATE TABLE IF NOT EXISTS company_board_sync (
    symbol      TEXT PRIMARY KEY,
    status      TEXT NOT NULL,              -- ok | empty | failed
    members     INT NOT NULL DEFAULT 0,
    reason      TEXT NOT NULL DEFAULT '',
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Chosen analytics columns of a watchlist (screener column ids, in order).
ALTER TABLE watchlists ADD COLUMN IF NOT EXISTS columns JSONB;

-- Paper orders. A filled order points at the paper transaction it booked.
-- Orders that cannot fill at once rest as 'pending' and are evaluated on
-- later price updates during market hours.
CREATE TABLE IF NOT EXISTS paper_orders (
    id               BIGSERIAL PRIMARY KEY,
    user_id          TEXT NOT NULL,
    symbol           TEXT NOT NULL,
    side             TEXT NOT NULL CHECK (side IN ('BUY', 'SELL')),
    order_type       TEXT NOT NULL CHECK (order_type IN ('market', 'limit')),
    shares           DOUBLE PRECISION NOT NULL CHECK (shares > 0),
    limit_price      DOUBLE PRECISION CHECK (limit_price IS NULL OR limit_price > 0),
    validity         TEXT NOT NULL DEFAULT 'day' CHECK (validity IN ('day', 'gtc')),
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'filled', 'cancelled', 'expired', 'rejected')),
    session_date     DATE NOT NULL,             -- first session the order may trade in
    expires_at       TIMESTAMPTZ NOT NULL,
    fill_price       DOUBLE PRECISION,
    fees_lkr         DOUBLE PRECISION,
    filled_at        TIMESTAMPTZ,
    transaction_id   BIGINT,
    reason           TEXT NOT NULL DEFAULT '',  -- why it is still pending, or was rejected or expired
    note             TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_paper_orders_pending ON paper_orders (symbol) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_paper_orders_user ON paper_orders (user_id, created_at DESC);
