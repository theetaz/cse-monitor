package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

// openPricesService connects to DATABASE_URL (applying migrations) and returns a
// prices service whose CSE client is rate limited by CSE_RATE_LIMIT_RPS.
func openPricesService(ctx context.Context) (*prices.Service, func(), error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, nil, errors.New("DATABASE_URL is required")
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	repo, err := db.Connect(cctx, url)
	if err != nil {
		return nil, nil, err
	}
	return prices.NewService(cse.NewClient(), repo), repo.Close, nil
}
