package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeExec struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeExec) Defs() []ToolDef {
	return []ToolDef{{Name: "cse_quote", Description: "quotes", Parameters: map[string]any{"type": "object"}}}
}

func (f *fakeExec) Execute(_ context.Context, name string, args json.RawMessage) (ToolOutput, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+string(args))
	f.mu.Unlock()
	if strings.Contains(string(args), "FAIL") {
		return ToolOutput{}, errors.New("boom")
	}
	return ToolOutput{Content: `{"symbol":"JKH.N0000","price":20.5}`, Label: name + "(JKH)", Summary: "Quotes (live tool result)"}, nil
}

// scripted serves one canned completion per request and records the requests.
type scripted struct {
	mu       sync.Mutex
	replies  []string
	requests []map[string]any
}

func (s *scripted) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(b, &req)
		s.mu.Lock()
		s.requests = append(s.requests, req)
		i := len(s.requests) - 1
		s.mu.Unlock()
		if i >= len(s.replies) {
			t.Errorf("unexpected request %d", i+1)
			http.Error(w, "no more", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, s.replies[i])
	}
}

func toolCallReply(id, name, args string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": nil,
			"tool_calls": []any{map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}}}}},
		"usage": map[string]any{"total_tokens": 1000},
	})
	return string(b)
}

func textReply(text string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": text}}},
		"usage": map[string]any{"total_tokens": 500}})
	return string(b)
}

func testPack() *FactPack {
	p := NewFactPack("JKH.N0000", "John Keells")
	p.Add("Price", "Last price", "LKR 20.50", "CSE", "2026-12-04")
	return p
}

func TestRunAgentCallsToolsAndCites(t *testing.T) {
	sc := &scripted{replies: []string{
		toolCallReply("c1", "cse_quote", `{"symbols":["JKH"]}`),
		textReply("JKH last traded at LKR 20.50 [F1], unchanged in the live quote [T1]. Also [T9]."),
	}}
	srv := httptest.NewServer(sc.handler(t))
	defer srv.Close()
	ex := &fakeExec{}
	var events []string
	opts := AgentOptions{MaxSteps: 3, TokenBudget: 10000, OnEvent: func(e AgentEvent) { events = append(events, e.Type) }}
	p := testPack()
	r := RunAgent(context.Background(), Config{BaseURL: srv.URL, APIKey: "k", Model: "m"}, "intro", p, nil, "price?", ex, opts)
	if !r.UsedLLM || r.Label != "AI answer (with tools)" || r.StoppedBy != "answer" || r.Steps != 2 {
		t.Fatalf("reply = %+v", r)
	}
	if len(r.ToolCalls) != 1 || r.ToolCalls[0].Ref != "T1" || r.ToolCalls[0].Label != "cse_quote(JKH)" {
		t.Fatalf("tool calls = %+v", r.ToolCalls)
	}
	if len(r.Citations) != 2 || r.Citations[1].ID != "T1" || r.Citations[1].Section != "Tool" {
		t.Fatalf("citations = %+v", r.Citations)
	}
	if len(r.Unknown) != 1 || r.Unknown[0] != "T9" {
		t.Fatalf("unknown = %v", r.Unknown)
	}
	if r.TokensUsed != 1500 {
		t.Fatalf("tokens = %d", r.TokensUsed)
	}
	if got := strings.Join(events, ","); got != "step,tool_call,tool_result,step" {
		t.Fatalf("events = %s", got)
	}
	// The second request carries the tool result labelled [T1].
	msgs := sc.requests[1]["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	if last["role"] != "tool" || last["tool_call_id"] != "c1" || !strings.HasPrefix(last["content"].(string), "[T1] result of cse_quote(JKH)") {
		t.Fatalf("tool message = %v", last)
	}
	if sc.requests[0]["tool_choice"] != "auto" {
		t.Fatalf("tool_choice = %v", sc.requests[0]["tool_choice"])
	}
}

func TestRunAgentStepLimitForbidsMoreCalls(t *testing.T) {
	sc := &scripted{replies: []string{
		toolCallReply("c1", "cse_quote", `{"symbols":["JKH"]}`),
		// No usage block: the loop must estimate the tokens instead.
		`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Answer from gathered data [T1]."}}]}`,
	}}
	srv := httptest.NewServer(sc.handler(t))
	defer srv.Close()
	r := RunAgent(context.Background(), Config{BaseURL: srv.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "q", &fakeExec{}, AgentOptions{MaxSteps: 1, TokenBudget: 10000})
	if r.StoppedBy != "step_limit" || len(sc.requests) != 2 || sc.requests[1]["tool_choice"] != "none" {
		t.Fatalf("stopped=%s requests=%d choice=%v", r.StoppedBy, len(sc.requests), sc.requests[1]["tool_choice"])
	}
	if r.TokensUsed == 0 {
		t.Fatal("estimated tokens should be counted when usage is missing")
	}
}

func TestRunAgentTokenBudgetAndDuplicates(t *testing.T) {
	two := `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[` +
		`{"id":"a","type":"function","function":{"name":"cse_quote","arguments":"{\"symbols\":[\"JKH\"]}"}},` +
		`{"id":"b","type":"function","function":{"name":"cse_quote","arguments":"{\"symbols\":[\"JKH\"]}"}},` +
		`{"id":"c","type":"function","function":{"name":"cse_quote","arguments":"{\"symbols\":[\"FAIL\"]}"}}]}}],"usage":{"total_tokens":5000}}`
	sc := &scripted{replies: []string{two, textReply("done [T1]")}}
	srv := httptest.NewServer(sc.handler(t))
	defer srv.Close()
	ex := &fakeExec{}
	r := RunAgent(context.Background(), Config{BaseURL: srv.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "q", ex, AgentOptions{MaxSteps: 5, TokenBudget: 4000})
	if len(ex.calls) != 2 {
		t.Fatalf("executed %v, want the duplicate skipped", ex.calls)
	}
	if len(r.ToolCalls) != 2 || r.ToolCalls[1].Error != "boom" {
		t.Fatalf("records = %+v", r.ToolCalls)
	}
	if r.StoppedBy != "token_budget" || sc.requests[1]["tool_choice"] != "none" {
		t.Fatalf("stopped=%s", r.StoppedBy)
	}
}

func TestRunAgentFallbacks(t *testing.T) {
	// No model configured: labelled fact lookup, no tools run.
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_API_KEY", "")
	ex := &fakeExec{}
	r := RunAgent(context.Background(), Config{}, "intro", testPack(), nil, "last price", ex, AgentOptions{MaxSteps: 2})
	if r.UsedLLM || r.StoppedBy != "no_model" || len(ex.calls) != 0 || !strings.Contains(r.Reason, NotConfiguredReason) {
		t.Fatalf("no-model reply = %+v", r)
	}
	// Endpoint without tool support: plain grounded chat.
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		n++
		if strings.Contains(string(b), `"tools"`) {
			http.Error(w, `{"error":"tools are not supported by this model"}`, 400)
			return
		}
		_, _ = io.WriteString(w, textReply("Price is LKR 20.50 [F1]."))
	}))
	defer srv.Close()
	r = RunAgent(context.Background(), Config{BaseURL: srv.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "q", ex, AgentOptions{MaxSteps: 2})
	if r.StoppedBy != "no_tools" || !r.UsedLLM || len(r.Citations) != 1 || !strings.Contains(r.Reason, "does not accept tool calls") || n != 2 {
		t.Fatalf("no-tools reply = %+v (requests %d)", r, n)
	}
}
