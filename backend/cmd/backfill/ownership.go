package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/holders/ownsync"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func init() {
	register("ownership", "walk each company's quarterly filings for older top-20 tables and public-holding %",
		runOwnership)
	register("dealings", "read CSE director dealing notices (market wire, or every notice of given companies)",
		runDealings)
}

func connectRepo(ctx context.Context) (*db.Repo, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return db.Connect(cctx, dbURL)
}

// ordinarySymbols lists the voting ordinary lines from one tradeSummary call.
func ordinarySymbols(ctx context.Context, client *cse.Client) ([]string, error) {
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stocks, _, err := client.TradeSummary(qctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, st := range stocks {
		if filings.OrdinaryClass(st.ShareClass, st.Symbol) {
			out = append(out, st.Symbol)
		}
	}
	sort.Strings(out)
	return out, nil
}

func runOwnership(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("ownership", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated CSE symbols (default: every listed ordinary line)")
	limit := fs.Int("limit", 0, "process at most this many symbols (0 = all)")
	maxDocs := fs.Int("max-docs", 8, "recent interim filings per symbol (8 = two years)")
	force := fs.Bool("force", false, "re-read filings already read by this backfill")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer repo.Close()
	client := cse.NewClient().WithLimiter(cse.SharedLimiter())

	symbols := splitList(*symbolsFlag)
	for i := range symbols {
		symbols[i] = strings.ToUpper(symbols[i])
	}
	extra := 0
	if len(symbols) == 0 {
		if symbols, err = ordinarySymbols(ctx, client); err != nil {
			return fmt.Errorf("list symbols: %w", err)
		}
		extra = 1
	}
	if *limit > 0 && len(symbols) > *limit {
		symbols = symbols[:*limit]
	}
	fmt.Fprintf(os.Stderr, "backfill ownership: %d symbols, up to %d filings each, one upstream request per %s\n",
		len(symbols), *maxDocs, cse.SharedLimiter().Interval())
	rep := ownsync.New(client, repo).Run(ctx, symbols, ownsync.Options{MaxDocs: *maxDocs, Force: *force})
	rep.Requests += extra
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return err
	}
	return ctx.Err()
}

func runDealings(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dealings", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated symbols: read every structured dealing notice of these companies")
	all := fs.Bool("all", false, "every listed company (one announcement list per company plus one request per notice)")
	limit := fs.Int("limit", 0, "with -all, process at most this many companies")
	since := fs.String("since", time.Now().AddDate(-2, 0, 0).Format("2006-01-02"),
		"with -symbols or -all, only notices announced on or after this date (YYYY-MM-DD)")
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

	var notices []store.DealingNotice
	if len(symbols) == 0 {
		// Market-wide wire: one request.
		actx, cancel := context.WithTimeout(ctx, 30*time.Second)
		annc, err := client.ApprovedAnnouncements(actx)
		cancel()
		if err != nil {
			return fmt.Errorf("approved announcements: %w", err)
		}
		requests++
		for _, a := range annc {
			if cse.IsDirectorDealing(a.Category) && a.AnnouncementID > 0 {
				notices = append(notices, store.DealingNotice{AnnouncementID: a.AnnouncementID, Company: a.Company, DateISO: a.DateISO})
			}
		}
	} else {
		for _, sym := range symbols {
			if ctx.Err() != nil {
				break
			}
			ns, err := st.CompanyDealingNotices(ctx, strings.ToUpper(sym))
			requests++
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: list announcements: %v\n", sym, err)
				continue
			}
			for _, n := range ns {
				if n.DateISO == "" || n.DateISO >= *since {
					notices = append(notices, n)
				}
			}
		}
	}
	fmt.Fprintf(os.Stderr, "backfill dealings: %d director dealing notices, one upstream request per %s\n",
		len(notices), cse.SharedLimiter().Interval())
	rep := st.SyncDirectorDealings(ctx, notices)
	rep.Requests += requests
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return err
	}
	return ctx.Err()
}
