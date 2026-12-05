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
)

func init() {
	register("filings", "parse recent interim filings (statements + Top-20 shareholders) into PostgreSQL",
		func(ctx context.Context, args []string) error { return runFilings(ctx, "filings", args) })
	register("shareholders", "parse only the latest interim filing per symbol (Top-20 shareholders)",
		func(ctx context.Context, args []string) error { return runFilings(ctx, "shareholders", args) })
}

func runFilings(ctx context.Context, mode string, args []string) error {
	fs := flag.NewFlagSet(mode, flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated CSE symbols (default: every listed symbol)")
	limit := fs.Int("limit", 0, "process at most this many symbols (0 = all)")
	maxDocs := fs.Int("max-docs", 0, "recent filings per symbol (default 5, env FILINGS_MAX_DOCS; ignored by shareholders)")
	force := fs.Bool("force", false, "re-parse documents already parsed by the current parser")
	annual := fs.Bool("include-annual", false, "also parse annual reports (large PDFs)")
	show := fs.Bool("show", false, "print the derived valuation (TTM EPS, NAVPS, ROE, P/E, P/B) per symbol afterwards")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	repo, err := db.Connect(cctx, dbURL)
	cancel()
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer repo.Close()

	client := cse.NewClient()
	// One tradeSummary call supplies prices and market caps for the sanity checks and, when no
	// symbols are given, the symbol universe.
	lim := filings.NewLimiter(0)
	if err := lim.Wait(ctx); err != nil {
		return err
	}
	qctx, qcancel := context.WithTimeout(ctx, 30*time.Second)
	stocks, _, err := client.TradeSummary(qctx)
	qcancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: tradeSummary failed (%v); market-cap sanity checks are disabled\n", err)
	}

	var symbols []string
	if *symbolsFlag != "" {
		for _, s := range strings.Split(*symbolsFlag, ",") {
			if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
				symbols = append(symbols, s)
			}
		}
	} else {
		if len(stocks) == 0 {
			return errors.New("no symbols given and the symbol list could not be fetched")
		}
		for _, st := range stocks {
			if filings.OrdinaryClass(st.ShareClass, st.Symbol) {
				symbols = append(symbols, st.Symbol)
			}
		}
		sort.Strings(symbols)
	}
	if *limit > 0 && len(symbols) > *limit {
		symbols = symbols[:*limit]
	}

	quote, shares := filingQuotes(ctx, repo, stocks)
	sy := filings.NewSyncer(client, repo, quote)
	sy.Limiter = lim
	sy.OnText = ownsync.PublicHoldingHook(repo) // public-holding % from the same text
	if f, ok := sy.Fetcher.(*filings.CDNFetcher); ok {
		f.Limiter = lim
	}
	opts := filings.Options{MaxDocs: *maxDocs, Force: *force, IncludeAnnual: *annual}
	fmt.Fprintf(os.Stderr, "backfill %s: %d symbols, at most one upstream request per %s\n", mode, len(symbols), lim.Interval())

	var rep filings.Report
	if mode == "shareholders" {
		rep = sy.SyncShareholders(ctx, symbols, opts)
	} else {
		rep = sy.SyncFilings(ctx, symbols, opts)
	}
	rep.Requests++ // the tradeSummary call above
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return err
	}

	if *show {
		priceOf := map[string]float64{}
		for _, st := range stocks {
			priceOf[st.Symbol] = st.Price
		}
		for _, sym := range symbols {
			facts, err := repo.ListFilingFacts(ctx, sym)
			if err != nil {
				return err
			}
			v := filings.Derive(sym, facts, shares(sym), time.Now()).ForQuote(sym, "", priceOf[sym])
			pe, peWhy := v.PE(priceOf[sym])
			pb, pbWhy := v.PB(priceOf[sym])
			out := map[string]any{"valuation": v, "price": priceOf[sym], "pe": pe, "peBasis": peWhy, "pb": pb, "pbBasis": pbWhy}
			if err := enc.Encode(out); err != nil {
				return err
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}
