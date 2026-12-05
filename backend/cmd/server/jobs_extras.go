package main

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/worldmkt"
)

// Job names for the world markets, food, tourism and trade sources (roadmap 4.4).
const (
	jobWorldFX          = "world-fx"
	jobWorldCommodities = "world-commodities"
	jobFoodPrices       = "food-prices"
	jobWEIHighlights    = "wei-highlights"
	jobTradePartners    = "trade-partners"
)

// registerExtrasJobs schedules the lawful public sources of internal/worldmkt.
// Every fetch goes through the worldmkt per-host limiter
// (WORLDMKT_MIN_REQUEST_INTERVAL_MS, default 2000 ms). None touches cse.lk.
func registerExtrasJobs(sched *jobs.Scheduler, st *store.MarketStore) {
	repo := st.Repo()
	if repo == nil {
		return
	}
	svc := worldmkt.NewService(repo, nil)
	// FRED publishes US closes overnight and CBSL its TT rates in the
	// morning: one CBSL request and seven FRED CSV requests, Tue-Sat.
	sched.MustAdd(jobWorldFX, jobs.MustCron("15 9 * * 2-6"), svc.SyncFX,
		jobs.Timeout(10*time.Minute),
		jobs.Description("CBSL TT rates (9 currencies), FRED world indices and INR, derived INR/LKR (8 requests)"))
	// The Pink Sheet is updated on the second business day of the month.
	sched.MustAdd(jobWorldCommodities, jobs.MustCron("30 9 * * 0"), svc.SyncCommodities,
		jobs.Timeout(10*time.Minute),
		jobs.Description("World Bank Pink Sheet monthly commodity prices (2 requests, about 600 KB)"))
	sched.MustAdd(jobFoodPrices, jobs.MustCron("0 10 6 * *"), svc.SyncFoodPrices,
		jobs.Timeout(15*time.Minute),
		jobs.Description("WFP Colombo retail food prices from HDX (2 requests, about 5 MB)"))
	// The WEI is published on Friday evenings.
	sched.MustAdd(jobWEIHighlights, jobs.MustCron("0 10 * * 6"), svc.SyncWEIHighlights,
		jobs.Timeout(15*time.Minute),
		jobs.Description("Tourist arrivals and CCPI food inflation from the CBSL WEI highlights (2 requests)"))
	sched.MustAdd(jobTradePartners, jobs.MustCron("0 11 8 * *"), svc.SyncTrade,
		jobs.Timeout(15*time.Minute),
		jobs.Description("Sri Lanka trade by partner and HS chapter from UN Comtrade (up to 11 requests)"))
}
