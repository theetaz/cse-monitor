package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// registerMarketInternalsRoutes adds the macro and market-internals routes
// (roadmap 2.12: MA1, MA5, MA6, MA8, MA9, MA10, M5).
func (s *Server) registerMarketInternalsRoutes() {
	s.mux.HandleFunc("GET /api/v1/macro/ticker", s.handleMacroTicker)
	s.mux.HandleFunc("GET /api/v1/market/stats", s.handleMarketStats)
	s.mux.HandleFunc("GET /api/v1/market/turnover", s.handleMarketTurnover)
	s.mux.HandleFunc("GET /api/v1/market/breadth", s.handleMarketBreadth)
	s.mux.HandleFunc("GET /api/v1/market/internals", s.handleMarketInternals)
	s.mux.HandleFunc("GET /api/v1/market/sentiment", s.handleMarketSentiment)
	s.mux.HandleFunc("GET /api/v1/market/sector-fundamentals", s.handleSectorFundamentals)
}

// queryUint reads a positive integer query parameter (0 when absent or invalid).
func queryUint(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (s *Server) handleMacroTicker(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.MacroTicker())
}

func (s *Server) handleMarketStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.MarketStats(queryUint(r, "days")))
}

func (s *Server) handleMarketTurnover(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.MarketTurnover(ctx, queryUint(r, "days"), queryUint(r, "bucket")))
}

func (s *Server) handleMarketBreadth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.MarketBreadthHistory(queryUint(r, "days")))
}

func (s *Server) handleMarketInternals(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.MarketInternals())
}

func (s *Server) handleMarketSentiment(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.MarketSentiment())
}

func (s *Server) handleSectorFundamentals(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.SectorFundamentals(ctx))
}
