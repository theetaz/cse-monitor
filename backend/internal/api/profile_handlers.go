package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/prefs"
)

func (s *Server) handleStockProfile(w http.ResponseWriter, r *http.Request) {
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	period := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("period")))
	if period == "" {
		period = "1Y"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	payload, err := s.store.StockProfile(ctx, sym, period)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleParseCompanyFilings(w http.ResponseWriter, r *http.Request) {
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	maxDocs := 4
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 8 {
			maxDocs = n
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()

	parsed, shCount, err := s.store.ParseCompanyFilings(ctx, sym, maxDocs)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":       sym,
		"parsedDocs":   parsed,
		"shareholders": shCount,
	})
}

func (s *Server) handleStockSummary(w http.ResponseWriter, r *http.Request) {
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	var body struct {
		LLM llm.Config `json:"llm"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := llm.ResolveConfig(body.LLM).Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	brief, err := s.store.GenerateStockSummary(ctx, sym, body.LLM.WithLang(prefs.RequestLanguage(r)))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, brief)
}

func (s *Server) handleMarketInsights(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.MarketInsights(ctx))
}

func (s *Server) handleSearchShareholders(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 60
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"query": q, "results": []db.ShareholderRecord{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	rows, err := repo.SearchShareholders(ctx, q, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		rows = []db.ShareholderRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":   q,
		"count":   len(rows),
		"results": rows,
	})
}
