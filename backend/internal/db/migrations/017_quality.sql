-- 017: data clean-up from the Phase 2 data-quality pass.
-- Idempotent: safe to run on every start.

-- The filings sync used to parse a company's filings again under its rights and warrant lines
-- (NTB.R0000, …) and stored copies of the ordinary Top-20 table under them. Those lines have no
-- statements or shareholder register of their own; the sync now skips them.
DELETE FROM shareholder_snapshots WHERE symbol ~ '\.[RW][0-9]{4}$';
DELETE FROM filing_documents WHERE symbol ~ '\.[RW][0-9]{4}$';
