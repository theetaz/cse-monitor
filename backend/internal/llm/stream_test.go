package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func sseChunk(delta map[string]any, finish string) string {
	ch := map[string]any{"delta": delta}
	if finish != "" {
		ch["finish_reason"] = finish
	}
	b, _ := json.Marshal(map[string]any{"choices": []any{ch}})
	return "data: " + string(b) + "\n\n"
}

// streamServer answers each request with the next script entry: a list of SSE bodies when the
// request asks to stream, a JSON body otherwise.
type streamServer struct {
	mu       sync.Mutex
	streams  [][]string
	json     []string
	rejectSt bool
	requests []map[string]any
}

func (s *streamServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(b, &req)
		s.mu.Lock()
		s.requests = append(s.requests, req)
		s.mu.Unlock()
		if req["stream"] == true {
			if s.rejectSt {
				http.Error(w, `{"error":{"message":"stream is not supported for this model"}}`, http.StatusBadRequest)
				return
			}
			s.mu.Lock()
			if len(s.streams) == 0 {
				s.mu.Unlock()
				t.Error("unexpected streamed request")
				http.Error(w, "no more", 500)
				return
			}
			body := s.streams[0]
			s.streams = s.streams[1:]
			s.mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			for _, c := range body {
				_, _ = io.WriteString(w, c)
				w.(http.Flusher).Flush()
			}
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		s.mu.Lock()
		if len(s.json) == 0 {
			s.mu.Unlock()
			t.Error("unexpected request")
			http.Error(w, "no more", 500)
			return
		}
		body := s.json[0]
		s.json = s.json[1:]
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

func streamOpts(events *[]AgentEvent) AgentOptions {
	var mu sync.Mutex
	return AgentOptions{MaxSteps: 4, TokenBudget: 50000, Stream: true, OnEvent: func(e AgentEvent) {
		mu.Lock()
		*events = append(*events, e)
		mu.Unlock()
	}}
}

func deltaText(events []AgentEvent, step int) string {
	var b strings.Builder
	for _, e := range events {
		if e.Type == "delta" && e.Step == step {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func TestRunAgentStreamsToolCallsAndAnswer(t *testing.T) {
	srv := &streamServer{streams: [][]string{
		{ // step 1: a tool call split across chunks
			sseChunk(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "c1", "type": "function",
				"function": map[string]any{"name": "cse_quote", "arguments": `{"symbols":`}}}}, ""),
			sseChunk(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "function": map[string]any{"arguments": `["JKH"]}`}}}}, "tool_calls"),
		},
		{ // step 2: the answer, token by token
			sseChunk(map[string]any{"content": "JKH last traded "}, ""),
			sseChunk(map[string]any{"content": "at LKR 20.50 "}, ""),
			sseChunk(map[string]any{"content": "[T1]."}, "stop"),
		},
	}}
	ts := httptest.NewServer(srv.handler(t))
	defer ts.Close()
	exec := &fakeExec{}
	var events []AgentEvent
	r := RunAgent(context.Background(), Config{BaseURL: ts.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "price?", exec, streamOpts(&events))
	if r.Text != "JKH last traded at LKR 20.50 [T1]." || !r.UsedLLM || !r.Streamed || r.StoppedBy != "answer" {
		t.Fatalf("reply = %+v", r)
	}
	if len(exec.calls) != 1 || exec.calls[0] != `cse_quote{"symbols":["JKH"]}` {
		t.Fatalf("tool calls = %v", exec.calls)
	}
	if got := deltaText(events, 2); got != r.Text {
		t.Fatalf("streamed text %q != answer %q", got, r.Text)
	}
	if len(r.Citations) == 0 || r.Citations[0].ID != "T1" {
		t.Fatalf("citations = %+v", r.Citations)
	}
}

func TestRunAgentFallsBackWhenStreamingRejected(t *testing.T) {
	srv := &streamServer{rejectSt: true, json: []string{textReply("Price is LKR 20.50 [F1].")}}
	ts := httptest.NewServer(srv.handler(t))
	defer ts.Close()
	var events []AgentEvent
	r := RunAgent(context.Background(), Config{BaseURL: ts.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "price?", &fakeExec{}, streamOpts(&events))
	if r.Text != "Price is LKR 20.50 [F1]." || r.Streamed || r.StoppedBy != "answer" {
		t.Fatalf("reply = %+v", r)
	}
	if len(srv.requests) != 2 || srv.requests[0]["stream"] != true || srv.requests[1]["stream"] != nil {
		t.Fatalf("requests = %v", srv.requests)
	}
}

// An endpoint that ignores "stream" and answers with one JSON body still works, and the whole
// answer is sent as one delta.
func TestRunAgentStreamIgnoredByEndpoint(t *testing.T) {
	ts := httptest.NewServer((&scripted{replies: []string{textReply("All quiet [F1].")}}).handler(t))
	defer ts.Close()
	var events []AgentEvent
	r := RunAgent(context.Background(), Config{BaseURL: ts.URL, APIKey: "k", Model: "m"}, "intro", testPack(), nil, "q", &fakeExec{}, streamOpts(&events))
	if r.Text != "All quiet [F1]." || deltaText(events, 1) != "All quiet [F1]." {
		t.Fatalf("reply = %+v events = %+v", r, events)
	}
}

func TestReadStreamWithoutIndexAndErrors(t *testing.T) {
	// Calls sent whole, without an index (as some providers do), become separate calls.
	body := sseChunk(map[string]any{"tool_calls": []any{
		map[string]any{"id": "a", "function": map[string]any{"name": "cse_quote", "arguments": `{"symbols":["JKH"]}`}},
		map[string]any{"id": "b", "function": map[string]any{"name": "cse_chart", "arguments": `{"symbol":"JKH"}`}},
	}}, "tool_calls") + "data: [DONE]\n\n"
	comp, err := readStream(strings.NewReader(body), nil)
	if err != nil || len(comp.Message.ToolCalls) != 2 || comp.Message.ToolCalls[1].Function.Name != "cse_chart" {
		t.Fatalf("calls = %+v, %v", comp, err)
	}
	if _, err := readStream(strings.NewReader(`data: {"error":{"message":"quota"}}`+"\n\n"), nil); err == nil || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("stream error not reported: %v", err)
	}
	if _, err := readStream(strings.NewReader(""), nil); err == nil {
		t.Fatal("empty stream accepted")
	}
	if err := chatHTTPError(400, []byte("stream_options not supported"), true, true); !strings.Contains(fmt.Sprint(err), "streaming") {
		t.Fatalf("stream rejection = %v", err)
	}
}
