package db

import (
	"context"
	"sync"
	"time"
)

// JobRunRetention is how long the job run log (job_runs) is kept. The log is
// write-only diagnostics; the latest state of every job lives in job_status.
const JobRunRetention = 90 * 24 * time.Hour

var (
	jobRunPruneMu sync.Mutex
	jobRunPruned  time.Time
)

// pruneJobRuns deletes job run log rows older than JobRunRetention, at most
// once a day per process.
func (r *Repo) pruneJobRuns(ctx context.Context) error {
	jobRunPruneMu.Lock()
	due := time.Since(jobRunPruned) > 24*time.Hour
	if due {
		jobRunPruned = time.Now()
	}
	jobRunPruneMu.Unlock()
	if !due {
		return nil
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM job_runs WHERE started_at < $1`, time.Now().Add(-JobRunRetention))
	return err
}
