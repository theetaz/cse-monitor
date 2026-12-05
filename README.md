# CSE Monitor

An open-source, institutional-style market monitor and equity research terminal for the **Colombo Stock Exchange (CSE)** in Sri Lanka.

Built with a **Go** backend, **PostgreSQL / TimescaleDB** time-series storage, **Redis 7** caching, a **React + Vite + shadcn/ui + TanStack + TradingView `lightweight-charts` + Leaflet + ReactFlow** desktop-style web workspace, a multi-tab **Go Bubble Tea TUI**, and a native **MCP server** for AI agent integration.

---

## Highlights

> **Data coverage.** Prices, turnover and crossings cover every listed stock. Fundamentals (P/E, P/B, DY), technicals (RSI-14, 1Y %) and shareholder data cover only the companies whose candles, filings and dividend notices have been loaded, so many cells read `n/a`. Column headers show how many stocks have a value (for example `P/E 22/288`), and screener filters say how many stocks were excluded because the value is missing. Scores, projected event dates and trading signals are rule-of-thumb heuristics and are labelled as such.

- **Desktop-Terminal Web Workspace (Dark & Light Themes):** Viewport-locked multi-desk interface (`Markets`, `Equity`, `Investors`, `Multi-View`, `Geopolitics`, `Economics`, `Calendar`, `Portfolio`, `AI Chat`, `Backtest`, `Nodes`) with a live Colombo IST clock, zero-CLS layout, full-height rails, Market Pulse panel, and universal `Cmd+K` / `Ctrl+K` / `/` search across all listed CSE equities and sectors, plus the shareholders, recent disclosures and PDF filings the backend has indexed so far.
- **3-Pane Individual Stock Profile Workstation (`/?stock=JKH.N0000`):**
  - **Left Collapsible Rail:** Quarterly, Annual, and Other CSE PDF filings with YoY growth badges (`R`, `PBTx`, `NP`, `EPS`) from filings parsed by a batch job (`cmd/backfill filings` and the nightly `filings` job). Every figure keeps its source PDF, period and check status; figures that fail sanity checks are flagged for review instead of shown as correct.
  - **Center Workspace:** Ticker switcher, 6 headline KPI cards (`EPS`, `P/E`, `NAV`, `P/B`, `ROE`, `DY`; EPS is trailing twelve months, ROE is annualised and NAV is the latest reported figure, each with a `basis` shown on hover; DY is trailing-twelve-month DPS, shown as `n/a` until the dividends backfill has covered the company), a heuristic Smart Score badge, and 6 visualized tabs:
    - **AI Summary:** Template research brief (one paragraph is LLM-written when an LLM key is configured), shareholder and P&L flow diagram (placeholders until filings are parsed), 1Y sparkchart, 52W range & sector valuation gauges, catalysts/risks, and Board of Directors.
    - **Charts:** Interactive **TradingView `lightweight-charts` v5** canvas (Area/Candles/Line, `SMA20`, `SMA50`, `Bollinger Bands`, Volume histogram, event markers, and a `%` comparison against today's intraday ASPI) with a separate RSI-14 sub-chart. Candle opens are synthesised from the previous close, and analytics run on downsampled points.
    - **Signals:** Heuristic 5-factor radar (`Momentum`, `Trend`, `Valuation`, `Liquidity`, `Catalysts`) built from a few clamped inputs, factor bars, and technical/fundamental signal cards. These are rules of thumb, not recommendations.
    - **Financials:** Multi-quarter Revenue vs Net Profit & NP Margin % ComposedChart, NAV & EPS progression chart, and full Consolidated Financial Performance Summary table.
    - **Shareholders:** Ownership Concentration Donut Chart, Top 20 Major Shareholders extracted from official CSE interim/annual PDFs for the companies that have been parsed, and inline cross-CSE shareholder graph lookup.
    - **Peers:** Interactive Sector Peer Scatter Plot (Market Cap vs Return %) and peer valuation matrix vs sector medians.
    - **Docked Ask AI Drawer:** Stock-scoped analyst chat with quick research prompts (needs an LLM key; without one it explains that no key is set).
  - **Right Collapsible Rail:** Categorized Announcements & Media with semantic tags (`Cash Dividend`, `Director Dealing`, `AGM / Governance`, `Circular`) and 3-bar impact meters.
- **Interconnected CSE Investor / Shareholder Profiles (`/?investor=<NAME>`):**
  - Click any shareholder name anywhere in the terminal to inspect their estimated CSE equity wealth (LKR), session P&L, a 365-day wealth trajectory (which assumes today's holdings were held all year), estimated annual dividends, sector exposure, disclosed holdings, and a co-investor graph. All of these are lower bounds drawn only from the companies whose shareholder lists have been parsed.
- **Multi-View Split Grid & Multi-Monitor Pop-Out Sync:**
  - Switch between **2×2 Quad**, **2-Col Split**, **1+2 Focus**, and **3-Col Desk** layouts where every pane independently chooses any module and sync group (`GRP A` / `GRP B` / `FREE`).
  - Tear any desk or pane out into an independent browser window (`/?popout=<module>&group=A`) to drag across physical monitors while staying synced in real time via `BroadcastChannel`.
- **Power Screener, Custom Saved Sections, Heatmap & Market Insights:**
  - PostgreSQL-backed **Custom Screener Sections** with multi-criteria filters (`Sector`, `P/E`, `P/B`, `DY`, `RSI-14`, `1Y %`, `Turnover`, `Crossings today`) and inline **Screener AI Chat**. Each column shows its coverage, and the result bar shows how many stocks a filter excluded only because the value is missing.
  - **Sector Treemap Heatmap** sized by Market Cap or Turnover. Sectors come from the GICS industry group CSE publishes for each company; a keyword heuristic is used only as a labelled fallback when CSE has no value.
  - **Market Insights Hub:** Smart Sort leaders, 20D Turnover Surge rankings (stocks with stored history only), Crossings History, Cross-CSE Shareholder Search, and a keyword-scored Sri Lanka news feed.
  - **Crossings** are negotiated (off-board) trades only: crossing volume is CSE's total minus its on-board counters, and the LKR value is summed from the CSE trade tape (marked `EXACT`) or estimated as volume × last price (marked `EST.`). Only stocks with a crossing are stored.
- **Real Interactive Sri Lanka Geopolitics & Corridor Map:**
  - Live **Leaflet** map (zero-API-key Esri Dark Gray Canvas & Street tiles) plotting 8 Sri Lankan economic/maritime corridors (Colombo Port/CBD, Katunayake FTZ, Hambantota Port, Trincomalee Energy, Central Plantations, Galle Tourism, Mannar Wind, Jaffna), Indian Ocean shipping lanes, and scenario-linked CSE equities.
- **Sri Lanka Economics & CBSL Yield Curve:** Multi-year World Bank (`LKA`) macro indicators; the CBSL indicative `USD/LKR` spot rate (a third-party relay is used only as a fallback and is labelled `3RD-PARTY`); a Treasury curve (3M, 6M and 12M bills and the bond closest to each bond tenor) from the secondary-market two-way quotes in CBSL's Weekly Economic Indicators; policy rates (`OPR`, `SDFR`, `SLFR`, `SRR`, weekly `AWPR`) with their effective or reference dates; and CSE dividend yields against the 12-month T-bill. Every value carries its CBSL source and as-of date, and anything that could not be fetched shows `n/a` with a reason.
- **Corporate Calendar & Projected Events:** Real-time CSE disclosures plus heuristic dividend, interim earnings and AGM dates projected as fixed offsets (+3, +6, +12 months) from the latest disclosure. Projections are labelled `HEURISTIC`.
- **Portfolio 2.0, ATrad Import, Paper Trading & Live Alert Evaluator:**
  - Portfolio value history from stored daily candles (as far back as candles exist for each holding).
  - ATrad CSV/TSV transaction importer (header detection; each row gets a fingerprint, so re-importing a file adds nothing, and skipped rows are counted).
  - CSE paper trading simulator with LKR 1,000,000 virtual cash, fills at the last traded price only, a flat 1.12% fee estimate, BUY/SELL blotter, and realized/unrealized P&L.
  - Alert evaluator on every CSE poll cycle with an SSE push, an in-app toast, and optional webhook delivery. Webhook URLs must be HTTPS.
- **Visual Node Editor (`@xyflow/react`) & Strategy Backtester:** A fixed five-node screening canvas with stage counts and saved workflows (the graph does not yet drive the result), plus pure-Go SMA/RSI/Buy-and-Hold backtests on downsampled points.
- **Guest Sessions & Optional Google OAuth 2.0:** Without sign-in, the server issues an anonymous guest session (an `HttpOnly` cookie backed by a hashed PostgreSQL session). Holdings, watchlist, alerts and other user data are stored per user. Write routes need a session and are rate limited per IP. Configure `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in `.env` for Google sign-in.
- **Multi-Tab Go Bubble Tea TUI & Native Go MCP Server:** 5-tab keyboard TUI (`tui/`) with live search and ASCII 90D sparklines (where candles are stored), plus `backend/cmd/mcp` stdio server for external AI agents.

---

## Architecture

```mermaid
flowchart LR
    subgraph Sources["Public Data Sources (No API Key Required)"]
        CSE["cse.lk/api/* & cdn.cse.lk PDFs"]
        CBSL["CBSL rates, FX & Weekly Economic Indicators"]
        WB["World Bank Open Data (LKA)"]
        NEWS["Sri Lankan news RSS (Daily FT, Daily Mirror, LBO, The Island, EconomyNext, Google News)"]
    end

    subgraph Backend["Go Backend (backend/)"]
        POLL["CSE Poller, CBSL/News Sync, Backfill & Alert Evaluator"]
        ANAL["Technicals, Event Correlator, Heuristic Projections & Backtester"]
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
│       ├── cse/              # Decoupled CSE HTTP client, crossings, sector mapping & domain models
│       ├── db/               # pgx/v5 PostgreSQL/TimescaleDB repository & SQL migrations
│       ├── intel/            # World Bank LKA macro, policy signals & Shock Impact Map
│       ├── llm/              # OpenAI-compatible BYOK LLM client
│       ├── cbsl/             # CBSL policy rates, USD/LKR and Weekly Economic Indicators client
│       ├── hostlimit/        # Per-host request spacing and backoff for sync jobs
│       ├── macro/            # Multi-source Sri Lankan news aggregator and third-party FX fallback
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

   The backend connects to PostgreSQL + Redis, applies the SQL migrations, warms the live CSE snapshot, starts the CBSL and news syncs in the background (the yield curve needs Poppler's `pdftotext`), loads stored candles and technicals, starts the job scheduler (`GET /api/v1/jobs`), and listens on `http://localhost:8090`. The scheduler runs on Asia/Colombo time with the CSE trading calendar: daily candles, index closes and technicals after the close, the security master and dividends at 18:00, filings at 19:00, and weekly reconcile runs.

   On a new database, populate history once with the backfill command. Every subcommand shares one CSE rate limit (`CSE_RATE_LIMIT_RPS`, default 1 request per second), so a full run takes a couple of hours:

   ```bash
   cd backend
   go run ./cmd/backfill secmaster                      # ~11 min: official sectors, share classes, shares in issue
   go run ./cmd/backfill candles --symbols=ALL --days=365  # ~6 min: one year of daily bars for every stock
   go run ./cmd/backfill indices                        # ~1 min: ASPI, S&P SL20 and sector index history
   go run ./cmd/backfill technicals                     # no upstream requests
   go run ./cmd/backfill dividends -all -since 2021-01-01  # ~45 min: dividend history and TTM yields
   go run ./cmd/backfill filings                        # ~45-90 min: statements and top-20 shareholders
   ```

   After upgrading to a new filings parser version, every stored filing is re-parsed by the next nightly `filings` job (about 1,700 requests, 30+ minutes); run `go run ./cmd/backfill filings` off-hours to control when that happens. Scanned filings are read by OCR (`pdftoppm` + `tesseract`, installed in the backend image; set `FILINGS_OCR=off` to disable); values read by OCR are always flagged for review. A filing marked `no_text` is a scan that OCR could not read, or OCR is unavailable on that host. `go run ./cmd/backfill filings-recheck` re-applies unit inference and sanity checks to stored facts without downloading anything. The dividend sync restates dividends paid before a share sub-division or consolidation per current share, so yields stay comparable across splits.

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

Keyboard shortcuts: `1–5` (Active / Gainers / Losers / Crossings (negotiated trades only, by value) / Watchlist), `/` (live filter), `↑/↓` or `j/k` (navigate), `Enter` (toggle inline detail drawer with ASCII 90D sparkline), `r` (refresh), `q` (quit).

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
| `LLM_ALLOWED_HOSTS` | *(empty)* | User-supplied (BYOK) base URLs are limited to an allowlist of known providers; add extra hosts here |
| `LLM_ALLOW_PRIVATE_BASE_URL` | `false` | Allow BYOK base URLs on localhost or private networks; set `true` for local Ollama |
| `ALERT_WEBHOOK_ALLOW_PRIVATE` | `false` | Allow alert webhooks to loopback/private hosts (webhooks must otherwise be public HTTPS) |
| `RATE_LIMIT_WRITE_PER_MIN` | `60` | Per-IP limit on write routes (see `.env.example` for the other session and rate-limit settings) |
| `CSE_RATE_LIMIT_RPS` | `1` | Requests per second to cse.lk and cdn.cse.lk, shared by every job and backfill |
| `CSE_EXTRA_HOLIDAYS` | *(empty)* | Extra market closures (comma-separated dates) on top of the built-in calendar |
| `FILINGS_OCR` | `on` | Set `off` to skip OCR of scanned filings (OCR needs `tesseract`) |
| `ADMIN_TOKEN` | *(empty)* | Enables admin-only routes such as `POST /api/v1/candles/import` (send it as `X-Admin-Token`) |
| `CBSL_SYNC_INTERVAL` | `6h` | How often the backend refreshes CBSL policy rates, USD/LKR and the Weekly Economic Indicators |
| `NEWS_SYNC_INTERVAL` | `10m` | How often the news feeds are refreshed |
| `MACRO_AUTO_SYNC` | `true` | Set `false` to stop the server starting CBSL and news syncs on its own (for an external scheduler) |
| `CBSL_MIN_REQUEST_INTERVAL_MS` | `1000` | Minimum spacing between requests to cbsl.gov.lk |
| `NEWS_MIN_REQUEST_INTERVAL_MS` | `1000` | Minimum spacing between requests to each news host |

---

## Selected API Endpoints

| Method & Endpoint | Description |
|---|---|
| `GET /api/v1/health` | Sync status, PostgreSQL & Redis status, stored candle count |
| `GET /api/v1/search?q=jkh` | Search across CSE equities, sectors, and indexed shareholders, filings & disclosures |
| `GET /api/v1/market/{overview,stocks,sectors,movers}` | Live CSE overview, enriched equities, sectors, and daily movers |
| `GET /api/v1/market/coverage` | Per-column coverage counts (for example P/E 22/288) and source dates |
| `GET /api/v1/stocks/{symbol}/profile?period=1Y` | Full 3-pane ticker profile (KPIs, PDFs, financials, signals, Top 20 shareholders, peers, brief) |
| `POST /api/v1/stocks/{symbol}/parse-filings` | Run the filings sync job for one symbol (statements and Top 20 shareholders) |
| `GET /api/v1/stocks/{symbol}/filing-facts` | Every stored filing figure with its source PDF, period and check status |
| `GET /api/v1/stocks/{symbol}/dividends` | Dividend history and trailing-twelve-month DPS |
| `GET /api/v1/filings/review` | Filings that were not stored as clean (needs review, rejected, unsupported) |
| `GET /api/v1/indices` and `GET /api/v1/indices/{code}/history?days=N` | Stored index closes (ASPI, S&P SL20, sector indices) |
| `GET /api/v1/refdata/{securities,resolve?name=}` | Security master and company-name to symbol resolver |
| `GET /api/v1/jobs` | Scheduler status, last runs and the CSE trading calendar |
| `GET /api/v1/investors/leaderboard` | Major shareholders ranked by estimated LKR wealth across parsed companies |
| `GET /api/v1/investors/profile?name=...` | Deep investor profile (wealth, daily P&L, 365D curve, sector mix, co-investors) |
| `GET /api/v1/insights/{market,shareholders}` | Smart Sort, Turnover Surge, Crossings History, Media Sentiment & Shareholder Search |
| `GET/POST/DELETE /api/v1/screener/sections` | Custom saved stock screener sections |
| `GET/POST/DELETE /api/v1/portfolio{,/transactions}` | Portfolio holdings, transaction ledger, and `POST /api/v1/portfolio/import-atrad` |
| `GET /api/v1/portfolio/history?account=real\|paper&days=400` | Portfolio valuation curve from stored daily candles |
| `GET/POST /api/v1/paper/{summary,orders,reset}` | CSE paper trading simulator with a flat 1.12% fee estimate |
| `GET /api/v1/wire/{announcements,news,calendar,predictions}` | Live disclosures, multi-source news (with per-source health), corporate calendar, and heuristic event projections |
| `GET /api/v1/wire/news/sources` | Health of each news source (last success, last error, cached items) |
| `GET /api/v1/intel/{geopolitics,economics,yields}` | Sri Lanka geopolitics, World Bank macro series, and the CBSL Treasury curve, policy rates and DY spreads |
| `GET /api/v1/macro/cbsl` | Every stored CBSL series and quote table, with as-of dates and source URLs |
| `GET/POST/DELETE /api/v1/workflows` | PostgreSQL-persisted ReactFlow research graphs |
| `GET /api/v1/auth/{me,google/login,google/callback}` | Guest session, optional Google OAuth 2.0 sign-in & session endpoints |
| `GET /api/v1/context?format=md\|json` & `GET /api/v1/stream` | Structured LLM context export and real-time SSE stream |

---

## Verification

Run all backend tests, Go vet, TUI build, TypeScript checks, and production web build:

```bash
make test
```

---

## Disclaimer

This project is an independent open-source market research tool for educational and personal informational use. It is **not affiliated with or endorsed by the Colombo Stock Exchange (CSE)** or the Central Bank of Sri Lanka (CBSL). Public market endpoints and analytical outputs (including technical indicators, heuristic scores and projections, backtests, geopolitical mappings, shareholder estimates, and AI summaries) are provided strictly for research and **do not constitute financial or investment advice**.

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for branching, Conventional Commits, and pull request guidelines. Additional architectural notes live in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/TECH_STACK.md](docs/TECH_STACK.md).
