package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func main() {
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(os.Stdout)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		if req.ID == nil {
			// Notification (e.g. notifications/initialized) — no response required.
			continue
		}
		resp := handleRequest(st, req)
		_ = enc.Encode(resp)
	}
}

func handleRequest(st *store.MarketStore, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]string{
					"name":    "cse-monitor-mcp",
					"version": "0.2.0",
				},
			},
		}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": []map[string]any{
					{
						"name":        "cse_market_overview",
						"description": "Fetch live Colombo Stock Exchange (CSE) status, ASPI, S&P SL20, turnover, market breadth, and the USD/LKR rate (CBSL indicative spot rate; the payload names its source).",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
					{
						"name":        "cse_stock_explorer",
						"description": "Fetch live CSE equity tearsheet, 1Y technicals (RSI-14, SMA-50, MACD), detected price swings with correlated news/filings, and quarterly PDF URLs.",
						"inputSchema": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"symbol": map[string]any{"type": "string", "description": "CSE ticker symbol, e.g. JKH.N0000 or COMB"},
								"period": map[string]any{"type": "string", "description": "1D, 1W, 1M, 3M, or 1Y (default 1Y)"},
							},
							"required": []string{"symbol"},
						},
					},
					{
						"name":        "cse_geopolitics",
						"description": "Fetch Sri Lanka political/policy risk pulse, live policy headlines, and Shock -> CSE Sector -> Stock transmission scenarios.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
					{
						"name":        "cse_economics",
						"description": "Fetch multi-year Sri Lanka macroeconomic indicators (GDP, CPI inflation, reserves, remittances, exports, unemployment) from World Bank + CBSL FX.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
					financialsTool,
					calendarTool,
				},
			},
		}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		var out any
		var err error
		switch p.Name {
		case "cse_market_overview":
			_ = st.RefreshAll(ctx)
			if st.Overview().FXUSD == nil {
				_ = st.SyncCBSL(ctx)
			}
			out = st.Overview()
		case "cse_stock_explorer":
			sym, _ := p.Arguments["symbol"].(string)
			period, _ := p.Arguments["period"].(string)
			if period == "" {
				period = "1Y"
			}
			out, err = st.StockExplorer(ctx, sym, period)
		case "cse_geopolitics":
			if len(st.Stocks()) == 0 {
				_ = st.RefreshAll(ctx)
			}
			out = st.Geopolitics(ctx)
		case "cse_economics":
			if st.Overview().FXUSD == nil {
				_ = st.SyncCBSL(ctx)
			}
			out = st.Economics(ctx)
		case "cse_financials":
			out, err = callFinancials(ctx, st, p.Arguments)
		case "cse_events_calendar":
			out, err = callCalendar(ctx, st, p.Arguments)
		default:
			err = fmt.Errorf("unknown tool: %s", p.Name)
		}
		if err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]string{{"type": "text", "text": err.Error()}},
				},
			}
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]string{{"type": "text", "text": string(b)}},
			},
		}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}}
	}
}
