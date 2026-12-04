package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// handleUniversalSearch searches across all CSE equities (symbol, shortSymbol, name, sector),
// GICS sectors, recent CSE announcements, financial filings, news, and parsed Top 20 shareholders.
func (s *Server) handleUniversalSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	qLow := strings.ToLower(q)

	stocks := s.store.Stocks()
	sectors := s.store.Sectors()
	annc, fins := s.store.Announcements()
	news := s.store.News()

	type scoredStock struct {
		stock cse.StockQuote
		score int
	}
	var matchedStocks []scoredStock
	for _, st := range stocks {
		if qLow == "" {
			matchedStocks = append(matchedStocks, scoredStock{stock: st, score: 1})
			continue
		}
		symL := strings.ToLower(st.Symbol)
		shortL := strings.ToLower(st.ShortSymbol)
		nameL := strings.ToLower(st.Name)
		secL := strings.ToLower(st.Sector)

		score := 0
		switch {
		case shortL == qLow || symL == qLow:
			score = 100
		case strings.HasPrefix(shortL, qLow) || strings.HasPrefix(symL, qLow):
			score = 80
		case strings.HasPrefix(nameL, qLow):
			score = 65
		case strings.Contains(symL, qLow):
			score = 55
		case strings.Contains(nameL, qLow):
			score = 40
		case strings.Contains(secL, qLow):
			score = 20
		}
		if score > 0 {
			matchedStocks = append(matchedStocks, scoredStock{stock: st, score: score})
		}
	}

	sort.Slice(matchedStocks, func(i, j int) bool {
		if matchedStocks[i].score != matchedStocks[j].score {
			return matchedStocks[i].score > matchedStocks[j].score
		}
		return matchedStocks[i].stock.Turnover > matchedStocks[j].stock.Turnover
	})
	stockOut := make([]cse.StockQuote, 0, min(len(matchedStocks), 40))
	for i := 0; i < len(matchedStocks) && i < 40; i++ {
		stockOut = append(stockOut, matchedStocks[i].stock)
	}

	sectorOut := []cse.SectorQuote{}
	for _, sec := range sectors {
		if qLow == "" || strings.Contains(strings.ToLower(sec.Name), qLow) || strings.Contains(strings.ToLower(sec.Symbol), qLow) {
			sectorOut = append(sectorOut, sec)
		}
		if len(sectorOut) >= 12 {
			break
		}
	}

	anncOut := []cse.Announcement{}
	if qLow != "" {
		for _, a := range annc {
			if strings.Contains(strings.ToLower(a.Company), qLow) ||
				strings.Contains(strings.ToLower(a.Symbol), qLow) ||
				strings.Contains(strings.ToLower(a.Category), qLow) {
				anncOut = append(anncOut, a)
				if len(anncOut) >= 8 {
					break
				}
			}
		}
	}

	filingOut := []cse.FinancialReport{}
	if qLow != "" {
		for _, f := range fins {
			if strings.Contains(strings.ToLower(f.Company), qLow) ||
				strings.Contains(strings.ToLower(f.Symbol), qLow) ||
				strings.Contains(strings.ToLower(f.Title), qLow) {
				filingOut = append(filingOut, f)
				if len(filingOut) >= 6 {
					break
				}
			}
		}
	}

	newsOut := []cse.NewsItem{}
	if qLow != "" {
		for _, n := range news {
			if strings.Contains(strings.ToLower(n.Title), qLow) || strings.Contains(strings.ToLower(n.Summary), qLow) {
				newsOut = append(newsOut, n)
				if len(newsOut) >= 6 {
					break
				}
			}
		}
	}

	shareholdersOut := []db.ShareholderRecord{}
	if qLow != "" && len(qLow) >= 2 && s.store.Repo() != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		if rows, err := s.store.Repo().SearchShareholders(ctx, q, 10); err == nil && rows != nil {
			shareholdersOut = rows
		}
		cancel()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"query":         q,
		"stocks":        stockOut,
		"sectors":       sectorOut,
		"shareholders":  shareholdersOut,
		"announcements": anncOut,
		"filings":       filingOut,
		"news":          newsOut,
	})
}
