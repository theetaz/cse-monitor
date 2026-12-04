package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

func init() {
	register("secmaster", "refresh the security master (official sector, board, share class, shares in issue)", runSecMaster)
}

func runSecMaster(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("secmaster", flag.ContinueOnError)
	force := fs.Bool("force", false, "re-fetch company details even if fresh")
	symbols := fs.String("symbols", "", "comma-separated symbols/company codes to fetch details for (default: all stale)")
	maxAge := fs.Duration("max-age", 7*24*time.Hour, "re-fetch company details older than this")
	dump := fs.Bool("json", false, "print the resulting security master as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, cleanup, err := newRefDataService(ctx)
	if err != nil {
		return err
	}
	defer cleanup()
	svc.DetailMaxAge = *maxAge

	rep, err := svc.SyncSecurityMasterWithOptions(ctx, refdata.SecMasterOptions{Force: *force, Symbols: splitList(*symbols)})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *dump {
		secs := svc.Securities()
		sort.Slice(secs, func(i, j int) bool { return secs[i].Symbol < secs[j].Symbol })
		return enc.Encode(map[string]any{"report": rep, "securities": secs})
	}
	return enc.Encode(rep)
}
