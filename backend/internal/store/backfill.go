package store

import (
	"context"
	"encoding/csv"
	"io"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// startBackgroundBackfill populates screener technicals at startup.
//
// With PostgreSQL, technicals for every stock are computed from stored daily
// candles by the scheduled "technicals" job (internal/prices) and only loaded
// here; the full-universe history comes from `backfill candles`. Without a
// database (memory-only mode) it falls back to fetching 1Y bars for the 45 most
// active stocks.
func (s *MarketStore) startBackgroundBackfill(ctx context.Context) {
	if s.repo != nil {
		go func() {
			lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if err := s.ReloadTechnicals(lctx); err != nil {
				log.Printf("load persisted technicals: %v", err)
			}
		}()
		return
	}
	go func() {
		// Short delay after initial warm-up.
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}

		stocks := s.Stocks()
		if len(stocks) == 0 {
			return
		}

		// Prioritize top 45 equities by market cap and session turnover.
		sort.Slice(stocks, func(i, j int) bool {
			scoreI := stocks[i].Turnover*50 + stocks[i].MarketCap
			scoreJ := stocks[j].Turnover*50 + stocks[j].MarketCap
			return scoreI > scoreJ
		})
		limit := min(45, len(stocks))

		enriched := 0
		for i := 0; i < limit; i++ {
			select {
			case <-ctx.Done():
				return
			default:
			}
			st := stocks[i]
			if st.ID <= 0 {
				continue
			}

			reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			pts, err := s.cseClient.StockChart(reqCtx, st.ID, "1Y")
			cancel()
			if err != nil || len(pts) < 10 {
				continue
			}

			if tech := analytics.ComputeDailyTechnicals(pts, st.Turnover); tech != nil {
				s.techMu.Lock()
				s.techBySymbol[strings.ToUpper(st.Symbol)] = tech
				s.techMu.Unlock()
				enriched++
			}

			// Polite pacing between upstream CSE requests.
			select {
			case <-ctx.Done():
				return
			case <-time.After(350 * time.Millisecond):
			}
		}
		log.Printf("background backfill complete: enriched %d top CSE equities with 1Y candles & technicals", enriched)
	}()
}

// CorporateCalendar merges official CSE corporate disclosures and financial PDF filings
// into a structured calendar feed categorized into dividends, AGMs, rights, filings, and disclosures.
func (s *MarketStore) CorporateCalendar() []cse.CalendarEvent {
	annc, fins := s.Announcements()
	events := make([]cse.CalendarEvent, 0, len(annc)+len(fins))

	for _, a := range annc {
		upper := strings.ToUpper(a.Category)
		evType := "disclosure"
		switch {
		case strings.Contains(upper, "DIVIDEND"):
			evType = "dividend"
		case strings.Contains(upper, "AGM") || strings.Contains(upper, "EGM") || strings.Contains(upper, "MEETING"):
			evType = "agm"
		case strings.Contains(upper, "RIGHTS") || strings.Contains(upper, "SUBDIVISION") || strings.Contains(upper, "SCRIP") || strings.Contains(upper, "DEBENTURE"):
			evType = "rights"
		case strings.Contains(upper, "FINANCIAL") || strings.Contains(upper, "INTERIM") || strings.Contains(upper, "ANNUAL"):
			evType = "filing"
		}
		events = append(events, cse.CalendarEvent{
			ID:             a.ID,
			AnnouncementID: a.AnnouncementID,
			Date:           a.Date,
			DateISO:        a.DateISO,
			EventType:      evType,
			Category:       a.Category,
			Company:        a.Company,
			Symbol:         a.Symbol,
		})
	}

	for _, f := range fins {
		events = append(events, cse.CalendarEvent{
			ID:        f.ID + 1_000_000,
			Date:      f.UploadedDate,
			DateISO:   f.DateISO,
			EventType: "filing",
			Category:  "FINANCIAL REPORT",
			Company:   f.Company,
			Symbol:    f.Symbol,
			Title:     f.Title,
			PDFURL:    f.PDFURL,
		})
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].DateISO > events[j].DateISO
	})
	return events
}

// ImportCandlesCSV parses historical daily OHLCV CSV rows (date,open,high,low,close,volume)
// and upserts them into PostgreSQL daily_candles for multi-year (5Y+) history backfill.
func (s *MarketStore) ImportCandlesCSV(ctx context.Context, symbol string, r io.Reader) (int, error) {
	if s.repo == nil {
		return 0, nil
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	var pts []cse.ChartPoint
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < 2 {
			continue
		}
		dateStr := strings.TrimSpace(rec[0])
		if strings.EqualFold(dateStr, "date") || len(dateStr) < 8 {
			continue
		}
		// Supports either (date,close) or (date,open,high,low,close[,volume])
		var open, hi, lo, closeP float64
		var vol int64
		if len(rec) >= 5 {
			open, _ = strconv.ParseFloat(strings.TrimSpace(rec[1]), 64)
			hi, _ = strconv.ParseFloat(strings.TrimSpace(rec[2]), 64)
			lo, _ = strconv.ParseFloat(strings.TrimSpace(rec[3]), 64)
			closeP, _ = strconv.ParseFloat(strings.TrimSpace(rec[4]), 64)
			if len(rec) >= 6 {
				vol, _ = strconv.ParseInt(strings.TrimSpace(rec[5]), 10, 64)
			}
		} else {
			closeP, _ = strconv.ParseFloat(strings.TrimSpace(rec[1]), 64)
		}
		if closeP <= 0 {
			continue
		}
		pts = append(pts, cse.ChartPoint{
			Date:   dateStr[:10],
			Price:  closeP,
			High:   hi,
			Low:    lo,
			Volume: vol,
			Open:   open,
		})
	}

	n, err := s.repo.UpsertHistoricalCandles(ctx, strings.ToUpper(symbol), pts, db.CandleSourceCSVImport)
	if err != nil {
		return 0, err
	}
	return n, nil
}
