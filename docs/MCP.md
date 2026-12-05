# Connecting AI agents (MCP)

CSE Monitor serves its research data to AI agents through the [Model Context Protocol](https://modelcontextprotocol.io).
Claude Desktop, Claude Code, Cursor and other MCP clients can then look up quotes, screens, financials, ownership,
events, macro data, news and chart technicals. With your permission they can also read your own portfolios and
watchlists.

The same tools power the in-app research chat (AI desk → Market chat, and Ask AI on a stock), so an answer from an
external agent and one from the app rest on the same data.

All tools are **read-only**. An agent cannot place orders, change a portfolio or alter any setting. What an agent writes
from the tool results is its own output, not CSE Monitor's, and is not financial advice.

## Endpoint

| | |
|---|---|
| URL | `https://<your-host>/api/v1/mcp` (also `/mcp` on the API server itself) |
| Transport | Streamable HTTP: `POST` with one JSON-RPC message or a batch; JSON responses; no session, no server-sent stream (`GET` returns 405) |
| Protocol versions | `2025-06-18`, `2025-03-26`, `2024-11-05` |
| Auth | `Authorization: Bearer csm_…` (a personal API token) |
| Info | `GET /api/v1/mcp/info` lists the endpoint, scopes and tools |

The endpoint sits under `/api/`, so the web app's reverse proxy (`web/nginx.conf`, the Vite dev server) forwards it
with the rest of the API. Set `PUBLIC_API_URL` when the API lives on another origin. The "Connect agents" panel then
shows that address instead of the page's own.

## Personal API tokens

Create tokens in the app under **AI desk → Connect agents**.

- A token starts with `csm_`. The full token is shown **once**, and the server stores only its SHA-256 hash.
- Scopes:
  - `read` (always included): market data tools.
  - `portfolio:read` (optional): `my_portfolios` and `my_watchlists` for the token's owner.
- Expiry: 30 days, 90 days, 1 year or none. You can revoke a token at any time, and it stops working immediately.
- A user can have up to 20 live tokens. Each token is limited to `MCP_RATE_LIMIT_PER_MIN` calls a minute (default 120).
- Browsers may only call the endpoint from an allowed origin. Desktop clients send no `Origin` header and are not
  affected.

A guest session's tokens belong to that browser's guest account. They move to your account when you sign in from the
same browser.

## Claude Desktop

Claude Desktop starts local (stdio) servers. [`mcp-remote`](https://www.npmjs.com/package/mcp-remote) bridges to the HTTP
endpoint; it needs Node.js. To set it up, open Settings → Developer → Edit Config, add the following to
`claude_desktop_config.json`, and restart Claude Desktop:

```json
{
  "mcpServers": {
    "cse-monitor": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://<your-host>/api/v1/mcp", "--header", "Authorization:${AUTH_HEADER}"],
      "env": { "AUTH_HEADER": "Bearer csm_YOUR_TOKEN" }
    }
  }
}
```

Keeping the whole header value in `env` avoids a quoting bug with spaces in `args` on some clients. For a plain-HTTP
address that is not `localhost` (for example a LAN server), add `"--allow-http"` to `args`.

### Without Node.js: the local binary

`backend/cmd/mcp` is a stdio MCP server built from this repository. In **proxy mode** it forwards every message to a
running CSE Monitor, so it shares the server's live cache and makes no exchange requests of its own:

```sh
cd backend && go build -o cse-monitor-mcp ./cmd/mcp
```

```json
{
  "mcpServers": {
    "cse-monitor": {
      "command": "/absolute/path/to/cse-monitor-mcp",
      "env": { "CSE_MONITOR_URL": "https://<your-host>", "CSE_MONITOR_TOKEN": "csm_YOUR_TOKEN" }
    }
  }
}
```

`CSE_MONITOR_URL` is the app or API base URL. The binary calls `<base>/api/v1/mcp`; a URL that already ends in `/mcp`
is used as it is.

Without `CSE_MONITOR_URL`, the binary runs in **local mode**:

- It reads `DATABASE_URL` directly.
- It refreshes quotes at most once a minute, through the shared CSE rate limiter.
- It syncs CBSL rates once.
- With `CSE_MONITOR_TOKEN` set, the token's owner gets the portfolio tools its scopes allow.

## Claude Code

```sh
claude mcp add --transport http cse-monitor https://<your-host>/api/v1/mcp \
  --header "Authorization: Bearer csm_YOUR_TOKEN"
```

Check the connection with `/mcp` inside Claude Code.

## Other clients

Any client that supports Streamable HTTP with custom headers can connect directly (Cursor, Windsurf, VS Code, Zed and
others). To test the endpoint with curl:

```sh
curl -s https://<your-host>/api/v1/mcp \
  -H "Authorization: Bearer csm_YOUR_TOKEN" \
  -H "Content-Type: application/json" -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

## Tools

| Tool | What it returns | Scope |
|---|---|---|
| `cse_market_overview` | Session status, ASPI and S&P SL20, turnover, breadth, sector moves, movers, USD/LKR | read |
| `cse_quote` | Live quotes for up to 20 stocks | read |
| `cse_search` | Find a listed security by symbol, name or sector | read |
| `cse_stock_profile` | One-stock snapshot: quote, technicals, TTM fundamentals, valuation inputs, dividend metrics, peers | read |
| `cse_screener` | Screen every stock by preset, sector and metric ranges | read |
| `cse_screener_presets` | The screener's preset definitions | read |
| `cse_financials` | Parsed quarterly and annual financials and valuation | read |
| `cse_ownership` | Top 20 shareholders with history | read |
| `cse_holder_search` | Find a shareholder's holdings across companies | read |
| `cse_director_dealings` | Director share dealings | read |
| `cse_dividends` | Dividend history | read |
| `cse_events_calendar` | Dividends, AGMs, rights, splits and results dates; can be scoped to your holdings or watchlist | read (portfolio:read for your own scope) |
| `cse_macro` | Macro ticker: policy rates, T-bills, inflation, FX, reserves, oil, market P/E | read |
| `cse_market_internals` | Breadth history, foreign flow, turnover concentration | read |
| `cse_economics` | Sri Lanka economic indicators (World Bank, CBSL) | read |
| `cse_news` | Tagged financial news and CSE announcements for a stock or the market | read |
| `cse_announcements` | CSE announcements by category | read |
| `cse_chart` | Daily bars, indicators, heuristic signals, support and resistance, recent events | read |
| `my_portfolios` | Your portfolios: holdings, cost, value and P&L at live prices | portfolio:read |
| `my_watchlists` | Your watchlists with live quotes | portfolio:read |

Tool results follow the app's data rules. A value with no source is `null`, together with the reason; heuristics are
labelled as heuristics; and every payload says where its numbers come from.

## In-app research chat

The chats on the AI desk and on each stock run the same tools in a bounded tool-calling loop:

- **Endpoint:** any OpenAI-compatible endpoint that supports `tools`: the server's `LLM_BASE_URL`, `LLM_API_KEY` and
  `LLM_MODEL`, or a key saved in the browser (BYOK, subject to `LLM_ALLOWED_HOSTS`).
- **Bounds:** at most `LLM_AGENT_MAX_STEPS` tool rounds (default 6) and `LLM_AGENT_TOKEN_BUDGET` tokens per answer
  (default 30000). When either is reached, the model must answer from the data it has gathered.
- **Streaming:** tool calls appear in the UI as they run.
- **Citations:** `[F#]` for preloaded facts, `[T#]` for tool results.
- **Fallbacks:**
  - Endpoints that reject tool calls get the grounded answer without tools.
  - With no model at all, the answer is a labelled lookup of the stored facts.

## Morning brief and news digest

Users opt in under **AI desk → Briefs** and choose their delivery times:

- Morning brief: 05:00–09:25 Colombo time, trading days only.
- News digest: 14:35–21:00 Colombo time, trading days only.

Briefs are stored, appear in the notification centre and are sent as Web Push notifications if enabled.

Scheduled briefs use the server's model when one is configured. Otherwise they use the labelled structured template,
because keys saved in the browser never reach the server's scheduler. Other delivery channels can subscribe with
`store.RegisterBriefDeliverer`, which receives a `store.BriefMessage` (Markdown, plain text and a link).
