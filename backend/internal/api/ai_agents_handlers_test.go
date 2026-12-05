package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestNormalizeScopes(t *testing.T) {
	got, err := normalizeScopes(nil)
	if err != nil || strings.Join(got, ",") != "read" {
		t.Fatalf("default = %v %v", got, err)
	}
	got, err = normalizeScopes([]string{" portfolio:read ", "read", ""})
	if err != nil || strings.Join(got, ",") != "read,portfolio:read" {
		t.Fatalf("both = %v %v", got, err)
	}
	if _, err := normalizeScopes([]string{"write"}); err == nil {
		t.Fatal("unknown scope accepted")
	}
}

func TestIsAgentExpensivePath(t *testing.T) {
	for p, want := range map[string]bool{
		"/api/v1/ai/threads/4/messages/stream": true,
		"/api/v1/ai/briefs/generate":           true,
		"/api/v1/charts/JKH.N0000/ai-read":     true,
		"/api/v1/charts/JKH.N0000/signals":     false,
		"/api/v1/ai/briefs":                    false,
		"/api/v1/ai/diversification":           true,
		"/api/v1/ai/personas":                  false,
	} {
		if isAgentExpensivePath(p) != want {
			t.Errorf("%s: want %v", p, want)
		}
	}
}

func TestNewRawToken(t *testing.T) {
	a, err := newRawToken()
	b, _ := newRawToken()
	if err != nil || !strings.HasPrefix(a, tokenPrefix) || len(a) != len(tokenPrefix)+43 || a == b {
		t.Fatalf("tokens %q %q %v", a, b, err)
	}
}

func mcpPost(srv *Server, body string, hdr map[string]string) *httptest.ResponseRecorder {
	return mcpPostTo(srv, MCPPath, body, hdr)
}

func mcpPostTo(srv *Server, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestMCPEndpointWithoutDatabase(t *testing.T) {
	t.Setenv("MCP_ALLOW_ANONYMOUS", "")
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.ReplaceQuotesForTest([]cse.StockQuote{{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC", Price: 20}})
	srv := NewServer(st)

	for _, path := range []string{"/mcp", MCPPath} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
	}
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	if rec := mcpPost(srv, ping, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no db, no token = %d %s", rec.Code, rec.Body.String())
	}
	if rec := mcpPost(srv, ping, map[string]string{"Authorization": "Bearer csm_x"}); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no db, token = %d", rec.Code)
	}
	if rec := mcpPost(srv, ping, map[string]string{"Origin": "https://evil.example"}); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", rec.Code)
	}

	t.Setenv("MCP_ALLOW_ANONYMOUS", "true")
	rec := mcpPost(srv, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"cse_quote","arguments":{"symbols":"JKH"}}}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "JKH.N0000") {
		t.Fatalf("anonymous call = %d %s", rec.Code, rec.Body.String())
	}
	if rec := mcpPostTo(srv, "/mcp", `{"jsonrpc":"2.0","id":5,"method":"ping"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("/mcp alias = %d", rec.Code)
	}
	if rec := mcpPost(srv, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("notification = %d", rec.Code)
	}
	rec = mcpPost(srv, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, nil)
	if strings.Contains(rec.Body.String(), "my_portfolios") {
		t.Fatal("anonymous callers must not see portfolio tools")
	}

	info := httptest.NewRecorder()
	srv.ServeHTTP(info, httptest.NewRequest(http.MethodGet, "/api/v1/mcp/info", nil))
	var body map[string]any
	_ = json.Unmarshal(info.Body.Bytes(), &body)
	if !strings.HasSuffix(body["endpoint"].(string), MCPPath) || body["tokensEnabled"] != false || body["anonymous"] != true {
		t.Fatalf("info = %s", info.Body.String())
	}
}

// TestAgentsIntegration exercises API tokens, the authenticated MCP endpoint, briefs and the
// market chat against PostgreSQL (DATABASE_URL), without any AI model.
func TestAgentsIntegration(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("MCP_ALLOW_ANONYMOUS", "")
	srv := newDBServer(t)
	a := &client{t: t, srv: srv}
	if rec := a.do("POST", "/api/v1/tokens", `{}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token without session = %d", rec.Code)
	}
	a.do("POST", "/api/v1/auth/guest", "", nil)
	a.do("POST", "/api/v1/watchlist", `{"symbol":"DIAL"}`, nil)
	if rec := a.do("POST", "/api/v1/portfolio", `{"symbol":"JKH","shares":10,"avgCost":20}`, nil); rec.Code != http.StatusCreated {
		t.Fatalf("add holding = %d %s", rec.Code, rec.Body.String())
	}

	if rec := a.do("POST", "/api/v1/tokens", `{"scopes":["admin"]}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad scope = %d", rec.Code)
	}
	rec := a.do("POST", "/api/v1/tokens", `{"name":"Claude Desktop","scopes":["portfolio:read"],"expiresDays":30}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
		Info  struct {
			ID     int64    `json:"id"`
			Scopes []string `json:"scopes"`
		} `json:"info"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if !strings.HasPrefix(created.Token, "csm_") || len(created.Info.Scopes) != 2 {
		t.Fatalf("created = %s", rec.Body.String())
	}
	rec = a.do("GET", "/api/v1/tokens", "", nil)
	if strings.Contains(rec.Body.String(), created.Token) || !strings.Contains(rec.Body.String(), "Claude Desktop") {
		t.Fatalf("list leaks token or misses it: %s", rec.Body.String())
	}

	auth := map[string]string{"Authorization": "Bearer " + created.Token}
	if rec := mcpPost(srv, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, nil); rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("missing token = %d", rec.Code)
	}
	if rec := mcpPost(srv, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"Authorization": "Bearer csm_wrong"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d", rec.Code)
	}
	rec = mcpPost(srv, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"my_watchlists"}}`, auth)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DIAL") || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("my_watchlists = %d %s", rec.Code, rec.Body.String())
	}
	rec = mcpPost(srv, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"my_portfolios"}}`, auth)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) || !strings.Contains(rec.Body.String(), "JKH.N0000") {
		t.Fatalf("my_portfolios = %d %s", rec.Code, rec.Body.String())
	}

	// Another user cannot revoke it; the owner can, and it stops working at once.
	b := &client{t: t, srv: srv}
	b.do("POST", "/api/v1/auth/guest", "", nil)
	path := "/api/v1/tokens/" + itoa(created.Info.ID)
	if rec := b.do("DELETE", path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign revoke = %d", rec.Code)
	}
	if rec := a.do("DELETE", path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body.String())
	}
	if rec := mcpPost(srv, `{"jsonrpc":"2.0","id":4,"method":"ping"}`, auth); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token = %d", rec.Code)
	}

	// Brief settings and an on-demand brief (structured template without a model).
	if rec := a.do("POST", "/api/v1/ai/briefs/settings", `{"morningEnabled":true,"morningTime":"10:00","digestTime":"16:00"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad time = %d", rec.Code)
	}
	rec = a.do("POST", "/api/v1/ai/briefs/settings", `{"morningEnabled":true,"morningTime":"08:30","digestEnabled":false,"digestTime":"16:00","push":true}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"morningTime":"08:30"`) {
		t.Fatalf("save settings = %d %s", rec.Code, rec.Body.String())
	}
	rec = a.do("POST", "/api/v1/ai/briefs/generate", `{"kind":"morning","deliver":true}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"usedLlm":false`) || !strings.Contains(rec.Body.String(), "Morning brief") {
		t.Fatalf("generate = %d %s", rec.Code, rec.Body.String())
	}
	var gen struct {
		Brief struct {
			ID int64 `json:"id"`
		} `json:"brief"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &gen)
	if rec := a.do("GET", "/api/v1/ai/briefs", "", nil); !strings.Contains(rec.Body.String(), `"kind":"morning"`) {
		t.Fatalf("list briefs = %s", rec.Body.String())
	}
	if rec := a.do("GET", "/api/v1/ai/briefs/"+itoa(gen.Brief.ID), "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"summary"`) {
		t.Fatalf("get brief = %d %s", rec.Code, rec.Body.String())
	}
	if rec := b.do("GET", "/api/v1/ai/briefs/"+itoa(gen.Brief.ID), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("foreign brief = %d", rec.Code)
	}
	if rec := a.do("GET", "/api/v1/notifications", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "morning_brief") {
		t.Fatalf("brief not in notification centre: %s", rec.Body.String())
	}

	// Market-wide chat: no symbols, scope market, no-key fallback over the streaming endpoint.
	rec = a.do("POST", "/api/v1/ai/threads", `{"scope":"market"}`, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"scope":"market"`) {
		t.Fatalf("market thread = %d %s", rec.Code, rec.Body.String())
	}
	var th struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &th)
	rec = a.do("POST", "/api/v1/ai/threads/"+itoa(th.ID)+"/messages/stream", `{"content":"How did the market do?"}`, nil)
	out := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(out, "event: start") || !strings.Contains(out, "event: done") || !strings.Contains(out, `"stoppedBy":"no_model"`) {
		t.Fatalf("stream = %d %s", rec.Code, out)
	}
	if rec := a.do("GET", "/api/v1/ai/threads?scope=market", "", nil); !strings.Contains(rec.Body.String(), "Market chat") {
		t.Fatalf("market threads = %s", rec.Body.String())
	}
	if rec := a.do("GET", "/api/v1/ai/threads?scope=stock", "", nil); strings.Contains(rec.Body.String(), "Market chat") {
		t.Fatalf("stock threads include market chat: %s", rec.Body.String())
	}
}
