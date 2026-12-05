package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

func newTestServer() (*Server, tools.Env) {
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.ReplaceQuotesForTest([]cse.StockQuote{{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC", Price: 20}})
	return New(tools.NewRegistry()), tools.Env{Store: st, Scopes: []string{tools.ScopeRead}}
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return m
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	s, env := newTestServer()
	for req, want := range map[string]string{"2025-03-26": "2025-03-26", "2024-11-05": "2024-11-05", "1999-01-01": SupportedVersions[0], "": SupportedVersions[0]} {
		out := s.HandleMessage(context.Background(), env, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+req+`"}}`))
		res := decode(t, out)["result"].(map[string]any)
		if res["protocolVersion"] != want {
			t.Errorf("requested %q got %v", req, res["protocolVersion"])
		}
		if res["serverInfo"].(map[string]any)["name"] != ServerName {
			t.Error("server name")
		}
	}
}

func TestToolsListHidesUserToolsFromReadOnlyTokens(t *testing.T) {
	s, env := newTestServer()
	out := string(s.HandleMessage(context.Background(), env, []byte(`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)))
	if !strings.Contains(out, `"cse_quote"`) || strings.Contains(out, "my_portfolios") || !strings.Contains(out, `"readOnlyHint":true`) {
		t.Fatalf("tools/list = %.400s", out)
	}
	env.UserID, env.Scopes = "u1", []string{tools.ScopeRead, tools.ScopePortfolio}
	out = string(s.HandleMessage(context.Background(), env, []byte(`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)))
	if !strings.Contains(out, "my_portfolios") {
		t.Fatal("portfolio scope should list my_portfolios")
	}
}

func TestToolsCall(t *testing.T) {
	s, env := newTestServer()
	ctx := context.Background()
	m := decode(t, s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"cse_quote","arguments":{"symbols":["JKH"]}}}`)))
	res := m["result"].(map[string]any)
	if res["isError"] != false || !strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "JKH.N0000") {
		t.Fatalf("call = %v", m)
	}
	// A failing tool is a tool error result, not a protocol error.
	m = decode(t, s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"my_portfolios"}}`)))
	if m["result"].(map[string]any)["isError"] != true {
		t.Fatalf("forbidden tool = %v", m)
	}
	m = decode(t, s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`)))
	if m["error"].(map[string]any)["code"].(float64) != CodeInvalidParams {
		t.Fatalf("unknown tool = %v", m)
	}
	m = decode(t, s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","id":5,"method":"bogus"}`)))
	if m["error"].(map[string]any)["code"].(float64) != CodeMethodNotFound {
		t.Fatalf("bogus method = %v", m)
	}
}

func TestNotificationsBatchesAndResponses(t *testing.T) {
	s, env := newTestServer()
	ctx := context.Background()
	if out := s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); out != nil {
		t.Fatalf("notification answered: %s", out)
	}
	if out := s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"2.0","id":9,"result":{}}`)); out != nil {
		t.Fatalf("client response answered: %s", out)
	}
	out := s.HandleMessage(ctx, env, []byte(`[{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"prompts/list"}]`))
	var batch []map[string]any
	if err := json.Unmarshal(out, &batch); err != nil || len(batch) != 2 {
		t.Fatalf("batch = %s (%v)", out, err)
	}
	if out := s.HandleMessage(ctx, env, []byte(`{not json`)); decode(t, out)["error"].(map[string]any)["code"].(float64) != CodeParseError {
		t.Fatalf("parse error = %s", out)
	}
	if out := s.HandleMessage(ctx, env, []byte(`{"jsonrpc":"1.0","id":1,"method":"ping"}`)); decode(t, out)["error"] == nil {
		t.Fatalf("bad version accepted: %s", out)
	}
}
