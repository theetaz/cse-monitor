-- Per-user ownership for watchlists, holdings and alerts; anonymous guest
-- users; alert webhook delivery status; ATrad import de-duplication.
--
-- Rows created before this migration had no owner. They are kept and assigned
-- to the legacy owner 'default' (the id older code already used as fallback),
-- which can later be claimed by a real user. Nothing is deleted.
-- Idempotent: it runs on every server start.

-- Users: guests have no e-mail; "kind" distinguishes google | guest | legacy.
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'google';

INSERT INTO users (id, email, name, kind)
VALUES ('default', NULL, 'Legacy shared data', 'legacy')
ON CONFLICT (id) DO NOTHING;

-- Watchlist: owner column, primary key becomes (user_id, symbol).
ALTER TABLE watchlist_items ADD COLUMN IF NOT EXISTS user_id TEXT NOT NULL DEFAULT 'default';
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_constraint c
        WHERE c.conrelid = 'watchlist_items'::regclass
          AND c.contype = 'p'
          AND array_length(c.conkey, 1) = 1
    ) THEN
        ALTER TABLE watchlist_items DROP CONSTRAINT watchlist_items_pkey;
        ALTER TABLE watchlist_items ADD CONSTRAINT watchlist_items_pkey PRIMARY KEY (user_id, symbol);
    END IF;
END $$;

-- Holdings: owner and origin ('manual' | 'atrad').
ALTER TABLE portfolio_holdings ADD COLUMN IF NOT EXISTS user_id TEXT NOT NULL DEFAULT 'default';
ALTER TABLE portfolio_holdings ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'manual';
UPDATE portfolio_holdings SET source = 'atrad'
WHERE source = 'manual' AND note = 'Imported from ATrad';
CREATE INDEX IF NOT EXISTS idx_portfolio_holdings_user ON portfolio_holdings (user_id, created_at);

-- Alerts: user_id already exists (003). Add webhook delivery bookkeeping.
ALTER TABLE price_alerts ADD COLUMN IF NOT EXISTS webhook_status TEXT NOT NULL DEFAULT '';
ALTER TABLE price_alerts ADD COLUMN IF NOT EXISTS webhook_attempted_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_price_alerts_user ON price_alerts (user_id, created_at DESC);

-- Transactions: stable fingerprint of an imported broker row so re-importing
-- the same ATrad file does not create duplicates.
ALTER TABLE portfolio_transactions ADD COLUMN IF NOT EXISTS external_ref TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS uq_portfolio_tx_external_ref
    ON portfolio_transactions (user_id, account_type, external_ref)
    WHERE external_ref <> '';

CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions (user_id);
