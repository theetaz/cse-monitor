package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/ownergraph"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerAnalyticsRoutes adds the Phase 3 analytics routes (roadmap 3.6 to
// 3.8): the ownership graph, watchlist analytics, the honest backtest and
// resting paper orders.
func (s *Server) registerAnalyticsRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/ownership/graph", s.handleOwnershipGraph)
	m.HandleFunc("GET /api/v1/ownership/graph/search", s.handleOwnershipGraphSearch)
	m.HandleFunc("GET /api/v1/ownership/interlocks", s.handleInterlocks)
	m.HandleFunc("POST /api/v1/backtest/honest", s.handleHonestBacktest)
	m.HandleFunc("GET /api/v1/fees/cse", s.handleCSEFees)
	m.HandleFunc("GET /api/v1/watchlists/{id}/columns", s.handleGetWatchlistColumns)
	m.HandleFunc("POST /api/v1/watchlists/{id}/columns", s.handleSaveWatchlistColumns)
	m.HandleFunc("GET /api/v1/watchlists/{id}/correlation", s.handleWatchlistCorrelation)
	m.HandleFunc("GET /api/v1/watchlists/{id}/export", s.handleWatchlistExport)
	m.HandleFunc("POST /api/v1/watchlists/{id}/import", s.handleWatchlistImport)
	m.HandleFunc("GET /api/v1/paper/orders", s.handleListPaperOrders)
	m.HandleFunc("DELETE /api/v1/paper/orders/{id}", s.handleCancelPaperOrder)
	m.HandleFunc("GET /api/v1/paper/rules", s.handlePaperRules)
}

// ---- ownership graph ----

func graphOptions(r *http.Request) ownergraph.Options {
	q := r.URL.Query()
	atoi := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	o := ownergraph.Options{Depth: atoi("depth"), MaxNodes: atoi("maxNodes"), PerNode: atoi("perNode")}
	if v, err := strconv.ParseFloat(q.Get("minPct"), 64); err == nil && v > 0 {
		o.MinPct = v
	}
	for _, c := range strings.Split(q.Get("categories"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			o.Categories = append(o.Categories, c)
		}
	}
	o.Directors = q.Get("directors") != "0"
	o.Holders = q.Get("holders") != "0"
	return o
}

// graphFocusID turns "company:JKH", "holder:<key>", "director:<key>" or a raw
// node id into a node id.
func graphFocusID(raw string) string {
	raw = strings.TrimSpace(raw)
	kind, val, ok := strings.Cut(raw, ":")
	if !ok {
		return ""
	}
	switch kind {
	case "company", "c":
		sym := strings.ToUpper(val)
		if !strings.Contains(sym, ".") {
			sym += ".N0000"
		}
		return ownergraph.CompanyID(sym)
	case "holder", "h":
		return ownergraph.HolderID(val)
	case "director", "d":
		return ownergraph.DirectorID(val)
	}
	return ""
}

func (s *Server) handleOwnershipGraph(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	g, notes, err := s.store.OwnershipGraph(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	o := graphOptions(r)
	resp := map[string]any{"basis": store.OwnershipGraphBasis, "notes": notes, "stats": g.Stats()}
	focus := graphFocusID(r.URL.Query().Get("focus"))
	if raw := r.URL.Query().Get("focus"); raw != "" && focus == "" {
		writeError(w, http.StatusBadRequest, "focus must look like company:JKH, holder:<key> or director:<key>")
		return
	}
	if focus != "" {
		if _, ok := g.Node(focus); !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not in the ownership graph: " + focus, "stats": g.Stats(), "notes": notes})
			return
		}
		v := g.Expand([]string{focus}, o)
		resp["view"] = v
		resp["related"] = g.RelatedTo(focus, o, 15)
	} else {
		hubs, _ := strconv.Atoi(r.URL.Query().Get("hubs"))
		if hubs <= 0 || hubs > 60 {
			hubs = 15
		}
		if o.Depth == 0 {
			o.Depth = 1
		}
		seeds := g.Hubs(hubs, o)
		v := g.Expand(seeds, o)
		resp["view"] = v
		resp["hubs"] = seeds
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleOwnershipGraphSearch(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	g, _, err := s.store.OwnershipGraph(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	writeJSON(w, http.StatusOK, map[string]any{"results": g.Search(r.URL.Query().Get("q"), limit)})
}

func (s *Server) handleInterlocks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	g, notes, err := s.store.OwnershipGraph(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ils := g.Interlocks()
	writeJSON(w, http.StatusOK, map[string]any{"interlocks": ils, "count": len(ils), "notes": notes, "basis": store.OwnershipGraphBasis})
}

// ---- backtest ----

func (s *Server) handleHonestBacktest(w http.ResponseWriter, r *http.Request) {
	var req analytics.HonestBacktestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid backtest payload")
		return
	}
	if strings.TrimSpace(req.Symbol) == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	switch req.Strategy {
	case "", "sma_crossover", "rsi_mean_reversion", "buy_and_hold":
	default:
		writeError(w, http.StatusBadRequest, "strategy must be sma_crossover, rsi_mean_reversion or buy_and_hold")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res, err := s.store.HonestBacktest(ctx, req)
	if errors.Is(err, store.ErrNoStoredBars) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCSEFees(w http.ResponseWriter, r *http.Request) {
	v, _ := strconv.ParseFloat(r.URL.Query().Get("value"), 64)
	writeJSON(w, http.StatusOK, map[string]any{"fees": analytics.CSEFees(v), "source": analytics.CSEFeeSource,
		"retailPct": analytics.CSEFeePctRetail, "largePct": analytics.CSEFeePctLarge, "tierLkr": analytics.CSEFeeTierLKR})
}

// ---- watchlist analytics ----

// maxWatchlistColumns bounds a saved column list.
const maxWatchlistColumns = 40

func (s *Server) handleGetWatchlistColumns(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	cols, err := repo.GetWatchlistColumns(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watchlistId": id, "columns": cols, "saved": cols != nil})
}

func (s *Server) handleSaveWatchlistColumns(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	var body struct {
		Columns []string `json:"columns"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(body.Columns) > maxWatchlistColumns {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("at most %d columns", maxWatchlistColumns))
		return
	}
	cols := make([]string, 0, len(body.Columns))
	seen := map[string]bool{}
	for _, c := range body.Columns {
		c = strings.TrimSpace(c)
		if c == "" || len(c) > 40 || seen[c] {
			continue
		}
		seen[c] = true
		cols = append(cols, c)
	}
	if err := repo.SaveWatchlistColumns(r.Context(), uid, id, cols); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watchlistId": id, "columns": cols, "saved": true})
}

func (s *Server) handleWatchlistCorrelation(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	days := 180
	if n, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && n >= 30 && n <= 1100 {
		days = n
	}
	minOverlap := 20
	if n, err := strconv.Atoi(r.URL.Query().Get("minOverlap")); err == nil && n >= 5 && n <= 250 {
		minOverlap = n
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	wl, _, err := repo.GetWatchlist(ctx, uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	syms := wl.Symbols
	truncated := false
	if len(syms) > 40 {
		syms, truncated = syms[:40], true
	}
	from := marketcal.DateString(time.Now().AddDate(0, 0, -days))
	closes, err := repo.ClosesFor(ctx, syms, from)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The ASPI's trading days are the market calendar: a return counts only when
	// the stock traded in two consecutive sessions.
	var sessions []string
	if rows, err := repo.GetIndexHistory(ctx, "ASPI", from); err == nil {
		for _, row := range rows {
			sessions = append(sessions, row.Date)
		}
	}
	calendar := "ASPI trading days"
	if len(sessions) < 2 {
		sessions, calendar = nil, "days any listed stock in the list traded (no stored ASPI history)"
	}
	m := analytics.Correlations(syms, closes, sessions, minOverlap)
	writeJSON(w, http.StatusOK, map[string]any{
		"watchlistId": id, "name": wl.Name, "days": days, "matrix": m, "truncated": truncated,
		"basis": fmt.Sprintf("Pearson correlation of one-session close-to-close returns over the last %d calendar days, from stored daily closes. A return is used only when the stock traded in two consecutive sessions (%s); pairs with fewer than %d shared returns show n/a. Prices are not adjusted for splits or dividends.", days, calendar, minOverlap),
	})
}

func (s *Server) handleWatchlistExport(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	wl, entries, err := repo.GetWatchlist(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"symbol", "name", "sector", "last_price", "added_at"})
	for _, e := range entries {
		row := []string{e.Symbol, "", "", "", e.AddedAt.UTC().Format(time.RFC3339)}
		if q, ok := s.store.StockBySymbol(e.Symbol); ok {
			row[1], row[2] = q.Name, q.Sector
			if q.Price > 0 {
				row[3] = strconv.FormatFloat(q.Price, 'f', 2, 64)
			}
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, wl.Name)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="watchlist-%s-%s.csv"`, name, time.Now().Format("2006-01-02")))
	_, _ = w.Write(buf.Bytes())
}

// WatchlistImportRow reports what happened to one symbol of an import file.
type WatchlistImportRow struct {
	Line   int    `json:"line"`
	Raw    string `json:"raw"`
	Symbol string `json:"symbol,omitempty"`
	Status string `json:"status"` // new | duplicate | unknown | invalid
	Name   string `json:"name,omitempty"`
}

// parseWatchlistCSV reads symbols from a CSV or plain list. A header row with
// a symbol, ticker, code or security column picks that column; otherwise the
// first column is used. Raw values are normalised to CSE symbols ("JKH" ->
// "JKH.N0000"); values that cannot be symbols are returned with an empty Symbol.
func parseWatchlistCSV(data []byte) ([]WatchlistImportRow, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	cr.LazyQuotes = true
	col := 0
	var out []WatchlistImportRow
	line := 0
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return out, fmt.Errorf("line %d: %v", line+1, err)
		}
		line++
		if len(rec) == 0 || strings.HasPrefix(strings.TrimSpace(rec[0]), "#") {
			continue
		}
		if line == 1 {
			header := false
			for i, h := range rec {
				switch strings.ToLower(strings.TrimSpace(h)) {
				case "symbol", "ticker", "code", "security", "stock", "security code", "stock code":
					col, header = i, true
				}
				if header {
					break
				}
			}
			if header {
				continue
			}
		}
		if col >= len(rec) {
			continue
		}
		raw := strings.TrimSpace(rec[col])
		if raw == "" {
			continue
		}
		out = append(out, WatchlistImportRow{Line: line, Raw: raw, Symbol: portfolio.NormalizeSymbol(raw)})
		if len(out) > 1000 {
			return out, errors.New("more than 1000 rows")
		}
	}
	return out, nil
}

func (s *Server) handleWatchlistImport(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 256<<10+1))
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		writeError(w, http.StatusBadRequest, "send the CSV file (or one symbol per line) as the request body")
		return
	}
	if len(data) > 256<<10 {
		writeError(w, http.StatusRequestEntityTooLarge, "file larger than 256 KB")
		return
	}
	rows, err := parseWatchlistCSV(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	wl, _, err := repo.GetWatchlist(ctx, uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	have := map[string]bool{}
	for _, sym := range wl.Symbols {
		have[sym] = true
	}
	var add []string
	counts := map[string]int{}
	for i := range rows {
		row := &rows[i]
		switch q, known := s.store.FindStock(row.Symbol); {
		case row.Symbol == "":
			row.Status = "invalid"
		case !known:
			row.Status = "unknown"
		case have[q.Symbol]:
			row.Symbol, row.Name, row.Status = q.Symbol, q.Name, "duplicate"
		default:
			row.Symbol, row.Name, row.Status = q.Symbol, q.Name, "new"
			have[q.Symbol] = true
			add = append(add, q.Symbol)
		}
		counts[row.Status]++
	}
	dryRun := r.URL.Query().Get("dryRun") == "1"
	added := 0
	if !dryRun && len(add) > 0 {
		if added, err = repo.AddWatchlistSymbols(ctx, uid, id, add); err != nil {
			writeRepoErr(w, err)
			return
		}
	}
	if rows == nil {
		rows = []WatchlistImportRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"watchlistId": id, "dryRun": dryRun, "added": added, "counts": counts, "rows": rows,
		"note": "Symbols are matched against the securities currently listed on the CSE; unknown and invalid rows are skipped."})
}

// ---- paper orders ----

func (s *Server) handleListPaperOrders(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := s.store.EvaluatePaperOrders(ctx, uid, time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	orders, err := repo.ListPaperOrders(ctx, uid, 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders, "rules": store.PaperTradingRules(time.Now())})
}

func (s *Server) handleCancelPaperOrder(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid order id")
		return
	}
	o, err := repo.SetPaperOrderState(r.Context(), uid, id, "cancelled", "cancelled by you")
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusConflict, "only a pending order of yours can be cancelled")
		return
	}
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) handlePaperRules(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, store.PaperTradingRules(time.Now()))
}
