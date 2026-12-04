# CSE Monitor

An open-source, institutional-style market monitor and equity research terminal for the **Colombo Stock Exchange (CSE)** in Sri Lanka.

Built with a **Go** backend, **PostgreSQL / TimescaleDB** time-series storage, **Redis 7** caching, a **React + Vite + shadcn/ui + TanStack + TradingView `lightweight-charts` + Leaflet + ReactFlow** desktop-style web workspace, a multi-tab **Go Bubble Tea TUI**, and a native **MCP server** for AI agent integration.

---

## Highlights

- **Desktop-Terminal Web Workspace (Dark & Light Themes):** Viewport-locked multi-desk interface (`Markets`, `Equity`, `Investors`, `Multi-View`, `Geopolitics`, `Economics`, `Calendar`, `Portfolio`, `AI Chat`, `Backtest`, `Nodes`) with a live Colombo IST clock, zero-CLS layout, full-height rails, Market Pulse panel, and universal `Cmd+K` / `Ctrl+K` / `/` search across all 288+ CSE equities, GICS sectors, Top 20 shareholders, disclosures, and PDF filings.
- **3-Pane Individual Stock Profile Workstation (`/?stock=JKH.N0000`):**
  - **Left Collapsible Rail:** Quarterly, Annual, and Other CSE PDF filings with extracted YoY growth badges (`R`, `PBTx`, `NP`, `EPS`, `NAV`) and on-demand PDF extraction.
  - **Center Workspace:** Ticker switcher, 6 headline KPI cards (`EPS`, `P/E`, `NAV`, `P/B`, `ROE`, `DY`), Smart Score badge, and 6 visualized tabs:
    - **AI Summary:** Executive research brief, **Capital Structure & Value-Chain Flow Diagram**, 1Y sparkchart, 52W range & sector valuation gauges, catalysts/risks, and Board of Directors.
    - **Charts:** Interactive **TradingView `lightweight-charts` v5** canvas (Area/Candles/Line, `SMA20`, `SMA50`, `Bollinger Bands`, Volume histogram, event markers, and `%` comparison vs `^ASPI`) paired with a synchronized **RSI-14 oscillator** sub-chart.
    - **Signals:** 5-Factor Equity Signal Radar (`Momentum`, `Trend`, `Valuation`, `Liquidity`, `Catalysts`), factor bars, and technical/fundamental signal cards.
    - **Financials:** Multi-quarter Revenue vs Net Profit & NP Margin % ComposedChart, NAV & EPS progression chart, and full Consolidated Financial Performance Summary table.
    - **Shareholders:** Ownership Concentration Donut Chart, Top 20 Major Shareholders extracted directly from official CSE interim/annual PDFs, and inline cross-CSE shareholder graph lookup.
    - **Peers:** Interactive GICS Sector Peer Scatter Plot (Market Cap vs Return %) and peer valuation matrix vs sector medians.
    - **Docked Ask AI Drawer:** Stock-scoped analyst chat with quick research prompts.
  - **Right Collapsible Rail:** Categorized Announcements & Media with semantic tags (`Cash Dividend`, `Director Dealing`, `AGM / Governance`, `Circular`) and 3-bar impact meters.
- **Interconnected CSE Investor / Shareholder Profiles (`/?investor=<NAME>`):**
  - Click any shareholder name anywhere in the terminal to inspect their **Estimated CSE Equity Wealth (LKR)**, **Session P&L**, **365-Day Portfolio Wealth Trajectory** (replayed over TimescaleDB candles), **Est. Annual Dividends**, **GICS Sector Exposure Donut**, **Disclosed Holdings Table**, and an interactive **Ownership & Co-Investor Relationship Graph** connecting every investor, company, and co-investor.
- **Multi-View Split Grid & Multi-Monitor Pop-Out Sync:**
  - Switch between **2×2 Quad**, **2-Col Split**, **1+2 Focus**, and **3-Col Desk** layouts where every pane independently chooses any module and sync group (`GRP A` / `GRP B` / `FREE`).
  - Tear any desk or pane out into an independent browser window (`/?popout=<module>&group=A`) to drag across physical monitors while staying synced in real time via `BroadcastChannel`.
- **Power Screener, Custom Saved Sections, Heatmap & Market Insights:**
  - Unlimited PostgreSQL-backed **Custom Screener Sections** with multi-criteria filters (`Sector`, `P/E`, `P/B`, `DY`, `RSI-14`, `1Y %`, `Turnover`, `Crossings`) and inline **Screener AI Chat**.
  - **CSE GICS Sector Treemap Heatmap** sized by Market Cap or Turnover.
  - **Market Insights Hub:** Smart Sort leaders, 20D Turnover Surge rankings, persisted Crossings History, Cross-CSE Shareholder Search, and sentiment-scored Sri Lanka media feed.
- **Real Interactive Sri Lanka Geopolitics & Corridor Map:**
  - Live **Leaflet** map (zero-API-key Esri Dark Gray Canvas & Street tiles) plotting 8 Sri Lankan economic/maritime corridors (Colombo Port/CBD, Katunayake FTZ, Hambantota Port, Trincomalee Energy, Central Plantations, Galle Tourism, Mannar Wind, Jaffna), Indian Ocean shipping lanes, and scenario-reactive CSE equity links.
- **Sri Lanka Economics & CBSL Yield Curve:** Multi-year World Bank (`LKA`) macro indicators, live CBSL indicative `USD/LKR`, **91D–10Y Treasury Yield Curve**, monetary policy rates (`OPR`, `SDFR`, `SLFR`, `AWPR`), and **CSE Dividend Yield vs 364D T-Bill spreads**.
- **Corporate Calendar & Future Event Predictions:** Real-time CSE disclosures plus projected upcoming dividend, interim earnings, and AGM windows based on historical filing cadences.
- **Portfolio 2.0, ATrad Import, Paper Trading & Live Alert Evaluator:**
  - **400-Day Actual Portfolio Value History** computed from TimescaleDB daily candles.
  - **ATrad CSV/TSV Transaction Importer** (auto-detects columns & syncs holdings).
  - **CSE Paper Trading Simulator** with LKR 1,000,000 virtual cash, realistic **1.12%** CSE statutory transaction fees, BUY/SELL blotter, and realized/unrealized P&L.
  - **Live Alert Evaluator** running on every CSE poll cycle with SSE `alert_triggered` push and optional webhook delivery.
- **Visual Node Editor (`@xyflow/react`) & Strategy Backtester:** Drag-and-drop CSE screening pipeline canvas with live stage throughput counts and PostgreSQL saved workflows, plus pure-Go SMA/RSI/Buy-and-Hold strategy backtesting.
- **Optional Google OAuth 2.0 + Zero-Login Guest Mode:** Works immediately in guest mode locally, or configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in `.env` for Google sign-in with `HttpOnly` hashed PostgreSQL sessions.
- **Multi-Tab Go Bubble Tea TUI & Native Go MCP Server:** 5-tab keyboard TUI (`tui/`) with live search and ASCII 90D sparklines, plus `backend/cmd/mcp` stdio server for external AI agents.

---

## Architecture

```mermaid
flowchart LR
    subgraph Sources["Public Data Sources (No API Key Required)"]
        CSE["cse.lk/api/* & cdn.cse.lk PDFs"]
        CBSL["CBSL FX & Sovereign Curve"]
        WB["World Bank Open Data (LKA)"]
        NEWS["EconomyNext & Google News LK"]
    end

    subgraph Backend["Go Backend (backend/)"]
        POLL["Market-Hours Poller, Backfill & Alert Evaluator"]
        ANAL["Technicals, Event Correlator, Predictions & Backtester"]
        PDF["Poppler SLFRS Financial & Top-20 Shareholder Parser"]
        INV["Investor Wealth & Co-Investor Graph Engine"]
        API["REST API (/api/v1/*), OAuth & SSE Hub"]
        MCP["MCP Stdio Server (cmd/mcp)"]
    end

    subgraph Storage["Docker Infra"]
        PG["PostgreSQL 16 + TimescaleDB"]
        REDIS["Redis 7 Cache"]
    end

    subgraph Clients["Clients"]
        WEB["React 19 + Vite + TradingView + Leaflet + ReactFlow"]
        TUI["Go Bubble Tea TUI (tui/)"]
        AGENT["External AI Agents (MCP / Context API)"]
    end

    CSE --> POLL
    CBSL --> POLL
    WB --> POLL
    NEWS --> POLL
    POLL --> ANAL
    POLL --> PG
    POLL --> REDIS
    PDF --> PG
    PG --> INV
    ANAL --> API
    INV --> API
    PG --> API
    REDIS --> API
    API --> WEB
    API --> TUI
    MCP --> AGENT
```

---

## Tech Stack

| Layer | Technologies |
|---|---|
| **Backend** | Go 1.24+, stdlib `net/http`, `pgx/v5`, `go-redis/v9`, Server-Sent Events (SSE), Poppler `pdftotext` |
| **Database & Cache** | PostgreSQL 16 with **TimescaleDB** hypertables (`daily_candles`, `index_snapshots`), Redis 7 |
| **Web Frontend** | React 19, Vite 6, TypeScript, Tailwind CSS v4, shadcn/ui, TanStack Query v5, TanStack Table v8, TradingView `lightweight-charts` v5, `leaflet`, `@xyflow/react`, Recharts |
| **Terminal UI** | Go Bubble Tea + Lip Gloss (`tui/`) |
| **AI / Agentic** | `/api/v1/context` (Markdown & JSON), OpenAI-compatible BYOK LLM proxy, native Go MCP stdio server |

---

## Repository Layout

```text
cse-monitor/
├── backend/
│   ├── Dockerfile            # Multi-stage Go + Poppler production image
│   ├── cmd/server/           # HTTP + SSE API server (:8090)
│   ├── cmd/mcp/              # Native MCP stdio server for AI agents
│   └── internal/
│       ├── analytics/        # RSI-14, SMA, MACD, ATR, move correlator & backtester
│       ├── api/              # REST, SSE, Auth, Search, Investor, Portfolio & Workflow handlers
│       ├── cache/            # Optional Redis cache layer
│       ├── cse/              # Decoupled CSE HTTP client, GICS classifier & domain models
│       ├── db/               # pgx/v5 PostgreSQL/TimescaleDB repository & SQL migrations (001-003)
│       ├── intel/            # World Bank LKA macro, policy signals & Shock Impact Map
│       ├── llm/              # OpenAI-compatible BYOK LLM client
│       ├── macro/            # CBSL FX & EconomyNext / Google News RSS clients
│       ├── pdf/              # Official cdn.cse.lk SLFRS financial & Top-20 shareholder parser
│       └── store/            # Thread-safe cache, poller, backfill, profile, investor graph & alerts
├── web/                      # React + Vite + shadcn/ui desktop web terminal (:5180)
│   ├── Dockerfile            # Multi-stage pnpm + Nginx SPA/SSE reverse proxy image
│   └── nginx.conf            # Production SPA + /api/ SSE proxy configuration
├── tui/                      # 5-tab Go Bubble Tea terminal UI client
├── .github/workflows/ci.yml  # Go backend/TUI tests & Web typecheck/build CI
├── docker-compose.yml        # Local infra (default) + full-stack (--profile full)
├── .env.example              # Environment configuration template
├── Makefile                  # Development and test shortcuts
└── CONTRIBUTING.md           # Branching, commit, and pull request conventions
```

---

## Getting Started

### Prerequisites

- **Docker** (for PostgreSQL / TimescaleDB and Redis, or full-stack deployment)
- **Go 1.24+**
- **Node.js 22+** and **pnpm**
- **Poppler** (`pdftotext`) for quarterly PDF extraction (`brew install poppler` on macOS, `apt install poppler-utils` on Debian/Ubuntu)

### Option A: Local Development

1. **Start PostgreSQL (TimescaleDB) & Redis:**

   ```bash
   make infra-up
   ```

2. **Start the Go Backend (`:8090`):**

   ```bash
   make backend
   ```

   The backend connects to PostgreSQL + Redis, applies SQL migrations (`001`–`003`), warms live CSE/CBSL/News snapshots, starts the 1Y candle backfill and fundamentals/shareholder workers, and listens on `http://localhost:8090`.

3. **Start the Web Terminal (`:5180`):**

   ```bash
   cd web && pnpm install && pnpm dev
   ```

   Open **http://localhost:5180/** in your browser (or jump directly to `http://localhost:5180/?stock=JKH.N0000` or `http://localhost:5180/?investor=HWIC%20Asia%20Fund`).

### Option B: One-Command Full-Stack Docker

```bash
docker compose --profile full up --build
```

Starts PostgreSQL/TimescaleDB, Redis, Go Backend (`:8090`), and Nginx-hosted Web Terminal (`:5180`) together.

### Optional: Run the Go TUI

```bash
make tui
```

Keyboard shortcuts: `1–5` (Active / Gainers / Losers / Crossings / Watchlist), `/` (live filter), `↑/↓` or `j/k` (navigate), `Enter` (toggle inline detail drawer with ASCII 90D sparkline), `r` (refresh), `q` (quit).

### Optional: Run the MCP Server

```bash
make mcp
```

Exposed stdio MCP tools: `cse_market_overview`, `cse_stock_explorer`, `cse_geopolitics`, `cse_economics`.

---

## Configuration

Copy `.env.example` to `.env` (never commit `.env`):

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8090` | Go HTTP/SSE API listening port |
| `DATABASE_URL` | `postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable` | PostgreSQL / TimescaleDB connection string |
| `REDIS_URL` | `redis://localhost:6379/0` | Optional Redis connection string |
| `GOOGLE_CLIENT_ID` | *(empty)* | Optional Google OAuth 2.0 Client ID (guest mode works when blank) |
| `GOOGLE_CLIENT_SECRET` | *(empty)* | Optional Google OAuth 2.0 Client Secret |
| `GOOGLE_REDIRECT_URL` | `http://localhost:8090/api/v1/auth/google/callback` | Google OAuth callback URL |
| `FRONTEND_URL` | `http://localhost:5180/` | Frontend redirect URL after Google sign-in |
| `LLM_API_KEY` | *(empty)* | Optional OpenAI-compatible API key (or set per-session in AI Chat) |
| `LLM_BASE_URL` | `https://api.openai.com/v1` | OpenAI, Gemini OpenAI-compat, OpenRouter, Groq, or Ollama URL |
| `LLM_MODEL` | `gpt-4o-mini` | Model identifier |

---

## Selected API Endpoints

| Method & Endpoint | Description |
|---|---|
| `GET /api/v1/health` | Sync status, PostgreSQL & Redis status, stored candle count |
| `GET /api/v1/search?q=jkh` | Universal search across all CSE equities, GICS sectors, shareholders, filings & disclosures |
| `GET /api/v1/market/{overview,stocks,sectors,movers}` | Live CSE overview, enriched equities, GICS sectors, and daily movers |
| `GET /api/v1/stocks/{symbol}/profile?period=1Y` | Full 3-pane ticker profile (KPIs, PDFs, financials, signals, Top 20 shareholders, peers, brief) |
| `POST /api/v1/stocks/{symbol}/parse-filings?limit=4` | Parse official `cdn.cse.lk` PDFs for quarterly financials & Top 20 shareholders |
| `GET /api/v1/investors/leaderboard` | Top CSE major shareholders ranked by estimated LKR portfolio wealth |
| `GET /api/v1/investors/profile?name=...` | Deep investor profile (wealth, daily P&L, 365D curve, sector mix, co-investors) |
| `GET /api/v1/insights/{market,shareholders}` | Smart Sort, Turnover Surge, Crossings History, Media Sentiment & Shareholder Search |
| `GET/POST/DELETE /api/v1/screener/sections` | Custom saved stock screener sections |
| `GET/POST/DELETE /api/v1/portfolio{,/transactions}` | Portfolio holdings, transaction ledger, and `POST /api/v1/portfolio/import-atrad` |
| `GET /api/v1/portfolio/history?account=real\|paper&days=400` | 400-day historical portfolio valuation curve from TimescaleDB candles |
| `GET/POST /api/v1/paper/{summary,orders,reset}` | CSE paper trading simulator with 1.12% statutory fee calculation |
| `GET /api/v1/wire/{announcements,news,calendar,predictions}` | Live disclosures, news, corporate calendar, and future event predictions |
| `GET /api/v1/intel/{geopolitics,economics,yields}` | Sri Lanka geopolitics, World Bank macro series, and CBSL sovereign yield curve |
| `GET/POST/DELETE /api/v1/workflows` | PostgreSQL-persisted ReactFlow research graphs |
| `GET /api/v1/auth/{me,google/login,google/callback}` | Optional Google OAuth 2.0 authentication & session endpoints |
| `GET /api/v1/context?format=md\|json` & `GET /api/v1/stream` | Structured LLM context export and real-time SSE stream |

---

## Verification

Run all backend tests, Go vet, TUI build, TypeScript checks, and production web build:

```bash
make test
```

---

## Disclaimer

This project is an independent open-source market research tool for educational and personal informational use. It is **not affiliated with or endorsed by the Colombo Stock Exchange (CSE)** or the Central Bank of Sri Lanka (CBSL). Public market endpoints and analytical outputs (including technical indicators, backtests, geopolitical mappings, shareholder estimates, and AI summaries) are provided strictly for research and **do not constitute financial or investment advice**.

---

## Contributing

See [CONTRIBUTING.md](file:///Volumes/externalSSD/nipun/personal/cse-monitor/CONTRIBUTING.md) for branching, Conventional Commits, and pull request guidelines. Additional architectural notes live in [docs/ARCHITECTURE.md](file:///Volumes/externalSSD/nipun/personal/cse-monitor/docs/ARCHITECTURE.md) and [docs/TECH_STACK.md](file:///Volumes/externalSSD/nipun/personal/cse-monitor/docs/TECH_STACK.md).
