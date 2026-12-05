package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func init() {
	register("storage", "print table and hypertable sizes, chunk counts and compression (read-only)", runStorage)
}

func runStorage(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("storage", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	top := fs.Int("top", 20, "ordinary tables to list, largest first (0 for all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	repo, err := db.Connect(cctx, url)
	if err != nil {
		return err
	}
	defer repo.Close()
	rep, err := repo.StorageReport(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	printStorageReport(rep, *top)
	return nil
}

func printStorageReport(rep db.StorageReport, top int) {
	ts := rep.Timescale
	if ts == "" {
		ts = "not installed"
	}
	fmt.Printf("database %s: %s (TimescaleDB %s)\n\n", rep.Database, humanBytes(rep.DatabaseBytes), ts)
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	if len(rep.Hypertables) > 0 {
		fmt.Fprintln(tw, "hypertable\tinterval\tchunks\tcompressed\t~rows\tsize\tbefore\tafter\tratio\tcompress after\tdrop after\t")
		for _, h := range rep.Hypertables {
			ratio := "-"
			if h.CompressionRatio > 0 {
				ratio = fmt.Sprintf("%.1fx", h.CompressionRatio)
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t\n", h.Name, h.ChunkInterval, h.Chunks, h.CompressedChunks,
				h.ApproxRows, humanBytes(h.TotalBytes), humanBytes(h.BeforeBytes), humanBytes(h.AfterBytes), ratio,
				dash(h.CompressAfter), dash(h.DropAfter))
		}
		fmt.Fprintln(tw, "\t\t\t\t\t\t\t\t\t\t\t")
	}
	fmt.Fprintln(tw, "table\t~rows\tsize\tindexes\t")
	for i, t := range rep.Tables {
		if top > 0 && i >= top {
			fmt.Fprintf(tw, "(%d more)\t\t\t\t\n", len(rep.Tables)-top)
			break
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t\n", t.Name, t.ApproxRows, humanBytes(t.TotalBytes), humanBytes(t.IndexBytes))
	}
	tw.Flush()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
