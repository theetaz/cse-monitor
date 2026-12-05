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
)

func init() {
	register("filings-recheck", "re-run unit inference and sanity checks on stored filing facts (no PDF downloads)", runFilingsRecheck)
}

// runFilingsRecheck re-checks stored facts after the check logic changes. It makes one upstream
// request (tradeSummary, for prices, market caps and issued shares) and downloads no PDFs.
func runFilingsRecheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("filings-recheck", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated CSE symbols (default: every symbol with stored filings)")
	show := fs.Bool("show", false, "print the derived valuation (TTM EPS, NAVPS, P/E, P/B) per symbol afterwards")
	offline := fs.Bool("offline", false, "take prices from stored daily candles instead of one tradeSummary call (no upstream requests)")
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

	// Unit inference needs issued shares and market caps: one tradeSummary call (or, offline,
	// the stored closes and the security master).
	stocks, err := quoteSource(ctx, repo, cse.NewClient().WithLimiter(cse.SharedLimiter()), *offline)
	if err != nil || len(stocks) == 0 {
		return fmt.Errorf("tradeSummary is needed for issued shares and market caps: %v", err)
	}

	var symbols []string
	if *symbolsFlag != "" {
		for _, s := range strings.Split(*symbolsFlag, ",") {
			if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
				symbols = append(symbols, s)
			}
		}
	} else {
		all, err := repo.ListAllFilingFacts(ctx)
		if err != nil {
			return err
		}
		for sym := range all {
			symbols = append(symbols, sym)
		}
		sort.Strings(symbols)
	}
	quote, shares := filingQuotes(ctx, repo, stocks)
	fmt.Fprintf(os.Stderr, "filings-recheck: %d symbols, no PDF downloads\n", len(symbols))
	rep := filings.Recheck(ctx, repo, symbols, quote)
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
			if err := enc.Encode(map[string]any{"valuation": v, "price": priceOf[sym], "pe": pe, "peBasis": peWhy, "pb": pb, "pbBasis": pbWhy}); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(os.Stderr, "restart the server (or call ReloadValuations) so it re-derives valuations from the rechecked facts")
	return ctx.Err()
}

// filingQuotes returns the sanity-check reference and issued-share count per symbol, preferring
// the security master's shares in issue (it covers lines that did not trade today) over market
// cap / price from tradeSummary.
func filingQuotes(ctx context.Context, repo *db.Repo, stocks []cse.StockQuote) (func(string) filings.QuoteRef, func(string) float64) {
	var secShares map[string]float64
	if secs, err := repo.ListSecurities(ctx); err == nil {
		secShares = filings.SharesInIssueByIssuer(secs)
	} else {
		fmt.Fprintf(os.Stderr, "warning: security master unavailable (%v); using market cap / price for issued shares\n", err)
	}
	shares := func(sym string) float64 {
		if n := secShares[filings.IssuerPrefix(sym)]; n > 0 {
			return n
		}
		return filings.IssuedShares(stocks, sym)
	}
	splits, err := repo.ListShareSplits(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: share splits unavailable (%v); pre-split per-share figures are not restated\n", err)
	}
	quote := func(sym string) filings.QuoteRef {
		q := filings.QuoteRefFrom(stocks, sym)
		q.Shares = shares(sym)
		q.Splits = filings.SplitEventsFor(splits[cse.CompanyCode(sym)], "N")
		return q
	}
	return quote, shares
}
