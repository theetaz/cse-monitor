package main

import (
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// newScheduler builds the background job scheduler. Status is persisted in
// PostgreSQL (job_status, job_runs) and guarded by advisory locks when a
// database is configured; otherwise it is kept in memory and only DB-free jobs
// are registered.
//
// To add a job, append one line below, for example:
//
//	sched.MustAdd("filings", jobs.MustCron("0 17 * * 1-5"), filingsJob,
//		jobs.TradingDaysOnly(), jobs.Timeout(2*time.Hour))
//
// Schedules are cron expressions in Asia/Colombo time (or jobs.Every(d)); job
// functions have the signature func(ctx context.Context) error and should return
// jobs.Skipped("reason") when there is nothing to do. Fetch jobs must use a
// rate-limited client: cse.NewClient().WithLimiter(cse.SharedLimiter()).
func newScheduler(st *store.MarketStore) *jobs.Scheduler {
	repo := st.Repo()
	if repo == nil {
		return jobs.New(marketcal.Default(), nil, nil)
	}
	sched := jobs.New(marketcal.Default(), repo, repo)
	prices.Register(sched, prices.NewService(cse.NewClient(), repo), st.ReloadTechnicals)
	return sched
}
