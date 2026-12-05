package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/agent"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/mcpserver"
	"github.com/theetaz/cse-monitor/backend/internal/prefs"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

// AI agents (roadmap 3.1, 3.2, 3.5, C8): the Streamable HTTP MCP endpoint with personal API
// tokens, the streaming tool-calling chat, scheduled briefs and the AI chart read.

var agentShared struct {
	once    sync.Once
	reg     *tools.Registry
	mcp     *mcpserver.Server
	limiter *rateLimiter
}

func sharedTools() (*tools.Registry, *mcpserver.Server, *rateLimiter) {
	agentShared.once.Do(func() {
		agentShared.reg = tools.NewRegistry()
		agentShared.mcp = mcpserver.New(agentShared.reg)
		n := envInt("MCP_RATE_LIMIT_PER_MIN", 120)
		agentShared.limiter = newRateLimiter(n, time.Minute, n)
	})
	return agentShared.reg, agentShared.mcp, agentShared.limiter
}

func (s *Server) agentService() *agent.Service {
	reg, _, _ := sharedTools()
	return agent.NewService(s.store, reg)
}

// isAgentExpensivePath marks the AI routes of this file for the expensive-route rate limit.
func isAgentExpensivePath(p string) bool {
	return strings.HasSuffix(p, "/messages/stream") || p == "/api/v1/ai/briefs/generate" || p == DiversificationPath ||
		(strings.HasPrefix(p, "/api/v1/charts/") && strings.HasSuffix(p, "/ai-read"))
}

// MCPPath is the MCP endpoint. It sits under /api/ so the web app's reverse proxy (nginx, the
// Vite dev server) forwards it like every other API route; /mcp is an alias for clients that
// talk to the backend directly.
const MCPPath = "/api/v1/mcp"

func (s *Server) registerAgentRoutes() {
	s.mux.HandleFunc(MCPPath, s.handleMCP)
	s.mux.HandleFunc("/mcp", s.handleMCP)
	s.mux.HandleFunc("GET /api/v1/mcp/info", s.handleMCPInfo)
	s.mux.HandleFunc("GET /api/v1/tokens", s.handleListTokens)
	s.mux.HandleFunc("POST /api/v1/tokens", s.handleCreateToken)
	s.mux.HandleFunc("DELETE /api/v1/tokens/{id}", s.handleRevokeToken)
	s.mux.HandleFunc("POST /api/v1/ai/threads/{id}/messages/stream", s.handleChatMessageStream)
	s.mux.HandleFunc("GET /api/v1/ai/briefs", s.handleListBriefs)
	s.mux.HandleFunc("GET /api/v1/ai/briefs/settings", s.handleGetBriefSettings)
	s.mux.HandleFunc("POST /api/v1/ai/briefs/settings", s.handleSaveBriefSettings)
	s.mux.HandleFunc("POST /api/v1/ai/briefs/generate", s.handleGenerateBrief)
	s.mux.HandleFunc("GET /api/v1/ai/briefs/{id}", s.handleGetBrief)
	s.mux.HandleFunc("POST /api/v1/charts/{symbol}/ai-read", s.handleChartAIRead)
}

// ---- MCP over Streamable HTTP ----

const (
	tokenPrefix       = "csm_"
	mcpBodyLimit      = 1 << 20
	mcpUnauthorized   = -32001
	mcpRateLimited    = -32002
	mcpUnavailableMsg = "the MCP endpoint needs PostgreSQL for API tokens (set DATABASE_URL), or MCP_ALLOW_ANONYMOUS=true for public read-only tools"
)

func mcpError(w http.ResponseWriter, status, code int, msg string) {
	writeJSON(w, status, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": code, "message": msg}})
}

func anonymousMCP() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MCP_ALLOW_ANONYMOUS"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// mcpEnv authenticates an MCP request: "Authorization: Bearer csm_..." resolves the token's user
// and scopes. It returns the rate-limit key, or a status and message when refused.
func (s *Server) mcpEnv(r *http.Request) (tools.Env, string, int, string) {
	env := tools.Env{Store: s.store}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	raw := ""
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		raw = strings.TrimSpace(auth[7:])
	}
	if raw == "" {
		if anonymousMCP() {
			env.Scopes = []string{tools.ScopeRead}
			return env, "anon:" + clientIP(r), 0, ""
		}
		if s.store.Repo() == nil {
			return env, "", http.StatusServiceUnavailable, mcpUnavailableMsg
		}
		return env, "", http.StatusUnauthorized, "missing bearer token: create a personal API token in CSE Monitor (AI desk → Connect agents) and send it as 'Authorization: Bearer <token>'"
	}
	repo := s.store.Repo()
	if repo == nil {
		return env, "", http.StatusServiceUnavailable, mcpUnavailableMsg
	}
	if !strings.HasPrefix(raw, tokenPrefix) || len(raw) > 128 {
		return env, "", http.StatusUnauthorized, "invalid API token"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	tok, err := repo.LookupAPIToken(ctx, hashSessionToken(raw))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return env, "", http.StatusUnauthorized, "invalid, expired or revoked API token"
		}
		return env, "", http.StatusServiceUnavailable, "token lookup failed: " + err.Error()
	}
	env.UserID, env.Scopes = tok.UserID, tok.Scopes
	go func(id int64) {
		tctx, tcancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer tcancel()
		_ = repo.TouchAPIToken(tctx, id)
	}(tok.ID)
	return env, fmt.Sprintf("tok:%d", tok.ID), 0, ""
}

// handleMCP serves MCP's Streamable HTTP transport: each POST carries one JSON-RPC message (or a
// batch) and gets a JSON response. The server keeps no session and opens no server-to-client
// stream, so GET and DELETE return 405 as the transport allows.
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Mcp-Session-Id, Mcp-Protocol-Version")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		mcpError(w, http.StatusMethodNotAllowed, mcpserver.CodeInvalidRequest, "this MCP endpoint accepts POST only (no server-sent stream)")
		return
	}
	if !originAllowed(r) {
		mcpError(w, http.StatusForbidden, mcpserver.CodeInvalidRequest, "origin not allowed")
		return
	}
	_, srv, limiter := sharedTools()
	env, key, status, msg := s.mcpEnv(r)
	if status != 0 {
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Bearer realm="cse-monitor", error="invalid_token"`)
		}
		mcpError(w, status, mcpUnauthorized, msg)
		return
	}
	if ok, wait := limiter.allow(key); !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
		mcpError(w, http.StatusTooManyRequests, mcpRateLimited, "rate limit exceeded; slow down")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mcpBodyLimit))
	if err != nil {
		mcpError(w, http.StatusRequestEntityTooLarge, mcpserver.CodeInvalidRequest, "request body too large")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	out := srv.HandleMessage(ctx, env, body)
	if out == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

// publicBaseURL is PUBLIC_API_URL when set, else the scheme and host of the request.
func publicBaseURL(r *http.Request) string {
	if u := configuredPublicURL(); u != "" {
		return u
	}
	scheme := "http"
	if requestIsHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	if proxyTrust(r) {
		if fh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); fh != "" {
			host = fh
		}
	}
	return scheme + "://" + host
}

func configuredPublicURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_API_URL")), "/")
}

// handleMCPInfo describes the MCP endpoint and its tools for the "Connect agents" panel.
func (s *Server) handleMCPInfo(w http.ResponseWriter, r *http.Request) {
	reg, _, _ := sharedTools()
	type toolInfo struct {
		Name        string `json:"name"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Scope       string `json:"scope"`
	}
	list := make([]toolInfo, 0)
	for _, t := range reg.All() {
		list = append(list, toolInfo{Name: t.Name, Title: t.Title, Description: t.Description, Scope: t.Scope})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"endpoint":         publicBaseURL(r) + MCPPath,
		"endpointPath":     MCPPath,
		"publicUrlSet":     configuredPublicURL() != "",
		"transport":        "streamable-http",
		"protocolVersions": mcpserver.SupportedVersions,
		"server":           map[string]string{"name": mcpserver.ServerName, "version": mcpserver.ServerVersion},
		"scopes": []map[string]string{
			{"id": tools.ScopeRead, "label": "Market data (read-only)", "description": "Quotes, screener, financials, ownership, events, macro, news and chart technicals."},
			{"id": tools.ScopePortfolio, "label": "My portfolios and watchlists (read-only)", "description": "Lets the agent read your own holdings and watchlists. Nothing can be changed."},
		},
		"anonymous":     anonymousMCP(),
		"tokensEnabled": s.store.Repo() != nil,
		"tools":         list,
	})
}

// ---- Personal API tokens ----

type tokenBody struct {
	Name        string   `json:"name"`
	Scopes      []string `json:"scopes"`
	ExpiresDays int      `json:"expiresDays"`
}

func newRawToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// normalizeScopes keeps known scopes and always includes read.
func normalizeScopes(in []string) ([]string, error) {
	set := map[string]bool{tools.ScopeRead: true}
	for _, sc := range in {
		sc = strings.TrimSpace(sc)
		if sc == "" {
			continue
		}
		known := false
		for _, k := range tools.KnownScopes {
			if k == sc {
				known = true
			}
		}
		if !known {
			return nil, fmt.Errorf("unknown scope %q (allowed: %s)", sc, strings.Join(tools.KnownScopes, ", "))
		}
		set[sc] = true
	}
	out := []string{}
	for _, k := range tools.KnownScopes {
		if set[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"tokens": []db.APIToken{}, "personal": false})
		return
	}
	list, err := repo.ListAPITokens(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	u := s.sessionUser(r)
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list, "personal": true, "guest": u != nil && u.Kind == "guest"})
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body tokenBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = "MCP client"
	}
	if len(name) > 60 {
		writeError(w, http.StatusBadRequest, "name must be at most 60 characters")
		return
	}
	scopes, err := normalizeScopes(body.Scopes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpiresDays < 0 || body.ExpiresDays > 365 {
		writeError(w, http.StatusBadRequest, "expiresDays must be 0 (never) to 365")
		return
	}
	var expires *time.Time
	if body.ExpiresDays > 0 {
		t := time.Now().Add(time.Duration(body.ExpiresDays) * 24 * time.Hour)
		expires = &t
	}
	raw, err := newRawToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate a token")
		return
	}
	tok, err := repo.CreateAPIToken(r.Context(), uid, name, hashSessionToken(raw), raw[:len(tokenPrefix)+6], scopes, expires)
	if err != nil {
		if errors.Is(err, db.ErrTooManyTokens) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": raw, "info": tok,
		"note": "Copy this token now; it is stored only as a hash and cannot be shown again."})
}

func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid token id")
		return
	}
	if err := repo.RevokeAPIToken(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Streaming tool-calling chat ----

// handleChatMessageStream answers a chat turn as Server-Sent Events: "step", "tool_call",
// "tool_result" and "notice" while the loop runs, then "done" with the stored turn (or "error").
func (s *Server) handleChatMessageStream(w http.ResponseWriter, r *http.Request) {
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
	flusher, canFlush := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	var mu sync.Mutex
	send := func(event string, v any) {
		b, _ := json.Marshal(v)
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		if canFlush {
			flusher.Flush()
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	send("start", map[string]any{"model": cfg.Model, "usesModel": cfg.Enabled()})
	res, err := s.agentService().Turn(ctx, uid, id, body.Content, body.Persona, cfg, func(ev llm.AgentEvent) { send(ev.Type, ev) })
	if err != nil {
		send("error", map[string]string{"error": err.Error()})
		return
	}
	send("done", res)
}

// ---- Morning brief and news digest ----

func (s *Server) handleListBriefs(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"briefs": []db.Brief{}, "personal": false})
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != store.BriefMorning && kind != store.BriefDigest {
		writeError(w, http.StatusBadRequest, "kind must be morning or digest")
		return
	}
	list, err := repo.ListBriefs(r.Context(), uid, kind, 90)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"briefs": list, "personal": true})
}

func (s *Server) handleGetBrief(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid brief id")
		return
	}
	b, err := repo.GetBrief(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var sum llm.Summary
	_ = json.Unmarshal(b.Payload, &sum)
	b.Payload = nil
	writeJSON(w, http.StatusOK, map[string]any{"brief": b, "summary": sum})
}

func briefSchedule() map[string]any {
	return map[string]any{
		"timezone":        "Asia/Colombo",
		"morning":         map[string]string{"earliest": store.MorningEarliest, "latest": store.MorningLatest},
		"digest":          map[string]string{"earliest": store.DigestEarliest, "latest": store.DigestLatest},
		"tradingDaysOnly": true,
		"usesServerModel": llm.ResolveConfig(llm.Config{}).Enabled(),
		"note":            "Scheduled briefs use the server's AI model when one is configured (LLM_API_KEY); keys saved in your browser are never stored on the server, so without a server key the scheduled brief is the structured summary.",
	}
}

func (s *Server) handleGetBriefSettings(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"settings": db.DefaultBriefSettings(), "personal": false, "schedule": briefSchedule()})
		return
	}
	set, err := repo.GetBriefSettings(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": set, "personal": true, "schedule": briefSchedule(), "push": s.store.PushStatus()})
}

func (s *Server) handleSaveBriefSettings(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body db.BriefSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := store.ValidateBriefSettings(body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := repo.SaveBriefSettings(r.Context(), uid, body); err != nil {
		writeRepoErr(w, err)
		return
	}
	set, _ := repo.GetBriefSettings(r.Context(), uid)
	writeJSON(w, http.StatusOK, map[string]any{"settings": set, "personal": true, "schedule": briefSchedule()})
}

func (s *Server) handleGenerateBrief(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Kind    string     `json:"kind"`
		LLM     llm.Config `json:"llm"`
		Deliver bool       `json:"deliver"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	cfg := llm.ResolveConfig(body.LLM.WithLang(prefs.RequestLanguage(r)))
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	b, sum, err := s.store.GenerateBrief(ctx, uid, body.Kind, cfg, "manual")
	if err != nil {
		writeAIError(w, err)
		return
	}
	if body.Deliver {
		set, _ := repo.GetBriefSettings(ctx, uid)
		if err := s.store.DeliverBrief(ctx, uid, b, sum, set.Push); err != nil {
			writeAIError(w, err)
			return
		}
	}
	b.Payload = nil
	writeJSON(w, http.StatusOK, map[string]any{"brief": b, "summary": sum})
}

// ---- AI chart read (C8) ----

func (s *Server) handleChartAIRead(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LLM        llm.Config `json:"llm"`
		Indicators []string   `json:"indicators"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
	}
	cfg := llm.ResolveConfig(body.LLM.WithLang(prefs.RequestLanguage(r)))
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	sum, analysis, err := s.store.ChartAIRead(ctx, s.resolveSymbol(r.PathValue("symbol")), body.Indicators, cfg, true)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum, "analysis": analysis})
}
