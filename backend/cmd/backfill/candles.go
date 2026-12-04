package main

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

func init() {
	register("candles", "fetch daily candles from CSE into daily_candles", runCandles)
}

func runCandles(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("candles", flag.ContinueOnError)
	symbols := fs.String("symbols", "ALL", "ALL or a comma-separated list (JKH,COMB or JKH.N0000)")
	days := fs.Int("days", 365, "calendar days of history (CSE serves at most about 365)")
	dryRun := fs.Bool("dry-run", false, "print the plan (request count, duration) without fetching candles")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *days > 366 {
		fmt.Printf("note: CSE's chart endpoint serves at most about one year; older history needs POST /api/v1/candles/import (CSV)\n")
	}
	svc, closeFn, err := openPricesService(ctx)
	if err != nil {
		return err
	}
	defer closeFn()

	list := strings.Split(*symbols, ",")
	interval := cse.SharedLimiter().Interval()
	if *dryRun {
		uni, err := svc.Universe(ctx)
		if err != nil {
			return err
		}
		targets, missing := prices.ResolveSymbols(uni, list)
		n := prices.EstimateRequests(len(targets))
		fmt.Printf("plan: %d symbols, period %s, %d CSE requests at one per %s, about %s (plus network latency)\n",
			len(targets), prices.PeriodForDays(*days), n, interval, (time.Duration(n) * interval).Round(time.Second))
		if len(missing) > 0 {
			fmt.Printf("unknown symbols: %s\n", strings.Join(missing, ", "))
		}
		return nil
	}

	start := time.Now()
	rep, err := svc.BackfillCandles(ctx, prices.CandleBackfillOptions{
		Symbols: list,
		Days:    *days,
		Progress: func(done, total int, sym string, rows int, perr error) {
			if perr != nil {
				fmt.Printf("[%d/%d] %s failed: %v\n", done, total, sym, perr)
				return
			}
			if done%10 == 0 || done == total || total <= 10 {
				el := time.Since(start)
				eta := time.Duration(float64(el) / float64(done) * float64(total-done))
				fmt.Printf("[%d/%d] %s %d bars (elapsed %s, eta %s)\n", done, total, sym, rows, el.Round(time.Second), eta.Round(time.Second))
			}
		},
	})
	fmt.Printf("candles: %d symbols, %d ok, %d empty, %d failed, %d rows, %d requests, %s\n",
		rep.Symbols, rep.Succeeded, rep.Empty, rep.Failed, rep.Rows, rep.Requests, rep.Duration.Round(time.Second))
	if len(rep.Missing) > 0 {
		fmt.Printf("unknown symbols: %s\n", strings.Join(rep.Missing, ", "))
	}
	for sym, msg := range rep.Failures {
		fmt.Printf("  %s: %s\n", sym, msg)
	}
	if err != nil {
		return err
	}
	if len(rep.Resolved) > 0 && len(rep.Resolved) <= 20 {
		if cov, cerr := svc.Repo.CandleCoverageFor(ctx, rep.Resolved); cerr == nil {
			for _, c := range cov {
				fmt.Printf("  stored %-12s %4d bars  %s .. %s\n", c.Symbol, c.Bars, c.First, c.Last)
			}
		}
	}
	return nil
}
