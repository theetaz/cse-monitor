# System Architecture

This document outlines how **CSE Monitor** ingests public Sri Lankan market data, normalizes and caches it in Go, and serves both the React + Vite web workspace and a future Go TUI.

## 1. High-Level Architecture

```mermaid
flowchart LR
    subgraph Upstream["Public Data Sources (Free, No Key)"]
        CSE["cse.lk/api/* (POST JSON)"]
        CBSL["CBSL FX API (USD/LKR)"]
        RSS["EconomyNext / LBO RSS"]
    end

    subgraph Backend["Go Backend Service (backend/)"]
        Sched["Market-Hours Poller<br/>(Asia/Colombo 09:30-14:30)"]
        Norm["Adapters & Normalizer<br/>(Schema + Diff Engine)"]
        Cache["In-Memory Snapshot Store"]
        DB["PostgreSQL 16 + TimescaleDB<br/>History, users, filings"]
        API["REST API (/api/v1/*)<br/>+ Agent Context (/api/v1/context)"]
        SSE["SSE Stream Hub<br/>(/api/v1/stream)"]
    end

    subgraph Clients["Clients"]
        Web["React + Vite + shadcn/ui<br/>TanStack Query & Table"]
        TUI["Go Bubble Tea TUI<br/>(Planned)"]
        Agent["LLM / Agentic Tools<br/>(JSON / Markdown Context)"]
    end

    CSE --> Sched
    CBSL --> Sched
    RSS --> Sched
    Sched --> Norm
    Norm --> Cache
    Norm --> DB
    Cache --> API
    Cache --> SSE
    DB --> API
    API --> Web
    SSE --> Web
    API --> TUI
    SSE --> TUI
    API --> Agent
```

## 2. Why a Go Backend Proxy Is Mandatory

Direct verification against `https://www.cse.lk/api/*` established three critical architectural constraints:

1. **Cross-Origin Requests Are Blocked (`HTTP 403`):** Sending a browser `Origin` header to `cse.lk/api/*` returns `403 Forbidden`. All CSE requests must be executed server-side.
2. **Polling Required (No Public WebSockets):** CSE exposes HTTP `POST` JSON endpoints (`application/x-www-form-urlencoded`). Centralizing polling in Go prevents duplicate upstream traffic across tabs/clients and enables clean delta broadcasting via SSE.
3. **Upstream Schema Quirks:** Several public endpoints carry legacy spelling (`marketSummery`, `companyInfoSummery`, `topLooses`, `reqFinancialAnnouncemnets`) and separate numeric IDs (`reqSymbolInfo.id` vs `securityId`). The Go adapter layer shields the frontend and TUI from upstream quirks.

## 3. Verified Upstream Data Map

| Domain | Upstream Endpoint | Cadence (Market Open) | Cadence (Market Closed) |
|---|---|---|---|
| Market Status | `POST /api/marketStatus` | 30s | 5m |
| Market Summary | `POST /api/marketSummery` | 10s | 15m |
| Indices (ASPI / SL20) | `POST /api/aspiData`, `POST /api/snpData` | 10s | 15m |
| Index Intraday Curve | `POST /api/chartData` (`chartId=1&period=1`) | 30s | 30m |
| All Traded Equities | `POST /api/tradeSummary` | 10s | 15m |
| Movers | `POST /api/topGainers`, `topLooses`, `mostActiveTrades` | 15s | 30m |
| GICS Sectors | `POST /api/allSectors` | 15s | 30m |
| Company Tearsheet | `POST /api/companyInfoSummery` (`symbol=...`) | On-demand (60s TTL) | On-demand (15m TTL) |
| Stock Charts (`1D`–`1Y`) | `POST /api/companyChartDataByStock` (`stockId=...&period=1..5`) | On-demand (30s–5m TTL) | On-demand (30m TTL) |
| Corporate Disclosures | `POST /api/approvedAnnouncement`, `getFinancialAnnouncement` | 2m | 15m |
| CBSL FX Rates | `GET allratestoday.com/api/open/central-bank/cbsl` | 15m | 1h |
| Financial News | `GET economynext.com/feed/` | 5m | 15m |

*Note on Market Hours:* CSE regular trading runs **Monday–Friday, 09:30–14:30 `Asia/Colombo` (UTC+5:30)**, excluding Sri Lankan public/Poya holidays. The Go poller inspects `marketStatus` directly so holiday closures automatically throttle polling without hardcoding a holiday calendar.

## 4. Planned Backend API Contract (`/api/v1`)

| Method & Path | Purpose |
|---|---|
| `GET /api/v1/health` | Service health, upstream latency, last sync timestamps |
| `GET /api/v1/market/overview` | Market status, ASPI, S&P SL20, turnover, breadth, CBSL USD/LKR |
| `GET /api/v1/market/stocks` | Full normalized equity table (sortable/filterable) |
| `GET /api/v1/market/sectors` | GICS industry group indices and sector turnover |
| `GET /api/v1/market/movers` | Top gainers, top losers, most active by volume & turnover |
| `GET /api/v1/stocks/{symbol}` | Company tearsheet (`companyInfoSummery` + latest quote) |
| `GET /api/v1/stocks/{symbol}/chart?period=1D\|1W\|1M\|3M\|1Y` | Normalized chart series (`t`, `price`, `high`, `low`, `volume`) |
| `GET /api/v1/wire/announcements` | Merged corporate disclosures & financial filing PDFs |
| `GET /api/v1/wire/news` | Parsed Sri Lankan financial news RSS headlines |
| `GET /api/v1/stream` | SSE stream pushing `market_tick`, `indices_update`, `announcement` events |
| `GET /api/v1/context?format=json\|md&symbols=...` | Agentic/LLM-ready compact market snapshot for AI workflows |

## 5. Known Limitations & Boundaries

- **No Free Level 2 Order Book:** Public CSE endpoints expose last trade and session summaries, not live bid/ask order queues. The UI will therefore highlight Day Range, Intraday Trade Flow, Turnover, and Sector Breadth instead of fabricating fake order-book depth.
- **PDF Financial Filings:** Detailed financial statements are published as PDF URLs via `getFinancialAnnouncement`. Phase 1 links directly to official CSE filing PDFs; Phase 3 can add optional on-demand PDF extraction for LLM Q&A.

## 6. Phased Rollout Plan

1. **Phase 0:** Repository setup, architecture documentation, and interactive home-page UI mockup backed by real CSE/CBSL/EconomyNext data for design approval.
2. **Phase 1 (MVP):** Go backend (`backend/`) with CSE/CBSL/RSS adapters, in-memory cache, and SSE stream + React/Vite/shadcn/ui web workspace (`web/`).
3. **Phase 2 (Persistence & Alerts):** Embedded SQLite history recorder, persistent watchlists, price/volume alerts, and multi-stock comparison overlays.
4. **Phase 3 (TUI & Agentic Layer):** Go Bubble Tea TUI sharing `backend/internal/*` packages, plus optional LLM chat/brief integration over `/api/v1/context`.

## 7. Storage

The backend stores everything in PostgreSQL 16, with TimescaleDB when the extension is installed (the Docker image pins `timescale/timescaledb:2.32.2-pg16`). Schema migrations are embedded SQL files in `backend/internal/db/migrations/`, applied idempotently and in order on every start; the app also runs on plain PostgreSQL. Time series are hypertables: `daily_candles` and `index_daily` (52-week chunks, compressed per symbol or index after 60 and 400 days), `index_snapshots` (13-week chunks) and `stock_intraday` (daily chunks, kept for 14 days by a retention policy). Disposable logs are pruned by the backend (`job_runs` after 90 days, news after `NEWS_RETENTION_DAYS`). Design, policies, growth estimate and how to check them: [STORAGE.md](STORAGE.md).

## 8. Reference Products

CSE Monitor draws on two reference products when deciding what to build and how the workspace should look.

| Product | Link | Scope | What we take from it |
|---|---|---|---|
| FinceptTerminal | <https://github.com/Fincept-Corporation/FinceptTerminal> | Open-source, global multi-asset financial terminal | Desk-based terminal layout, horizontal desk tab strip, breadth of research, analytics, and AI tooling |
| Pal | <https://pal.lk/> | Financial intelligence platform for the Colombo Stock Exchange | CSE-specific features, local investor workflows, and data coverage expectations |

The current feature comparison against both products, with the prioritised roadmap, is in [FEATURE_GAP_ANALYSIS.md](FEATURE_GAP_ANALYSIS.md).
