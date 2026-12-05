package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// cse_financials: financial series, ratios and valuation models derived from parsed CSE filings.
// It reads the same PostgreSQL database as the API server (DATABASE_URL).

var financialsTool = map[string]any{
	"name": "cse_financials",
	"description": "Financial statements and valuation for one CSE stock, derived from its parsed quarterly filings: " +
		"quarterly, TTM and fiscal-year series (revenue, gross/operating profit, PBT, PAT, EPS, NAVPS, ROE, ROA, cash flow, FCF) " +
		"with YoY/QoQ change; the ratio library (corporate, bank or insurer set by official sector); DuPont; dividend history; " +
		"and, with section=valuation or all, sector-median snapshot, Graham number, DCF scenarios on the CBSL risk-free rate and " +
		"heuristic consistency metrics. Missing inputs are null with a reason. Needs DATABASE_URL.",
	"inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"symbol":  map[string]any{"type": "string", "description": "CSE symbol, e.g. JKH.N0000"},
			"section": map[string]any{"type": "string", "description": "financials, valuation or all (default all)"},
		},
		"required": []string{"symbol"},
	},
}

var financialsSetup struct {
	once sync.Once
	err  error
}

// ensureFinancialsData connects the database and reference data once.
func ensureFinancialsData(ctx context.Context, st *store.MarketStore) error {
	financialsSetup.once.Do(func() {
		if st.Repo() != nil {
			return
		}
		url := os.Getenv("DATABASE_URL")
		if url == "" {
			financialsSetup.err = store.ErrNoDatabase
			return
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		repo, err := db.Connect(cctx, url)
		if err != nil {
			financialsSetup.err = fmt.Errorf("connect database: %w", err)
			return
		}
		st.SetRepo(repo)
		ref := refdata.NewService(cse.NewClient(), repo)
		if err := ref.Load(ctx); err != nil {
			log.Printf("reference data load: %v", err)
		}
		st.SetRefData(ref)
	})
	return financialsSetup.err
}

// callFinancials serves the cse_financials tool.
func callFinancials(ctx context.Context, st *store.MarketStore, args map[string]any) (any, error) {
	sym, _ := args["symbol"].(string)
	sym = strings.ToUpper(strings.TrimSpace(sym))
	if sym == "" {
		return nil, errors.New("symbol is required")
	}
	section, _ := args["section"].(string)
	section = strings.ToLower(strings.TrimSpace(section))
	if section == "" {
		section = "all"
	}
	if section != "all" && section != "financials" && section != "valuation" {
		return nil, fmt.Errorf("section must be financials, valuation or all")
	}
	if err := ensureFinancialsData(ctx, st); err != nil {
		return nil, err
	}
	if len(st.Stocks()) == 0 {
		_ = st.RefreshAll(ctx) // prices for the valuation ratios
	}
	out := map[string]any{"symbol": sym}
	if section == "valuation" || section == "all" {
		if !st.Yields().Available {
			_ = st.SyncCBSL(ctx) // CBSL risk-free rate
		}
		v, err := st.ValuationFor(ctx, sym)
		if err != nil {
			return nil, err
		}
		out["valuation"] = v
	}
	if section == "financials" || section == "all" {
		f, err := st.FinancialsFor(ctx, sym)
		if err != nil {
			return nil, err
		}
		out["financials"] = f
	}
	return out, nil
}
