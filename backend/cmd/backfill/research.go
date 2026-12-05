package main

import (
	"context"
	"flag"
	"log"

	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func init() {
	register("offices", "store registered office addresses from CSE company profiles (one paced request per company)", runOffices)
	register("econ-calendar", "read CBSL, DCS and PDMO release schedules into the economic calendar (about nine requests, no CSE)", runEconCalendar)
	register("research-factors", "store USD/LKR, OPR history and Brent for the scenario engine (three requests, no CSE)", runResearchFactors)
}

func runOffices(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("offices", flag.ContinueOnError)
	limit := fs.Int("limit", 5, "at most this many companies without a stored office (0 = all, about 290 requests)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, cleanup, err := newRefDataService(ctx)
	if err != nil {
		return err
	}
	defer cleanup()
	rep, err := svc.SyncCompanyOffices(ctx, *limit)
	log.Printf("offices: companies %d, stored %d, no office %d, errors %d, requests %d", rep.Companies, rep.Stored, rep.NoOffice, rep.Errors, rep.Requests)
	return err
}

func runEconCalendar(ctx context.Context, args []string) error {
	repo, err := connectRepo(ctx)
	if err != nil {
		return err
	}
	defer repo.Close()
	rep, err := store.SyncEconCalendarRepo(ctx, repo)
	for _, s := range rep.Sources {
		log.Printf("%s: %d events from %v %s", s.Source, s.Count, s.URLs, s.Err)
	}
	return err
}

func runResearchFactors(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("research-factors", flag.ContinueOnError)
	days := fs.Int("days", 800, "calendar days of USD/LKR and Brent history")
	if err := fs.Parse(args); err != nil {
		return err
	}
	repo, err := connectRepo(ctx)
	if err != nil {
		return err
	}
	defer repo.Close()
	_, err = store.SyncFactorHistory(ctx, repo, *days)
	return err
}
