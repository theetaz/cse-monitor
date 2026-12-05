package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// handleFilingReview lists parsed filings that were not stored as clean ("needs_review",
// "rejected", "unsupported", "no_text", "failed", "missing"): the review queue for work item 1.7.
// ?status=<one status> narrows it; ?limit= caps it (default 200).
func (s *Server) handleFilingReview(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is not configured")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	docs, err := repo.ListFilingDocumentsByStatus(ctx, strings.TrimSpace(r.URL.Query().Get("status")), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if docs == nil {
		docs = []db.FilingDocument{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(docs), "documents": docs})
}

// handleFilingFacts returns every stored number for a symbol with its provenance (source PDF,
// page, row label, entity, period end, period length, check status), the parsed documents and the
// derived valuation with its basis.
func (s *Server) handleFilingFacts(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is not configured")
		return
	}
	sym := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	docs, err := repo.ListFilingDocuments(ctx, sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	facts, err := repo.ListFilingFacts(ctx, sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if docs == nil {
		docs = []db.FilingDocument{}
	}
	if facts == nil {
		facts = []db.FilingFact{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":    sym,
		"documents": docs,
		"facts":     facts,
		"valuation": s.store.Valuation(sym),
	})
}
