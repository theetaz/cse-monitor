-- Phase 2 portfolio and research workspace: several named portfolios per
-- user, corporate actions applied to a portfolio ledger, several named
-- watchlists per user and private per-stock notes.
--
-- Idempotent: it runs on every server start. Existing rows are kept: real
-- transactions without a portfolio move into the owner's default portfolio,
-- manually entered holdings become dated opening entries in that ledger once,
-- and the single watchlist becomes the owner's default list lazily (see
-- db/portfolios.go).

CREATE TABLE IF NOT EXISTS portfolios (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL,
    name        TEXT NOT NULL,
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    -- Dividend withholding tax applied to cash dividends credited to this
    -- portfolio, in per cent. NULL means the built-in Sri Lankan default.
    wht_pct     DOUBLE PRECISION CHECK (wht_pct IS NULL OR (wht_pct >= 0 AND wht_pct <= 100)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_portfolios_user_name ON portfolios (user_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS uq_portfolios_user_default ON portfolios (user_id) WHERE is_default;

ALTER TABLE portfolio_transactions ADD COLUMN IF NOT EXISTS portfolio_id BIGINT;
CREATE INDEX IF NOT EXISTS idx_portfolio_tx_portfolio ON portfolio_transactions (portfolio_id, trade_date ASC, id ASC);

-- Every owner of real transactions or manual holdings gets a default portfolio.
INSERT INTO portfolios (user_id, name, is_default)
SELECT DISTINCT owner, 'Main', TRUE
FROM (
    SELECT user_id AS owner FROM portfolio_transactions WHERE account_type = 'real' AND portfolio_id IS NULL
    UNION
    SELECT user_id FROM portfolio_holdings WHERE source = 'manual'
) o
WHERE NOT EXISTS (SELECT 1 FROM portfolios p WHERE p.user_id = o.owner AND p.is_default)
ON CONFLICT DO NOTHING;

UPDATE portfolio_transactions t
SET portfolio_id = p.id
FROM portfolios p
WHERE t.portfolio_id IS NULL AND t.account_type = 'real' AND p.user_id = t.user_id AND p.is_default;

-- Manual holdings (symbol, shares, average cost) carry no trade date. They
-- become one opening BUY each, dated the day the holding was recorded, so the
-- ledger stays the single source of truth and no history is invented before
-- that date. migrated_at stops a deleted opening entry from coming back.
ALTER TABLE portfolio_holdings ADD COLUMN IF NOT EXISTS migrated_at TIMESTAMPTZ;

INSERT INTO portfolio_transactions
    (user_id, account_type, portfolio_id, trade_date, symbol, side, shares, price, fees_lkr, source, note, external_ref)
SELECT h.user_id, 'real', p.id, (h.created_at AT TIME ZONE 'Asia/Colombo')::date, h.symbol, 'BUY', h.shares, h.avg_cost, 0,
       'opening', CASE WHEN h.note <> '' THEN h.note ELSE 'Opening position from holdings list' END,
       'holding:' || h.id
FROM portfolio_holdings h
JOIN portfolios p ON p.user_id = h.user_id AND p.is_default
WHERE h.source = 'manual' AND h.migrated_at IS NULL
ON CONFLICT DO NOTHING;

UPDATE portfolio_holdings SET migrated_at = NOW() WHERE source = 'manual' AND migrated_at IS NULL;

-- Corporate actions applied to a portfolio. Terms are stored; entitlements
-- and amounts are computed by replaying the ledger, so a backdated trade
-- changes the dividend it earns. source_key identifies an automatically
-- applied action ('div:<company>:<event key>', 'split:<announcement id>') so
-- it is applied once and stays reversed when the user reverses it.
CREATE TABLE IF NOT EXISTS portfolio_corporate_actions (
    id            BIGSERIAL PRIMARY KEY,
    user_id       TEXT NOT NULL,
    portfolio_id  BIGINT NOT NULL REFERENCES portfolios(id) ON DELETE CASCADE,
    symbol        TEXT NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('cash_dividend', 'scrip_dividend', 'split', 'bonus', 'rights')),
    source_key    TEXT NOT NULL DEFAULT '',
    ex_date       DATE NOT NULL,
    pay_date      DATE,
    dps           DOUBLE PRECISION,          -- cash dividend per share (LKR)
    ratio_held    DOUBLE PRECISION,          -- scrip: shares held per new share
    factor        DOUBLE PRECISION,          -- split/bonus: resulting shares per held share; rights: new per held
    price         DOUBLE PRECISION,          -- scrip consideration or rights subscription price (LKR)
    shares        DOUBLE PRECISION,          -- rights: shares actually subscribed (NULL = full entitlement)
    wht_pct       DOUBLE PRECISION,          -- override; NULL = the portfolio setting
    status        TEXT NOT NULL DEFAULT 'applied' CHECK (status IN ('applied', 'reversed')),
    auto          BOOLEAN NOT NULL DEFAULT FALSE,
    note          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_portfolio_actions_source
    ON portfolio_corporate_actions (portfolio_id, source_key) WHERE source_key <> '';
CREATE INDEX IF NOT EXISTS idx_portfolio_actions_portfolio ON portfolio_corporate_actions (portfolio_id, ex_date);

-- Named watchlists per user.
CREATE TABLE IF NOT EXISTS watchlists (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL,
    name        TEXT NOT NULL,
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    position    INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_watchlists_user_name ON watchlists (user_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS uq_watchlists_user_default ON watchlists (user_id) WHERE is_default;

CREATE TABLE IF NOT EXISTS watchlist_symbols (
    watchlist_id BIGINT NOT NULL REFERENCES watchlists(id) ON DELETE CASCADE,
    symbol       TEXT NOT NULL,
    added_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (watchlist_id, symbol)
);

-- Private per-stock notes.
CREATE TABLE IF NOT EXISTS stock_notes (
    user_id     TEXT NOT NULL,
    symbol      TEXT NOT NULL,
    body        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, symbol)
);
