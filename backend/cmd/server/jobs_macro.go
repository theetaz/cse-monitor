package main

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Job names for the market internals and external macro jobs.
const (
	jobMarketStats      = "market-stats"
	jobMarketStatsRetry = "market-stats-retry"
	jobMacroExternal    = "macro-external"
	jobMarketInternals  = "market-internals"
)

// registerMacroJobs schedules CSE daily market statistics, the external macro
// series (Brent, NCPI) and the database-only market internals recompute. CBSL
// series keep their own polite cadence (CBSL_SYNC_INTERVAL, default 6h, with
// backoff) in the store.
func registerMacroJobs(sched *jobs.Scheduler, st *store.MarketStore) {
	// One CSE request (latest two sessions) after the close, through the
	// shared CSE limiter, and a later retry in case the summary was late.
	sched.MustAdd(jobMarketStats, jobs.MustCron("35 15 * * 1-5"), st.SyncMarketStats,
		jobs.TradingDaysOnly(), jobs.Timeout(5*time.Minute),
		jobs.Description("CSE daily market statistics: foreign flow, P/E, P/B, DY, turnover (1 request)"))
	sched.MustAdd(jobMarketStatsRetry, jobs.MustCron("30 17 * * 1-5"), st.SyncMarketStats,
		jobs.TradingDaysOnly(), jobs.Timeout(5*time.Minute),
		jobs.Description("Retry of the CSE daily market statistics fetch (1 request)"))
	// Two requests a day: FRED Brent CSV and the DCS NCPI page.
	sched.MustAdd(jobMacroExternal, jobs.MustCron("30 7 * * *"), st.SyncExternalMacro,
		jobs.Timeout(5*time.Minute),
		jobs.Description("Brent spot (FRED) and NCPI (DCS) macro series (2 requests)"))
	// Database only: after candles (15:25) and technicals (15:40).
	sched.MustAdd(jobMarketInternals, jobs.MustCron("50 15 * * 1-5"), st.RecomputeMarketInternals,
		jobs.RunOnStart(), jobs.Timeout(10*time.Minute),
		jobs.Description("Recompute breadth, liquidity, volatility and rotation from stored data"))
}
