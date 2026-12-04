package store

import (
	"context"
	"log"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

var dividendAmtRe = regexp.MustCompile(`(?i)(?:rs\.?|lkr)\s*([0-9]+(?:\.[0-9]+)?)`)

// ParseDividendPerShare extracts a per-share cash dividend in LKR from CSE announcement remarks.
func ParseDividendPerShare(remarks string) (float64, bool) {
	m := dividendAmtRe.FindStringSubmatch(remarks)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 || v > 5000 {
		return 0, false
	}
	return v, true
}

// loadFundamentalsFromDB warms the in-memory fundamentals map from PostgreSQL on startup.
func (s *MarketStore) loadFundamentalsFromDB(ctx context.Context) {
	if s.repo == nil {
		return
	}
	recs, err := s.repo.ListLatestFundamentals(ctx)
	if err != nil {
		log.Printf("loadFundamentalsFromDB: %v", err)
		return
	}
	s.fundMu.Lock()
	for k, v := range recs {
		s.fundBySymbol[k] = v
	}
	s.fundMu.Unlock()
	if len(recs) > 0 {
		log.Printf("loaded %d cached fundamental records from PostgreSQL", len(recs))
	}
}

// SyncFundamentals scans recent trailing-12-month cash dividends for top liquid CSE stocks and
// persists the TTM dividend per share to PostgreSQL. Filing PDFs are parsed by SyncFilings.
func (s *MarketStore) SyncFundamentals(ctx context.Context, limit int) int {
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	stocks := s.Stocks()
	if len(stocks) == 0 {
		return 0
	}
	sort.Slice(stocks, func(i, j int) bool {
		return (stocks[i].Turnover*40 + stocks[i].MarketCap) > (stocks[j].Turnover*40 + stocks[j].MarketCap)
	})
	if len(stocks) > limit {
		stocks = stocks[:limit]
	}

	cutoff := time.Now().AddDate(-1, 0, 0).Format("2006-01-02")
	updated := 0

	for _, st := range stocks {
		select {
		case <-ctx.Done():
			return updated
		default:
		}

		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		annc, err := s.cseClient.CompanyAnnouncements(reqCtx, st.Symbol)
		cancel()
		if err != nil {
			continue
		}

		// Sum cash dividends declared within the past 12 months.
		ttmDiv := 0.0
		divChecked := 0
		for _, a := range annc {
			if a.DateISO != "" && a.DateISO < cutoff {
				break
			}
			if !strings.Contains(strings.ToUpper(a.Category), "DIVIDEND") || a.AnnouncementID <= 0 {
				continue
			}
			if divChecked >= 4 {
				break
			}
			dCtx, dCancel := context.WithTimeout(ctx, 8*time.Second)
			det, err := s.cseClient.AnnouncementByID(dCtx, a.AnnouncementID)
			dCancel()
			divChecked++
			if err == nil && det != nil {
				if amt, ok := ParseDividendPerShare(det.Remarks); ok {
					ttmDiv += amt
				}
			}
		}

		// EPS, NAV per share and ROE are no longer taken from a single filing here: they are
		// derived from stored filing facts (store/valuations.go, filled by SyncFilings).
		var periodLabel string
		s.fundMu.RLock()
		existing, hasExisting := s.fundBySymbol[strings.ToUpper(st.Symbol)]
		s.fundMu.RUnlock()
		if hasExisting {
			periodLabel = existing.PeriodLabel
		}

		if ttmDiv == 0 {
			continue
		}

		var divPtr *float64
		if ttmDiv > 0 {
			rounded := math.Round(ttmDiv*100) / 100
			divPtr = &rounded
		}
		if periodLabel == "" {
			periodLabel = "TTM Dividends & Filings (" + time.Now().Format("2006-01") + ")"
		}

		rec := db.FundamentalRecord{
			Symbol:           strings.ToUpper(st.Symbol),
			PeriodLabel:      periodLabel,
			DividendPerShare: divPtr,
			UpdatedAt:        time.Now().UTC(),
		}

		if s.repo != nil {
			pCtx, pCancel := context.WithTimeout(ctx, 5*time.Second)
			_ = s.repo.UpsertFundamental(pCtx, rec)
			pCancel()
		}

		s.fundMu.Lock()
		s.fundBySymbol[strings.ToUpper(st.Symbol)] = rec
		s.fundMu.Unlock()
		updated++

		select {
		case <-ctx.Done():
			return updated
		case <-time.After(250 * time.Millisecond):
		}
	}

	log.Printf("fundamentals sync complete: enriched %d CSE stocks with TTM dividends / ratios", updated)
	return updated
}

// RecordFundamental updates both PostgreSQL and the in-memory fundamentals cache immediately.
func (s *MarketStore) RecordFundamental(ctx context.Context, rec db.FundamentalRecord) {
	if s.repo != nil {
		_ = s.repo.UpsertFundamental(ctx, rec)
	}
	s.fundMu.Lock()
	prev := s.fundBySymbol[strings.ToUpper(rec.Symbol)]
	if rec.DividendPerShare == nil && prev.DividendPerShare != nil {
		rec.DividendPerShare = prev.DividendPerShare
	}
	s.fundBySymbol[strings.ToUpper(rec.Symbol)] = rec
	s.fundMu.Unlock()
}
