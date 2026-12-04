# CSE Monitor

A Bloomberg-inspired, real-time market monitor and research terminal for the Colombo Stock Exchange (CSE), combining a lightweight Go backend, a React + Vite web workspace, and a planned terminal user interface (TUI).

## Overview

CSE Monitor aggregates publicly available Sri Lankan equity market data, sector indices, corporate announcements, quarterly and annual financial PDFs, Central Bank of Sri Lanka (CBSL) indicative exchange rates, and local financial news into a fast, keyboard-first, agentic-ready interface.

Key capabilities in the current MVP:

- **Go Market Backend (`backend/`):** Concurrently polls public CSE, CBSL, and Sri Lankan financial news sources, normalizes schemas, computes technical indicators (RSI-14, SMA-20/50, MACD, ATR-14), detects major price inflection points correlated with announcements/news, and streams updates over Server-Sent Events (SSE).
- **Web Terminal (`web/`):** Built with React 19, Vite, TypeScript, Tailwind CSS, shadcn/ui, TanStack Query, TanStack Table, Recharts, and `cmdk` — supporting both **Dark** and **Light** themes.
- **Stock Explorer with Event Overlay:** Interactive `1D–1Y` price/volume charts pinned with detected rallies, pullbacks, dividends, and correlated CSE filings + EconomyNext/Google News articles, alongside direct quarterly/annual PDF report links.
- **Agentic-First Context API:** Exposes `/api/v1/context?format=md|json` for direct consumption by LLMs and agent tools.

## Repository layout

```text
cse-monitor/
├── .github/                  # Pull request template and repository workflows
├── backend/                  # Go HTTP/SSE API server, CSE/CBSL/News clients & analytics
├── web/                      # React + Vite + shadcn/ui + TanStack web terminal
├── docs/                     # Architecture, tech stack, and interactive UI mockup
├── tui/                      # (Planned) Go Bubble Tea terminal UI client
├── CONTRIBUTING.md           # Branching, commit, and pull request conventions
├── Makefile                  # Dev and verification shortcuts
└── README.md
```

## Deliberately not versioned

The following paths are ignored via `.gitignore` and must stay local:

- Market snapshot databases and cached datasets (`data/`, `*.db`, `*.sqlite*`, `cache/`)
- Secrets and environment files (`.env`, `.env.*`, keys, credentials)
- Build artifacts and dependencies (`bin/`, `dist/`, `node_modules/`)
- Editor and assistant configuration files

## Documentation

- [Architecture & Data Flow](docs/ARCHITECTURE.md)
- [Tech Stack & Design System](docs/TECH_STACK.md)
- [Interactive Home Page Mockup](docs/mockup/index.html)
- [Contributing Guide](CONTRIBUTING.md)

## Getting started

### Prerequisites

- Docker (for local PostgreSQL / TimescaleDB and Redis)
- Go 1.24+
- Node.js 22+ and `pnpm`
- `poppler` (`pdftotext`) for quarterly PDF report extraction

### Run locally

Start PostgreSQL 16 (TimescaleDB) and Redis 7:

```bash
make infra-up
```

Start the Go backend (auto-applies SQL migrations, records daily CSE candles, and serves port `8090`):

```bash
make backend
```

In a second terminal, start the React + Vite frontend (proxies `/api/*` to `:8090`):

```bash
cd web && pnpm install && pnpm dev
```

Open `http://localhost:5180`.

### Run checks

```bash
make test
```
