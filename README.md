# CSE Monitor

A Bloomberg-inspired, real-time market monitor and research terminal for the Colombo Stock Exchange (CSE), combining a lightweight Go backend, a React + Vite web workspace, and a planned terminal user interface (TUI).

## Overview

CSE Monitor aggregates publicly available Sri Lankan equity market data, sector indices, corporate announcements, Central Bank of Sri Lanka (CBSL) indicative exchange rates, and local financial news into a fast, keyboard-first, agentic-ready interface.

Key design goals:

- **Low-latency, low-footprint ingestion:** A single Go service polls public CSE endpoints respectfully during trading hours, caches normalized snapshots, computes deltas, and streams updates to clients over Server-Sent Events (SSE) / WebSockets.
- **Dense, responsive terminal UX:** Built with React, Vite, TypeScript, shadcn/ui, TanStack Query, and TanStack Table for high-density market tables, interactive charts, and command-bar navigation.
- **Agentic-first workflows:** Unified command and natural-language bar, structured JSON/Markdown context export, and grounded market summaries designed for both human traders and LLM tools.
- **Shared Go core for TUI:** Core market data clients and domain models live in Go packages so a future terminal UI (Bubble Tea) can share the same data layer.

## Repository layout

```text
cse-monitor/
├── .github/                  # Pull request template and repository workflows
├── docs/                     # Architecture, tech stack, and interactive UI mockups
├── backend/                  # (Planned) Go HTTP/SSE API server & CSE data collector
├── web/                      # (Planned) React + Vite + shadcn/ui web application
├── tui/                      # (Planned) Go terminal UI client
├── CONTRIBUTING.md           # Branching, commit, and pull request conventions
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

Design and architecture are currently under review before scaffolding the `backend/` and `web/` applications.

To preview the interactive home page mockup locally:

```bash
open docs/mockup/index.html
```

Or serve it over HTTP:

```bash
python3 -m http.server 8080 --directory docs/mockup
```
