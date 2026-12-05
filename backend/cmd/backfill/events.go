package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func init() {
	register("events", "read CSE corporate event notices (rights, splits, bonus, AGM/EGM, listings) for the calendar",
		runEvents)
}

func runEvents(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("events", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated symbols: read the event notices in these companies' announcement history")
	all := fs.Bool("all", false, "every listed company (one announcement list per company plus one request per new notice)")
	limit := fs.Int("limit", 0, "with -all, process at most this many companies")
	since := fs.String("since", time.Now().AddDate(-1, 0, 0).Format("2006-01-02"),
		"with -symbols or -all, only notices announced on or after this date (YYYY-MM-DD)")
	maxRequests := fs.Int("max", 200, "at most this many notice detail requests (0 = no limit)")
	reextract := fs.Bool("reextract", false, "re-run date extraction over stored payloads only (no requests)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer repo.Close()
	ref, cleanup, err := newRefDataService(ctx)
	if err != nil {
		return fmt.Errorf("reference data: %w", err)
	}
	defer cleanup()
	base := cse.NewClient()
	st := store.NewMarketStore(base, nil)
	st.SetRepo(repo)
	st.SetRefData(ref)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	if *reextract {
		n, rows, err := st.ReextractEventNotices(ctx)
		if err != nil {
			return err
		}
		return enc.Encode(map[string]int{"notices": n, "events": rows, "requests": 0})
	}

	client := base.WithLimiter(cse.SharedLimiter())
	symbols := splitList(*symbolsFlag)
	requests := 0
	if *all {
		if symbols, err = ordinarySymbols(ctx, client); err != nil {
			return fmt.Errorf("list symbols: %w", err)
		}
		requests++
		if *limit > 0 && len(symbols) > *limit {
			symbols = symbols[:*limit]
		}
	}
	var refs []store.EventNoticeRef
	if len(symbols) == 0 {
		// Market-wide wire: one request.
		actx, cancel := context.WithTimeout(ctx, 30*time.Second)
		annc, err := client.ApprovedAnnouncements(actx)
		cancel()
		if err != nil {
			return fmt.Errorf("approved announcements: %w", err)
		}
		requests++
		refs = store.EventNoticeRefs(annc)
	} else {
		for _, sym := range symbols {
			if ctx.Err() != nil {
				break
			}
			rs, err := st.CompanyEventNoticeRefs(ctx, strings.ToUpper(sym))
			requests++
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: list announcements: %v\n", sym, err)
				continue
			}
			for _, r := range rs {
				if r.DateISO == "" || r.DateISO >= *since {
					refs = append(refs, r)
				}
			}
		}
	}
	fmt.Fprintf(os.Stderr, "backfill events: %d event notices, at most %d detail requests, one upstream request per %s\n",
		len(refs), *maxRequests, cse.SharedLimiter().Interval())
	rep := st.SyncEventNotices(ctx, refs, *maxRequests)
	out := map[string]any{"report": rep, "listRequests": requests, "totalRequests": requests + rep.Requests}
	if err := enc.Encode(out); err != nil {
		return err
	}
	return ctx.Err()
}
