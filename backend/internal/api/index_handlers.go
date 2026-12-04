package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// handleListIndices lists stored index series with their coverage.
func (s *Server) handleListIndices(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	list, err := repo.ListMarketIndices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cov, err := repo.IndexCoverage(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	byCode := map[string]db.CandleCoverage{}
	for _, c := range cov {
		byCode[c.Symbol] = c
	}
	out := make([]map[string]any, 0, len(list))
	for _, ix := range list {
		c := byCode[ix.Code]
		out = append(out, map[string]any{
			"code": ix.Code, "name": ix.Name, "kind": ix.Kind, "chartId": ix.ChartID,
			"days": c.Bars, "from": c.First, "to": c.Last,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "indices": out})
}

// handleIndexHistory serves stored daily closes: GET /api/v1/indices/{code}/history?days=365.
// Each row carries its source (cse_eod, cse_chart_derived or cse_chart).
func (s *Server) handleIndexHistory(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	code := strings.ToUpper(strings.TrimSpace(r.PathValue("code")))
	if code == "ASI" {
		code = "ASPI"
	}
	days := 365
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 3660 {
			days = n
		}
	}
	from := marketcal.DateString(time.Now().AddDate(0, 0, -days))
	rows, err := repo.GetIndexHistory(r.Context(), code, from)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		rows = []db.IndexDailyRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "count": len(rows), "history": rows})
}
