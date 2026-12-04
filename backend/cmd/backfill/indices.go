package main

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"strings"
)

func init() {
	register("indices", "fetch about one year of daily ASPI, S&P SL20 and sector index closes", runIndices)
}

func runIndices(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("indices", flag.ContinueOnError)
	codesFlag := fs.String("codes", "ALL", "ALL or a comma-separated list of index codes (ASPI,SL20,BNK,...)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, closeFn, err := openPricesService(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	var list []string
	if !strings.EqualFold(strings.TrimSpace(*codesFlag), "ALL") {
		list = strings.Split(*codesFlag, ",")
	}
	rep, err := svc.BackfillIndexHistory(ctx, list...)
	codes := make([]string, 0, len(rep.Rows))
	for c := range rep.Rows {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	for _, c := range codes {
		fmt.Printf("  %-6s %4d chart closes\n", c, rep.Rows[c])
	}
	for c, msg := range rep.Failures {
		fmt.Printf("  %s failed: %s\n", c, msg)
	}
	fmt.Printf("indices: %d indices, %d requests\n", rep.Indices, rep.Requests)
	if cov, cerr := svc.Repo.IndexCoverage(ctx); cerr == nil {
		for _, c := range cov {
			fmt.Printf("  stored %-6s %4d days  %s .. %s\n", c.Symbol, c.Bars, c.First, c.Last)
		}
	}
	return err
}
