package prices

import (
	"context"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
)

// Job names registered by Register.
const (
	JobIndexEOD       = "index-eod"
	JobCandlesDaily   = "candles-daily"
	JobTechnicals     = "technicals"
	JobCandlesWeekly  = "candles-reconcile"
	JobIndicesRefresh = "index-history-refresh"
)

// Register adds the price-history jobs to the scheduler. afterTechnicals (may be
// nil) runs after indicators are recomputed, e.g. to reload the API's cache.
//
// Schedule (Asia/Colombo; the session closes at 14:30):
//
//	index-eod              15:20 trading days   1 request  (allSectors)
//	candles-daily          15:25 trading days   1 request  (tradeSummary)
//	technicals             15:40 trading days   0 requests (database only; also at startup)
//	candles-reconcile      Sat 06:00            ~290 requests (last 31 days, every security)
//	index-history-refresh  Sat 06:40            ~23 requests (1Y closes for all indices)
func Register(sched *jobs.Scheduler, svc *Service, afterTechnicals func(context.Context) error) {
	sched.MustAdd(JobIndexEOD, jobs.MustCron("20 15 * * 1-5"), svc.RecordIndexEOD,
		jobs.TradingDaysOnly(), jobs.Timeout(5*time.Minute),
		jobs.Description("Store closing values of ASPI, S&P SL20 and sector indices"))
	sched.MustAdd(JobCandlesDaily, jobs.MustCron("25 15 * * 1-5"), svc.AppendDailyCandles,
		jobs.TradingDaysOnly(), jobs.Timeout(5*time.Minute),
		jobs.Description("Append today's OHLCV candle for every security that traded"))
	sched.MustAdd(JobTechnicals, jobs.MustCron("40 15 * * 1-5"), func(ctx context.Context) error {
		if _, err := svc.RecomputeTechnicals(ctx); err != nil {
			return err
		}
		if afterTechnicals != nil {
			return afterTechnicals(ctx)
		}
		return nil
	}, jobs.TradingDaysOnly(), jobs.RunOnStart(), jobs.Timeout(15*time.Minute),
		jobs.Description("Recompute RSI, SMA, MACD, ATR and returns from stored daily candles"))
	sched.MustAdd(JobCandlesWeekly, jobs.MustCron("0 6 * * 6"), svc.ReconcileCandles,
		jobs.Timeout(45*time.Minute),
		jobs.Description("Re-fetch the last 31 days of bars for every security to fill gaps"))
	sched.MustAdd(JobIndicesRefresh, jobs.MustCron("40 6 * * 6"), func(ctx context.Context) error {
		_, err := svc.BackfillIndexHistory(ctx)
		return err
	}, jobs.Timeout(15*time.Minute),
		jobs.Description("Refresh one year of daily index closes from CSE charts"))
}
