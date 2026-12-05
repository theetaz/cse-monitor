package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

func init() {
	register("foreign", "collect foreign holding from the CSE daily reports still listed (1 request + 1 PDF per new report), or ingest a local report", runForeign)
}

// runForeign runs the daily foreign-holding collector once, or ingests a
// report already on disk (-pdf or -text) for the date given with -date.
func runForeign(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("foreign", flag.ContinueOnError)
	pdfPath := fs.String("pdf", "", "ingest this local report PDF instead of fetching")
	textPath := fs.String("text", "", "ingest this pdftotext -layout output instead of fetching")
	date := fs.String("date", "", "report date (YYYY-MM-DD) for -pdf or -text")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return err
	}
	defer repo.Close()
	svc := foreign.NewService(cse.NewClient().WithLimiter(cse.SharedLimiter()), repo, marketcal.Default())

	if *pdfPath != "" || *textPath != "" {
		var text string
		src := *textPath
		if *pdfPath != "" {
			src = *pdfPath
			raw, err := os.ReadFile(*pdfPath)
			if err != nil {
				return err
			}
			if text, err = foreign.PDFToText(ctx, raw); err != nil {
				return err
			}
		} else {
			raw, err := os.ReadFile(*textPath)
			if err != nil {
				return err
			}
			text = string(raw)
		}
		rec := foreign.ReportRecord{SourcePath: "local/" + filepath.Base(src), ReportDate: strings.TrimSpace(*date), URL: "file://" + filepath.Base(src)}
		out, err := svc.Ingest(ctx, rec, text)
		if err != nil {
			return err
		}
		printReport(out)
		return nil
	}

	res, err := svc.Collect(ctx)
	if res != nil {
		fmt.Printf("expected report %s; %d listed; %d request(s); %d downloaded\n", res.Expected, res.Listed, res.Requests, res.Downloaded)
		if res.Note != "" {
			fmt.Println(res.Note)
		}
		for _, r := range res.Reports {
			printReport(r)
		}
	}
	return err
}

func printReport(r foreign.ReportRecord) {
	fmt.Printf("  %s %-6s parsed=%d matched=%d incomplete=%d unmatched=%d bytes=%d %s\n", r.ReportDate, r.Status,
		r.RowsParsed, r.RowsMatched, r.RowsSkipped, len(r.Unmatched), r.Bytes, r.Error)
	for _, u := range r.Unmatched {
		fmt.Println("    unmatched:", u)
	}
	if os.Getenv("FOREIGN_JSON") != "" {
		b, _ := json.MarshalIndent(r, "  ", "  ")
		fmt.Println(string(b))
	}
}
