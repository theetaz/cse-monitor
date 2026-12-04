-- Stock-to-GICS Sector Mapping

CREATE TABLE IF NOT EXISTS stock_sectors (
    symbol      TEXT PRIMARY KEY,
    sector_name TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_stock_sectors_name ON stock_sectors (sector_name);
