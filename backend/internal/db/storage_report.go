package db

import (
	"context"
	"time"
)

// StorageReport describes database size, hypertable layout and compression.
type StorageReport struct {
	Database      string              `json:"database"`
	DatabaseBytes int64               `json:"databaseBytes"`
	Timescale     string              `json:"timescale,omitempty"` // extension version; empty on plain PostgreSQL
	Hypertables   []HypertableStorage `json:"hypertables"`
	Tables        []TableStorage      `json:"tables"`
	GeneratedAt   time.Time           `json:"generatedAt"`
}

// HypertableStorage is one TimescaleDB hypertable.
type HypertableStorage struct {
	Name             string  `json:"name"`
	ChunkInterval    string  `json:"chunkInterval"`
	Chunks           int     `json:"chunks"`
	CompressedChunks int     `json:"compressedChunks"`
	ApproxRows       int64   `json:"approxRows"`
	TotalBytes       int64   `json:"totalBytes"`
	BeforeBytes      int64   `json:"beforeCompressionBytes"` // compressed chunks only
	AfterBytes       int64   `json:"afterCompressionBytes"`
	CompressionRatio float64 `json:"compressionRatio,omitempty"` // before / after
	CompressAfter    string  `json:"compressAfter,omitempty"`
	DropAfter        string  `json:"dropAfter,omitempty"`
	OldestChunk      string  `json:"oldestChunk,omitempty"` // range start of the oldest chunk
	NewestChunk      string  `json:"newestChunk,omitempty"` // range end of the newest chunk
}

// TableStorage is one ordinary table in the public schema.
type TableStorage struct {
	Name       string `json:"name"`
	ApproxRows int64  `json:"approxRows"` // planner estimate (pg_class.reltuples)
	TotalBytes int64  `json:"totalBytes"` // heap + indexes + TOAST
	IndexBytes int64  `json:"indexBytes"`
}

// StorageReport returns sizes of every public table, plus chunk counts,
// policies and compression ratios of the hypertables when TimescaleDB is
// installed. It reads catalog views only.
func (r *Repo) StorageReport(ctx context.Context) (StorageReport, error) {
	rep := StorageReport{Hypertables: []HypertableStorage{}, Tables: []TableStorage{}, GeneratedAt: time.Now().UTC()}
	if err := r.pool.QueryRow(ctx, `SELECT current_database(), pg_database_size(current_database())`).
		Scan(&rep.Database, &rep.DatabaseBytes); err != nil {
		return rep, err
	}
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE((SELECT extversion FROM pg_extension WHERE extname = 'timescaledb'), '')`).
		Scan(&rep.Timescale); err != nil {
		return rep, err
	}
	if rep.Timescale != "" {
		rows, err := r.pool.Query(ctx, `
			SELECT h.hypertable_name,
				COALESCE((SELECT d.time_interval::text FROM timescaledb_information.dimensions d
					WHERE d.hypertable_schema = h.hypertable_schema AND d.hypertable_name = h.hypertable_name
					  AND d.dimension_number = 1), ''),
				h.num_chunks,
				(SELECT COUNT(*) FROM timescaledb_information.chunks c
					WHERE c.hypertable_schema = h.hypertable_schema AND c.hypertable_name = h.hypertable_name AND c.is_compressed),
				GREATEST(approximate_row_count(format('%I.%I', h.hypertable_schema, h.hypertable_name)::regclass), 0),
				COALESCE(hypertable_size(format('%I.%I', h.hypertable_schema, h.hypertable_name)::regclass), 0),
				COALESCE((SELECT SUM(s.before_compression_total_bytes) FROM hypertable_compression_stats(
					format('%I.%I', h.hypertable_schema, h.hypertable_name)::regclass) s), 0)::bigint,
				COALESCE((SELECT SUM(s.after_compression_total_bytes) FROM hypertable_compression_stats(
					format('%I.%I', h.hypertable_schema, h.hypertable_name)::regclass) s), 0)::bigint,
				COALESCE((SELECT j.config->>'compress_after' FROM timescaledb_information.jobs j
					WHERE j.proc_name = 'policy_compression' AND j.hypertable_schema = h.hypertable_schema
					  AND j.hypertable_name = h.hypertable_name LIMIT 1), ''),
				COALESCE((SELECT j.config->>'drop_after' FROM timescaledb_information.jobs j
					WHERE j.proc_name = 'policy_retention' AND j.hypertable_schema = h.hypertable_schema
					  AND j.hypertable_name = h.hypertable_name LIMIT 1), ''),
				COALESCE((SELECT MIN(c.range_start)::date::text FROM timescaledb_information.chunks c
					WHERE c.hypertable_schema = h.hypertable_schema AND c.hypertable_name = h.hypertable_name), ''),
				COALESCE((SELECT MAX(c.range_end)::date::text FROM timescaledb_information.chunks c
					WHERE c.hypertable_schema = h.hypertable_schema AND c.hypertable_name = h.hypertable_name), '')
			FROM timescaledb_information.hypertables h
			WHERE h.hypertable_schema = 'public'
			ORDER BY h.hypertable_name`)
		if err != nil {
			return rep, err
		}
		for rows.Next() {
			var h HypertableStorage
			if err := rows.Scan(&h.Name, &h.ChunkInterval, &h.Chunks, &h.CompressedChunks, &h.ApproxRows, &h.TotalBytes,
				&h.BeforeBytes, &h.AfterBytes, &h.CompressAfter, &h.DropAfter, &h.OldestChunk, &h.NewestChunk); err != nil {
				rows.Close()
				return rep, err
			}
			if h.AfterBytes > 0 {
				h.CompressionRatio = float64(h.BeforeBytes) / float64(h.AfterBytes)
			}
			rep.Hypertables = append(rep.Hypertables, h)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return rep, err
		}
	}
	// Ordinary tables; a hypertable's parent table holds no rows itself and is
	// reported above.
	rows, err := r.pool.Query(ctx, `
		SELECT c.relname, GREATEST(c.reltuples, 0)::bigint, pg_total_relation_size(c.oid), pg_indexes_size(c.oid)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		  AND NOT (c.relname = ANY($1))
		ORDER BY pg_total_relation_size(c.oid) DESC, c.relname`, hypertableNames(rep.Hypertables))
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	for rows.Next() {
		var t TableStorage
		if err := rows.Scan(&t.Name, &t.ApproxRows, &t.TotalBytes, &t.IndexBytes); err != nil {
			return rep, err
		}
		rep.Tables = append(rep.Tables, t)
	}
	return rep, rows.Err()
}

func hypertableNames(hs []HypertableStorage) []string {
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}
