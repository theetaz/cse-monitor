package api

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// registerNewsRoutes mounts the ticker-tagged news wire and the per-stock news sidebar (Phase 2
// item 2.14).
func (s *Server) registerNewsRoutes() {
	s.mux.HandleFunc("GET /api/v1/news/tagged", s.handleTaggedNews)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/news", s.handleStockNews)
}

func (s *Server) handleTaggedNews(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if sym != "" {
		sym = s.resolveSymbol(sym)
	}
	limit := queryInt(r, "limit", 120, 1, 500)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.TaggedNews(ctx, sym, limit))
}

func (s *Server) handleStockNews(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "missing stock symbol")
		return
	}
	limit := queryInt(r, "limit", 40, 1, 100)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.CompanyNews(ctx, s.resolveSymbol(sym), limit))
}
