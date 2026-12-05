package api

import (
	"context"
	"net/http"
	"time"
)

// registerConcentrationRoutes mounts the market concentration history (O6).
func (s *Server) registerConcentrationRoutes() {
	s.mux.HandleFunc("GET /api/v1/ownership/concentration-history", s.handleConcentrationHistory)
}

func (s *Server) handleConcentrationHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	h, reason := s.store.ConcentrationHistory(ctx)
	if h == nil {
		writeJSON(w, http.StatusOK, map[string]any{"quarters": []any{}, "excluded": 0, "method": "", "unavailable": reason})
		return
	}
	writeJSON(w, http.StatusOK, h)
}
