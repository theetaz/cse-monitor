# Tech Stack & Design System

This document defines the chosen technologies, component libraries, and visual design principles for **CSE Monitor**.

## 1. Frontend (`web/`)

| Layer | Technology | Rationale |
|---|---|---|
| **Framework & Bundler** | **React 19 + Vite + TypeScript** | Fast HMR, zero SSR overhead for a real-time client dashboard, clean static bundle that can even be embedded into the Go binary via `embed.FS` later. |
| **Styling & Design System** | **Tailwind CSS v4 + shadcn/ui** | Owned, composable source components with crisp dark-mode tokens, accessible keyboard primitives, and easy customization for high-density terminal views. |
| **Charting** | **shadcn/ui Charts (Recharts)** | Native integration with shadcn/ui theming, tooltips, responsive containers, area/bar/composed charts, and sparklines. *(Optional Phase 2 addition: TradingView Lightweight Charts only if advanced multi-indicator OHLC candlestick studies are needed.)* |
| **Server State & Caching** | **TanStack Query (v5)** | Background refetching, stale-while-revalidate caching, SSE cache invalidation/patching via `queryClient.setQueryData`, and clean loading/error states. |
| **Market Data Tables** | **TanStack Table (v8)** | Headless sorting, filtering, column pinning, and virtualized row rendering across ~280 CSE tickers with zero layout jitter. |
| **Command & Intent Bar** | **shadcn Command (`cmdk`)** | Instant keyboard-first navigation (`⌘K` / `/`) supporting both Bloomberg-style shortcuts (`JKH GP`, `MOST`, `SECT`, `ANNC`) and natural-language queries. |
| **Icons** | **Lucide React** | Minimal 1.5px stroke icons consistent with shadcn/ui. |

## 2. Backend (`backend/`)

| Layer | Technology | Rationale |
|---|---|---|
| **Language & Runtime** | **Go (1.24+)** | Tiny memory footprint (~15–30 MB RAM), fast concurrent HTTP fan-out with goroutines, single static binary deployment, and native support for long-lived SSE connections. |
| **HTTP Router** | **Go stdlib `net/http` (Go 1.22+ enhanced routing) or `chi`** | Zero heavy framework bloat, standard middleware chain (CORS, logging, compression, timeouts). |
| **Real-Time Transport** | **Server-Sent Events (SSE)** | One-way server-to-client market tick/delta streaming over standard HTTP with automatic browser reconnection and minimal complexity. |
| **Persistence (Phase 1+)** | **SQLite (`modernc.org/sqlite`)** | Pure-Go zero-CGO embedded SQLite for storing user watchlists, alert rules, and accumulated intraday/daily CSE snapshots without running an external database server. |
| **Upstream Clients** | **Custom Go adapters (`internal/cse`, `internal/cbsl`, `internal/news`)** | Isolates quirky upstream endpoints and schemas behind clean, typed Go structs. |

## 3. Planned Terminal UI (`tui/`)

| Layer | Technology | Rationale |
|---|---|---|
| **Framework** | **Bubble Tea + Lip Gloss + Bubbles (Charm)** | Idiomatic Go TUI stack that directly imports `backend/internal/cse` or connects to the local Go daemon's HTTP/SSE API for a zero-latency keyboard terminal experience. |

## 4. Visual & UX Design Principles

### Modern Bloomberg Meets shadcn/ui
Instead of mimicking 1990s CRT clutter, CSE Monitor combines **Bloomberg's information density and keyboard velocity** with **modern dark obsidian shadcn/ui aesthetics**:

- **Surface Hierarchy:** Deep obsidian canvas (`#09090b`), hairline card surfaces (`#111216`), crisp `1px` borders (`rgba(255,255,255,0.08)`), zero heavy drop shadows.
- **Semantic Market Palette:**
  - **Amber (`#f59e0b`)** — Active terminal command prompt, focused ticker accent, market notices.
  - **Emerald (`#10b981`)** — Positive price change, advancers, market open indicator.
  - **Rose (`#f43f5e`)** — Negative price change, decliners, alerts.
  - **Sky (`#38bdf8`)** — Agentic/LLM insights, macro/FX indicators, interactive filters.
- **Typography:**
  - UI labels & headers: **Inter / Geist Sans**
  - All prices, percentages, volumes, timestamps, and ticker codes: **JetBrains Mono / Geist Mono** with strict `font-variant-numeric: tabular-nums` so live ticks never shift column alignment.
- **Responsive Layout:**
  - **Desktop (`>= 1280px`):** Multi-pane terminal grid (Primary Chart + Quote Grid on left; Agentic Brief + Sector Heatmap + Live Wire on right).
  - **Tablet (`768px–1279px`):** 2-column adaptive layout with collapsible Intelligence Rail.
  - **Mobile (`< 768px`):** Compact market strip + tabbed views (`Market`, `Chart`, `Wire`, `Agent`) for one-handed monitoring.

### Agentic-First & LLM-Friendly Design
- **Unified Command + Intent Bar:** One entry point handles instant symbol jumps (`JKH`), Bloomberg-style verbs (`MOST`, `GAIN`, `LOSE`, `SECT`, `ANNC`), and natural-language analytical queries.
- **Structured Machine-Readable Context:** Every view can export clean Markdown or JSON market context (and the Go backend exposes `/api/v1/context` for direct consumption by AI agents or MCP tools).
- **Grounded Inline Actions:** Market summaries cite exact live numbers and render clickable ticker chips (`$JKH`, `$COMB`, `$AEL`) that synchronize the chart and tearsheet immediately.
