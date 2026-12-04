package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// handleSecurities serves the security master. Optional filters: q (symbol
// or name substring), sector, class (share class letter), status.
func (s *Server) handleSecurities(w http.ResponseWriter, r *http.Request) {
	ref := s.store.RefData()
	if ref == nil {
		writeError(w, http.StatusServiceUnavailable, "reference data not configured")
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	sector := strings.TrimSpace(r.URL.Query().Get("sector"))
	class := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("class")))
	status := strings.TrimSpace(r.URL.Query().Get("status"))

	all := ref.Securities()
	out := make([]cse.Security, 0, len(all))
	for _, sec := range all {
		if q != "" && !strings.Contains(strings.ToLower(sec.Symbol), q) && !strings.Contains(strings.ToLower(sec.CompanyName), q) {
			continue
		}
		if sector != "" && !strings.EqualFold(sec.Sector, sector) {
			continue
		}
		if class != "" && sec.ShareClass != class {
			continue
		}
		if status != "" && sec.ListingStatus != status {
			continue
		}
		out = append(out, sec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "securities": out})
}

// handleResolveCompany maps a company name to CSE symbols.
func (s *Server) handleResolveCompany(w http.ResponseWriter, r *http.Request) {
	ref := s.store.RefData()
	if ref == nil {
		writeError(w, http.StatusServiceUnavailable, "reference data not configured")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, "name query param is required")
		return
	}
	res, ok := ref.Resolve(name)
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "resolved": ok, "resolution": res})
}

// handleStockDividends serves a company's dividend history (from CSE
// announcement details) and the security's trailing-twelve-month summary.
func (s *Server) handleStockDividends(w http.ResponseWriter, r *http.Request) {
	ref := s.store.RefData()
	if ref == nil {
		writeError(w, http.StatusServiceUnavailable, "reference data not configured")
		return
	}
	sym := s.resolveSymbol(r.PathValue("symbol"))
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	history, err := ref.DividendHistory(ctx, sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if history == nil {
		history = []cse.DividendEvent{}
	}
	resp := map[string]any{
		"symbol":   sym,
		"history":  history,
		"metrics":  nil,
		"yield":    nil,
		"currency": "LKR",
	}
	if m, ok := ref.DividendMetrics(sym); ok {
		resp["metrics"] = m
		if q, ok := s.store.FindStock(sym); ok {
			price := q.Price
			if price <= 0 {
				price = q.PrevClose
			}
			resp["yield"] = cse.DividendYieldPct(m.DPSTTM, price)
			resp["price"] = price
		}
	} else {
		resp["unavailableReason"] = "dividend history for this company has not been synced yet"
	}
	writeJSON(w, http.StatusOK, resp)
}
