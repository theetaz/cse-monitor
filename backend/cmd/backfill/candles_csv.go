package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

func init() {
	register("candles-csv", "import daily candles older than CSE's one-year window from CSV files (no CSE requests)", runCandlesCSV)
}

// runCandlesCSV loads longer price history than CSE publishes. CSE's chart
// endpoint stops at about one year, so multi-year charts need bars from
// another source, e.g. a broker's historical export.
//
//	backfill candles-csv -symbol JKH.N0000 -file jkh.csv
//	backfill candles-csv -dir ./history        (one SYMBOL.csv per security)
//	backfill candles-csv -dir ./history -dry-run
func runCandlesCSV(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("candles-csv", flag.ContinueOnError)
	symbol := fs.String("symbol", "", "security symbol for -file (e.g. JKH.N0000)")
	file := fs.String("file", "", "CSV file: date,open,high,low,close[,volume] or date,close[,volume]")
	dir := fs.String("dir", "", "directory of <SYMBOL>.csv files (e.g. JKH.N0000.csv)")
	dryRun := fs.Bool("dry-run", false, "parse and report without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	type job struct{ symbol, path string }
	var jobs []job
	switch {
	case *file != "" && *dir != "":
		return errors.New("use either -file or -dir")
	case *file != "":
		if strings.TrimSpace(*symbol) == "" {
			return errors.New("-symbol is required with -file")
		}
		jobs = append(jobs, job{strings.ToUpper(*symbol), *file})
	case *dir != "":
		matches, err := filepath.Glob(filepath.Join(*dir, "*.csv"))
		if err != nil {
			return err
		}
		sort.Strings(matches)
		for _, m := range matches {
			sym := strings.ToUpper(strings.TrimSuffix(filepath.Base(m), filepath.Ext(m)))
			jobs = append(jobs, job{sym, m})
		}
		if len(jobs) == 0 {
			return fmt.Errorf("no .csv files in %s", *dir)
		}
	default:
		return errors.New("-file (with -symbol) or -dir is required")
	}

	var svc *prices.Service
	if !*dryRun {
		var closeFn func()
		var err error
		svc, closeFn, err = openPricesService(ctx)
		if err != nil {
			return err
		}
		defer closeFn()
	}
	failed := 0
	for _, j := range jobs {
		f, err := os.Open(j.path)
		if err != nil {
			fmt.Printf("%-12s %v\n", j.symbol, err)
			failed++
			continue
		}
		pts, rep, err := prices.ParseCandlesCSV(f)
		_ = f.Close()
		if err != nil {
			fmt.Printf("%-12s parse error: %v\n", j.symbol, err)
			failed++
			continue
		}
		stored := 0
		if !*dryRun && len(pts) > 0 {
			if stored, err = svc.ImportCandles(ctx, j.symbol, pts); err != nil {
				fmt.Printf("%-12s store error: %v\n", j.symbol, err)
				failed++
				continue
			}
		}
		ohl := "close only"
		if rep.WithOHL {
			ohl = "OHLC"
		}
		fmt.Printf("%-12s %5d bars %s .. %s (%s, %d skipped), %d stored\n", j.symbol, len(pts), rep.First, rep.Last, ohl, rep.Skipped, stored)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d files failed", failed, len(jobs))
	}
	if !*dryRun {
		fmt.Println("run 'backfill technicals' afterwards to recompute indicators on the longer history")
	}
	return nil
}
