package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

func init() {
	register("dividends", "fetch dividend history from CSE announcement details and recompute TTM DPS", runDividends)
}

func runDividends(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dividends", flag.ContinueOnError)
	symbols := fs.String("symbols", "", "comma-separated symbols or company codes, e.g. JKH,COMB")
	all := fs.Bool("all", false, "sync every active ordinary-share company in the security master")
	since := fs.String("since", "", "skip notices before this date (YYYY-MM-DD; default 5 years ago)")
	skipLegacy := fs.Bool("skip-legacy", false, "skip pre-2019 announcements")
	refetch := fs.Bool("refetch", false, "re-request details already fetched")
	recomputeOnly := fs.Bool("recompute-only", false, "only recompute TTM metrics from stored history (no upstream requests)")
	rebuild := fs.Bool("rebuild", false, "re-merge stored notices into history and recompute metrics (no upstream requests)")
	printOut := fs.Bool("print", false, "print parsed history and TTM metrics for the synced symbols")
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, cleanup, err := newRefDataService(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	if *rebuild {
		n, err := svc.RebuildDividendHistory(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("rebuilt dividend history for %d companies\n", n)
		return nil
	}
	if *recomputeOnly {
		n, err := svc.RecomputeDividendMetrics(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("recomputed TTM dividend metrics for %d securities\n", n)
		return nil
	}

	list := splitList(*symbols)
	if len(list) == 0 && !*all {
		return errors.New("pass -symbols JKH,COMB or -all")
	}
	if *all && len(list) > 0 {
		return errors.New("use either -symbols or -all")
	}
	opts := refdata.DividendSyncOptions{SkipLegacy: *skipLegacy, Refetch: *refetch, All: *all}
	if *since != "" {
		t, err := time.Parse("2006-01-02", *since)
		if err != nil {
			return fmt.Errorf("-since: %w", err)
		}
		opts.Since = t
	}

	rep, err := svc.SyncDividendsWithOptions(ctx, list, opts)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *printOut {
		type out struct {
			Symbol  string               `json:"symbol"`
			Metrics *cse.DividendMetrics `json:"metrics,omitempty"`
			History []cse.DividendEvent  `json:"history"`
		}
		var rows []out
		for _, sym := range list {
			sec, ok := svc.Security(sym)
			full := sym
			if ok {
				full = sec.Symbol
			}
			h, err := svc.DividendHistory(ctx, full)
			if err != nil {
				return err
			}
			row := out{Symbol: full, History: h}
			if m, ok := svc.DividendMetrics(full); ok {
				row.Metrics = &m
			}
			rows = append(rows, row)
		}
		if err := enc.Encode(rows); err != nil {
			return err
		}
	}
	if err := enc.Encode(rep); err != nil {
		return err
	}
	if len(rep.FailedCompanies) > 0 {
		return fmt.Errorf("%d companies failed; rerun to retry", len(rep.FailedCompanies))
	}
	return nil
}
