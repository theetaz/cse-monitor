package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

// newRefDataService connects to PostgreSQL when DATABASE_URL is set (memory
// only otherwise) and returns a loaded reference-data service.
func newRefDataService(ctx context.Context) (*refdata.Service, func(), error) {
	var repo *db.Repo
	cleanup := func() {}
	if url := strings.TrimSpace(os.Getenv("DATABASE_URL")); url != "" {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		r, err := db.Connect(cctx, url)
		cancel()
		if err != nil {
			return nil, cleanup, err
		}
		repo = r
		cleanup = r.Close
	} else {
		log.Printf("DATABASE_URL not set: running in memory, nothing will be persisted")
	}
	svc := refdata.NewService(cse.NewClient(), repo)
	if err := svc.Load(ctx); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	log.Printf("upstream rate limit: one request every %s (%s)", cse.NewPacerFromEnv().Interval(), cse.RateLimitEnvVar)
	return svc, cleanup, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
