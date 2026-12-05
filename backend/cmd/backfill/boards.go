package main

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func init() {
	register("boards", "read each company's board from its CSE profile page (one request per company) for director interlocks",
		runBoards)
}

func runBoards(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("boards", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated CSE symbols (default: every listed ordinary line)")
	maxAge := fs.Duration("max-age", 7*24*time.Hour, "skip companies read more recently than this (0 = read all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return err
	}
	defer repo.Close()
	client := cse.NewClient().WithLimiter(cse.SharedLimiter())
	var symbols []string
	if *symbolsFlag != "" {
		for _, s := range strings.Split(*symbolsFlag, ",") {
			if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
				symbols = append(symbols, s)
			}
		}
	} else if symbols, err = ordinarySymbols(ctx, client); err != nil {
		return err
	}
	rep := store.SyncBoards(ctx, repo, client, symbols, *maxAge)
	fmt.Printf("boards: %d symbols, %d read, %d members, %d skipped, %d failed\n", rep.Symbols, rep.Fetched, rep.Members, rep.Skipped, rep.Failed)
	for _, e := range rep.Errors {
		fmt.Println("  error:", e)
	}
	return nil
}
