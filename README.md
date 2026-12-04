# CSE Monitor

An open-source, Bloomberg-inspired market monitor and research terminal for the **Colombo Stock Exchange (CSE)** in Sri Lanka.

Built with a lightweight **Go** backend, **PostgreSQL / TimescaleDB** time-series storage, a **React + Vite + shadcn/ui + TanStack** desktop-style web workspace, a **Go Bubble Tea TUI**, and a native **MCP server** for AI agent integration.

---

## Highlights

- **Desktop-Terminal Web Workspace (Dark & Light Themes):** Viewport-locked multi-desk interface (`Markets`, `Equity`, `Geopolitics`, `Economics`, `Calendar`, `Portfolio`, `AI Chat`, `Backtest`, `Nodes`) with a live Colombo IST clock, command palette (`Ctrl+K` / `/`), and pinned bottom telemetry bar.
- **Live CSE Equities Screener:** Tracks all ~288 actively traded CSE equities with live sorting, search, persistent watchlists, block crossings, day-range bars, inline **90D trend sparklines**, **RSI-14**, and **1Y %** returns populated via a background TimescaleDB backfill.
- **Stock Explorer & Event-Overlaid Charts:** Interactive `1D / 1W / 1M / 3M / 1Y` price and volume charts automatically pinned with major **Rally**, **Pullback**, and **Dividend / Filing** inflection points correlated with official CSE disclosures and Sri Lankan press coverage.
- **Quarterly & Annual PDF Report Analyzer:** Fetches official CSE financial statements from `cdn.cse.lk`, extracts text and key SLFRS ratios (EPS, NAV per share) via Poppler `pdftotext`, optionally summarizes via BYOK LLM, and persists fundamentals to PostgreSQL.
- **Sri Lanka Geopolitics & Shock Impact Map:** Tracks live Sri Lankan policy, IMF, FX, energy, and maritime headlines with tone classification and translates macro/political shocks into affected CSE GICS sectors and live-priced equities.
- **Sri Lanka Macroeconomics Desk:** Multi-year World Bank (`LKA`) indicators (Real GDP Growth, CPI Inflation, Foreign Reserves, Worker Remittances, Exports, Unemployment) paired with live CBSL indicative `USD/LKR`.
- **Corporate Calendar:** Unified feed of CSE cash dividends, AGMs, rights issues, financial PDF filings, and disclosures with expandable official remarks.
- **PostgreSQL Portfolio & Server-Side Alerts:** Local paper ledger marked to live CSE quotes plus price alerts evaluated automatically on every market refresh and streamed via SSE.
- **Pure-Go Strategy Backtesting Lab:** Simulates SMA Crossover, RSI Mean-Reversion, and Buy & Hold strategies over CSE daily bars with configurable Sri Lankan statutory transaction fees (`1.12%`), equity curves, max drawdown, and trade logs.
- **Visual Node Research Pipeline:** Interactive scanner canvas with Sri Lanka templates (*High-Turnover Breakout*, *Oversold Blue-Chip Scan*, *Sharp Pullback Watch*) evaluated live across all CSE equities.
- **Agentic-First (BYOK AI Desk + MCP Server):** Exposes `/api/v1/context?format=md|json`, an OpenAI-compatible BYOK LLM proxy (OpenAI, Google Gemini, OpenRouter, Ollama), and a zero-dependency Go MCP stdio server (`backend/cmd/mcp`).
- **Go Bubble Tea TUI:** Keyboard-first terminal client (`tui/`) connecting directly to the Go backend.

---

## Architecture

```mermaid
flowchart LR
    subgraph Sources["Public Data Sources (No API Key Required)"]
        CSE["cse.lk/api/* & cdn.cse.lk PDFs"]
        CBSL["CBSL Indicative FX (USD/LKR)"]
        WB["World Bank Open Data (LKA)"]
        NEWS["EconomyNext & Google News LK"]
    end

    subgraph Backend["Go Backend (backend/)"]
        POLL["Market-Hours Poller & 1Y Backfill"]
        ANAL["Technicals, Move Correlator & Backtester"]
        PDF["Poppler PDF Extractor & BYOK LLM Proxy"]
        API["REST API (/api/v1/*) + SSE Stream Hub"]
        MCP["MCP Stdio Server (cmd/mcp)"]
    end

    subgraph Storage["Docker Infra"]
        PG["PostgreSQL 16 + TimescaleDB"]
        REDIS["Redis 7"]
    end

    subgraph Clients["Clients"]
        WEB["React 19 + Vite + shadcn/ui + TanStack"]
        TUI["Go Bubble Tea TUI (tui/)"]
        AGENT["External AI Agents (MCP / Context API)"]
    end

    CSE --> POLL
    CBSL --> POLL
    WB --> POLL
    NEWS --> POLL
    POLL --> ANAL
    POLL --> PG
    ANAL --> API
    PDF --> API
    PG --> API
    API --> WEB
    API --> TUI
    MCP --> AGENT
```

---

## Tech Stack

| Layer | Technologies |
|---|---|
| **Backend** | Go 1.24+, stdlib `net/http`, `pgx/v5`, Server-Sent Events (SSE), Poppler `pdftotext` |
| **Database & Cache** | PostgreSQL 16 with **TimescaleDB** hypertables (`daily_candles`, `index_snapshots`), Redis 7 |
| **Web Frontend** | React 19, Vite 6, TypeScript, Tailwind CSS v4, shadcn/ui, TanStack Query v5, TanStack Table v8, Recharts, `cmdk` |
| **Terminal UI** | Go Bubble Tea + Lip Gloss (`tui/`) |
| **AI / Agentic** | `/api/v1/context` (Markdown & JSON), OpenAI-compatible BYOK LLM proxy, native Go MCP stdio server |

---

## Repository Layout

```text
cse-monitor/
├── backend/
│   ├── cmd/server/           # HTTP + SSE API server (:8090)
│   ├── cmd/mcp/              # Native MCP stdio server for AI agents
│   └── internal/
│       ├── analytics/        # RSI-14, SMA, MACD, ATR, move correlator & backtester
│       ├── api/              # REST, SSE & /api/v1/context handlers
│       ├── cse/              # Decoupled CSE HTTP client & domain models
│       ├── db/               # pgx/v5 PostgreSQL/TimescaleDB repository & SQL migrations
│       ├── intel/            # World Bank LKA macro, policy signals & Shock Impact Map
│       ├── llm/              # OpenAI-compatible BYOK LLM client
│       ├── macro/            # CBSL FX & EconomyNext / Google News RSS clients
│       ├── pdf/              # Official cdn.cse.lk quarterly/annual PDF extractor
│       └── store/            # Thread-safe cache, market-hours poller & 1Y backfill worker
├── web/                      # React + Vite + shadcn/ui desktop-style web terminal (:5180)
├── tui/                      # Go Bubble Tea terminal UI client
├── docs/                     # Architecture, tech stack, and static HTML mockup
├── docker-compose.yml        # Local PostgreSQL 16 (TimescaleDB) and Redis 7
├── .env.example              # Environment configuration template
├── Makefile                  # Development and test shortcuts
└── CONTRIBUTING.md           # Branching, commit, and pull request conventions
```

---

## Getting Started

### Prerequisites

- **Docker** (for PostgreSQL / TimescaleDB and Redis)
- **Go 1.24+**
- **Node.js 22+** and **pnpm**
- **Poppler** (`pdftotext`) for quarterly PDF extraction (`brew install poppler` on macOS, `apt install poppler-utils` on Debian/Ubuntu)

### 1. Start PostgreSQL (TimescaleDB) & Redis

```bash
make infra-up
```

### 2. Start the Go Backend (`:8090`)

```bash
make backend
```

The backend automatically connects to PostgreSQL, applies embedded SQL migrations, warms the live CSE/CBSL/News snapshot, starts the polite 1Y candle backfill worker, and listens on `http://localhost:8090`.

> If PostgreSQL is not running, the backend still starts in memory-only mode with read-only market endpoints active.

### 3. Start the Web Terminal (`:5180`)

In a second terminal:

```bash
cd web && pnpm install && pnpm dev
```

Open **http://localhost:5180/** in your browser.

### 4. Optional: Run the Go TUI

```bash
make tui
```

Keyboard shortcuts: `a` (most active), `g` (gainers), `l` (losers), `↑/↓` or `j/k` (select), `r` (refresh), `q` (quit).

### 5. Optional: Run the MCP Server

```bash
make mcp
```

Or configure your MCP client to run `go run ./cmd/mcp` inside `backend/`. Exposed tools:
- `cse_market_overview`
- `cse_stock_explorer`
- `cse_geopolitics`
- `cse_economics`

---

## Configuration

Copy `.env.example` to `.env` (never commit `.env`) if you want to customize ports, database credentials, or default server-side BYOK LLM keys:

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8090` | Go HTTP/SSE API listening port |
| `DATABASE_URL` | `postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable` | PostgreSQL / TimescaleDB connection string |
| `REDIS_URL` | `redis://localhost:6379/0` | Optional Redis connection string |
| `LLM_API_KEY` | *(empty)* | Optional OpenAI-compatible API key (can also be supplied per-session in the AI Chat UI) |
| `LLM_BASE_URL` | `https://api.openai.com/v1` | OpenAI, Gemini OpenAI-compat, OpenRouter, Groq, or local Ollama URL |
| `LLM_MODEL` | `gpt-4o-mini` | Model identifier |

---

## Selected API Endpoints

| Method & Endpoint | Description |
|---|---|
| `GET /api/v1/health` | Sync status, PostgreSQL connection, and stored candle count |
| `GET /api/v1/market/overview` | Market status, ASPI, S&P SL20, intraday curve, breadth, CBSL USD/LKR |
| `GET /api/v1/market/stocks` | All CSE equities enriched with backfilled 90D sparklines, RSI-14, and 1Y % |
| `GET /api/v1/market/sectors` | All GICS sector indices and session turnover |
| `GET /api/v1/stocks/{symbol}/explorer?period=1Y` | Tearsheet, chart, technicals, detected price events, filings, PDFs, and news |
| `POST /api/v1/stocks/{symbol}/analyze-pdf` | Extract EPS/NAV and summary from an official `cdn.cse.lk` PDF |
| `GET /api/v1/intel/geopolitics` | Sri Lanka policy risk pulse, headlines, and Shock → CSE Stock scenarios |
| `GET /api/v1/intel/economics` | World Bank Sri Lanka multi-year macro series + CBSL FX |
| `GET /api/v1/wire/calendar` | CSE dividends, AGMs, rights issues, and financial report filings |
| `POST /api/v1/backtest` | Run SMA Crossover, RSI Mean-Reversion, or Buy & Hold simulation on CSE bars |
| `POST /api/v1/candles/import?symbol=JKH.N0000` | Bulk-import historical daily OHLCV CSV rows into TimescaleDB |
| `GET/POST/DELETE /api/v1/{watchlist,portfolio,alerts}` | PostgreSQL-backed personal watchlists, holdings, and price alerts |
| `GET /api/v1/context?format=md\|json` | Structured LLM-friendly market snapshot |
| `GET /api/v1/stream` | Server-Sent Events stream (`market_update`, `alert_triggered`) |

---

## Verification

Run all backend tests, Go vet, TUI build, TypeScript checks, and production web build:

```bash
make test
```

Run live PostgreSQL integration tests (requires `make infra-up`):

```bash
cd backend && DATABASE_URL="postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable" go test -v ./...
```

---

## Disclaimer

This project is an independent open-source market research tool for educational and personal informational use. It is **not affiliated with or endorsed by the Colombo Stock Exchange (CSE)** or the Central Bank of Sri Lanka (CBSL). Public market endpoints and analytical outputs (including technical indicators, backtests, geopolitical mappings, and AI summaries) are provided strictly for research and **do not constitute financial or investment advice**.

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for branching, Conventional Commits, and pull request guidelines. Additional architectural notes live in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/TECH_STACK.md](docs/TECH_STACK.md).
