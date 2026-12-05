package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/prefs"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerAIRoutes mounts AI summaries, filing summaries and saved stock chats (Phase 2 item
// 2.13). Every answer is grounded in stored data and cites it; with no LLM key the routes return
// a labelled structured summary or fact lookup.
func (s *Server) registerAIRoutes() {
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/ai/summary", s.handleAISummaryGet)
	s.mux.HandleFunc("POST /api/v1/stocks/{symbol}/ai/summary", s.handleAISummaryPost)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/ai/facts", s.handleAIFacts)
	s.mux.HandleFunc("POST /api/v1/stocks/{symbol}/filings/summary", s.handleFilingSummary)
	s.mux.HandleFunc("POST /api/v1/ai/compare/summary", s.handleCompareSummary)
	s.mux.HandleFunc("GET /api/v1/ai/threads", s.handleListChatThreads)
	s.mux.HandleFunc("POST /api/v1/ai/threads", s.handleCreateChatThread)
	s.mux.HandleFunc("GET /api/v1/ai/threads/{id}", s.handleGetChatThread)
	s.mux.HandleFunc("PATCH /api/v1/ai/threads/{id}", s.handleRenameChatThread)
	s.mux.HandleFunc("DELETE /api/v1/ai/threads/{id}", s.handleDeleteChatThread)
	s.mux.HandleFunc("POST /api/v1/ai/threads/{id}/messages", s.handleChatMessage)
	s.mux.HandleFunc("GET /api/v1/ai/threads/{id}/export.md", s.handleExportChatThread)
}

type aiRequest struct {
	LLM     llm.Config `json:"llm"`
	Refresh bool       `json:"refresh"`
	PDFURL  string     `json:"pdfUrl"`
	Symbols []string   `json:"symbols"`
	Content string     `json:"content"`
	Title   string     `json:"title"`
	Scope   string     `json:"scope"`   // stock (default) | market
	Persona string     `json:"persona"` // persona agent id (agent.Personas); "" = general assistant
}

func decodeAIRequest(w http.ResponseWriter, r *http.Request) (aiRequest, llm.Config, bool) {
	var body aiRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return body, llm.Config{}, false
		}
	}
	cfg := llm.ResolveConfig(body.LLM.WithLang(prefs.RequestLanguage(r)))
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return body, cfg, false
	}
	return body, cfg, true
}

func writeAIError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNoDatabase):
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL not configured (set DATABASE_URL)")
	case errors.Is(err, store.ErrFilingNotParsed), errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "timed out building the answer")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

// handleAISummaryGet returns the cached AI summary while the data is unchanged, otherwise the
// structured summary. It never calls the model.
func (s *Server) handleAISummaryGet(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	sum, err := s.store.StockAISummary(ctx, s.resolveSymbol(r.PathValue("symbol")), llm.ResolveConfig(llm.Config{Lang: prefs.RequestLanguage(r)}), false, false)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleAISummaryPost(w http.ResponseWriter, r *http.Request) {
	body, cfg, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	sum, err := s.store.StockAISummary(ctx, s.resolveSymbol(r.PathValue("symbol")), cfg, true, body.Refresh)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleAIFacts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.store.StockFactPack(ctx, s.resolveSymbol(r.PathValue("symbol")))
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleFilingSummary(w http.ResponseWriter, r *http.Request) {
	body, cfg, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(body.PDFURL) == "" {
		writeError(w, http.StatusBadRequest, "pdfUrl is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	sum, err := s.store.FilingAISummary(ctx, s.resolveSymbol(r.PathValue("symbol")), strings.TrimSpace(body.PDFURL), cfg, true, body.Refresh)
	if err != nil {
		if errors.Is(err, store.ErrFilingNotParsed) {
			writeError(w, http.StatusNotFound, "this filing has not been parsed yet, so there is nothing to summarise; parse the company's filings first")
			return
		}
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) normalizeSymbols(raw []string) []string {
	var out []string
	for _, sym := range raw {
		if sym = strings.TrimSpace(sym); sym != "" {
			out = append(out, s.resolveSymbol(sym))
		}
	}
	return out
}

func (s *Server) handleCompareSummary(w http.ResponseWriter, r *http.Request) {
	body, cfg, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	syms := s.normalizeSymbols(body.Symbols)
	if len(syms) != 2 {
		writeError(w, http.StatusBadRequest, "symbols must name exactly two stocks")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	sum, err := s.store.CompareAISummary(ctx, syms, cfg, cfg.Enabled(), body.Refresh)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// ---- Saved chats ----

func (s *Server) chatUser(w http.ResponseWriter, r *http.Request) (*db.Repo, string, bool) {
	repo := s.requireRepo(w)
	if repo == nil {
		return nil, "", false
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "sign in (or start a guest session) to keep chat history")
		return nil, "", false
	}
	return repo, uid, true
}

func threadID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid thread id")
		return 0, false
	}
	return id, true
}

func (s *Server) handleListChatThreads(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"threads": []db.ChatThread{}, "personal": false})
		return
	}
	sym := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol")))
	if sym != "" {
		sym = s.resolveSymbol(sym)
	}
	scope := r.URL.Query().Get("scope")
	if scope != "" && scope != "stock" && scope != "market" {
		writeError(w, http.StatusBadRequest, "scope must be stock or market")
		return
	}
	list, err := repo.ListScopedChatThreads(r.Context(), uid, sym, scope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []db.ChatThread{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": list, "personal": true})
}

func defaultThreadTitle(syms []string) string {
	short := make([]string, len(syms))
	for i, s := range syms {
		short[i] = strings.SplitN(s, ".", 2)[0]
	}
	if len(short) == 2 {
		return short[0] + " vs " + short[1]
	}
	return short[0] + " research"
}

func (s *Server) handleCreateChatThread(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	body, _, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	syms := s.normalizeSymbols(body.Symbols)
	scope := "stock"
	if body.Scope == "market" {
		scope, syms = "market", []string{}
	} else if len(syms) < 1 || len(syms) > 2 {
		writeError(w, http.StatusBadRequest, "symbols must name one stock, or two to compare (or set scope to market)")
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		if scope == "market" {
			title = "Market chat · " + time.Now().In(time.FixedZone("+0530", 19800)).Format("2 Jan 15:04")
		} else {
			title = defaultThreadTitle(syms)
		}
	}
	if len(title) > 120 {
		title = title[:120]
	}
	th, err := repo.CreateScopedChatThread(r.Context(), uid, title, scope, syms)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, th)
}

func (s *Server) handleGetChatThread(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	id, ok := threadID(w, r)
	if !ok {
		return
	}
	th, err := repo.GetChatThread(r.Context(), uid, id)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, th)
}

func (s *Server) handleRenameChatThread(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	id, ok := threadID(w, r)
	if !ok {
		return
	}
	body, _, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || len(title) > 120 {
		writeError(w, http.StatusBadRequest, "title must be 1 to 120 characters")
		return
	}
	if err := repo.RenameChatThread(r.Context(), uid, id, title); err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "title": title})
}

func (s *Server) handleDeleteChatThread(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	id, ok := threadID(w, r)
	if !ok {
		return
	}
	if err := repo.DeleteChatThread(r.Context(), uid, id); err != nil {
		writeAIError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleChatMessage(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	id, ok := threadID(w, r)
	if !ok {
		return
	}
	body, cfg, ok := decodeAIRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	res, err := s.agentService().Turn(ctx, uid, id, body.Content, body.Persona, cfg, nil)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportChatThread(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.chatUser(w, r)
	if !ok {
		return
	}
	id, ok := threadID(w, r)
	if !ok {
		return
	}
	title, md, err := s.store.ChatThreadMarkdown(r.Context(), uid, id)
	if err != nil {
		writeAIError(w, err)
		return
	}
	name := strings.Trim(unsafeFileChars.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if name == "" {
		name = "chat"
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.md"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(md))
}
