// Package mcpserver speaks the Model Context Protocol (JSON-RPC 2.0) over the shared tool layer in
// internal/tools. The same dispatcher serves the stdio binary (cmd/mcp) and the Streamable HTTP
// endpoint (/mcp) of the API server.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

// Protocol revisions this server speaks, newest first.
var SupportedVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// ServerName and ServerVersion identify the server in initialize.
const (
	ServerName    = "cse-monitor"
	ServerVersion = "0.3.0"
)

// Instructions tell the client's model how to use the tools.
const Instructions = "CSE Monitor serves stored and live data on the Colombo Stock Exchange (Sri Lanka): quotes, " +
	"screener, financials parsed from filings, valuation, shareholders, director dealings, dividends, corporate events, " +
	"macro, market internals, news and chart technicals; with a personal token, the owner's portfolios and watchlists. " +
	"All tools are read-only. Values that cannot be sourced are null with a reason; never fill them in. Heuristic " +
	"readings are labelled as such. Cite the tool output you rely on, and do not present answers as investment advice. " +
	"Use cse_search to turn a company name into a symbol."

// JSON-RPC error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// Request is a JSON-RPC request or notification (no id).
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// IsNotification reports whether the message expects no response.
func (r Request) IsNotification() bool {
	return len(r.ID) == 0 || string(r.ID) == "null"
}

// Response is a JSON-RPC response.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is a JSON-RPC error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server dispatches MCP requests to the tool registry.
type Server struct {
	Registry *tools.Registry
}

// New returns a server over the registry.
func New(reg *tools.Registry) *Server { return &Server{Registry: reg} }

// NegotiateVersion returns the client's protocol version when supported, else the newest.
func NegotiateVersion(requested string) string {
	for _, v := range SupportedVersions {
		if v == requested {
			return v
		}
	}
	return SupportedVersions[0]
}

func errResp(id json.RawMessage, code int, msg string) *Response {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &Response{JSONRPC: "2.0", ID: id, Error: &Error{Code: code, Message: msg}}
}

// Handle answers one request; it returns nil for notifications.
func (s *Server) Handle(ctx context.Context, env tools.Env, req Request) *Response {
	if req.IsNotification() {
		return nil
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return errResp(req.ID, CodeInvalidRequest, "invalid JSON-RPC 2.0 request")
	}
	ok := func(result any) *Response { return &Response{JSONRPC: "2.0", ID: req.ID, Result: result} }
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return ok(map[string]any{
			"protocolVersion": NegotiateVersion(p.ProtocolVersion),
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]string{"name": ServerName, "title": "CSE Monitor", "version": ServerVersion},
			"instructions":    Instructions,
		})
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		list := s.Registry.List(env)
		specs := make([]tools.Spec, 0, len(list))
		for _, t := range list {
			specs = append(specs, t.Spec())
		}
		return ok(map[string]any{"tools": specs})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return errResp(req.ID, CodeInvalidParams, "tools/call needs a tool name")
		}
		res, err := s.Registry.Call(ctx, env, p.Name, p.Arguments)
		if errors.Is(err, tools.ErrUnknownTool) {
			return errResp(req.ID, CodeInvalidParams, err.Error())
		}
		if err != nil {
			return ok(map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": err.Error()}}})
		}
		return ok(map[string]any{"content": []map[string]string{{"type": "text", "text": string(res.JSON)}}, "isError": false})
	case "resources/list":
		return ok(map[string]any{"resources": []any{}})
	case "resources/templates/list":
		return ok(map[string]any{"resourceTemplates": []any{}})
	case "prompts/list":
		return ok(map[string]any{"prompts": []any{}})
	}
	return errResp(req.ID, CodeMethodNotFound, fmt.Sprintf("method not found: %s", req.Method))
}

// HandleMessage answers a raw JSON-RPC message: one request or a batch (an array). It returns nil
// when nothing needs to be sent back (only notifications or responses were received).
func (s *Server) HandleMessage(ctx context.Context, env tools.Env, body []byte) []byte {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return mustJSON(errResp(nil, CodeInvalidRequest, "empty message"))
	}
	if body[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil || len(batch) == 0 {
			return mustJSON(errResp(nil, CodeParseError, "invalid JSON"))
		}
		var out []*Response
		for _, raw := range batch {
			if r := s.handleOne(ctx, env, raw); r != nil {
				out = append(out, r)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return mustJSON(out)
	}
	if r := s.handleOne(ctx, env, body); r != nil {
		return mustJSON(r)
	}
	return nil
}

func (s *Server) handleOne(ctx context.Context, env tools.Env, raw json.RawMessage) *Response {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return errResp(nil, CodeParseError, "invalid JSON")
	}
	if _, isResponse := probe["result"]; isResponse {
		return nil // a client's response to a server request; this server sends none
	}
	if _, isResponse := probe["error"]; isResponse {
		return nil
	}
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return errResp(nil, CodeInvalidRequest, "invalid request")
	}
	return s.Handle(ctx, env, req)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(errResp(nil, CodeInternalError, err.Error()))
	}
	return b
}
