package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Server serves the CSE Monitor REST & SSE API.
type Server struct {
	store *store.MarketStore
	mux   *http.ServeMux

	limits    limiters // per-IP rate limits, see access.go
	pruneMu   sync.Mutex
	lastPrune time.Time
	jobs      *jobs.Scheduler
}

// NewServer registers all /api/v1 routes and middleware.
func NewServer(st *store.MarketStore) *Server {
	s := &Server{
		store:  st,
		mux:    http.NewServeMux(),
		limits: newLimitersFromEnv(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Permissive CORS for local Vite dev server & TUI/agent tooling.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r = s.guard(w, r); r == nil {
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/market/overview", s.handleOverview)
	s.mux.HandleFunc("GET /api/v1/market/stocks", s.handleStocks)
	s.mux.HandleFunc("GET /api/v1/market/sectors", s.handleSectors)
	s.mux.HandleFunc("GET /api/v1/market/movers", s.handleMovers)
	s.mux.HandleFunc("GET /api/v1/search", s.handleUniversalSearch)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/explorer", s.handleStockExplorer)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/profile", s.handleStockProfile)
	s.mux.HandleFunc("POST /api/v1/stocks/{symbol}/parse-filings", s.handleParseCompanyFilings)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/filing-facts", s.handleFilingFacts)
	s.mux.HandleFunc("GET /api/v1/filings/review", s.handleFilingReview)
	s.mux.HandleFunc("POST /api/v1/stocks/{symbol}/summary", s.handleStockSummary)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/candles", s.handleStockCandles)
	s.mux.HandleFunc("GET /api/v1/insights/market", s.handleMarketInsights)
	s.mux.HandleFunc("GET /api/v1/insights/shareholders", s.handleSearchShareholders)
	s.mux.HandleFunc("GET /api/v1/investors/leaderboard", s.handleInvestorLeaderboard)
	s.mux.HandleFunc("GET /api/v1/investors/profile", s.handleInvestorProfile)
	s.mux.HandleFunc("POST /api/v1/investors/crawl", s.handleCrawlInvestors)
	s.mux.HandleFunc("GET /api/v1/screener/sections", s.handleListScreenerSections)
	s.mux.HandleFunc("POST /api/v1/screener/sections", s.handleCreateScreenerSection)
	s.mux.HandleFunc("DELETE /api/v1/screener/sections/{id}", s.handleDeleteScreenerSection)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/fundamentals", s.handleStockFundamentals)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/dividends", s.handleStockDividends)
	s.mux.HandleFunc("GET /api/v1/refdata/securities", s.handleSecurities)
	s.mux.HandleFunc("GET /api/v1/refdata/resolve", s.handleResolveCompany)
	s.mux.HandleFunc("POST /api/v1/stocks/{symbol}/analyze-pdf", s.handleAnalyzePDF)
	s.mux.HandleFunc("POST /api/v1/fundamentals/sync", s.handleSyncFundamentals)
	s.mux.HandleFunc("POST /api/v1/ai/chat", s.handleAIChat)
	s.mux.HandleFunc("GET /api/v1/announcements/{id}", s.handleAnnouncementDetail)
	s.mux.HandleFunc("GET /api/v1/wire/announcements", s.handleWireAnnouncements)
	s.mux.HandleFunc("GET /api/v1/wire/news", s.handleWireNews)
	s.mux.HandleFunc("GET /api/v1/wire/calendar", s.handleWireCalendar)
	s.mux.HandleFunc("GET /api/v1/wire/predictions", s.handleEventPredictions)
	s.mux.HandleFunc("POST /api/v1/candles/import", s.handleImportCandles)
	s.mux.HandleFunc("GET /api/v1/intel/geopolitics", s.handleGeopolitics)
	s.mux.HandleFunc("GET /api/v1/intel/economics", s.handleEconomics)
	s.mux.HandleFunc("GET /api/v1/intel/yields", s.handleCBSLYields)
	s.mux.HandleFunc("GET /api/v1/macro/cbsl", s.handleCBSLData)
	s.mux.HandleFunc("GET /api/v1/market/coverage", s.handleMarketCoverage)
	s.mux.HandleFunc("GET /api/v1/wire/news/sources", s.handleNewsSources)
	s.mux.HandleFunc("GET /api/v1/workflows", s.handleListWorkflows)
	s.mux.HandleFunc("POST /api/v1/workflows", s.handleSaveWorkflow)
	s.mux.HandleFunc("DELETE /api/v1/workflows/{id}", s.handleDeleteWorkflow)
	s.mux.HandleFunc("POST /api/v1/backtest", s.handleBacktest)
	s.mux.HandleFunc("GET /api/v1/watchlist", s.handleListWatchlist)
	s.mux.HandleFunc("POST /api/v1/watchlist", s.handleAddWatchlist)
	s.mux.HandleFunc("DELETE /api/v1/watchlist/{symbol}", s.handleDeleteWatchlist)
	s.mux.HandleFunc("GET /api/v1/portfolio", s.handleListPortfolio)
	s.mux.HandleFunc("POST /api/v1/portfolio", s.handleAddPortfolio)
	s.mux.HandleFunc("DELETE /api/v1/portfolio/{id}", s.handleDeletePortfolio)
	s.mux.HandleFunc("GET /api/v1/portfolio/transactions", s.handleListTransactions)
	s.mux.HandleFunc("POST /api/v1/portfolio/transactions", s.handleAddTransaction)
	s.mux.HandleFunc("DELETE /api/v1/portfolio/transactions/{id}", s.handleDeleteTransaction)
	s.mux.HandleFunc("POST /api/v1/portfolio/import-atrad", s.handleImportATrad)
	s.mux.HandleFunc("GET /api/v1/portfolio/history", s.handlePortfolioHistory)
	s.mux.HandleFunc("GET /api/v1/paper/summary", s.handlePaperSummary)
	s.mux.HandleFunc("POST /api/v1/paper/orders", s.handlePlacePaperOrder)
	s.mux.HandleFunc("POST /api/v1/paper/reset", s.handleResetPaperAccount)
	s.mux.HandleFunc("GET /api/v1/alerts", s.handleListAlerts)
	s.mux.HandleFunc("POST /api/v1/alerts", s.handleAddAlert)
	s.mux.HandleFunc("DELETE /api/v1/alerts/{id}", s.handleDeleteAlert)
	s.mux.HandleFunc("GET /api/v1/context", s.handleContext)
	s.mux.HandleFunc("GET /api/v1/stream", s.handleStream)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("GET /api/v1/auth/google/login", s.handleGoogleLogin)
	s.mux.HandleFunc("GET /api/v1/auth/google/callback", s.handleGoogleCallback)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("POST /api/v1/auth/guest", s.handleGuestSession)
	s.mux.HandleFunc("POST /api/v1/auth/claim-legacy", s.handleClaimLegacy)
	s.mux.HandleFunc("GET /api/v1/jobs", s.handleJobs)
	s.mux.HandleFunc("GET /api/v1/indices", s.handleListIndices)
	s.mux.HandleFunc("GET /api/v1/indices/{code}/history", s.handleIndexHistory)
	s.registerScreenerRoutes()
	s.registerFinancialsRoutes()
	s.registerOwnershipRoutes()
	s.registerChartRoutes(s.mux)
	s.registerPortfolioRoutes()
	s.registerAnalyticsRoutes()
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Health())
}

func (s *Server) handleOverview(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Overview())
}

func (s *Server) handleStocks(w http.ResponseWriter, r *http.Request) {
	stocks := s.store.Stocks()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q != "" {
		filtered := make([]cse.StockQuote, 0, 32)
		for _, st := range stocks {
			if strings.Contains(strings.ToLower(st.Symbol), q) ||
				strings.Contains(strings.ToLower(st.Name), q) {
				filtered = append(filtered, st)
			}
		}
		stocks = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(stocks),
		"stocks": stocks,
	})
}

func (s *Server) handleSectors(w http.ResponseWriter, _ *http.Request) {
	sectors := s.store.Sectors()
	sort.Slice(sectors, func(i, j int) bool { return sectors[i].Pct > sectors[j].Pct })
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(sectors),
		"sectors": sectors,
	})
}

func (s *Server) handleMovers(w http.ResponseWriter, r *http.Request) {
	limit := 15
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, s.store.Movers(limit))
}

func (s *Server) handleStockExplorer(w http.ResponseWriter, r *http.Request) {
	symbol := r.PathValue("symbol")
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "missing stock symbol")
		return
	}
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "1Y"
	}
	payload, err := s.store.StockExplorer(r.Context(), symbol, period)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAnnouncementDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid announcement id")
		return
	}
	detail, err := s.store.AnnouncementDetail(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleWireAnnouncements(w http.ResponseWriter, _ *http.Request) {
	annc, fins := s.store.Announcements()
	writeJSON(w, http.StatusOK, map[string]any{
		"announcements": annc,
		"financials":    fins,
	})
}

func (s *Server) handleWireNews(w http.ResponseWriter, _ *http.Request) {
	news := s.store.News()
	if news == nil {
		news = []cse.NewsItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"news":    news,
		"sources": s.store.NewsSources(),
	})
}

func (s *Server) handleWireCalendar(w http.ResponseWriter, _ *http.Request) {
	events := s.store.CorporateCalendar()
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(events),
		"events": events,
	})
}

func (s *Server) handleImportCandles(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	if s.requireRepo(w) == nil {
		return
	}
	sym := s.resolveSymbol(r.URL.Query().Get("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "symbol query param is required")
		return
	}
	n, err := s.store.ImportCandlesCSV(r.Context(), sym, r.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "imported": n})
}

func (s *Server) handleGeopolitics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Geopolitics(r.Context()))
}

func (s *Server) handleEconomics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Economics(r.Context()))
}

func (s *Server) handleBacktest(w http.ResponseWriter, r *http.Request) {
	var req analytics.BacktestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid backtest payload")
		return
	}
	if strings.TrimSpace(req.Symbol) == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	res, err := s.store.Backtest(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) requireRepo(w http.ResponseWriter) *db.Repo {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL not configured (set DATABASE_URL)")
		return nil
	}
	return repo
}

func (s *Server) resolveSymbol(raw string) string {
	sym := strings.ToUpper(strings.TrimSpace(raw))
	if q, ok := s.store.FindStock(sym); ok {
		return q.Symbol
	}
	if sym != "" && !strings.Contains(sym, ".") {
		return sym + ".N0000"
	}
	return sym
}

func (s *Server) handleStockCandles(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	sym := s.resolveSymbol(r.PathValue("symbol"))
	limit := 500
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	candles, err := repo.GetCandles(r.Context(), sym, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "count": len(candles), "candles": candles})
}

func (s *Server) handleListWatchlist(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		// No session (TUI, scripts): the default list, clearly marked as not personal.
		writeJSON(w, http.StatusOK, map[string]any{"symbols": db.DefaultWatchlist, "personal": false})
		return
	}
	syms, err := repo.ListWatchlist(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbols": syms, "personal": true})
}

func (s *Server) handleAddWatchlist(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body struct {
		Symbol string `json:"symbol"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Symbol) == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	sym := s.resolveSymbol(body.Symbol)
	if err := repo.AddWatchlist(r.Context(), s.currentUserID(r), sym); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"symbol": sym})
}

func (s *Server) handleDeleteWatchlist(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	sym := s.resolveSymbol(r.PathValue("symbol"))
	if err := repo.RemoveWatchlist(r.Context(), s.currentUserID(r), sym); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListPortfolio(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"holdings": []db.Holding{}, "personal": false})
		return
	}
	items, err := repo.ListHoldings(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"holdings": items, "personal": true})
}

func (s *Server) handleAddPortfolio(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body db.Holding
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Symbol == "" || body.Shares <= 0 || body.AvgCost <= 0 {
		writeError(w, http.StatusBadRequest, "symbol, shares (>0), and avgCost (>0) are required")
		return
	}
	body.Symbol = s.resolveSymbol(body.Symbol)
	body.Source = "manual"
	created, err := repo.AddHolding(r.Context(), s.currentUserID(r), body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeletePortfolio(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid holding id")
		return
	}
	if err := repo.DeleteHolding(r.Context(), s.currentUserID(r), id); err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "holding not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"alerts": []db.PriceAlert{}, "personal": false})
		return
	}
	items, err := repo.ListAlerts(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": items, "personal": true})
}

func (s *Server) handleAddAlert(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body db.PriceAlert
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Symbol == "" || body.TargetPrice <= 0 || (body.Condition != "above" && body.Condition != "below") {
		writeError(w, http.StatusBadRequest, "symbol, condition ('above'|'below'), and targetPrice (>0) are required")
		return
	}
	body.Symbol = s.resolveSymbol(body.Symbol)
	webhook, err := store.ValidateWebhookURL(r.Context(), body.WebhookURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "webhookUrl rejected: "+err.Error())
		return
	}
	body.WebhookURL = webhook
	created, err := repo.AddAlert(r.Context(), s.currentUserID(r), body)
	if errors.Is(err, db.ErrAlertLimit) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("alert limit reached (%d per user); delete old alerts first", db.MaxAlertsPerUser))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid alert id")
		return
	}
	if err := repo.DeleteAlert(r.Context(), s.currentUserID(r), id); err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStockFundamentals(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	sym := s.resolveSymbol(r.PathValue("symbol"))
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "fundamentals": []db.FundamentalRecord{}})
		return
	}
	items, err := repo.ListFundamentals(r.Context(), sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "fundamentals": items})
}

func (s *Server) handleAnalyzePDF(w http.ResponseWriter, r *http.Request) {
	sym := s.resolveSymbol(r.PathValue("symbol"))
	var body struct {
		Title  string     `json:"title"`
		PDFURL string     `json:"pdfUrl"`
		LLM    llm.Config `json:"llm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PDFURL == "" {
		writeError(w, http.StatusBadRequest, "pdfUrl is required")
		return
	}
	if err := llm.ResolveConfig(body.LLM).Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := pdf.AnalyzeCSEPDF(r.Context(), sym, body.Title, body.PDFURL, body.LLM)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.store.RecordFundamental(r.Context(), res.Record)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSyncFundamentals(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 40 {
			limit = n
		}
	}
	go s.store.SyncFundamentals(context.Background(), limit)
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "syncing", "limit": limit})
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Persona string     `json:"persona"`
		Symbol  string     `json:"symbol"`
		Prompt  string     `json:"prompt"`
		LLM     llm.Config `json:"llm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Prompt) == "" {
		writeError(w, http.StatusBadRequest, "prompt is required")
		return
	}

	cfg := llm.ResolveConfig(body.LLM)
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !cfg.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"usedLlm":       false,
			"llmConfigured": false,
			"reply":         "",
			"reason":        llm.NotConfiguredReason,
		})
		return
	}

	// Ground every LLM response in live CSE + CBSL + focused security context.
	ov := s.store.Overview()
	sectors := s.store.Sectors()
	sort.Slice(sectors, func(i, j int) bool { return sectors[i].Pct > sectors[j].Pct })
	movers := s.store.Movers(5)
	annc, _ := s.store.Announcements()
	var ex *cse.StockExplorerPayload
	if body.Symbol != "" {
		if loaded, err := s.store.StockExplorer(r.Context(), body.Symbol, "1Y"); err == nil {
			ex = loaded
		}
	}
	mdContext := renderMarkdownContext(ov, sectors, movers, annc, ex)

	systemPrompt := fmt.Sprintf(
		"You are a specialist Sri Lanka Colombo Stock Exchange (%s) research assistant. Answer clearly in plain English using ONLY the verified live market data provided below. Cite exact LKR figures and dates. Never invent prices or guarantee future returns; include a brief reminder that analysis is informational, not financial advice.\n\nLIVE MARKET CONTEXT:\n%s",
		body.Persona, mdContext,
	)

	reply, err := llm.Complete(r.Context(), cfg, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: body.Prompt},
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if strings.TrimSpace(reply) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"usedLlm":       false,
			"llmConfigured": true,
			"model":         cfg.Model,
			"reply":         "",
			"reason":        "The LLM returned an empty reply. Try again or check the model name in BYOK LLM settings.",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"usedLlm":       true,
		"llmConfigured": true,
		"model":         cfg.Model,
		"reply":         reply,
	})
}

func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))

	ov := s.store.Overview()
	sectors := s.store.Sectors()
	sort.Slice(sectors, func(i, j int) bool { return sectors[i].Pct > sectors[j].Pct })
	movers := s.store.Movers(5)
	annc, _ := s.store.Announcements()

	var explorer *cse.StockExplorerPayload
	if symbol != "" {
		if ex, err := s.store.StockExplorer(r.Context(), symbol, "1Y"); err == nil {
			explorer = ex
		}
	}

	if format == "md" || format == "markdown" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(renderMarkdownContext(ov, sectors, movers, annc, explorer)))
		return
	}

	topSectors := sectors
	if len(topSectors) > 6 {
		topSectors = topSectors[:6]
	}
	topAnnc := annc
	if len(topAnnc) > 8 {
		topAnnc = topAnnc[:8]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"exchange":            "CSE (XCOL)",
		"overview":            ov,
		"topSectors":          topSectors,
		"movers":              movers,
		"latestAnnouncements": topAnnc,
		"focusedStock":        explorer,
	})
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := s.store.Subscribe()
	defer s.store.Unsubscribe(ch)

	// Alert events go only to the owner's own connections.
	uid := s.currentUserID(r)
	alertCh := s.store.SubscribeAlerts(uid)
	defer s.store.UnsubscribeAlerts(uid, alertCh)

	// Immediately send current overview on connect.
	if b, err := json.Marshal(store.SSEEvent{
		Type:      "market_update",
		Timestamp: time.Now().UTC(),
		Payload:   s.store.Overview(),
	}); err == nil {
		fmt.Fprintf(w, "event: market_update\ndata: %s\n\n", b)
		flusher.Flush()
	}

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", sseEventName(msg), msg)
			flusher.Flush()
		case msg, open := <-alertCh:
			if !open {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", store.AlertEventType, msg)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprintf(w, ": ping %d\n\n", time.Now().Unix())
			flusher.Flush()
		}
	}
}

// sseEventName returns the SSE event name for a broadcast frame, taken from
// its "type" field, so each frame is labelled with what it actually carries.
func sseEventName(msg []byte) string {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(msg, &head); err != nil || head.Type == "" {
		return "market_update"
	}
	for _, c := range head.Type {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return "market_update"
		}
	}
	return head.Type
}

func renderMarkdownContext(ov cse.MarketOverview, sectors []cse.SectorQuote, movers cse.MarketMovers, annc []cse.Announcement, ex *cse.StockExplorerPayload) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Colombo Stock Exchange (CSE) Market Context\n")
	fmt.Fprintf(&sb, "- **Captured:** %s | **Status:** %s\n", ov.CapturedAt.Format(time.RFC3339), ov.MarketStatus)
	fmt.Fprintf(&sb, "- **ASPI:** %.2f (%+.2f%%) | **S&P SL20:** %.2f (%+.2f%%)\n", ov.ASPI.Value, ov.ASPI.Pct, ov.SNP.Value, ov.SNP.Pct)
	fmt.Fprintf(&sb, "- **Turnover:** LKR %.2fM | **Trades:** %d | **Breadth:** %d↑ / %d↓ / %d—\n", ov.Turnover/1e6, ov.Trades, ov.Breadth.Advancers, ov.Breadth.Decliners, ov.Breadth.Unchanged)
	if ov.FXUSD != nil {
		fmt.Fprintf(&sb, "- **CBSL USD/LKR:** %.2f (%s)\n", ov.FXUSD.Rate, ov.FXUSD.Date)
	}

	if ex != nil && ex.Detail != nil {
		fmt.Fprintf(&sb, "\n## Focused Security: %s (%s)\n", ex.Symbol, ex.Detail.Name)
		fmt.Fprintf(&sb, "- **Price:** LKR %.2f (%+.2f%%) | **Market Cap:** LKR %.2fB\n", ex.Detail.Price, ex.Detail.Pct, ex.Detail.MarketCap/1e9)
		fmt.Fprintf(&sb, "- **52W Range:** %.2f – %.2f | **Beta (ASPI/SL20):** %.2f / %.2f\n", ex.Detail.P12Low, ex.Detail.P12High, ex.Detail.BetaASPI, ex.Detail.BetaSL20)
		if ex.Technicals != nil {
			fmt.Fprintf(&sb, "- **Technicals:** RSI-14 %.1f (%s) | SMA-50 %.2f (%+.1f%%) | MACD %s | 1Y Return %+.1f%%\n",
				ex.Technicals.RSI14, ex.Technicals.RSILabel, ex.Technicals.SMA50, ex.Technicals.SMA50DiffPct, ex.Technicals.MACDBias, ex.Technicals.Return1Y)
		}
		if len(ex.Events) > 0 {
			fmt.Fprintf(&sb, "\n### Key Detected Price Moves & Catalysts\n")
			for i, ev := range ex.Events {
				if i >= 6 {
					break
				}
				fmt.Fprintf(&sb, "- **[%s]** LKR %.2f (%+.2f%%): %s — %s\n", ev.DateISO, ev.Price, ev.MovePct, ev.Headline, ev.Explanation)
			}
		}
	}

	if len(movers.Active) > 0 {
		fmt.Fprintf(&sb, "\n## Top Turnover Equities\n")
		for _, m := range movers.Active {
			fmt.Fprintf(&sb, "- **%s** (%s): LKR %.2f (%+.2f%%) · Turnover LKR %.2fM\n", m.ShortSymbol, m.Name, m.Price, m.Pct, m.Turnover/1e6)
		}
	}
	if len(annc) > 0 {
		fmt.Fprintf(&sb, "\n## Latest Corporate Disclosures\n")
		for i, a := range annc {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&sb, "- [%s] **%s** — %s\n", a.Date, a.Company, a.Category)
		}
	}
	return sb.String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
