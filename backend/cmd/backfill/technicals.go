package main

import (
	"context"
	"flag"
	"fmt"
)

func init() {
	register("technicals", "recompute indicators for every symbol from stored candles (no upstream requests)", runTechnicals)
}

func runTechnicals(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("technicals", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, closeFn, err := openPricesService(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	n, err := svc.RecomputeTechnicals(ctx)
	fmt.Printf("technicals: %d symbols\n", n)
	return err
}
