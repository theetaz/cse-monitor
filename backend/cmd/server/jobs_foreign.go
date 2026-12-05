package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Job names for the daily foreign-holding collector (gap analysis O3).
const (
	jobForeignHoldings = "foreign-holdings"
	jobForeignCatchUp  = "foreign-holdings-catchup"
)

// registerForeignJobs schedules the CSE Daily Market Movements collector.
// CSE uploads the report at about 16:30-17:15 and lists only the latest few,
// with no archive, so the evening job retries every 30 minutes until 20:30 and
// a catch-up job runs at start-up and every morning. A run makes no request
// when the expected report is stored, otherwise one cseDailyNew request plus
// one PDF download (about 25 MB) per listed report not stored yet, all through
// the shared CSE limiter.
func registerForeignJobs(sched *jobs.Scheduler, st *store.MarketStore) {
	repo := st.Repo()
	if repo == nil {
		return
	}
	cal := marketcal.Default()
	svc := foreign.NewService(cse.NewClient().WithLimiter(cse.SharedLimiter()), repo, cal)
	var mu sync.Mutex // the two jobs share one collector
	run := func(ctx context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		res, err := svc.Collect(ctx)
		if res != nil && len(res.Reports) > 0 {
			if rerr := st.RefreshOwnership(ctx); rerr != nil {
				log.Printf("foreign: refresh ownership: %v", rerr)
			}
			st.InvalidateScreener()
		}
		switch {
		case errors.Is(err, foreign.ErrNotPublished):
			return jobs.Skipped(fmt.Sprintf("report for %s not listed yet (%d stored this run)", res.Expected, len(res.Reports)))
		case err != nil:
			return err
		case res.Requests == 0:
			return jobs.Skipped(res.Note)
		}
		return nil
	}
	sched.MustAdd(jobForeignHoldings, jobs.MustCron("*/30 17-20 * * 1-5"), run,
		jobs.TradingDaysOnly(), jobs.Timeout(40*time.Minute),
		jobs.Description("Foreign holding per security from the CSE daily report (1 list request + 1 PDF per new report)"))
	sched.MustAdd(jobForeignCatchUp, jobs.MustCron("45 8 * * *"), run,
		jobs.RunOnStart(), jobs.Timeout(60*time.Minute),
		jobs.Description("Store any listed CSE daily report not collected yet (no request when up to date)"))
}
