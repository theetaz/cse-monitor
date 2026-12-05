-- 028: storage layout for many years of history (see docs/STORAGE.md).
-- Re-applied on every start: every statement is idempotent and a no-op once the
-- layout is in place. Everything TimescaleDB-specific is skipped on plain
-- PostgreSQL, where the application keeps working unchanged.

-- Foreign keys whose referencing column had no index. Deleting a parent row
-- (the daily alert prune removes old alert_events; deleting a price alert)
-- scanned the whole child table once per deleted row.
CREATE INDEX IF NOT EXISTS idx_alert_events_alert ON alert_events (alert_id) WHERE alert_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_keyword_monitor_hits_event ON keyword_monitor_hits (event_id) WHERE event_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_user_workspace_prefs_layout ON user_workspace_prefs (active_layout_id) WHERE active_layout_id IS NOT NULL;

-- cse_storage_layout gives a hypertable its chunk interval, compression settings
-- and compression policy. When the hypertable still has the old interval, the
-- existing chunks are merged once into chunks of the new interval (the old 7-day
-- chunks compress poorly and make long per-symbol reads touch dozens of chunks).
-- Intervals are whole weeks so old 7-day chunk boundaries line up with the new
-- ones and every merge group falls inside one new chunk range.
CREATE OR REPLACE FUNCTION pg_temp.cse_storage_layout(
    ht regclass, chunk_interval interval, segmentby text, orderby text, compress_after interval
) RETURNS void LANGUAGE plpgsql AS $fn$
DECLARE
    ht_schema name;
    ht_name   name;
    cur       interval;
    compressed boolean;
    policy_after interval;
    grp       record;
BEGIN
    SELECT n.nspname, c.relname INTO ht_schema, ht_name
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = ht;

    SELECT d.time_interval INTO cur
    FROM timescaledb_information.dimensions d
    WHERE d.hypertable_schema = ht_schema AND d.hypertable_name = ht_name AND d.dimension_number = 1;
    IF NOT FOUND THEN
        RAISE WARNING 'storage: %.% is not a hypertable, layout skipped', ht_schema, ht_name;
        RETURN;
    END IF;

    -- 1. Chunk interval, consolidating existing chunks once. Only uncompressed
    -- chunks are merged; merge_chunks needs TimescaleDB 2.18 or later, and older
    -- versions keep their existing chunks (new chunks still use the interval).
    IF cur IS DISTINCT FROM chunk_interval THEN
        PERFORM set_chunk_time_interval(ht, chunk_interval);
        IF to_regprocedure('merge_chunks(regclass[])') IS NOT NULL THEN
            FOR grp IN
                SELECT array_agg(format('%I.%I', ch.chunk_schema, ch.chunk_name)::regclass ORDER BY ch.range_start) AS chunks
                FROM timescaledb_information.chunks ch
                WHERE ch.hypertable_schema = ht_schema AND ch.hypertable_name = ht_name AND NOT ch.is_compressed
                GROUP BY floor(extract(epoch FROM ch.range_start) / extract(epoch FROM chunk_interval))
                HAVING count(*) > 1
            LOOP
                CALL merge_chunks(grp.chunks);
            END LOOP;
        END IF;
    END IF;

    -- 2. Compression settings: set once (they cannot change while chunks are compressed).
    SELECT h.compression_enabled INTO compressed
    FROM timescaledb_information.hypertables h
    WHERE h.hypertable_schema = ht_schema AND h.hypertable_name = ht_name;
    IF NOT compressed THEN
        EXECUTE format('ALTER TABLE %s SET (timescaledb.compress, timescaledb.compress_segmentby = %L, timescaledb.compress_orderby = %L)',
            ht, segmentby, orderby);
    END IF;

    -- 3. Compression policy; the value in this file is the source of truth.
    SELECT (j.config->>'compress_after')::interval INTO policy_after
    FROM timescaledb_information.jobs j
    WHERE j.proc_name = 'policy_compression' AND j.hypertable_schema = ht_schema AND j.hypertable_name = ht_name;
    IF FOUND AND policy_after IS DISTINCT FROM compress_after THEN
        PERFORM remove_compression_policy(ht, if_exists => TRUE);
    END IF;
    PERFORM add_compression_policy(ht, compress_after => compress_after, if_not_exists => TRUE);
END
$fn$;

-- cse_storage_retention keeps a retention (drop_chunks) policy in line with this file.
CREATE OR REPLACE FUNCTION pg_temp.cse_storage_retention(ht regclass, drop_after interval)
RETURNS void LANGUAGE plpgsql AS $fn$
DECLARE
    cur interval;
BEGIN
    SELECT (j.config->>'drop_after')::interval INTO cur
    FROM timescaledb_information.jobs j
    JOIN pg_class c ON c.relname = j.hypertable_name
    JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = j.hypertable_schema
    WHERE j.proc_name = 'policy_retention' AND c.oid = ht;
    IF FOUND AND cur IS DISTINCT FROM drop_after THEN
        PERFORM remove_retention_policy(ht, if_exists => TRUE);
    END IF;
    PERFORM add_retention_policy(ht, drop_after => drop_after, if_not_exists => TRUE);
END
$fn$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
        RETURN; -- plain PostgreSQL: tables stay as they are
    END IF;

    -- Each table is handled in its own sub-transaction: a failure is reported as
    -- a WARNING (logged by the server) and rolls back only that table's changes,
    -- so a storage tweak can never stop the application from starting.

    -- daily_candles: ~67k rows a year (~290 lines x ~245 sessions). One 52-week
    -- chunk holds one year, so each symbol is a single compressed batch per year.
    -- Routine writes reach back at most 31 days (nightly append, Saturday
    -- reconcile); 60 days keeps them away from compressed chunks.
    BEGIN
        PERFORM pg_temp.cse_storage_layout('daily_candles', INTERVAL '364 days', 'symbol', 'trade_date DESC', INTERVAL '60 days');
    EXCEPTION WHEN OTHERS THEN
        RAISE WARNING 'storage: daily_candles layout skipped: %', SQLERRM;
    END;

    -- index_daily: ~23 indices x ~245 sessions a year. The Saturday refresh
    -- re-upserts a year of closes, so chunks are compressed only once they are
    -- older than that window.
    BEGIN
        PERFORM pg_temp.cse_storage_layout('index_daily', INTERVAL '364 days', 'index_code', 'trade_date DESC', INTERVAL '400 days');
    EXCEPTION WHEN OTHERS THEN
        RAISE WARNING 'storage: index_daily layout skipped: %', SQLERRM;
    END;

    -- index_snapshots: intraday ASPI / S&P SL20 readings, written only at "now".
    BEGIN
        PERFORM pg_temp.cse_storage_layout('index_snapshots', INTERVAL '91 days', 'index_code', 'captured_at DESC', INTERVAL '7 days');
    EXCEPTION WHEN OTHERS THEN
        RAISE WARNING 'storage: index_snapshots layout skipped: %', SQLERRM;
    END;

    -- stock_intraday: per-minute samples kept for 14 days (db.IntradayRetention).
    -- A hypertable with daily chunks lets a retention policy drop whole days
    -- instead of the hourly DELETE; samples are written only for the current
    -- minute, and older sessions are read per symbol for the 1D chart warm-up.
    BEGIN
        IF NOT EXISTS (SELECT 1 FROM timescaledb_information.hypertables
                       WHERE hypertable_schema = 'public' AND hypertable_name = 'stock_intraday') THEN
            PERFORM create_hypertable('stock_intraday', 'minute', chunk_time_interval => INTERVAL '1 day',
                create_default_indexes => FALSE, migrate_data => TRUE);
        END IF;
        PERFORM pg_temp.cse_storage_layout('stock_intraday', INTERVAL '1 day', 'symbol', 'minute DESC', INTERVAL '2 days');
        PERFORM pg_temp.cse_storage_retention('stock_intraday', INTERVAL '14 days');
    EXCEPTION WHEN OTHERS THEN
        RAISE WARNING 'storage: stock_intraday layout skipped: %', SQLERRM;
    END;
END $$;
