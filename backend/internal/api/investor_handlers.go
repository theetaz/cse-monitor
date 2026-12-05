package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// handleInvestorLeaderboard ranks every holder in the stored top-20 tables.
// Query: sort (value | companies | qoq | qoqDown | qoqPct | today), category
// (comma list of holder categories), foreign=1, minCompanies, q, limit, offset.
func (s *Server) handleInvestorLeaderboard(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	q := store.LeaderboardQuery{Sort: qv.Get("sort"), ForeignOnly: qv.Get("foreign") == "1", Text: qv.Get("q"), Limit: 60}
	if n, err := strconv.Atoi(qv.Get("limit")); err == nil && n > 0 && n <= 500 {
		q.Limit = n
	}
	if n, err := strconv.Atoi(qv.Get("offset")); err == nil && n > 0 {
		q.Offset = n
	}
	if n, err := strconv.Atoi(qv.Get("minCompanies")); err == nil && n > 0 {
		q.MinCompanies = n
	}
	for _, c := range strings.Split(qv.Get("category"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			q.Categories = append(q.Categories, c)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	res, err := s.store.RankInvestors(ctx, q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"companiesIndexed": res.CompaniesIndexed,
		"count":            len(res.Investors),
		"total":            res.Total,
		"sort":             res.Sort,
		"categories":       res.Categories,
		"valueBasis":       res.ValueBasis,
		"qoqBasis":         res.QoQBasis,
		"investors":        res.Investors,
	})
}

func (s *Server) handleInvestorProfile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, "investor name query param (?name=...) is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	prof, err := s.store.InvestorProfile(ctx, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

func (s *Server) handleCrawlInvestors(w http.ResponseWriter, r *http.Request) {
	limit := 25
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 60 {
			limit = n
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		s.store.SyncFundamentals(ctx, limit)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "crawling",
		"limit":  limit,
	})
}
