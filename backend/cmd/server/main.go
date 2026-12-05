package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/api"
	"github.com/theetaz/cse-monitor/backend/internal/cache"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cseClient := cse.NewClient()
	st := store.NewMarketStore(cseClient, macro.NewClient())

	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		repo, err := db.Connect(dbCtx, dbURL)
		cancel()
		if err != nil {
			log.Printf("WARNING: PostgreSQL unavailable (%v); continuing in memory-only mode", err)
		} else {
			defer repo.Close()
			st.SetRepo(repo)
			log.Println("PostgreSQL / TimescaleDB connected and migrations applied")
		}
	}

	// Reference data: security master, name resolver, dividend metrics.
	// Sync jobs (SyncSecurityMaster, SyncDividends) are run by cmd/backfill
	// or the scheduler; the server only loads what they stored.
	ref := refdata.NewService(cseClient, st.Repo())
	if err := ref.Load(ctx); err != nil {
		log.Printf("WARNING: reference data load failed: %v", err)
	}
	st.SetRefData(ref)

	// Portfolio stress tests use the research scenario engine's measured
	// presets, falling back to the built-in templates when it cannot measure.
	store.SetScenarioSource(store.NewEngineScenarioSource(st))

	if redisURL := os.Getenv("REDIS_URL"); redisURL != "" {
		rCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		rc, err := cache.Connect(rCtx, redisURL)
		cancel()
		if err != nil {
			log.Printf("WARNING: Redis unavailable (%v); continuing with in-memory cache", err)
		} else {
			defer rc.Close()
			st.SetRedis(rc)
			log.Println("Redis cache connected")
		}
	}

	log.Println("warming CSE, CBSL, and financial news snapshot...")
	st.Start(ctx)
	st.StartAlertChannels(ctx)

	sched := newScheduler(st)
	sched.Start(ctx)

	apiServer := api.NewServer(st)
	apiServer.SetScheduler(sched)
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           apiServer,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("CSE Monitor Go API listening on http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down CSE Monitor API...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
