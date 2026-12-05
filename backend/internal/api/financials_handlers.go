package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Financials and valuation routes (roadmap items 2.2 and 2.3). Both are read-only and derived
// from stored filings; neither calls an upstream.
func (s *Server) registerFinancialsRoutes() {
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/financials", s.handleStockFinancials)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/valuation", s.handleStockValuation)
}

func financialsStatus(err error) int {
	if errors.Is(err, store.ErrNoDatabase) {
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// handleStockFinancials returns quarterly, TTM and annual series, the ratio library, DuPont and
// the dividend history for one symbol.
func (s *Server) handleStockFinancials(w http.ResponseWriter, r *http.Request) {
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.store.FinancialsFor(ctx, sym)
	if err != nil {
		writeError(w, financialsStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleStockValuation returns the sector snapshot, Graham values, DCF scenarios and safety
// metrics for one symbol.
func (s *Server) handleStockValuation(w http.ResponseWriter, r *http.Request) {
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := s.store.ValuationFor(ctx, sym)
	if err != nil {
		writeError(w, financialsStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}
