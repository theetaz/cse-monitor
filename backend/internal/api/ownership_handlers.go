package api

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/announce"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerOwnershipRoutes mounts the ownership, holder search, director dealing and announcement
// label routes (Phase 2 items 2.4 and 2.5).
func (s *Server) registerOwnershipRoutes() {
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/ownership", s.handleStockOwnership)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/foreign-holding", s.handleStockForeignHolding)
	s.mux.HandleFunc("GET /api/v1/market/foreign-flows", s.handleForeignFlows)
	s.mux.HandleFunc("GET /api/v1/ownership/holders", s.handleHolderSearch)
	s.mux.HandleFunc("GET /api/v1/investors/export", s.handleInvestorExport)
	s.mux.HandleFunc("GET /api/v1/insiders/dealings", s.handleDirectorDealings)
	s.mux.HandleFunc("GET /api/v1/announcements/labelled", s.handleLabelledAnnouncements)
	s.mux.HandleFunc("GET /api/v1/announcements/label-rules", s.handleAnnouncementLabelRules)
}

func queryInt(r *http.Request, name string, def, lo, hi int) int {
	if raw := r.URL.Query().Get(name); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= lo && n <= hi {
			return n
		}
	}
	return def
}

func (s *Server) handleStockOwnership(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "missing stock symbol")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	p, err := s.store.StockOwnership(ctx, sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleStockForeignHolding returns the daily foreign-holding series from
// CSE's Daily Market Movements report (?days=, default 365).
func (s *Server) handleStockForeignHolding(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "missing stock symbol")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	p, err := s.store.StockForeignHolding(ctx, sym, queryInt(r, "days", 365, 1, 3660))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleForeignFlows ranks net foreign buyers and sellers
// (?window=1d|5d|20d, default 5d; ?limit=, default 15).
func (s *Server) handleForeignFlows(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	p, err := s.store.MarketForeignFlows(ctx, r.URL.Query().Get("window"), queryInt(r, "limit", 15, 1, 100))
	if errors.Is(err, store.ErrBadWindow) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleHolderSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 120 {
		q = q[:120]
	}
	limit := queryInt(r, "limit", 25, 1, 100)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, companies, err := s.store.SearchHolders(ctx, q, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":            q,
		"count":            len(res),
		"companiesIndexed": companies,
		"results":          res,
		"basis":            "Fuzzy match on resolved holder names across every stored top-20 table. Value = shares in each company's current table x latest price (lower bound).",
	})
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (s *Server) handleInvestorExport(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, "investor name query param (?name=...) is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	display, rows, err := s.store.InvestorExport(ctx, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		writeError(w, http.StatusNotFound, "no stored top-20 table lists this holder")
		return
	}
	fname := strings.Trim(unsafeFileChars.ReplaceAllString(display, "_"), "_")
	if fname == "" {
		fname = "holder"
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_holdings.csv"`, fname))
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"holder", "symbol", "company", "table_date", "rank", "shares", "pct_holding",
		"close_at_table_date", "value_at_table_date_lkr", "current_price", "current_value_lkr", "current_table", "table_status", "source_pdf"})
	f := func(v float64) string {
		if v == 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	for _, row := range rows {
		_ = cw.Write([]string{csvSafe(display), row.Symbol, csvSafe(row.Company), row.AsOf, strconv.Itoa(row.Rank),
			strconv.FormatInt(row.Shares, 10), strconv.FormatFloat(row.Pct, 'f', -1, 64), f(row.CloseAtAsOf), f(row.ValueAtAsOf),
			f(row.CurrentPrice), f(row.CurrentValue), strconv.FormatBool(row.Current), row.TableStatus, row.SourcePDF})
	}
	cw.Flush()
}

// csvSafe stops spreadsheet formula injection from printed names.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (s *Server) handleDirectorDealings(w http.ResponseWriter, r *http.Request) {
	q := store.DealingQuery{
		Symbol: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol"))),
		Side:   strings.ToLower(strings.TrimSpace(r.URL.Query().Get("side"))),
		Days:   queryInt(r, "days", 0, 0, 3650),
		Limit:  queryInt(r, "limit", 200, 1, 1000),
	}
	switch q.Side {
	case "", "buy", "sell", "other":
	default:
		writeError(w, http.StatusBadRequest, "side must be buy, sell or other")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	rows, err := s.store.DirectorDealings(ctx, q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(rows),
		"dealings": rows,
		"summary":  store.SummariseDealings(rows),
		"source":   "CSE \"Dealings by Directors\" announcements (structured fields entered by each company). Value = quantity x price per line.",
	})
}

func (s *Server) handleLabelledAnnouncements(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items := s.store.LabelledAnnouncements(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":         len(items),
		"announcements": items,
		"heuristic":     true,
	})
}

func (s *Server) handleAnnouncementLabelRules(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"rules":     announce.Rules(),
		"heuristic": true,
		"note":      "Labels describe how an event type is usually read. They are heuristics, not signals or advice.",
	})
}
