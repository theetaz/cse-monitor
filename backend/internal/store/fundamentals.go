package store

import (
	"context"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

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

// SyncFundamentals parses the latest quarterly PDFs for top liquid CSE stocks,
// persisting extracted EPS and NAV to PostgreSQL. Dividends are handled by
// refdata.Service.SyncDividends from CSE announcement details.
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

	updated := 0

	for _, st := range stocks {
		select {
		case <-ctx.Done():
			return updated
		default:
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

		if epsPtr == nil && navPtr == nil {
			continue
		}
		if periodLabel == "" {
			periodLabel = "Filings (" + time.Now().Format("2006-01") + ")"
		}

		rec := db.FundamentalRecord{
			Symbol:           strings.ToUpper(st.Symbol),
			PeriodLabel:      periodLabel,
			EPSTTM:           epsPtr,
			NAVPerShare:      navPtr,
			DividendPerShare: nil, // dividends come from refdata.SyncDividends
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

	log.Printf("fundamentals sync complete: enriched %d CSE stocks with filing ratios", updated)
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
