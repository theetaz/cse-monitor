package main

import (
	"context"
	"fmt"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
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

	// Reference data: security master and dividends run after the close on
	// weekdays; a full dividend sweep catches anything the daily run missed.
	if ref := st.RefData(); ref != nil {
		sched.MustAdd("refdata-secmaster", jobs.MustCron("0 18 * * 1-5"), ref.SyncSecurityMaster,
			jobs.Timeout(time.Hour))
		sched.MustAdd("dividends-recent", jobs.MustCron("15 18 * * 1-5"), func(ctx context.Context) error {
			annc, _ := st.Announcements()
			return ref.SyncDividends(ctx, ref.DividendSymbolsFromAnnouncements(annc))
		}, jobs.Timeout(time.Hour))
		sched.MustAdd("dividends-full", jobs.MustCron("0 8 * * 0"), ref.SyncAllDividends,
			jobs.Timeout(4*time.Hour))
	}

	// Filings: parse new interim filings (statements and top-20 shareholders)
	// for every listed symbol after the reference-data jobs. Filings already
	// parsed with the current parser version are skipped.
	sched.MustAdd("filings", jobs.MustCron("0 19 * * 1-5"), func(ctx context.Context) error {
		rep := st.SyncFilings(ctx, nil, filings.Options{})
		if rep.Symbols == 0 && len(rep.Errors) > 0 {
			return fmt.Errorf("filings sync: %s", rep.Errors[0])
		}
		return nil
	}, jobs.Timeout(4*time.Hour))
	// Director dealings: read the announcements wire every two hours during the
	// trading day and parse new "Dealings by Directors" notices.
	sched.MustAdd("director-dealings", jobs.MustCron("0 10-18/2 * * 1-5"), st.DirectorDealingsJob, jobs.Timeout(20*time.Minute))
	registerMacroJobs(sched, st)
	registerResearchJobs(sched, st)
	registerExtrasJobs(sched, st)
	registerForeignJobs(sched, st)
	// Paper orders: fill resting orders on the latest quotes every minute of
	// the session; company boards (director interlocks) are read weekly.
	sched.MustAdd("paper-orders", jobs.MustCron("* 9-14 * * 1-5"), st.PaperOrdersJob, jobs.TradingDaysOnly(), jobs.Timeout(time.Minute))
	sched.MustAdd("company-boards", jobs.MustCron("30 8 * * 0"), st.CompanyBoardsJob, jobs.Timeout(2*time.Hour))
	// Calendar notices: new rights, sub-division, bonus, AGM/EGM, listing and debenture notices.
	sched.MustAdd("calendar-notices", jobs.MustCron("30 10-18/2 * * 1-5"), st.CalendarNoticesJob, jobs.Timeout(30*time.Minute))
	// AI briefs: per-user morning brief (05:00-09:25) and news digest (14:35-21:00) when due.
	sched.MustAdd("ai-briefs", jobs.MustCron("*/5 5-21 * * 1-5"), st.BriefsJob, jobs.TradingDaysOnly(), jobs.Timeout(20*time.Minute))
	// End-of-day scanner rules and workflows scheduled "after close": database
	// only, after candles (15:25) and technicals (15:40); 0 requests.
	sched.MustAdd("eod-scans", jobs.MustCron("0 16 * * 1-5"), st.EODScansJob, jobs.TradingDaysOnly(), jobs.Timeout(30*time.Minute),
		jobs.Description("Run after-close scanner rules and workflows on stored daily bars (0 requests)"))
	return sched
}
