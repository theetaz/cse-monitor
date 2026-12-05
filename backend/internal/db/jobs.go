package db

import (
	"context"
	"log"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
)

// LoadJobRecords implements jobs.StatusStore.
func (r *Repo) LoadJobRecords(ctx context.Context) (map[string]jobs.Record, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT name, last_started_at, last_finished_at, last_success_at, last_status, last_error,
			last_duration_ms, run_count, fail_count
		FROM job_status
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]jobs.Record{}
	for rows.Next() {
		var rec jobs.Record
		if err := rows.Scan(&rec.Name, &rec.LastStartedAt, &rec.LastFinishedAt, &rec.LastSuccessAt,
			&rec.LastStatus, &rec.LastError, &rec.LastDurationMs, &rec.RunCount, &rec.FailCount); err != nil {
			return nil, err
		}
		if rec.LastStatus == jobs.StatusRunning {
			// The process that started it is gone.
			rec.LastStatus, rec.LastError = jobs.StatusError, "interrupted (process stopped while running)"
		}
		out[rec.Name] = rec
	}
	return out, rows.Err()
}

// MarkJobStarted implements jobs.StatusStore.
func (r *Repo) MarkJobStarted(ctx context.Context, name string, startedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO job_status (name, last_started_at, last_status, updated_at)
		VALUES ($1, $2, 'running', NOW())
		ON CONFLICT (name) DO UPDATE SET last_started_at = EXCLUDED.last_started_at, last_status = 'running', updated_at = NOW()
	`, name, startedAt)
	return err
}

// SaveJobRun implements jobs.StatusStore.
func (r *Repo) SaveJobRun(ctx context.Context, rec jobs.Record, run jobs.Run) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `
		INSERT INTO job_status (name, last_started_at, last_finished_at, last_success_at, last_status, last_error,
			last_duration_ms, run_count, fail_count, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
		ON CONFLICT (name) DO UPDATE SET
			last_started_at = EXCLUDED.last_started_at, last_finished_at = EXCLUDED.last_finished_at,
			last_success_at = EXCLUDED.last_success_at, last_status = EXCLUDED.last_status,
			last_error = EXCLUDED.last_error, last_duration_ms = EXCLUDED.last_duration_ms,
			run_count = EXCLUDED.run_count, fail_count = EXCLUDED.fail_count, updated_at = NOW()
	`, rec.Name, rec.LastStartedAt, rec.LastFinishedAt, rec.LastSuccessAt, rec.LastStatus, rec.LastError,
		rec.LastDurationMs, rec.RunCount, rec.FailCount); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO job_runs (name, trigger, started_at, finished_at, status, error)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, run.Name, run.Trigger, run.StartedAt, run.FinishedAt, run.Status, run.Error); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if err := r.pruneJobRuns(ctx); err != nil {
		log.Printf("job_runs prune: %v", err)
	}
	return nil
}

// TryJobLock implements jobs.Locker with a session-level PostgreSQL advisory lock,
// so two server processes never run the same job at once.
func (r *Repo) TryJobLock(ctx context.Context, name string) (func(), bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext('cse-monitor-job:' || $1))`, name).Scan(&ok); err != nil {
		conn.Release()
		return nil, false, err
	}
	if !ok {
		conn.Release()
		return func() {}, false, nil
	}
	release := func() {
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(uctx, `SELECT pg_advisory_unlock(hashtext('cse-monitor-job:' || $1))`, name)
		conn.Release()
	}
	return release, true, nil
}
