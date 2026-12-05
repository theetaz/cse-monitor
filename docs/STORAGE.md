# Storage

How CSE Monitor lays out its PostgreSQL / TimescaleDB data so the database can grow for many years: chunking, compression, retention, indexes, and how to check it.

The layout is applied by `backend/internal/db/migrations/028_storage.sql` on every start (via `migrateStorage`, the last step of `migrateAll`). Every statement is idempotent and a no-op once the layout is in place. On plain PostgreSQL (no TimescaleDB extension) the TimescaleDB part is skipped and the application works unchanged; only the indexes and the Go-side pruning apply.

## Time-series tables

| Table | What it holds | Rows a year | Chunk interval | Compression (segment by / order by) | Compress after | Retention |
|---|---|---|---|---|---|---|
| `daily_candles` | Daily OHLCV per line | ~67,000 (≈290 lines × 245 sessions) | 364 days | `symbol` / `trade_date DESC` | 60 days | kept |
| `index_daily` | Daily closes of ASPI, S&P SL20 and 20 sector indices | ~5,300 | 364 days | `index_code` / `trade_date DESC` | 400 days | kept |
| `index_snapshots` | Intraday ASPI / S&P SL20 readings | ~60,000 (≈250 a day) | 91 days | `index_code` / `captured_at DESC` | 7 days | kept |
| `stock_intraday` | Per-minute samples of traded lines (1D chart) | rolling | 1 day | `symbol` / `minute DESC` | 2 days | 14 days (`drop_chunks` policy) |

### Why these intervals

- **One chunk per year for daily data.** At ~67,000 rows a year, the old default 7-day chunk held ~1,300 rows (5 per symbol). Weekly chunks compressed *worse* than raw (ratio 0.83–0.93: each symbol's batch had only 5 rows), and a per-symbol read over 20 years would touch ~1,000 chunks. With a 52-week chunk each symbol's year is one compressed batch of ~245 rows (the batch limit is 1,000), and a 20-year read touches 20 chunks.
- **Whole weeks.** 364 and 91 days are multiples of 7, so the boundaries of the old 7-day chunks line up with the new ones. This is what makes the one-time consolidation below exact. TimescaleDB aligns chunk boundaries to the Unix epoch, not to calendar years, so a "year" chunk runs from a Thursday to a Thursday.
- **Daily chunks for intraday samples.** Retention then drops whole days (`drop_chunks`) instead of running an hourly `DELETE` that leaves dead tuples behind. The CSE session (09:30–14:30 Asia/Colombo, 04:00–09:00 UTC) sits inside one UTC day, so each session is one chunk.

### Why these compression windows

Compressed chunks accept `INSERT … ON CONFLICT DO UPDATE` on TimescaleDB 2.32 (tested: `TestStorageLayout`), but every such write decompresses the affected batch and leaves the chunk partly uncompressed until the policy recompresses it. The windows keep routine writes away from compressed data:

| Writer | How far back it writes | Window |
|---|---|---|
| `candles-daily` (15:25 trading days) | today | 60 days |
| `candles-reconcile` (Saturday 06:00) | last 31 days | 60 days |
| `index-eod` (15:20 trading days) | today | 400 days |
| `index-history-refresh` (Saturday 06:40) | the last year of closes | 400 days |
| Index snapshot poller | now | 7 days |
| Intraday recorder | the current minute | 2 days |

The policy compresses a chunk once its *end* is older than the window, so with 364-day chunks the newest one to two years of daily data stay uncompressed (about 10–15 MB) and take writes at full speed.

Manual backfills can still reach compressed history: `backfill candles --days 365` re-upserts up to a year, and `backfill candles-csv` only inserts dates that have no candle yet (older history goes into new chunks, which the policy compresses on its next run). Both work; they are slower on compressed chunks and leave partial chunks behind until the next policy run. TimescaleDB refuses a single transaction that decompresses more than `timescaledb.max_tuples_decompressed_per_dml_transaction` rows (100,000 by default). One symbol's importer batch decompresses at most ~245 rows per year of history, far below that. For an unusual bulk rewrite, run `SET timescaledb.max_tuples_decompressed_per_dml_transaction = 0` in that session, or decompress the chunks first (`SELECT decompress_chunk(c) FROM show_chunks('daily_candles', older_than => …) c`).

The startup migration `005_prices_jobs.sql` runs `UPDATE daily_candles … WHERE source = 'pre005'` on every start. On compressed chunks this is a filtered scan with no writes (≈15 ms for a year of weekly chunks, measured); with yearly chunks it costs a few milliseconds a year of history.

### One-time consolidation of existing chunks

Databases created before 028 have 7-day chunks (53 for `daily_candles`, 52 for `index_daily` after a year). When a hypertable's interval differs from the target, `028_storage.sql`:

1. sets the new interval (`set_chunk_time_interval`), which applies to new chunks only;
2. groups the existing uncompressed chunks by the new chunk range they fall in and merges each group in place with `merge_chunks` (TimescaleDB 2.18 or later; older versions skip this step and keep their old chunks).

`merge_chunks` rewrites the rows into one chunk per group inside the migration transaction, keeping the table, its indexes, constraints and grants. No view, foreign key or continuous aggregate depends on these tables. On the live database it took about 0.3 s for 67,267 candles. The step runs only while the interval differs, so it is a no-op from the second start on. The newest group keeps its range (for example `2026-10-22 → 2026-12-10`); later rows go into a new chunk for the rest of that 364-day range, so the current range can have two chunks until it ends.

Each table is handled in its own sub-transaction: a failure is logged by the server as `postgres: storage: <table> layout skipped: …` and rolls back only that table. A storage step therefore never stops the application from starting.

## Rollups (continuous aggregates): not used

Weekly and monthly continuous aggregates over `daily_candles` were evaluated and left out:

- The chart API (`GET /api/v1/charts/{symbol}`) needs the daily series anyway. It computes indicators on full history, reports the daily coverage of every range, merges the live provisional bar into the current week or month, and aggregates with rules a SQL rollup would have to copy exactly (the open counts only when the first day has a real open; high and low are widened by open and close). Comparison, backtests, reports and technicals also read daily bars.
- Reading the daily bars is already cheap. With 20 years of history for all ~290 lines (1.49 million rows, synthetic), reading one symbol's full daily history took **1.3 ms**, while computing its weekly bars in SQL took 5.6 ms. A rollup would save less than a millisecond per chart and add refresh jobs that re-materialise whenever a backfill touches old data.

Revisit this if the chart API ever serves W/M bars without the daily series.

## Other growing tables

| Table | Growth | Policy |
|---|---|---|
| `job_runs` | One row per scheduled run: `paper-orders` runs every minute of the session, `ai-briefs` every five minutes; about 150,000 rows a year | Write-only diagnostics (the latest state is in `job_status`). Pruned to **90 days** (`db.JobRunRetention`), at most once a day, after a run is saved |
| `news_items` | Wire, policy and user-feed items | Pruned to `NEWS_RETENTION_DAYS` (default 365) and 500 items per user feed (existing) |
| `news_articles` | Legacy wire table, still written by the news sync | Now pruned with the same `NEWS_RETENTION_DAYS` window. `023_news_store.sql` copies it into `news_items` on every start, so old rows here used to bring pruned items back after every restart |
| `stock_intraday` | Per-minute samples | 14 days: the TimescaleDB retention policy, or an hourly `DELETE` on plain PostgreSQL |
| `alert_events`, `notification_deliveries` | Notifications and their delivery log | Events pruned to 180 days (existing); deliveries go with them (`ON DELETE CASCADE`) |
| `alert_seen_items` | Seen markers | Pruned to 30 days (existing) |
| `user_sessions` | Sessions | Expired sessions pruned (existing) |
| `ai_chat_threads` / `ai_chat_messages` | User chat history | User data: capped per user (existing), never aged out |
| `ai_briefs`, `scanner_runs`, `workflow_runs`, `keyword_monitor_hits` | Per-user history | User data: kept. `workflow_runs.log` and `scanner_runs.result` are JSONB and the largest per row; consider a per-rule cap if they grow |
| `filing_facts`, `shareholder_snapshots`, `macro_observations`, `market_crossings`, dividends, ownership | Reference and market data | Kept |

New indexes (any PostgreSQL): foreign keys whose referencing column had no index, so deleting a parent row scanned the whole child table once per row. The daily alert prune deletes old `alert_events`, each of which checked `keyword_monitor_hits.event_id`.

- `idx_alert_events_alert` on `alert_events (alert_id)`
- `idx_keyword_monitor_hits_event` on `keyword_monitor_hits (event_id)`
- `idx_user_workspace_prefs_layout` on `user_workspace_prefs (active_layout_id)`

The other hot reads (per-symbol filing facts, shareholder snapshots, macro series, crossings, director dealings, news by time) already have matching indexes.

## Growth estimate

Measured on a restore of the live database (one year of history, 2026-12-05):

| | Before 028 | After 028 |
|---|---|---|
| Database size | 101 MB | 85 MB (93 MB right after the migration; 85 MB once the closed 2025–26 chunk is compressed, as the policy does from 2026-12-21) |
| `daily_candles` | 53 chunks, 14 MB (indexes 4.6 MB) | 2 chunks, 2.7 MB: compressed chunk 8.9 → 1.4 MB (**6.3×**) |
| `index_daily` | 52 chunks, 4.4 MB | 2 chunks, 0.3 MB: compressed chunk 0.8 → 0.12 MB (6.9×) |
| `stock_intraday` (synthetic: 60 lines × 300 minutes × 15 sessions) | plain table, 55 MB, hourly `DELETE` | 10 daily chunks, 10 MB: compressed days 29.6 → 3.0 MB (9.9×) |

Per year of further history, compressed: about 1.5 MB of daily candles and 0.15 MB of index closes. A 20-year licensed backfill for every line (≈1.4 million candles) measured 242 MB uncompressed and **50 MB** compressed on synthetic prices (4.8×; real prices, with many unchanged days, compressed 6.3×). Filings (`filing_facts`, ~40 MB today, indexes 17 MB) and shareholder snapshots grow with each reporting quarter and will remain the largest tables.

Typical reads, median of 7 runs including planning (real data, one year):

| Query | Before | After |
|---|---|---|
| Last 500 candles of JKH (`GetCandles`) | 6.33 ms | 0.57 ms |
| All candles of JKH (`GetAllCandles`, chart) | 0.62 ms | 0.09 ms |
| Weekly bars of JKH in SQL | 1.84 ms | 0.31 ms |
| Every line, last 30 days (`CandlesSince`) | 6.52 ms | 2.67 ms |
| Every line, last 400 days (technicals) | 21.38 ms | 9.16 ms |
| Latest close of 5 lines (`DISTINCT ON`) | 1.50 ms | 0.42 ms |
| ASPI history (`GetIndexHistory`) | 0.49 ms | 0.06 ms |

With 20 years of history, the same reads on the old layout (1,045 weekly chunks, uncompressed) against the new one: all candles of one line 16.8 → 1.3 ms, last 500 9.9 → 1.4 ms, latest close of 5 lines 62 → 1.6 ms, every line over 400 days 68 → 13 ms.

Row counts of all 84 tables, a hash of every row of `daily_candles`, `index_daily` and `index_snapshots`, and a full technicals recompute were identical before and after the migration (and after compression).

## How to check

From the host, with `DATABASE_URL` set (read-only apart from the migrations every command applies):

```bash
cd backend
go run ./cmd/backfill storage            # sizes, chunks, compression ratio, policies
go run ./cmd/backfill storage --json     # the same as JSON
go run ./cmd/backfill storage --top 0    # every table, not only the 20 largest
```

Over HTTP, with `ADMIN_TOKEN` set on the server:

```bash
curl -s -H "X-Admin-Token: $ADMIN_TOKEN" http://localhost:8090/api/v1/admin/storage | jq
```

In SQL:

```sql
-- Policies and their last runs
SELECT j.job_id, j.proc_name, j.hypertable_name, j.config, s.last_run_status, s.last_successful_finish, s.next_start
FROM timescaledb_information.jobs j JOIN timescaledb_information.job_stats s USING (job_id)
WHERE j.hypertable_name IS NOT NULL ORDER BY j.hypertable_name;

-- Chunks of one hypertable
SELECT chunk_name, range_start, range_end, is_compressed
FROM timescaledb_information.chunks WHERE hypertable_name = 'daily_candles' ORDER BY range_start;

-- Compression per chunk
SELECT * FROM chunk_compression_stats('daily_candles');
```

## Changing the layout

The values in `028_storage.sql` are the source of truth. A changed `compress_after` or `drop_after` replaces the existing policy on the next start. A changed chunk interval applies to new chunks and merges existing uncompressed chunks once. Compression settings (segment by, order by) are set only when compression is first enabled; to change them, decompress the hypertable's chunks, disable compression (`ALTER TABLE … SET (timescaledb.compress = false)`) and restart.

To undo the layout by hand:

```sql
SELECT remove_compression_policy('daily_candles', if_exists => true);
SELECT decompress_chunk(c, if_compressed => true) FROM show_chunks('daily_candles') c;
ALTER TABLE daily_candles SET (timescaledb.compress = false);
SELECT remove_retention_policy('stock_intraday', if_exists => true);
```

(and the same for the other hypertables). The application restores the layout on its next start unless `028_storage.sql` is changed.
