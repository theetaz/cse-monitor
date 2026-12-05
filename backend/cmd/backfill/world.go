package main

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/worldmkt"
)

func init() {
	register("world", "populate world markets, FX, commodities, food prices, tourism and trade (about 25 requests, no cse.lk)", runWorld)
}

// runWorld runs the internal/worldmkt syncs once. The first FX run fetches
// a year of CBSL TT rates and two years of FRED series; the first WEI run
// reads up to -wei-weeks past reports.
func runWorld(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("world", flag.ContinueOnError)
	only := fs.String("only", "all", "all or a comma-separated list of: fx, commodities, food, wei, trade")
	weeks := fs.Int("wei-weeks", 12, "WEI reports to read when the tourist series is empty (1 PDF each)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return err
	}
	defer repo.Close()
	svc := worldmkt.NewService(repo, nil)
	svc.WEIBackfill = *weeks
	steps := []struct {
		name string
		run  func(context.Context) error
	}{
		{"fx", svc.SyncFX},
		{"commodities", svc.SyncCommodities},
		{"food", svc.SyncFoodPrices},
		{"wei", svc.SyncWEIHighlights},
		{"trade", svc.SyncTrade},
	}
	want := map[string]bool{}
	for _, s := range strings.Split(*only, ",") {
		want[strings.TrimSpace(strings.ToLower(s))] = true
	}
	failed := 0
	for _, st := range steps {
		if !want["all"] && !want[st.name] {
			continue
		}
		if err := st.run(ctx); err != nil {
			failed++
			fmt.Printf("  %-12s FAILED: %v\n", st.name, err)
			continue
		}
		fmt.Printf("  %-12s ok\n", st.name)
	}
	if failed > 0 {
		return fmt.Errorf("%d step(s) failed", failed)
	}
	return nil
}
