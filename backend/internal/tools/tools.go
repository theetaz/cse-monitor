// Package tools is the shared, read-only tool layer over CSE Monitor's stored data (roadmap 3.1,
// matrix I13). The same tools are served to outside agents through MCP (the stdio binary in
// cmd/mcp and the Streamable HTTP endpoint /mcp on the API server) and to the in-app tool-calling
// chat (roadmap 3.2). Tools wrap MarketStore and Repo reads; none of them writes or calls cse.lk
// directly, so an agent loop cannot multiply upstream requests.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Token scopes. Every tool is read-only; portfolio tools additionally need the user's grant.
const (
	ScopeRead      = "read"           // market, research and macro data
	ScopePortfolio = "portfolio:read" // the token owner's portfolios and watchlists
)

// KnownScopes lists the scopes a token can be granted.
var KnownScopes = []string{ScopeRead, ScopePortfolio}

// Errors returned by Call.
var (
	ErrUnknownTool = errors.New("unknown tool")
	ErrForbidden   = errors.New("this tool needs a scope the caller was not granted")
	ErrNeedsUser   = errors.New("this tool reads per-user data; connect with a personal API token")
)

// Env is the caller of a tool: the store and, for per-user tools, the user and granted scopes.
type Env struct {
	Store  *store.MarketStore
	UserID string
	Scopes []string
}

// Has reports whether the scope was granted.
func (e Env) Has(scope string) bool {
	for _, s := range e.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// Tool is one callable tool.
type Tool struct {
	Name        string
	Title       string
	Description string
	Input       map[string]any // JSON Schema of the arguments
	Scope       string
	User        bool // reads the caller's own data
	NeedsDB     bool
	Run         func(ctx context.Context, env Env, a Args) (any, error)
}

// Spec is the public description of a tool (MCP tools/list, OpenAI function definitions).
type Spec struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

// Spec describes the tool.
func (t Tool) Spec() Spec {
	return Spec{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: t.Input,
		Annotations: map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}}
}

// Registry holds the tools.
type Registry struct {
	tools []Tool
	idx   map[string]int
	// Before runs before every call (the stdio binary uses it to connect the database and
	// refresh quotes lazily). It may be nil.
	Before func(ctx context.Context, t Tool) error
	// Timeout bounds one call (default 20s).
	Timeout time.Duration
}

// NewRegistry builds the registry with every tool.
func NewRegistry() *Registry {
	r := &Registry{idx: map[string]int{}, Timeout: 20 * time.Second}
	for _, t := range append(allTools(), personaTools()...) {
		r.idx[t.Name] = len(r.tools)
		r.tools = append(r.tools, t)
	}
	return r
}

// All returns every tool.
func (r *Registry) All() []Tool { return append([]Tool(nil), r.tools...) }

// Get finds a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	i, ok := r.idx[name]
	if !ok {
		return Tool{}, false
	}
	return r.tools[i], true
}

// Allowed reports whether the caller may use the tool.
func Allowed(t Tool, env Env) bool {
	if t.User && env.UserID == "" {
		return false
	}
	return env.Has(t.Scope)
}

// List returns the tools the caller may use.
func (r *Registry) List(env Env) []Tool {
	var out []Tool
	for _, t := range r.tools {
		if Allowed(t, env) {
			out = append(out, t)
		}
	}
	return out
}

// Result is the outcome of one call.
type Result struct {
	Tool  string          `json:"tool"`
	Args  json.RawMessage `json:"args"`
	Value any             `json:"-"`
	JSON  []byte          `json:"-"` // compact JSON of Value with bulky arrays removed
}

// Call runs a tool with raw JSON arguments.
func (r *Registry) Call(ctx context.Context, env Env, name string, raw json.RawMessage) (*Result, error) {
	t, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownTool, name)
	}
	if t.User && env.UserID == "" {
		return nil, ErrNeedsUser
	}
	if !env.Has(t.Scope) {
		return nil, fmt.Errorf("%w (%s needs %q)", ErrForbidden, name, t.Scope)
	}
	args := Args{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
		}
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if r.Before != nil {
		if err := r.Before(cctx, t); err != nil {
			return nil, err
		}
	}
	if t.NeedsDB && (env.Store == nil || env.Store.Repo() == nil) {
		return nil, store.ErrNoDatabase
	}
	v, err := t.Run(cctx, env, args)
	if err != nil {
		return nil, err
	}
	canon, _ := json.Marshal(args)
	b, err := CompactJSON(v)
	if err != nil {
		return nil, err
	}
	return &Result{Tool: name, Args: canon, Value: v, JSON: b}, nil
}

// ---- arguments ----

// Args are decoded tool arguments.
type Args map[string]any

// String returns a trimmed string argument.
func (a Args) String(key string) string {
	switch v := a[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// Int returns an integer argument clamped to [lo, hi], or def when absent.
func (a Args) Int(key string, def, lo, hi int) int {
	n := def
	switch v := a[key].(type) {
	case float64:
		n = int(math.Round(v))
	case string:
		if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			n = p
		}
	}
	return max(lo, min(hi, n))
}

// Bool returns a boolean argument.
func (a Args) Bool(key string) bool {
	switch v := a[key].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true") || v == "1"
	}
	return false
}

// Float returns an optional number argument.
func (a Args) Float(key string) *float64 {
	switch v := a[key].(type) {
	case float64:
		return &v
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return &f
		}
	}
	return nil
}

// List accepts an array of strings or a comma-separated string.
func (a Args) List(key string) []string {
	var raw []string
	switch v := a[key].(type) {
	case string:
		raw = strings.Split(v, ",")
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				raw = append(raw, s)
			}
		}
	}
	var out []string
	for _, s := range raw {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ResolveSymbol turns "JKH", "jkh.n0000" or a company name into a CSE symbol.
func ResolveSymbol(st *store.MarketStore, raw string) string {
	sym := strings.ToUpper(strings.TrimSpace(raw))
	if sym == "" || st == nil {
		return sym
	}
	if q, ok := st.FindStock(sym); ok {
		return q.Symbol
	}
	if ref := st.RefData(); ref != nil {
		if sec, ok := ref.Security(sym); ok {
			return sec.Symbol
		}
		if !strings.Contains(sym, ".") {
			if sec, ok := ref.Security(sym + ".N0000"); ok {
				return sec.Symbol
			}
		}
		if strings.Contains(raw, " ") || len(sym) > 8 {
			if res, ok := ref.Resolve(raw); ok && res.Symbol != "" {
				return res.Symbol
			}
		}
	}
	if !strings.Contains(sym, ".") {
		return sym + ".N0000"
	}
	return sym
}

func requireSymbol(env Env, a Args, key string) (string, error) {
	raw := a.String(key)
	if raw == "" {
		return "", fmt.Errorf("%s is required (a CSE symbol such as JKH.N0000 or a company name)", key)
	}
	return ResolveSymbol(env.Store, raw), nil
}

// ---- schema helpers ----

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }

func integer(desc string, lo, hi int) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "minimum": lo, "maximum": hi}
}

func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}

func strList(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

const symbolDesc = "CSE symbol such as JKH.N0000 (JKH also works) or a company name"

// ---- output compaction ----

// bulkyKeys are dropped from tool output: chart arrays and raw payloads that cost many tokens
// and add nothing an agent can cite.
var bulkyKeys = map[string]bool{
	"sparkline90d": true, "aspiChart": true, "raw": true, "lines": true, "logoUrl": true,
	"benchmark": true, "chart": true,
}

// CompactJSON marshals v and removes bulky keys at any depth.
func CompactJSON(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		return b, nil
	}
	return json.Marshal(strip(generic))
}

func strip(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if bulkyKeys[k] {
				delete(t, k)
				continue
			}
			t[k] = strip(x)
		}
		return t
	case []any:
		for i := range t {
			t[i] = strip(t[i])
		}
	}
	return v
}

// Describe renders a call for display and citations: `cse_quote(symbols=JKH.N0000)`.
func Describe(name string, args json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(args, &m)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		var v string
		switch x := m[k].(type) {
		case string:
			v = x
		case []any:
			var s []string
			for _, e := range x {
				s = append(s, fmt.Sprint(e))
			}
			v = strings.Join(s, ",")
		default:
			b, _ := json.Marshal(x)
			v = string(b)
		}
		if len(v) > 40 {
			v = v[:40] + "…"
		}
		parts = append(parts, k+"="+v)
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}
