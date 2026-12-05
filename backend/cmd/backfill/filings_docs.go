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
	register("filings-docs", "re-parse filings already stored (by symbol, status or URL) without listing calls", runFilingsDocs)
}

// runFilingsDocs re-parses stored filing documents with the current parser. Unlike "filings" it
// does not list each company's filings first, so the request count is exactly the number of
// documents not found in the text cache (FILINGS_TEXT_CACHE). Documents are processed oldest
// period first per symbol, so cross-period checks see the corrected earlier filings.
func runFilingsDocs(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("filings-docs", flag.ContinueOnError)
	symbolsFlag := fs.String("symbols", "", "comma-separated CSE symbols (default: every symbol with stored filings matching -status)")
	status := fs.String("status", "", "only documents with this stored status (ok, needs_review, unsupported, no_text, failed, …)")
	urls := fs.String("urls", "", "comma-separated PDF URLs (restricts the selection further)")
	latest := fs.Int("latest", 0, "only the N most recent stored documents per symbol (0 = all)")
	maxDocs := fs.Int("max", 0, "stop after this many documents (0 = no cap)")
	offline := fs.Bool("offline", false, "take prices from stored daily candles instead of one tradeSummary call")
	dry := fs.Bool("dry-run", false, "list the selected documents and exit")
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

	docs, err := selectStoredDocs(ctx, repo, splitList(*symbolsFlag), *status, splitList(*urls), *latest)
	if err != nil {
		return err
	}
	if *maxDocs > 0 && len(docs) > *maxDocs {
		docs = docs[:*maxDocs]
	}
	if *dry {
		for _, d := range docs {
			pe := ""
			if d.PeriodEnd != nil {
				pe = d.PeriodEnd.Format("2006-01-02")
			}
			fmt.Printf("%-12s %-10s %-12s %s\n", d.Symbol, pe, d.Status, d.PDFURL)
		}
		fmt.Fprintf(os.Stderr, "%d documents selected\n", len(docs))
		return nil
	}

	client := cse.NewClient().WithLimiter(cse.SharedLimiter())
	stocks, err := quoteSource(ctx, repo, client, *offline)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v; market-cap sanity checks are disabled\n", err)
	}
	quote, _ := filingQuotes(ctx, repo, stocks)
	sy := filings.NewSyncer(client, repo, quote)
	sy.OnText = ownsync.PublicHoldingHook(repo)
	fmt.Fprintf(os.Stderr, "filings-docs: %d documents, at most one upstream request per %s (text cache: %q)\n",
		len(docs), sy.Limiter.Interval(), filings.TextCacheDir())

	byStatus := map[string]int{}
	var errs []string
	for _, d := range docs {
		if ctx.Err() != nil {
			break
		}
		st, err := sy.ReparseDocument(ctx, d)
		byStatus[st]++
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s %s: %v", d.Symbol, d.PDFURL, err))
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"documents": len(docs), "byStatus": byStatus, "requests": sy.Limiter.Requests(), "errors": errs})
}

// selectStoredDocs lists stored filing documents for re-parsing, oldest period first per symbol.
func selectStoredDocs(ctx context.Context, repo *db.Repo, symbols []string, status string, urls []string, latest int) ([]db.FilingDocument, error) {
	if len(symbols) == 0 {
		all, err := repo.ListFilingDocumentsByStatus(ctx, status, 1000)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, d := range all {
			if !seen[d.Symbol] {
				seen[d.Symbol] = true
				symbols = append(symbols, d.Symbol)
			}
		}
		sort.Strings(symbols)
	}
	want := map[string]bool{}
	for _, u := range urls {
		want[u] = true
	}
	var out []db.FilingDocument
	for _, sym := range symbols {
		ds, err := repo.ListFilingDocuments(ctx, strings.ToUpper(sym))
		if err != nil {
			return nil, err
		}
		// Newest first for the -latest cut, then oldest first for processing.
		sort.SliceStable(ds, func(i, j int) bool { return docOrderKey(ds[i]) > docOrderKey(ds[j]) })
		var keep []db.FilingDocument
		for _, d := range ds {
			if status != "" && d.Status != status {
				continue
			}
			if len(want) > 0 && !want[d.PDFURL] {
				continue
			}
			keep = append(keep, d)
		}
		if latest > 0 && len(keep) > latest {
			keep = keep[:latest]
		}
		for i := len(keep) - 1; i >= 0; i-- {
			out = append(out, keep[i])
		}
	}
	return out, nil
}

func docOrderKey(d db.FilingDocument) string {
	pe := "0000-00-00"
	if d.PeriodEnd != nil {
		pe = d.PeriodEnd.Format("2006-01-02")
	}
	return pe + "|" + d.UploadedDate
}

// quoteSource returns the market data used by the filing sanity checks: one tradeSummary call,
// or (offline) the latest stored daily close of each line with the security master's shares in
// issue for market capitalisation.
func quoteSource(ctx context.Context, repo *db.Repo, client *cse.Client, offline bool) ([]cse.StockQuote, error) {
	if !offline {
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		stocks, _, err := client.TradeSummary(qctx)
		if err != nil {
			return nil, fmt.Errorf("tradeSummary failed (%v)", err)
		}
		return stocks, nil
	}
	closes, _, err := repo.LatestCloses(ctx)
	if err != nil {
		return nil, fmt.Errorf("stored closes: %w", err)
	}
	secs, err := repo.ListSecurities(ctx)
	if err != nil {
		return nil, fmt.Errorf("security master: %w", err)
	}
	var out []cse.StockQuote
	for _, s := range secs {
		c := closes[s.Symbol]
		if c <= 0 {
			continue
		}
		q := cse.StockQuote{Symbol: s.Symbol, Price: c, ShareClass: s.ShareClass}
		if s.SharesInIssue != nil {
			q.MarketCap = c * float64(*s.SharesInIssue)
		}
		out = append(out, q)
	}
	return out, nil
}
