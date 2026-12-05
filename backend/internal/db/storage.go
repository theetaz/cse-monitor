package db

import (
	"context"
	_ "embed"
	"fmt"
)

//go:embed migrations/028_storage.sql
var storageMigrationSQL string

// migrateStorage applies 028_storage.sql (chunk intervals, compression and
// retention policies on TimescaleDB; indexes everywhere) and records whether
// TimescaleDB now drops old stock_intraday chunks, so the Go fallback DELETE
// runs only on plain PostgreSQL.
func (r *Repo) migrateStorage(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, storageMigrationSQL); err != nil {
		return fmt.Errorf("apply 028_storage.sql: %w", err)
	}
	managed, err := r.hasRetentionPolicy(ctx, "stock_intraday")
	if err != nil {
		return fmt.Errorf("028_storage.sql: check retention policy: %w", err)
	}
	r.intradayDroppedByPolicy = managed
	return nil
}

// hasTimescale reports whether the TimescaleDB extension is installed.
func (r *Repo) hasTimescale(ctx context.Context) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb')`).Scan(&ok)
	return ok, err
}

// hasRetentionPolicy reports whether a TimescaleDB retention policy exists on
// a public hypertable (false on plain PostgreSQL).
func (r *Repo) hasRetentionPolicy(ctx context.Context, table string) (bool, error) {
	ts, err := r.hasTimescale(ctx)
	if err != nil || !ts {
		return false, err
	}
	var ok bool
	err = r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM timescaledb_information.jobs
			WHERE proc_name = 'policy_retention' AND hypertable_schema = 'public' AND hypertable_name = $1)`,
		table).Scan(&ok)
	return ok, err
}
