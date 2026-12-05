package main

import (
	"context"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerResearchJobs schedules the research desk's data: the economic
// calendar (government release schedules), the factor series behind the
// scenario engine, and company registered offices for the map.
func registerResearchJobs(sched *jobs.Scheduler, st *store.MarketStore) {
	sched.MustAdd("econ-calendar", jobs.MustCron("0 7 * * 1"), func(ctx context.Context) error {
		_, err := st.SyncEconCalendar(ctx)
		return err
	}, jobs.Timeout(15*time.Minute))
	sched.MustAdd("research-factors", jobs.MustCron("45 7 * * *"), func(ctx context.Context) error {
		_, err := st.SyncResearchFactors(ctx, 800)
		if err == nil {
			st.InvalidateResearch()
		}
		return err
	}, jobs.Timeout(15*time.Minute))
	if ref := st.RefData(); ref != nil {
		sched.MustAdd("company-offices", jobs.MustCron("0 9 1 * *"), func(ctx context.Context) error {
			_, err := ref.SyncCompanyOffices(ctx, 0)
			return err
		}, jobs.Timeout(time.Hour))
	}
}
