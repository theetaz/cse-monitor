// Command mcp is the stdio MCP server of CSE Monitor (roadmap 3.1). It serves the same read-only
// tools as the API server's /mcp endpoint (internal/tools) in one of two modes:
//
//   - Proxy mode (CSE_MONITOR_URL set to the app or API base URL): every JSON-RPC message is
//     forwarded to the server's Streamable HTTP endpoint (/api/v1/mcp) with CSE_MONITOR_TOKEN as
//     the bearer token, so the agent
//     shares the server's live cache and database and fires no upstream requests of its own.
//   - Local mode: the tools read DATABASE_URL directly; quotes and CBSL rates are refreshed at
//     most once a minute through the shared CSE rate limiter. With CSE_MONITOR_TOKEN set (and the
//     database), the token's owner gets the portfolio tools its scopes allow.
//
// Messages are newline-delimited JSON-RPC on stdin and stdout; logs go to stderr.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/mcpserver"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

func main() {
	log.SetOutput(os.Stderr)
	log.SetPrefix("cse-monitor-mcp: ")
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	out := bufio.NewWriter(os.Stdout)
	write := func(b []byte) {
		if len(b) == 0 {
			return
		}
		var buf bytes.Buffer
		if json.Compact(&buf, b) == nil {
			b = buf.Bytes()
		}
		_, _ = out.Write(b)
		_ = out.WriteByte('\n')
		_ = out.Flush()
	}

	var handle func(line []byte) []byte
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("CSE_MONITOR_URL")), "/"); base != "" {
		endpoint := base + "/api/v1/mcp" // works on the API server and behind the web app's /api proxy
		if strings.HasSuffix(base, "/mcp") {
			endpoint = base // a full endpoint URL was given
		}
		p := &proxy{url: endpoint, token: strings.TrimSpace(os.Getenv("CSE_MONITOR_TOKEN")),
			client: &http.Client{Timeout: 90 * time.Second}}
		log.Printf("proxy mode: forwarding to %s", p.url)
		handle = p.forward
	} else {
		l := newLocal()
		handle = l.handle
	}
	for in.Scan() {
		line := bytes.TrimSpace(in.Bytes())
		if len(line) == 0 {
			continue
		}
		write(handle(append([]byte(nil), line...)))
	}
}

// ---- proxy mode ----

type proxy struct {
	url    string
	token  string
	client *http.Client
}

// rpcIDs returns the ids of the requests in a message (for error replies).
func rpcIDs(line []byte) []json.RawMessage {
	var one struct {
		ID json.RawMessage `json:"id"`
	}
	if len(line) > 0 && line[0] == '[' {
		var batch []struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(line, &batch)
		var ids []json.RawMessage
		for _, b := range batch {
			if len(b.ID) > 0 && string(b.ID) != "null" {
				ids = append(ids, b.ID)
			}
		}
		return ids
	}
	if json.Unmarshal(line, &one) == nil && len(one.ID) > 0 && string(one.ID) != "null" {
		return []json.RawMessage{one.ID}
	}
	return nil
}

func errorReply(line []byte, msg string) []byte {
	ids := rpcIDs(line)
	if len(ids) == 0 {
		return nil
	}
	var resps []mcpserver.Response
	for _, id := range ids {
		resps = append(resps, mcpserver.Response{JSONRPC: "2.0", ID: id, Error: &mcpserver.Error{Code: mcpserver.CodeInternalError, Message: msg}})
	}
	if len(resps) == 1 && line[0] != '[' {
		b, _ := json.Marshal(resps[0])
		return b
	}
	b, _ := json.Marshal(resps)
	return b
}

func (p *proxy) forward(line []byte) []byte {
	req, err := http.NewRequest(http.MethodPost, p.url, bytes.NewReader(line))
	if err != nil {
		return errorReply(line, err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return errorReply(line, "CSE Monitor server unreachable: "+err.Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch {
	case resp.StatusCode == http.StatusAccepted:
		return nil
	case resp.StatusCode == http.StatusOK:
		return body
	}
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	msg := fmt.Sprintf("CSE Monitor server returned HTTP %d", resp.StatusCode)
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		msg += ": " + e.Error.Message
	}
	return errorReply(line, msg)
}

// ---- local mode ----

type local struct {
	st  *store.MarketStore
	srv *mcpserver.Server
	env tools.Env

	mu          sync.Mutex
	dbOnce      sync.Once
	lastRefresh time.Time
	cbslTried   bool
}

func newLocal() *local {
	st := store.NewMarketStore(cse.NewClient().WithLimiter(cse.SharedLimiter()), macro.NewClient())
	reg := tools.NewRegistry()
	l := &local{st: st, srv: mcpserver.New(reg), env: tools.Env{Store: st, Scopes: []string{tools.ScopeRead}}}
	reg.Before = l.before
	reg.Timeout = 45 * time.Second
	return l
}

func (l *local) connect(ctx context.Context) {
	l.dbOnce.Do(func() {
		url := os.Getenv("DATABASE_URL")
		if url == "" {
			log.Printf("DATABASE_URL not set: database tools (financials, ownership, calendar, dividends ...) will report that")
			return
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		repo, err := db.Connect(cctx, url)
		if err != nil {
			log.Printf("database: %v", err)
			return
		}
		l.st.SetRepo(repo)
		ref := refdata.NewService(cse.NewClient(), repo)
		if err := ref.Load(cctx); err != nil {
			log.Printf("reference data load: %v", err)
		}
		l.st.SetRefData(ref)
		l.st.ReloadValuations(cctx)
		if tok := strings.TrimSpace(os.Getenv("CSE_MONITOR_TOKEN")); tok != "" {
			sum := sha256.Sum256([]byte(tok))
			if t, err := repo.LookupAPIToken(cctx, hex.EncodeToString(sum[:])); err == nil {
				l.env.UserID, l.env.Scopes = t.UserID, t.Scopes
				log.Printf("token %s… accepted (scopes %s)", t.Prefix, strings.Join(t.Scopes, ", "))
			} else {
				log.Printf("CSE_MONITOR_TOKEN rejected: %v", err)
			}
		}
	})
}

// before connects the database on first use and refreshes the live snapshot at most once a minute.
func (l *local) before(ctx context.Context, t tools.Tool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.lastRefresh) > time.Minute {
		l.lastRefresh = time.Now()
		if err := l.st.RefreshAll(ctx); err != nil {
			log.Printf("refresh: %v", err)
		}
	}
	if !l.cbslTried && (t.Name == "cse_financials" || t.Name == "cse_macro" || t.Name == "cse_market_overview" || t.Name == "cse_economics") {
		l.cbslTried = true
		if err := l.st.SyncCBSL(ctx); err != nil {
			log.Printf("CBSL sync: %v", err)
		}
	}
	return nil
}

func (l *local) handle(line []byte) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	l.connect(ctx)
	return l.srv.HandleMessage(ctx, l.env, line)
}
