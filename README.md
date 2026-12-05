# CSE Monitor

An open-source, self-hosted market terminal and equity research workspace for the **Colombo Stock Exchange (CSE)** in Sri Lanka.

It has a **Go** backend that polls CSE and other public sources, parses company filings and stores everything in **PostgreSQL / TimescaleDB** (with optional **Redis**). On top of that sit a **React 19 + Vite + shadcn/ui** desktop-style web terminal, a keyboard-driven **Bubble Tea TUI**, and an **MCP endpoint** for AI agents.

> **Honest data.** Every number on screen is sourced, derived from sourced data, or marked `n/a` with a reason. Derived values carry their source and as-of date where practical, and every heuristic (scores, labels, projections, sentiment, scenarios) is labelled as one. Nothing in the app is investment advice. See [Data sources and honesty rules](#data-sources-and-honesty-rules) and [What is heuristic or estimated](#what-is-heuristic-or-estimated).

---

## Contents

- [Features by desk](#features-by-desk)
- [Across the app](#across-the-app)
- [Languages: English, Sinhala and Tamil](#languages-english-sinhala-and-tamil)
- [Architecture](#architecture)
- [Getting started](#getting-started)
- [Loading data: backfill commands](#loading-data-backfill-commands)
- [Scheduler jobs](#scheduler-jobs)
- [Configuration](#configuration)
- [Terminal UI](#terminal-ui)
- [MCP server for AI agents](#mcp-server-for-ai-agents)
- [Data sources and honesty rules](#data-sources-and-honesty-rules)
- [What is heuristic or estimated](#what-is-heuristic-or-estimated)
- [API overview](#api-overview)
- [Repository layout](#repository-layout)
- [Checks](#checks)
- [Known gaps](#known-gaps)

---

## Features by desk

The web terminal has 17 desks, reachable from the left rail, the command palette (`Cmd/Ctrl+K`) or the GO bar. Each desk handles loading, empty and error states, and the layout is viewport-locked on desktop.

### Markets (`MKT`)

- Live tape of every CSE share with the index strip (ASPI, S&P SL20, turnover, volume, trades), intraday ASPI, movers and 22 official sector indices.
- **Screener** with server-side filters over technical, fundamental, ownership and activity metrics (returns 1W to 1Y, RSI, SMA gaps, ATR, MACD, Bollinger %B, beta, 52-week position, SMA 50/200 crosses, VWAP gap, EPS and NAV with YoY, P/E, P/B, ROE, DY, float proxy, foreign holding). Each column shows its coverage (for example `P/E 270/288`), and the result bar says how many stocks a filter excluded only because the value is missing.
- Presets (S&P SL20 constituents, gainers, losers, most active, turnover surge, unusual activity, crossings, SMA crosses, recent announcements and financials, top dividend yield, best P/E and P/B, cheap against the sector), column packs and saved column choices, verdict chips against official sector medians, a user-weighted Smart Sort, saved custom sections, fuzzy search and pasted symbol lists, and CSV export.
- Sector treemap heat map (by market cap or turnover, fullscreen) on the official CSE sectors, and Market Insights (turnover surge, crossings history, shareholder search).
- Market internals: breadth with % above moving averages, liquidity, volatility and rotation, daily turnover with crossing and foreign-flow layers and intraday turnover, CSE daily market statistics (net foreign flow, market P/E, P/B, DY), per-stock top net foreign buyers and sellers over 1D/5D/20D, a sector fundamentals table and a heuristic sentiment gauge.

### Dashboard (`DASH`)

A grid of widgets (indices, movers, watchlist, portfolio, chart, heat map, macro, sentiment, notifications, news, events) saved with the active layout. Press `E` to edit.

### Equity (`DES`): the stock profile

Open with `/?stock=JKH.N0000`. A three-pane workstation:

- **Left rail:** quarterly, annual and other CSE filings with YoY chips (revenue, PBT, profit, EPS) for every parsed filing; filings open on cdn.cse.lk.
- **Header:** six KPIs on a trailing basis (EPS TTM, P/E, NAV per share, P/B, ROE, DY), each with its basis and source on hover, and a heuristic Smart Score.
- **Tabs:**
  - **AI Summary:** a summary built from a facts pack of parsed filings, prices and dividends (written by an LLM when one is configured, otherwise the facts themselves), catalysts and risks, the board of directors, and the docked stock chat.
  - **Charts:** daily, weekly or monthly bars from stored candles, ranges from 1D to MAX, a server-side indicator library, drawing tools saved per stock, corporate-action markers (dividends, splits, filings, notices), comparison against other stocks, ASPI or sector indices, fullscreen, and an AI chart read.
  - **Signals:** server-computed technical signals (RSI, MACD, Bollinger, SMA, support and resistance). Descriptive, not trading signals.
  - **Financials:** quarterly, TTM and annual series from parsed statements, a ratio library with corporate, bank and insurer sets, DuPont analysis, dividend history and cash flow.
  - **Valuation:** Graham number and revised Graham value with margin of safety, a bear/base/bull DCF calculator using the CBSL risk-free rate, safety and consistency metrics, and valuation against the official sector median.
  - **Shareholders:** the top-20 matrix quarter by quarter, concentration and holder categories, float proxy, daily foreign holding from the CSE Daily Market Movements report (% of listed shares, LKR value, net 1D/5D/20D flow and a daily series; the quarterly top-20 lower bound is the fallback), and director dealings.
  - **Peers:** peers in the same official sector with a valuation matrix against sector medians.
  - **Studies:** seasonality and the price reaction around each filing and result.
- **Right rail:** announcements with symbol tags and heuristic labels, company news matched through the name resolver, and private notes.

### Compare (`COMP`)

Two stocks side by side: rebased prices, returns, valuation, fundamentals and correlation, with an optional AI comparison.

### Investors (`OWN`)

Open with `/?investor=<name>`. Top-20 holdings across every parsed company: an investor leaderboard, holder profiles with estimated value and its trend over the stored quarters, co-investors, an ownership graph with director interlocks, market-wide shareholder search and CSV export, and market-level concentration history. Values are lower bounds from the companies whose lists have been parsed.

### Multi-View (`QUAD`)

Linked panes (2×2, two columns, 1+2 focus, three columns), each choosing any module and a sync group (`GRP A`, `GRP B`, `FREE`). Any pane or desk can be popped out into its own window (`/?popout=<module>&group=A`) and stays in sync across windows through `BroadcastChannel`.

### Geopolitics (`GEO`)

Shock scenarios from the research scenario engine (measured sector and stock sensitivities, not hand-picked tickers), a Leaflet map of Sri Lanka with economic corridors and listed companies' registered offices, and a policy and geopolitics feed with a heuristic risk index built from the stored news wire.

### News (`TOP`)

A stored news wire from several Sri Lankan sources, clustered into stories across outlets with categories, heuristic per-story sentiment (optionally labelled by the server's LLM), velocity spikes and multi-source triangulation, the sentiment trend by category or sector, headline-to-ticker tagging through company-name aliases, your own RSS/Atom feeds, and an audio player that reads headlines with the browser's speech synthesis.

### Economics (`ECST`)

CBSL policy rates (OPR, SDFR, SLFR, SRR, AWPR) with effective dates, the Treasury curve from CBSL secondary-market quotes, reserves, USD/LKR, NCPI, Brent, World Bank annual indicators, dividend yield against the 12-month T-bill, a world board (CBSL TT rates for nine currencies, FRED world indices, World Bank commodity prices), Colombo food prices and tourist arrivals, Sri Lanka's trade by partner and product, and an economic calendar (CBSL, DCS and PDMO release schedules, exportable as `.ics`).

### Research (`RSCH`)

Studies on stored data: price reaction to quarterly results across the market, sector regimes (P/E against earnings growth), seasonality, and the scenario lab: shocks to ASPI, USD/LKR, Brent, the policy rate or a sector index, applied through measured sensitivities to every sector, stock and your portfolio.

### Calendar (`EVTS`)

A forward calendar of XD and payment dates, rights issues, sub-divisions, bonus issues, AGMs and EGMs, listings and debenture notices parsed from CSE notices, filterable by your portfolio and watchlist, with single-event and subscription `.ics` feeds. Projected dates are shown separately and labelled heuristic.

### Portfolio (`PORT`)

- Several named portfolios with a trade ledger, fees from the CSE fee schedule, and corporate actions (cash dividends net of WHT, scrip, splits, bonus, rights) applied from stored notices after review.
- Broker imports with a diff preview: ATrad order blotter and portfolio export, JBS CSV, CSE trade history and the CSV/XLSX templates, de-duplicated on re-import.
- Allocation, sector and benchmark analytics and risk metrics, value history from the ledger, upcoming events with estimated dividends, and the April-to-March activity statement with CSV export.
- **Quant lab:** Monte Carlo projection, an optimiser with a liquidity cap, stress tests (the worst stored ASPI weeks and months replayed on today's holdings, plus shock scenarios driven by the research scenario engine), custom basket indices, and DCA and average-cost calculators.
- A diversification report (sector, business line, rupee sensitivity, concentration).
- Paper trading with resting orders, filled only during the session at prices the stock actually traded at, whole shares, an assumed 10% price band, volume limits and CSE fees.
- Several named watchlists with configurable columns, a heat map, a correlation matrix and import/export.

### Reports (`RPT`)

A company tear-sheet and a weekly market wrap, rendered on the server as PDF from stored data with sources and as-of dates.

### Alerts (`ALRT`)

Rules for one stock, a watchlist or a portfolio: price and level, round levels, % move, volume spike, moving-average cross, RSI, Graham value, P/E and P/B (absolute or against the sector), dividend yield, new filings, announcements and crossings; public topic feeds; keyword monitors over news and announcements; a notification centre; and delivery by web push, Telegram, e-mail, WhatsApp (Meta Cloud API or Twilio) or HTTPS webhook, each with a test send and an hourly cap.

### AI Chat (`ASK`)

A tool-calling research chat over the terminal's own data (the same tools as the MCP endpoint), with saved threads, Markdown export, persona agents, a portfolio scope, scheduled morning briefs and an afternoon news digest, and the **Connect agents** panel for personal API tokens. Works with any OpenAI-compatible provider (OpenAI, Gemini, OpenRouter, Groq, local Ollama), set on the server or per user. Without a model, endpoints return the underlying facts instead of prose.

### Backtest (`BTST`)

Long-only strategy backtests on stored daily bars with CSE fees and liquidity limits.

### Nodes (`FLOW`)

A rule-based end-of-day scanner and a visual workflow editor (`@xyflow/react`) whose graphs run on the server: screens, filters, alerts and reports, on demand or after the close, with run history and CSV output.

## Across the app

- **Universal search** (`Cmd/Ctrl+K`, `/`) over stocks, sectors, shareholders, filings, announcements and news, plus a command palette with verbs and a GO bar.
- **Workspace:** named layouts, role templates (trader, analyst, macro), configurable keyboard shortcuts with an overlay, and light and dark themes.
- **Onboarding:** a welcome tour, a help panel per desk, metric explainers and a glossary.
- **Sharing:** share links to WhatsApp, X, Telegram and LinkedIn, and server-rendered public company pages (`/c/{symbol}`) with a sitemap, which can be switched off with `PUBLIC_PAGES=off`.
- **PWA:** installable, with web push. On a phone the desks stack into a scrolling page.
- **Ticker tape** and a macro ticker strip (FX, inflation, rates, reserves, T-bills, Brent, net foreign flow).
- **Accounts:** an anonymous guest session (an `HttpOnly` cookie backed by a hashed session row) with no sign-up; optional Google sign-in moves guest data to the account. All user data is per user, write routes need a session, and routes are rate limited per IP.

---

## Languages: English, Sinhala and Tamil

The whole web terminal is available in English, Sinhala (සිංහල) and Tamil (தமிழ்). Pick a language from the top-bar switcher (on a phone, the ⋮ menu), from Help → App, or with the `ENG` / `SIN` / `TAM` commands. The choice is saved in the browser and, with a session, on the server (`user_preferences.language`), so it follows you across devices.

- **Sinhala and Tamil are beta.** The translations were written with machine assistance and checked against the CBSL glossaries, but have not yet been reviewed by a native-speaking financial translator. Corrections are welcome.
- Tickers, company names, numbers (Western digits) and abbreviations such as P/E, EPS, NAV and RSI stay in Latin script.
- Labels the server sends (sectors, screener presets and signals, alert kinds and notification titles, scenarios, macro and World Bank series, heuristic bands) are translated on the client by stable keys and fall back to English. API errors, delivery messages and news content stay in English.
- AI answers (summaries, chat, agents, briefs) follow the interface language when the model supports it.
- All fonts (Inter, JetBrains Mono, Noto Sans Sinhala, Noto Sans Tamil) are self-hosted under the SIL Open Font License; nothing is loaded from Google Fonts.

How it works, how to add a string, the translator's glossary and what is still in English: [docs/I18N.md](docs/I18N.md). Check the catalogues with:

```bash
cd web && pnpm check:i18n   # key parity, arguments, plurals, glossary coverage
```

`pnpm typecheck` runs the same check after `tsc`.

---

## Architecture

```mermaid
flowchart LR
    subgraph Sources["Public sources (no API keys)"]
        CSE["cse.lk API, company pages and cdn.cse.lk PDFs"]
        CBSL["CBSL rates, FX, WEI, policy-rate history"]
        GOV["DCS, PDMO release calendars and NCPI"]
        INTL["FRED, World Bank, WFP/HDX, UN Comtrade"]
        NEWS["Sri Lankan news RSS and user feeds"]
    end

    subgraph Backend["Go backend (backend/)"]
        POLL["Market poller (market-hours aware)"]
        JOBS["Job scheduler (Asia/Colombo, CSE calendar)"]
        PARSE["Filing parser: statements, top-20, OCR"]
        DERIVE["Derived data: TTM, ratios, technicals, scenarios, quant"]
        ALERT["Alerts, monitors and channels"]
        API["REST API, SSE stream, public pages"]
        MCP["MCP endpoint and tool layer"]
    end

    subgraph Storage["Storage"]
        PG["PostgreSQL 16 + TimescaleDB"]
        REDIS["Redis 7 (optional)"]
    end

    subgraph Clients["Clients"]
        WEB["React web terminal"]
        TUI["Bubble Tea TUI"]
        AGENT["AI agents (MCP)"]
    end

    CSE --> POLL
    CSE --> JOBS
    CBSL --> JOBS
    GOV --> JOBS
    INTL --> JOBS
    NEWS --> JOBS
    JOBS --> PARSE
    POLL --> PG
    JOBS --> PG
    PARSE --> PG
    PG --> DERIVE
    DERIVE --> API
    POLL --> ALERT
    ALERT --> API
    PG --> API
    REDIS --> API
    API --> WEB
    API --> TUI
    MCP --> AGENT
    API --> MCP
```

Every request to cse.lk and cdn.cse.lk, from the server, the scheduler and every backfill, goes through one shared rate limiter (`CSE_RATE_LIMIT_RPS`, default one request per second) with exponential backoff. Other hosts have their own per-host spacing. Browser code never calls cse.lk (CSE answers cross-origin browser requests with HTTP 403); the backend proxies, normalises and caches everything. `backend/internal/cse` has no HTTP-server dependencies, so the TUI and tools reuse the same domain models.

More detail: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/STORAGE.md](docs/STORAGE.md), [docs/TECH_STACK.md](docs/TECH_STACK.md).

| Layer | Technologies |
|---|---|
| Backend | Go, stdlib `net/http`, `pgx/v5`, `go-redis/v9`, Server-Sent Events, Poppler (`pdftotext`, `pdftoppm`), Tesseract OCR |
| Storage | PostgreSQL 16 with TimescaleDB, Redis 7 (optional) |
| Web | React 19, Vite 6, TypeScript 5.8, Tailwind CSS 4, shadcn/ui, TanStack Query 5 and Table 8, `lightweight-charts` 5, Recharts, Leaflet, `@xyflow/react` |
| Terminal UI | Bubble Tea and Lip Gloss |
| AI | OpenAI-compatible chat completions with tool calling, MCP (streamable HTTP and a stdio bridge) |

---

## Getting started

### Prerequisites

- Docker (PostgreSQL/TimescaleDB and Redis, or the full stack)
- Go 1.24+ for the backend; the TUI module needs Go 1.27+
- Node.js 22+ and pnpm (web development only)
- Poppler (`pdftotext`, `pdftoppm`) and Tesseract to parse filings outside Docker (`brew install poppler tesseract` on macOS, `apt install poppler-utils tesseract-ocr` on Debian/Ubuntu). The backend image already has them.

### Option A: full stack in Docker

```bash
cp .env.example .env        # optional: set keys and channels; never commit .env
docker compose --profile full up --build
```

This starts PostgreSQL/TimescaleDB, Redis, the backend on `http://localhost:8090` and the Nginx-hosted web terminal on **http://localhost:5180**, which proxies `/api/`, `/c/`, `/sitemap.xml` and `/robots.txt` to the backend. The backend applies migrations on start. Its environment comes from the `backend` service in `docker-compose.yml`, which reads every setting from `.env` with the defaults listed under [Configuration](#configuration).

To run it on a server (loopback-only ports, HTTPS through nginx or Tailscale, nightly backups, moving an existing database), see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

The database starts empty. Load history once with the backfill commands below, run from the host against the exposed database:

```bash
cd backend
export DATABASE_URL=postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable
go run ./cmd/backfill help
```

### Option B: local development

```bash
make infra-up                     # PostgreSQL/TimescaleDB and Redis only
make backend                      # Go API on :8090 (go run ./cmd/server)
cd web && pnpm install && pnpm dev   # web terminal on :5180, proxying /api to :8090
```

On start the backend connects to PostgreSQL and Redis (each optional; without PostgreSQL it runs memory-only and backfills a year of candles for the 45 largest stocks), applies migrations, loads reference data, warms the live snapshot, starts the market poller and the CBSL and news syncs, and starts the scheduler (`GET /api/v1/jobs`).

Deep links: `http://localhost:5180/?stock=JKH.N0000`, `http://localhost:5180/?investor=<name>`.

---

## Loading data: backfill commands

`backend/cmd/backfill` runs one-off population tasks against `DATABASE_URL`. Every CSE request shares the `CSE_RATE_LIMIT_RPS` limit (one per second by default), so request counts map directly to minutes. Counts below are for the current universe of about 290 companies and 330 share lines; the scheduler keeps everything current afterwards.

A new database, in order:

```bash
cd backend
go run ./cmd/backfill secmaster                            # official sectors, share classes, shares in issue
go run ./cmd/backfill candles --symbols=ALL --days=365     # a year of daily bars for every stock
go run ./cmd/backfill indices                              # a year of ASPI, S&P SL20 and sector index closes
go run ./cmd/backfill technicals                           # indicators from stored candles
go run ./cmd/backfill dividends -all                       # dividend history and TTM yields
go run ./cmd/backfill filings                              # statements and top-20 shareholders
go run ./cmd/backfill ownership                            # older top-20 tables and public holding
go run ./cmd/backfill research-factors                     # USD/LKR, policy rate and Brent for the scenario engine
go run ./cmd/backfill econ-calendar                        # CBSL, DCS and PDMO release schedules
go run ./cmd/backfill world                                # FX board, commodities, food, tourism, trade
go run ./cmd/backfill foreign                              # foreign holding from the CSE daily reports CSE still lists
```

| Subcommand | What it does | Upstream requests (default flags) |
|---|---|---|
| `secmaster` | Security master: official sector, board, share class, shares in issue (`-force`, `-max-age`, `-symbols`) | About 650 on a first run (list plus company details); about a seventh of that when details are under 7 days old. ~11 min |
| `candles` | Daily bars into `daily_candles` (`--symbols=ALL\|JKH,COMB`, `--days`, `--dry-run` prints the plan) | One trade summary plus one per symbol: about 290. ~5 min |
| `candles-csv` | Import bars older than CSE's one-year window from CSV files (`-file`/`-symbol` or `-dir`) | 0 |
| `indices` | A year of daily closes for ASPI, S&P SL20 and the sector indices (`--codes`) | One per index: about 23. ~1 min |
| `technicals` | Recompute indicators for every symbol from stored candles | 0 |
| `dividends` | Dividend history from announcement details, split-restated, and TTM DPS (`-all` or `-symbols`, `-since` default 5 years, `-recompute-only`, `-rebuild`) | One announcement list per company plus one detail per new notice: about 2,500 on a first run. ~45 min |
| `filings` | Parse recent interim filings: statements and top-20 shareholders (`-symbols`, `-limit`, `-max-docs` default 5, `-force`, `-include-annual`, `-show`) | One filing list per company plus up to five PDFs each: about 1,700 on a first run; documents already parsed by the current parser version are skipped. 30–90 min |
| `shareholders` | Only the latest interim filing per symbol, for top-20 tables | About two per company: about 600 |
| `filings-docs` | Re-parse stored filings by symbol, status or URL without listing calls (`-status`, `-urls`, `-latest`, `-max`, `-dry-run`) | Exactly one per selected document (0 for documents in `FILINGS_TEXT_CACHE`) |
| `filings-recheck` | Re-run unit inference and sanity checks on stored facts | 1 trade summary (0 with `-offline`) |
| `ownership` | Walk each company's quarterly filings back for older top-20 tables and public-holding % (`-max-docs` default 8, two years) | Up to one list plus eight PDFs per company: up to about 2,600; documents already read are skipped |
| `dealings` | Director dealing notices: the market wire, or every notice of given companies (`-symbols`, `-all`, `-since`) | 1 for the wire; with `-all`, one list per company plus one per notice |
| `events` | Corporate event notices for the calendar (`-symbols`, `-all`, `-since`, `-max` default 200, `-reextract`) | 1 for the wire plus at most 200 notice details; with `-all`, one list per company as well |
| `boards` | Each company's board from its profile page, for director interlocks (`-max-age` 7 days) | One per company: about 290 |
| `offices` | Registered office addresses for the map (`-limit` default 5; `0` = all) | One per company without an office: up to about 290 |
| `research-factors` | USD/LKR, policy-rate history and Brent for the scenario engine (`-days` default 800) | 3 (CBSL and FRED, no CSE) |
| `econ-calendar` | CBSL, DCS and PDMO release schedules | About 9 (no CSE) |
| `world` | CBSL TT rates, FRED indices, World Bank commodities, WFP food prices, CBSL WEI tourism, UN Comtrade (`-only`) | About 25 (no cse.lk) |
| `storage` | Database and table sizes, hypertable chunks, compression ratio and policies (`--json`, `--top`) | 0 |
| `foreign` | Foreign holding per stock from the CSE Daily Market Movements reports still listed (CSE keeps about the last six; there is no archive). `-pdf` or `-text` with `-date` ingests a local file instead | One list plus one PDF (about 25 MB) per report not yet stored: up to 7 |

Price history is stored in TimescaleDB hypertables with yearly chunks and compression; per-minute intraday samples are kept for 14 days by a retention policy. The layout, policies, growth estimate and how to check them are in [docs/STORAGE.md](docs/STORAGE.md).

When the filings parser version changes, the nightly `filings` job re-parses every stored filing (about 1,700 requests, 30+ minutes); run `go run ./cmd/backfill filings` off-hours to control when that happens. Scanned filings are read by OCR (`FILINGS_OCR=off` disables it), and values read by OCR are always flagged for review. A filing marked `no_text` is a scan OCR could not read, or OCR is not installed on that host.

---

## Scheduler jobs

Jobs run in Asia/Colombo time on the CSE trading calendar (weekdays minus CSE holidays and `CSE_EXTRA_HOLIDAYS`). With PostgreSQL, status and run history are stored (`job_status`, `job_runs`) and advisory locks stop two servers running the same job. Status: `GET /api/v1/jobs`.

| Job | When | What | Requests |
|---|---|---|---|
| `paper-orders` | Every minute 09:00–14:59, trading days | Fill resting paper orders on the latest quotes | 0 |
| `index-eod` | 15:20, trading days | Store closing values of ASPI, S&P SL20 and sector indices | CSE |
| `candles-daily` | 15:25, trading days | Append today's bar for every security that traded | 1 |
| `market-stats` | 15:35, trading days | CSE daily market statistics: foreign flow, P/E, P/B, DY, turnover | 1 |
| `technicals` | 15:40, trading days, and on start | Recompute indicators from stored candles | 0 |
| `market-internals` | 15:50 weekdays, and on start | Recompute breadth, liquidity, volatility and rotation | 0 |
| `eod-scans` | 16:00, trading days | After-close scanner rules and workflows | 0 |
| `market-stats-retry` | 17:30, trading days | Retry of the market statistics fetch | 1 |
| `foreign-holdings` | Every 30 minutes 17:00–20:59, trading days, until the day's report is stored | Foreign holding per stock from the CSE Daily Market Movements report; retries until about 21:00 | 1 list plus 1 PDF per missing report; 0 once stored |
| `foreign-holdings-catchup` | 08:45 daily, and on start | Store any listed daily report that is still missing | As above |
| `refdata-secmaster` | 18:00 weekdays | Refresh the security master (details older than 7 days) | About 1 per stale company |
| `dividends-recent` | 18:15 weekdays | Dividends for companies with new dividend announcements | Per new notice |
| `filings` | 19:00 weekdays | Parse new interim filings for every listed symbol | One list per company plus new PDFs |
| `director-dealings` | 10:00–18:00 every two hours, weekdays | New director dealing notices on the wire | One per new notice |
| `calendar-notices` | 10:30–18:30 every two hours, weekdays | New rights, split, bonus, AGM/EGM, listing and debenture notices | One per new notice, at most 40 |
| `ai-briefs` | Every 5 minutes 05:00–21:55, trading days | Per-user morning brief and afternoon news digest when due | LLM only |
| `macro-external` | 07:30 daily | Brent (FRED) and NCPI (DCS) | 2 |
| `research-factors` | 07:45 daily | USD/LKR, policy rate and Brent for the scenario engine | 3 |
| `econ-calendar` | 07:00 Monday | CBSL, DCS and PDMO release schedules | About 9 |
| `world-fx` | 09:15 Tuesday–Saturday | CBSL TT rates, FRED world indices and INR | 8 |
| `wei-highlights` | 10:00 Saturday | Tourist arrivals and CCPI food inflation from the CBSL WEI | 2 |
| `candles-reconcile` | 06:00 Saturday | Re-fetch the last 31 days of bars for every security to fill gaps | About 290 |
| `index-history-refresh` | 06:40 Saturday | Refresh a year of daily index closes | About 23 |
| `dividends-full` | 08:00 Sunday | Full dividend sweep | As the `dividends -all` backfill |
| `company-boards` | 08:30 Sunday | Company boards for director interlocks | One per stale company |
| `world-commodities` | 09:30 Sunday | World Bank Pink Sheet monthly commodity prices | 2 |
| `company-offices` | 09:00 on the 1st | Registered offices for the map | One per company without one |
| `food-prices` | 10:00 on the 6th | WFP Colombo retail food prices (HDX) | 2 |
| `trade-partners` | 11:00 on the 8th | Trade by partner and HS chapter (UN Comtrade) | Up to 11 |

Outside the scheduler, the server also runs:

- the **market poller**: every 15 seconds while the market is open, every 5 minutes on other hours of a trading day, every 15 minutes otherwise, backing off on errors; alerts are evaluated on each cycle and pushed over SSE;
- the **CBSL sync** every `CBSL_SYNC_INTERVAL` (6 h) and the **news sync** every `NEWS_SYNC_INTERVAL` (10 min), which also clusters stories, applies keyword monitors and, when enabled, AI labels (`MACRO_AUTO_SYNC=false` turns both off);
- the **Telegram** long-poll when a bot token is set and no webhook secret is configured.

---

## Configuration

Copy `.env.example` to `.env` (never commit `.env`). `docker-compose.yml` passes every server setting below to the backend container with the same default.

### Core

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8090` | API listening port |
| `DATABASE_URL` | *(empty: memory-only)* | PostgreSQL/TimescaleDB URL. `.env.example` and `make backend` use `postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable` |
| `REDIS_URL` | *(empty: in-memory cache)* | Optional Redis cache, e.g. `redis://localhost:6379/0` |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_PORT`, `REDIS_PORT` | `cse`, `cse_local_dev`, `cse_monitor`, `5432`, `6379` | Compose only: database credentials and host ports |
| `ADMIN_TOKEN` | *(empty: admin routes off)* | 16+ characters; enables routes that change shared data, such as `POST /api/v1/candles/import`, and the operator storage report `GET /api/v1/admin/storage` (send as `X-Admin-Token`) |

### Sessions, sign-in and access

| Variable | Default | Description |
|---|---|---|
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | *(empty)* | Optional Google sign-in; guest sessions work without them |
| `GOOGLE_REDIRECT_URL` | `http://localhost:8090/api/v1/auth/google/callback` | OAuth callback |
| `FRONTEND_URL` | `http://localhost:5180/` | Where sign-in returns; also the default link base for alerts and public pages |
| `COOKIE_SECURE` | `auto` | `auto` (HTTPS or `X-Forwarded-Proto=https`), `true` or `false` |
| `TRUST_PROXY_HEADERS` | `auto` | Trust `X-Forwarded-*` only from loopback/private peers (`auto`), always or never |
| `ALLOWED_ORIGINS` | *(empty)* | Extra browser origins allowed to make write requests |
| `GUEST_SESSION_DAYS` | `180` | Guest session lifetime |
| `RATE_LIMIT_WRITE_PER_MIN` | `60` | Per-IP limit on write routes (0 disables) |
| `RATE_LIMIT_EXPENSIVE_PER_MIN` | `10` | Per-IP limit on expensive routes (AI, reports, scans) |
| `RATE_LIMIT_SESSIONS_PER_HOUR` | `30` | Per-IP limit on new guest sessions |
| `LEGACY_OWNER_EMAIL`, `LEGACY_CLAIM_TOKEN` | *(empty)* | Claim rows created before per-user data, by Google e-mail or by token (16+ characters) via `POST /api/v1/auth/claim-legacy` |

### AI and MCP

| Variable | Default | Description |
|---|---|---|
| `LLM_API_KEY` | *(empty)* | Server model key; users can also set their own in the app |
| `LLM_BASE_URL` | `https://api.openai.com/v1` | Any OpenAI-compatible endpoint (OpenAI, Gemini, OpenRouter, Groq, Ollama) |
| `LLM_MODEL` | `gpt-4o-mini` | Model name |
| `LLM_ALLOWED_HOSTS` | *(empty)* | Extra hosts for user-supplied base URLs (comma separated, `*` = any public host) |
| `LLM_ALLOW_PRIVATE_BASE_URL` | `false` | Allow user base URLs on localhost/private networks (local Ollama) |
| `LLM_AGENT_MAX_STEPS` | `6` | Tool rounds per chat answer (1–20) |
| `LLM_AGENT_TOKEN_BUDGET` | `30000` | Token budget per chat answer (minimum 2000) |
| `MCP_RATE_LIMIT_PER_MIN` | `120` | MCP calls per token per minute |
| `MCP_ALLOW_ANONYMOUS` | `false` | Allow MCP calls without a token (local use only) |
| `PUBLIC_API_URL` | *(empty)* | API origin shown in "Connect agents" when it differs from the page's |
| `NEWS_AI_LABELS` | on | Label new stories with the server's model; `false` turns it off |
| `NEWS_AI_LABELS_PER_SYNC` | `4` | Stories labelled per news sync (0–50) |

### Alert channels and push

Each channel stays off until its settings are present. Secrets stay on the server; the browser sees masked addresses and status only.

| Variable | Default | Description |
|---|---|---|
| `ALERT_WEBHOOK_ALLOW_PRIVATE` | `false` | Allow webhooks to loopback/private hosts (otherwise public HTTPS only) |
| `ALERT_LINK_BASE_URL` | `FRONTEND_URL` | Link used inside alert messages |
| `ALERT_CHANNEL_MAX_PER_HOUR` | `30` | Messages per user per channel per hour |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME` | *(empty)* | Bot from @BotFather; users link with a one-time `/start` link |
| `TELEGRAM_WEBHOOK_SECRET` | *(empty: long-poll)* | Use a webhook at `/api/v1/channels/telegram/webhook` instead of long-polling |
| `TELEGRAM_API_BASE` | Telegram's API | Override for testing |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` | *(empty)* | E-mail delivery |
| `SMTP_TLS` | `starttls` | `starttls` (587), `tls` (465) or `none` (local relay) |
| `WHATSAPP_PROVIDER` | *(empty)* | `meta` (WhatsApp Cloud API) or `twilio` |
| `WHATSAPP_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID`, `WHATSAPP_TEMPLATE`, `WHATSAPP_API_BASE` | *(empty)* | Meta Cloud API settings; messages outside the 24-hour window need an approved template with one body variable |
| `WHATSAPP_TEMPLATE_LANG` | `en_US` | Template language |
| `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_WHATSAPP_FROM`, `TWILIO_CONTENT_SID`, `TWILIO_API_BASE` | *(empty)* | Twilio settings |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | *(empty: push off)* | Web Push keys; generate once with `cd backend && go run ./cmd/vapid >> ../.env` |
| `VAPID_SUBJECT` | `mailto:alerts@cse-monitor.invalid` | Contact for push services |
| `WEBPUSH_ALLOWED_HOSTS` | *(empty)* | Extra push-service hosts besides the major browsers' |

### Upstream sources and syncs

| Variable | Default | Description |
|---|---|---|
| `CSE_RATE_LIMIT_RPS` | `1` | Requests per second to cse.lk and cdn.cse.lk, shared by the server, jobs and backfills |
| `CSE_EXTRA_HOLIDAYS` | *(empty)* | Extra market closures (`YYYY-MM-DD`, comma separated) |
| `FILINGS_OCR` | `on` | `off` skips OCR of scanned filings (OCR needs `pdftoppm` and `tesseract`) |
| `FILINGS_MAX_DOCS` | `5` | Recent filings per symbol per run (1–20) |
| `FILINGS_TEXT_CACHE` | *(empty: off)* | Directory that caches extracted filing text, so re-parses need no download |
| `CBSL_SYNC_INTERVAL` | `6h` | CBSL refresh interval |
| `NEWS_SYNC_INTERVAL` | `10m` | News refresh interval |
| `MACRO_AUTO_SYNC` | `true` | `false` stops the server starting the CBSL and news syncs itself |
| `CBSL_MIN_REQUEST_INTERVAL_MS` | `1000` | Spacing between requests to cbsl.gov.lk |
| `NEWS_MIN_REQUEST_INTERVAL_MS` | `1000` | Spacing between requests to each news host |
| `USER_FEED_MIN_REQUEST_INTERVAL_MS` | `5000` | Spacing between requests to each user-feed host |
| `USER_FEEDS_ALLOW_PRIVATE` | `false` | Allow user feeds on loopback/private hosts |
| `MACRO_EXTERNAL_MIN_INTERVAL_MS` | `2000` | Spacing for FRED and DCS |
| `WORLDMKT_MIN_REQUEST_INTERVAL_MS` | `2000` | Spacing for the world-markets, food, tourism and trade sources |
| `NEWS_RETENTION_DAYS` | `365` | Days of stored news kept (minimum 30), including the legacy wire table |

### Public pages

| Variable | Default | Description |
|---|---|---|
| `PUBLIC_PAGES` | `on` | Server-rendered `/c/{symbol}` pages and sitemap; `off` answers 404 and disallows robots |
| `PUBLIC_BASE_URL` | `FRONTEND_URL`, else the request host | Absolute origin for canonical links and the sitemap |

### Clients and tests

| Variable | Default | Used by |
|---|---|---|
| `CSE_API_URL` | `http://localhost:8090` | TUI: backend URL |
| `CSE_SESSION` | *(empty)* | TUI: session token to use instead of a guest session |
| `CSE_SESSION_FILE` | `<user config dir>/cse-monitor/tui-session` | TUI: where the guest session is kept |
| `CSE_MONITOR_URL` | *(empty: local mode)* | MCP stdio binary: forward to this server's `/api/v1/mcp` |
| `CSE_MONITOR_TOKEN` | *(empty)* | MCP stdio binary: personal API token (`csm_…`) |
| `CSE_TEST_DATABASE_URL` | *(empty: DB tests skipped)* | Backend tests: a throwaway database (never one with real data) |
| `OCR_TEST_PDF` | *(empty)* | Backend tests: a scanned PDF for the OCR test |
| `REPORTS_SNAPSHOT_DIR` | *(empty)* | Backend tests: write the rendered report PDFs to this directory for inspection |

---

## Terminal UI

```bash
make tui            # or: cd tui && CSE_API_URL=http://localhost:8090 go run .
```

Seven tabs over the same API: `1` Market, `2` Sectors, `3` Screener (server presets and column views), `4` Watchlists, `5` Portfolio, `6` Alerts (rules and notifications), `7` Wire (news, CSE announcements, financial filings). `Enter` opens a detail view with a price chart, financials, valuation and ownership; `/` filters, `s`/`S` sort, `[`/`]` switch presets, lists or ranges, `+` adds to a watchlist, `r` reloads, `?` shows every key, `q` quits. The TUI keeps its own guest session, or uses `CSE_SESSION`.

---

## MCP server for AI agents

The backend serves the [Model Context Protocol](https://modelcontextprotocol.io) at `/api/v1/mcp` (streamable HTTP, JSON-RPC). Twenty-one read-only tools cover quotes, search, profiles, the screener and presets, financials, ownership, daily foreign holding and flows, holder search, director dealings, dividends, the events calendar, macro, market internals, economics, news, announcements and charts; with the `portfolio:read` scope, `my_portfolios` and `my_watchlists`. Agents authenticate with personal API tokens (`csm_…`) created under **AI desk → Connect agents**.

`backend/cmd/mcp` is a stdio binary for clients that only start local servers: with `CSE_MONITOR_URL` it forwards to a running server, without it it runs the tools in-process against `DATABASE_URL` (`make mcp`).

Set-up for Claude Desktop, Claude Code, Cursor and others, scopes, limits and the tool list: **[docs/MCP.md](docs/MCP.md)**.

---

## Data sources and honesty rules

| Source | Used for |
|---|---|
| CSE (`cse.lk/api/*`, company pages, `cdn.cse.lk` PDFs) | Quotes, indices, trade summary and crossings, charts, announcements and notices, company details and boards, the security master, daily market statistics, the Daily Market Movements report (per-stock foreign holding, collected each trading day from the start of collection), interim and annual filings |
| Central Bank of Sri Lanka | Policy rates and their history, USD/LKR indicative spot, TT rates for nine currencies, Weekly Economic Indicators (Treasury quotes, AWPR, reserves, tourism, food inflation), release calendar |
| Department of Census and Statistics, PDMO | NCPI, release and auction calendars |
| FRED (St. Louis Fed) | Brent crude, world equity indices, INR |
| World Bank | Annual indicators for Sri Lanka, Pink Sheet commodity prices |
| WFP via HDX, UN Comtrade | Colombo retail food prices; Sri Lanka's trade by partner and product |
| Sri Lankan news RSS | Daily FT, Daily Mirror, Lanka Business Online, The Island, EconomyNext, Google News searches, plus users' own feeds |

Rules the code follows:

- **No fabricated numbers.** A value that cannot be sourced is `null` with a reason and shows `n/a`. Nothing market-related is hardcoded.
- **Provenance.** Derived values carry their source and as-of date; every filing figure keeps its source PDF, page, period and check status, and figures that fail sanity checks are flagged for review, not shown as correct. OCR-read values are always flagged.
- **Coverage is visible.** Columns show how many stocks have a value, and filters report what they excluded for missing data.
- **Labelled fallbacks.** A third-party USD/LKR relay is used only when CBSL is unreachable and is labelled `3RD-PARTY`; a sector from the keyword classifier is labelled `heuristic_fallback`; estimated calendar dates are marked as estimates.
- **Polite polling.** CSE is polled centrally with market-hours awareness (Mon–Fri 09:30–14:30 Asia/Colombo plus the holiday calendar), through one shared limiter with exponential backoff; every other host has its own spacing.
- **What is not built on purpose:** order-book depth (CSE shows it only to signed-in users of its own site; see [docs/PHASE4_DATA_SOURCES.md](docs/PHASE4_DATA_SOURCES.md)) and broker ratings (no public source; users can log the calls they receive).

## What is heuristic or estimated

These outputs are rules of thumb or estimates and are labelled as such in the app. None is a forecast, a trading signal or advice.

- **Scores and labels:** the Smart Score, the Signals tab, announcement bullish/bearish labels, screener verdict chips, activity signals, the sentiment gauge, news sentiment, the policy risk index and diversification flags.
- **Projected dates:** probable future events are fixed offsets (+3, +6, +12 months) from the latest disclosure; some economic-calendar dates are estimated from past schedules.
- **Ownership estimates:** where no recent CSE daily report row exists, foreign holding falls back to a lower bound from foreign-classified top-20 rows, labelled as such; net foreign flow per stock is the day-over-day change in CSE's foreign holding figure valued at the close, which moves on settlement and off-market transfers, so it does not match the market summary's foreign buying and selling; the float proxy comes from top-20 tables and stated public holding; investor wealth is a lower bound over parsed companies.
- **Crossings value:** exact when summed from the CSE trade tape, otherwise volume × last price, marked `EST.`.
- **Models:** the scenario engine (linear sensitivities from weekly co-movement in a short sample, with low-confidence and extrapolation notes), stress tests (betas, hypothetical shocks), Monte Carlo, the optimiser, Graham values, the DCF calculator (its equity risk premium is a stated assumption) and the safety metrics.
- **Simulation:** paper trading assumes a 10% price band (CSE does not publish the figure); backtests ignore market impact beyond the liquidity limit.
- **AI output:** summaries, chats, briefs and chart reads are written by a language model from the facts provided and can be wrong.

---

## API overview

All routes are under `/api/v1`; `GET /api/v1/stream` is the SSE stream. Main groups:

| Area | Routes |
|---|---|
| Market | `market/{overview,stocks,sectors,movers,coverage,breadth,internals,stats,turnover,sentiment,sector-fundamentals,foreign-flows}`, `indices`, `indices/{code}/history` |
| Screener | `screener/{query,metrics,presets,sector-medians,prefs,sections}`, `scanner/*` |
| Stocks | `stocks/{symbol}/{profile,candles,financials,valuation,fundamentals,dividends,filing-facts,ownership,foreign-holding,peers,news,ai/summary,ai/facts}`, `charts/{symbol}{,/events,/signals,/drawings,/ai-read}`, `charts/compare`, `compare` |
| Filings and refdata | `filings/review`, `refdata/{securities,resolve}`, `announcements/{labelled,label-rules}` |
| Ownership | `ownership/{holders,graph,interlocks,concentration-history}`, `investors/{leaderboard,profile,export}`, `insiders/dealings` |
| Calendar and macro | `calendar/{events,events.ics,feed,types}`, `macro/{cbsl,ticker,calendar,calendar.ics}`, `intel/{economics,yields,geopolitics}`, `world/{board,food-tourism,trade}` |
| Research | `research/{scenario,seasonality,sector-regimes,results-reactions,reactions/{symbol},company-locations}` |
| News | `wire/{news,announcements,calendar,predictions}`, `news/{stories,signals,sentiment-trend,policy,tagged,feeds,my}` |
| Portfolio | `portfolios/{id}/{summary,analytics,history,events,statement,trades,actions,import/*,montecarlo,optimise,stress}`, `quant/*`, `baskets/*`, `paper/*`, `watchlists/*`, `notes/*`, `broker-calls` |
| Alerts | `alerts/*`, `monitors/*`, `notifications/*`, `channels/*`, `push/*` |
| AI and agents | `ai/{chat,threads,briefs,personas,compare/summary}`, `tokens`, `mcp`, `mcp/info`, `context` |
| Workspace and reports | `workspace/*`, `reports/{tearsheet,market-wrap}`, `workflows/*`, `backtest/honest` |
| Platform | `health`, `jobs`, `search`, `auth/*` |

Public pages: `/c/{symbol}`, `/sitemap.xml`, `/robots.txt`.

---

## Repository layout

```text
cse-monitor/
├── backend/
│   ├── cmd/server/      # API, SSE, scheduler (jobs*.go)
│   ├── cmd/backfill/    # one-off data population subcommands
│   ├── cmd/mcp/         # stdio MCP binary (proxy or local mode)
│   ├── cmd/vapid/       # Web Push key generator
│   └── internal/
│       ├── cse/         # CSE client, crossings, sectors, share classes, rate limiter (no HTTP-server deps)
│       ├── refdata/     # security master, name resolver, dividends, offices
│       ├── prices/      # candles, index history, technicals, chart feed and events
│       ├── pdf/ filings/# statement and top-20 parsing, OCR, checks, derived financials and valuation models
│       ├── holders/ ownergraph/   # ownership matrix, holder resolution, graph and interlocks
│       ├── cbsl/ macro/ worldmkt/ econcal/ intel/   # macro, news, world markets, calendars
│       ├── research/    # seasonality, event studies, regimes, scenario engine
│       ├── quant/ portfolio/ papertrade/ analytics/ diversify/   # portfolio maths and simulation
│       ├── screener/ scanner/ workflow/   # screener, EOD scanner, workflow engine
│       ├── alerts/ keywords/ notify/ webpush/   # alert rules, monitors and delivery
│       ├── newsintel/ announce/   # news clustering, sentiment, signals; announcement labels
│       ├── llm/ agent/ tools/ mcpserver/   # model client, agents, tool layer, MCP
│       ├── reports/ workspace/   # PDF reports; layouts and shortcuts
│       ├── jobs/ marketcal/ events/   # scheduler, CSE trading calendar, corporate events
│       ├── db/ cache/ store/ api/   # persistence, cache, services, HTTP handlers
│       └── hostlimit/ netguard/ tz/
├── web/                 # React + Vite web terminal (:5180); Dockerfile and nginx.conf
├── tui/                 # Bubble Tea terminal client
├── docs/                # architecture, storage, tech stack, MCP, gap analysis, data notes
├── docker-compose.yml   # infra by default; backend and web with --profile full
├── .env.example
└── Makefile
```

---

## Checks

```bash
make test
```

runs, in order:

```bash
cd backend && go test -v ./... && go vet ./...
cd tui && go vet ./... && go build .   # build output goes to a temp file
cd web && pnpm typecheck && pnpm build
```

Database-backed tests run when `CSE_TEST_DATABASE_URL` points at a throwaway PostgreSQL/TimescaleDB database and are skipped otherwise. CI runs the same checks (`.github/workflows/ci.yml`).

---

## Known gaps

The feature status against Pal and FinceptTerminal, row by row, is in [docs/FEATURE_GAP_ANALYSIS.md](docs/FEATURE_GAP_ANALYSIS.md) (section 8). In short: price history goes back about one year (CSE's chart window) unless older bars are imported from CSV; per-stock foreign holding is collected daily but its history starts when collection started; there is no order-book depth or broker-ratings feed; the ratio library is narrower than Pal's; there is no in-app PDF viewer or phone-specific layout; and the Sinhala and Tamil translations are machine-assisted and awaiting native review, with server error and delivery text still in English.

---

## Disclaimer

An independent open-source research tool for personal and educational use. It is **not affiliated with or endorsed by the Colombo Stock Exchange or the Central Bank of Sri Lanka**. Market data, analytics, heuristics, scenarios, simulations and AI output are for research only and **are not financial or investment advice**.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for branches, Conventional Commits and pull requests.
