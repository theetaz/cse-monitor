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
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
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

// MaxFundamentalsSyncLimit is the largest batch one fundamentals sync accepts.
// Larger requests are capped here; they used to be silently reset to 20.
const MaxFundamentalsSyncLimit = 60

func clampSyncLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	return min(limit, MaxFundamentalsSyncLimit)
}

// SyncFundamentals scans recent trailing-12-month cash dividends and latest quarterly PDFs
// for top liquid CSE stocks, persisting extracted EPS, NAV, and TTM Dividend/Share to PostgreSQL.
func (s *MarketStore) SyncFundamentals(ctx context.Context, limit int) int {
	limit = clampSyncLimit(limit)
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

		// Try extracting EPS / NAV from the most recent quarterly filing if not already extracted.
		var epsPtr, navPtr *float64
		var periodLabel, pdfURL, summary string
		s.fundMu.RLock()
		existing, hasExisting := s.fundBySymbol[strings.ToUpper(st.Symbol)]
		s.fundMu.RUnlock()
		if hasExisting {
			epsPtr = existing.EPSTTM
			navPtr = existing.NAVPerShare
			periodLabel = existing.PeriodLabel
			pdfURL = existing.SourcePDFURL
			summary = existing.Summary
		}

		needShareholders := false
		if s.repo != nil {
			sCtx, sCancel := context.WithTimeout(ctx, 4*time.Second)
			existingSh, _ := s.repo.ListShareholders(sCtx, st.Symbol)
			sCancel()
			needShareholders = len(existingSh) == 0
		}

		if epsPtr == nil || navPtr == nil || needShareholders {
			fCtx, fCancel := context.WithTimeout(ctx, 12*time.Second)
			fins, err := s.cseClient.CompanyFinancials(fCtx, st.Symbol)
			fCancel()
			if err == nil && len(fins) > 0 {
				target := fins[0]
				pCtx, pCancel := context.WithTimeout(ctx, 22*time.Second)
				deepRes, deepErr := pdf.DeepParseCSEPDF(pCtx, st.Symbol, target.Title, target.DateISO, target.UploadedDate, target.PDFURL)
				pCancel()
				if deepErr == nil && deepRes != nil {
					epsPtr = deepRes.Financial.EPS
					navPtr = deepRes.Financial.NAV
					periodLabel = deepRes.Financial.Title
					pdfURL = deepRes.Financial.PDFURL
					summary = deepRes.Financial.SummaryText
					if s.repo != nil {
						wCtx, wCancel := context.WithTimeout(ctx, 5*time.Second)
						_ = s.repo.UpsertQuarterlyFinancial(wCtx, deepRes.Financial)
						if len(deepRes.Shareholders) > 0 {
							_ = s.repo.ReplaceShareholders(wCtx, st.Symbol, deepRes.Shareholders)
						}
						wCancel()
					}
				} else {
					pCtx2, pCancel2 := context.WithTimeout(ctx, 20*time.Second)
					res, err := pdf.AnalyzeCSEPDF(pCtx2, st.Symbol, target.Title, target.PDFURL, llm.Config{})
					pCancel2()
					if err == nil && res != nil {
						epsPtr = res.Record.EPSTTM
						navPtr = res.Record.NAVPerShare
						periodLabel = res.Record.PeriodLabel
						pdfURL = res.Record.SourcePDFURL
						summary = res.Record.Summary
					}
				}
			}
		}

		if ttmDiv == 0 && epsPtr == nil && navPtr == nil {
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
			EPSTTM:           epsPtr,
			NAVPerShare:      navPtr,
			DividendPerShare: divPtr,
			Summary:          summary,
			SourcePDFURL:     pdfURL,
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
