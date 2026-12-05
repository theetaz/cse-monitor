# CSE Monitor: feature gap analysis against Pal and FinceptTerminal

Written 2026-12-04. Inputs: public feature inventories of Pal (https://pal.lk/) and FinceptTerminal (https://github.com/Fincept-Corporation/FinceptTerminal), and a code-verified inventory of this repository, plus read-only spot checks of `web/src` and `backend/internal/api/server.go`. The README was not used as evidence.

How to read the tables:

- **Pal column** gives the tier where Pal offers the feature (Free, Login, Gated, Plus, Unknown tier) or "No". A dagger (†) means the feature was read from Pal's JavaScript bundle text only and was not seen working.
- **Fincept column** gives the row number in the Fincept inventory and its CSE applicability (High, Medium, Low). A double dagger (‡) means the Fincept feature is inferred from file and class names only. Items Fincept tags N/A for the CSE (derivatives, broker APIs, crypto, prediction markets) are left out.
- **Ours** is FULL, PARTIAL or MISSING. A stub counts as MISSING.
- **Value** is value to a CSE user. **Effort** is S (days), M (one to two weeks), L (several weeks). **Pri** is P0 fix now, P1 Pal parity, P2 differentiator, P3 later.
- File paths in the Gap column are relative to `backend/internal/` or `web/src/components/` as in our inventory.

---

## 1. Executive summary

- **Counts.** The unified list has 176 features. We have 24 FULL (14%), 84 PARTIAL (48%) and 68 MISSING (39%).
- **Against Pal.** Of the 138 rows Pal offers, we are FULL on 17, PARTIAL on 68 and MISSING on 53. We match Pal on the live market core (quotes, indices, movers, sector indices, announcements, filings lists) and trail it on everything that depends on parsed filings: financials, valuation, dividends, shareholders, float, foreign holding.
- **Against Fincept.** Of the 129 rows where a Fincept feature applies to the CSE, we are FULL on 20, PARTIAL on 66 and MISSING on 43. We already have the terminal shell ideas that matter (command palette, linked multi-pane layouts, pop-outs, MCP). We lack its alert channels, watchlist analytics, tool-calling AI, news pipeline and export-from-anywhere.
- **The blocker is data coverage, not screens.** Technicals exist for 45 of 288 stocks, fundamentals for about 22, a dividend yield for 1, shareholders for 11 companies, a year of candles for 47 symbols. Pal covers all 293 counters. No amount of UI work reaches parity until this is fixed, so the roadmap starts with a data foundation track.
- **Several screens show wrong numbers.** Crossings are total volume, the yield curve and policy rates are hardcoded and labelled CBSL, EPS is not TTM, parsed revenue includes values such as LKR 8,400 for JKH, and the ASPI comparison overlays intraday data on a daily series. These are P0 because they mislead.
- **Priorities.** 37 rows are P0, 69 are P1, 26 are P2 and 20 are P3.

**Five biggest gaps**

1. **Fundamentals coverage and accuracy.** About 22 of 288 stocks, with regex extraction that mixes columns. Pal parses every filing for every counter (D5, D6, D7, F1).
2. **No valuation or statement depth.** No TTM or annual series, ratio library, Graham value, DCF, dividend history or cash flow. Category 5 has no FULL row (F2, F3, F7, F9, F10, F12).
3. **Ownership and flow data.** Shareholders for 11 companies, crossings that are not crossings, and no float proxy, foreign holding or net foreign flow (D8, D9, P5, O3, MA9).
4. **Macro is thin and partly fake.** Hardcoded yield curve and policy rates, third-party FX, no CBSL feed, no market statistics, no sector fundamentals (D10, MA2, MA3, MA9, MA10).
5. **Nothing reaches the user, and nothing is protected.** Alerts never notify, there are no filing or technical alerts, no push, no PWA; holdings, watchlist and alerts are global and no route requires a session (AL1 to AL8, U11, X2, X3).

**Five biggest strengths**

1. **Terminal workspace.** Multi-pane layouts with symbol link groups, pop-out windows with cross-window sync, a command palette with verbs. Pal has none of this (U2, U6, U7).
2. **Open and self-hosted.** Open source, Docker, 59 REST routes and SSE. Pal advertises no API and gates most analysis behind plans and quotas (X5, X7).
3. **Agent and power-user access.** MCP server, Markdown/JSON context export and a TUI. Pal has only a handoff link to Claude.ai or ChatGPT (I5, I13, X6).
4. **A live market core that is real end to end.** 288 quotes, both indices, movers, 22 sector indices, the announcements wire, per-company filings and announcement detail with XD and payment dates (M1 to M4, M6, A1, A3, A4).
5. **Investor-centric and scenario views.** Investor profiles, a leaderboard, a co-investor graph, shock scenarios and a Sri Lanka map, plus backtesting and paper trading. Neither reference offers these for the CSE. All are PARTIAL today because of data coverage (O5, O9, O10, MA16, MA17, PF13, PF14).

---

## 2. Scorecard by category

| Category | Rows | FULL | PARTIAL | MISSING | Verdict |
|---|---|---|---|---|---|
| 1. Data foundation | 14 | 0 | 11 | 3 | Everything else sits on this. Nothing is FULL; this is why most features downstream are PARTIAL. |
| 2. Market overview | 9 | 5 | 3 | 1 | Solid. This is the part of the app that is real end to end. |
| 3. Screener | 13 | 1 | 10 | 2 | The table works; most columns are empty for most stocks. |
| 4. Stock profile | 12 | 2 | 7 | 3 | Layout is ahead of the data that fills it. |
| 5. Fundamentals and valuation | 12 | 0 | 3 | 9 | Pal's core. Our weakest area: 3 partial, 9 missing. |
| 6. Charting and technicals | 11 | 2 | 5 | 4 | Real data, wrong resolution. Fixing the 160-point cap unlocks most of this. |
| 7. Ownership, crossings, director dealings | 10 | 0 | 8 | 2 | Our most distinctive idea, on 4% of the market. |
| 8. Announcements, filings, calendar | 8 | 3 | 4 | 1 | Raw feeds are complete; the semantics on top are thin. |
| 9. AI | 13 | 1 | 8 | 4 | Plumbing exists; nothing answers without a key, and nothing calls tools. |
| 10. Portfolio, watchlists, simulation | 14 | 1 | 6 | 7 | Ledger is sound. Local specifics (corporate actions, broker files) are not. |
| 11. Alerts and notifications | 9 | 0 | 2 | 7 | Evaluation works. Nothing reaches the user. |
| 12. Macro, market internals, geopolitics | 18 | 1 | 5 | 12 | Two hardcoded panels presented as CBSL data. Pal's macro view is far wider. |
| 13. News and sentiment | 9 | 0 | 5 | 4 | One fragile source and keyword counting. |
| 14. Workspace and UX | 16 | 6 | 4 | 6 | Our strongest category, and the one Pal does not compete in. |
| 15. Platform, accounts, access | 8 | 2 | 3 | 3 | Open and scriptable, but unprotected. |
| **Total** | **176** | **24** | **84** | **68** | |


---

## 3. Unified comparison matrix

### 1. Data foundation

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| D1 | Security master: official sector (GICS group) per stock, share classes, symbol on every announcement | Free (20 GICS groups; voting and non-voting combined at issuer level †) | #44 High ‡ | PARTIAL | Sector is a hardcoded map of ~150 symbols plus name keywords, default bucket holds 43 stocks, only 17 of 22 groups ever assigned (`cse/sectors.go:6-131`). Announcements carry no symbol (0 of 111). | High | M | P0 |
| D2 | Daily price history for the full universe | Free (charts 1M to 10Y) | #48 High ‡ | PARTIAL | 288 symbols have rows but only 47 have more than 100 candles; startup backfill covers the top 45 only (`store/backfill.go:33-39`). Max 1Y. CSE gives no open price. | High | M | P0 |
| D3 | Index history (ASPI, S&P SL20, sector indices) | Free (Market Turnover chart vs ASPI); Indices sub-tab † | #35 High ‡ | MISSING | `index_snapshots` holds same-day rows only (206). No multi-day index series exists, which breaks benchmark comparison, beta and relative strength. | High | M | P0 |
| D4 | Technical indicators stored for every stock | Free (screener columns) | #50 High | PARTIAL | 45 of 288 stocks. Held in memory, built once at startup, never refreshed (`backfill.go:33-71`). | High | S | P0 |
| D5 | Filing PDF to structured financials for every counter | Free chips, Gated detail | #56 High ‡ | PARTIAL | 23 symbols with quarterly rows, 22 with fundamentals. Regex takes the first two numbers on the first matching line (`pdf/deep_parser.go:97-214`), so group vs company and quarter vs cumulative columns are mixed. Stored errors: JKH revenue LKR 8,400; COMB LKR 14.37; DIST negative LKR 374.8M. Text PDFs only, first 36 pages, no validation. | High | L | P0 |
| D6 | TTM EPS, annualised ROE, NAV per share | Free ("last 4 quarters") | #57 High ‡ | PARTIAL | EPS is the figure from the latest single filing (`store/profile.go:642-673`); JKH shows EPS 0.29 and P/E 64.14. ROE annualisation keys on title keywords that CSE titles never contain (`deep_parser.go:160-176`). | High | M | P0 |
| D7 | Dividend per share, yield and history | Free (DY), Gated (history) | #60 High ‡ | PARTIAL | Regex on announcement remarks, first `Rs.` figure, at most 4 announcements (`store/fundamentals.go:18-31,87-109`). 1 of 288 stocks has a yield. | High | M | P0 |
| D8 | Top-20 shareholder lists for all companies, by quarter | Gated † | #61 High ‡ | PARTIAL | 11 of 288 companies, single snapshot, parsed only when a stock is synced or opened (`deep_parser.go:301-354`). No entity resolution beyond an EPF special case. | High | L | P0 |
| D9 | Crossings (negotiated block trades) | Gated (live count seen; shares are estimated †) | No | PARTIAL | Upstream `crossingVolume` equals total volume for 286 of 288 stocks (`cse/client.go:181-182`, `store/cache.go:488-494`). What we store and show is total turnover, not crossings. | High | M | P0 |
| D10 | CBSL data: policy rates, T-bill and bond yields, reserves, official FX | Free (macro ticker) | No CBSL connector found | MISSING | No CBSL integration. Yield curve and policy rates are Go literals (`api/predictions_workflows_handlers.go:165-173,202-207`); USD/LKR comes from allratestoday.com (`macro/client.go:36`). | High | M | P0 |
| D11 | Scheduled sync and refresh jobs | Free (freshness badge on every page) | #137 High | PARTIAL | Fundamentals sync runs once, 12 s after start, for the top 20 (`cache.go:108-115`); manual trigger caps at 40 and clamps larger requests to 20 (`fundamentals.go:56-58`). Three migrations re-applied on every start. | High | M | P0 |
| D12 | Field-level provenance and an explicit "no data" state | No | #65 High | MISSING | Filters silently drop the 240+ stocks with no data (`CustomScreenerView.tsx:120-155`). No per-field source, as-of date or coverage count is shown. | High | S | P0 |
| D13 | News ingestion from several local sources with fallback | Unknown tier (12 categories, source filter †) | #108 High | PARTIAL | One market-wide source (EconomyNext RSS). It returned HTTP 520 during verification and the wire was `null` (`macro/client.go:68-74`). | High | M | P0 |
| D14 | Trading calendar: Asia/Colombo hours, weekdays, holidays | Not stated | #36 High (no Colombo profile found) | PARTIAL | Poll cadence keys off CSE's status string only (`cache.go:118-145`). Trade dates use the container's UTC clock. | Med | S | P0 |

### 2. Market overview

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| M1 | Index strip: ASPI and S&P SL20 with turnover, volume, trades | Free | #28, #35 High | FULL | None. `cse/client.go:80-135,162-231`. | High | - | - |
| M2 | Intraday ASPI chart | Free (intraday turnover by time of day is the nearest Pal view) | #48 High ‡ | FULL | Today only, 90 points. Multi-day history is row D3. | Med | - | - |
| M3 | Market status, pulse panel, feed health and status bar | Free (freshness badge) | #14, #34 High ‡ | FULL | None for the status itself. Session calendar is row D14. | High | - | - |
| M4 | Top movers: gainers, losers, most active | Free | #32 High | FULL | None (`cache.go:477-508`). | High | - | - |
| M5 | Breadth | Unknown tier † (advancers/decliners, % above SMAs) | No | PARTIAL | Advancers and decliners are computed from the trade summary. No % above SMA or history. | Med | S | P1 |
| M6 | Sector index quotes (22 CSE industry groups) | Free (sector list with daily change) | #35 High ‡ | FULL | None (`cse/client.go:234-271`). | High | - | - |
| M7 | Sector treemap heatmap | Unknown tier † (size by turnover, volume, trades, float; fullscreen) | #31 High ‡ | PARTIAL | Sizes by market cap or turnover are real, but grouping uses the heuristic sectors (D1). No fullscreen, no other size modes. | High | S | P1 |
| M8 | Live push updates | Claims real-time (not verified) | #137 High | PARTIAL | SSE works for market updates. Alert events are sent under the wrong event name (`api/server.go:617`). | High | S | P0 |
| M9 | Scrolling ticker tape | Free (mobile market strip) | #29 High ‡ | MISSING | No ticker tape component in `web/src`. | Low | S | P3 |

### 3. Screener

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| S1 | Full-universe quote table | Free (293 counters) | #42 High ‡ | FULL | 288 equities live. | High | - | - |
| S2 | Technical columns (sparkline, RSI, returns, SMA gap, ATR, beta, MACD, Bollinger, 52-week position, golden/death cross, VWAP) | Free | #38 High | PARTIAL | RSI-14, SMA-50 gap, 1M and 1Y return and sparkline only, for 45 of 288 stocks. No 1W or 3M return, ATR, MACD, Bollinger, cross or VWAP columns. | High | M | P1 |
| S3 | Fundamental columns (EPS and NAV with YoY, P/E, P/B, ROE, DY, foreign %, float proxy) | Free | #38 High | PARTIAL | P/E on 15 stocks, P/B on 21, DY on 1 (`cache.go:432-455`). No YoY, ROE, foreign % or float columns. | High | M | P1 |
| S4 | Plain-language verdict chips (Cheap / Fair / High vs sector) | Free | No | PARTIAL | Sector valuation gauges exist on the profile only, from at most 15 peers of which few have a P/E (`ProfileVisuals.tsx:294-400`). Nothing in the screener. | High | S | P1 |
| S5 | View modes and column packs / configurable columns | Unknown tier † | #38 High | MISSING | One fixed column set. | Med | M | P1 |
| S6 | Preset sections (SL20, turnover surge, crossings, foreign, announcements, financials, top DY, best P/E, best P/B) | Free to see; surge and crossings Gated | #69 High | PARTIAL | Deep Value, Dividend Income, Oversold, Momentum, Crossings (`CustomScreenerView.tsx:13-52`). Dividend Income can match 1 stock. No SL20, foreign, announcement or financials sections. | High | S | P1 |
| S7 | Sector filter | Free | #70 High | PARTIAL | Works on the heuristic mapping (D1). | High | S | P0 |
| S8 | Custom saved sections with range filters | Login (up to 8) | #70 High | PARTIAL | Save, list and delete work. Filtering is client-side and excludes stocks with no data without saying so. | High | S | P1 |
| S9 | Weighted Smart Sort across many metrics | Gated † | No | PARTIAL | Our Smart Sort is one additive heuristic score. No user weights, no valuation or consistency metrics. | Med | M | P1 |
| S10 | Turnover surge and unusual-activity signals | Surge Gated; activity signals Unknown tier † | No | PARTIAL | Surge needs 3 or more stored candles, so it covers the backfilled stocks (4 hits live). No foreign, float or holder-churn signals. | High | S | P1 |
| S11 | Multi-symbol paste and fuzzy name search | Free | #5 High ‡ | PARTIAL | Single-query search over stocks and sectors is complete; no multi-ticker paste. | Low | S | P3 |
| S12 | Result actions: export CSV, add to watchlist, open in profile | Free/Login (row quick actions) | #71 High | PARTIAL | Open-in-profile and watchlist exist. No CSV export anywhere in `web/src`. | Med | S | P1 |
| S13 | Rule-based end-of-day technical scanner | No | #72 Medium ‡ | MISSING | The Workflows desk is a six-field filter form, not a rule scanner. | Med | M | P3 |

### 4. Stock profile

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| P1 | Stock research workspace (tabs/panes) | Free (6 tabs) | #55 High ‡ | PARTIAL | 3-pane desk with real data, but a GET can download and parse PDFs and write to the database (`profile.go:209-246`). | High | S | P0 |
| P2 | Header KPIs: EPS, P/E, NAV, P/B, ROE, DY on TTM basis | Free | #57 High ‡ | PARTIAL | See D6 and D7. EPS is not TTM, ROE not annualised, DY nearly always empty. | High | M | P0 |
| P3 | Company detail: 52-week range, beta, market cap, ISIN | Free | #55 High ‡ | FULL | None (`cse/client.go:274-352`). | High | - | - |
| P4 | Board of directors | Not found | #66 High ‡ (officers) | FULL | Names only (`cse/client.go:355-374`). | Med | - | - |
| P5 | Capital line: float proxy and foreign holding value and % | Free | No | MISSING | Neither is computed. Float proxy needs D8. | High | M | P1 |
| P6 | Filings sidebar with YoY chips and an in-app PDF viewer | Free | #62 High ‡ | PARTIAL | Per-company list is complete (JKH: 20 documents). Chips exist only for parsed filings (JKH: 3 of 20). No in-app viewer. | High | M | P1 |
| P7 | Per-stock news and updates sidebar | Free † | #64 Medium ‡ | PARTIAL | Company news is a Google News search on the first three words of the name; noisy for generic names. | Med | M | P1 |
| P8 | Per-stock notes | Login † | #153 Medium ‡ | MISSING | No notes feature. | Med | S | P1 |
| P9 | Compare two stocks side by side | Unknown tier † | #59 High ‡ | MISSING | No compare view. | Med | M | P1 |
| P10 | Peers table | Unknown tier | #59 High ‡ | PARTIAL | Top 15 by market cap in our own sector label (`profile.go:675-716`). | High | S | P1 |
| P11 | Composite scores (profit, quality, momentum, risk, trend) | Unknown tier † (formulas obfuscated) | No | PARTIAL | One Smart Score, additive from 50, labelled "STRONG BUY BIAS"; every stock gets +5 for a crossing that is not a crossing (`profile.go:843-909`). | Med | M | P0 |
| P12 | Metric explainers | Free (popovers with Investopedia links) | #23 Medium | PARTIAL | A few tooltips (for example beta). No systematic explainer. | Med | S | P1 |

### 5. Fundamentals and valuation

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| F1 | Quarterly trend: revenue, GP, operating profit, PBT, PAT, EPS, NAVPS, ROE, ROA; TTM and adjusted ratios | Gated † | #56 High ‡ | PARTIAL | Table and charts exist for parsed stocks only, with the D5 errors. No TTM view, no adjusted ratios. | High | L | P1 |
| F2 | Long-run annual series (10Y income statement and balance sheet) | Gated † (external data, provider not named) | #56 High ‡ | MISSING | No annual series. | High | L | P1 |
| F3 | Ratio library (~80, with bank and insurer sets) | Gated † | #57 High ‡ | MISSING | Six KPIs only. | High | L | P1 |
| F4 | Valuation snapshot vs sector median | Gated † | #59 High ‡ | PARTIAL | Sector gauges from at most 15 peers; sectors are heuristic. | High | S | P1 |
| F5 | Annual-report anatomy: revenue mix, earnings-flow Sankey, balance-sheet buckets, working-capital cycle | Gated † | No | PARTIAL | "Capital Structure and Value-Chain" diagram shows the top 3 shareholders and the latest parsed P&L, with placeholder nodes when unparsed (`ProfileVisuals.tsx:40-116`). | Med | L | P1 |
| F6 | DuPont analysis | Gated † | No | MISSING | Not built. | Med | S | P1 |
| F7 | Dividend history view | Gated † | #60 High ‡ | MISSING | No history; data gap is D7. | High | M | P1 |
| F8 | Price reaction around each filing | Unknown tier † | No | MISSING | Nearest thing is chart event markers (C6), which match by date only. | Med | M | P2 |
| F9 | Graham-style intrinsic value with margin of safety | Gated † | No | MISSING | Not built. | High | S | P1 |
| F10 | DCF scenario calculator | Gated † | #58 High ‡ | MISSING | Not built. No cash-flow data. | High | M | P1 |
| F11 | Safety and consistency metrics (earnings power, EPS and NAV hit rate, ROE stability, dividend consistency) | Gated / Unknown tier † | No | MISSING | Not built. | Med | M | P1 |
| F12 | Cash-flow statement and free cash flow | Gated † (cash-flow pack, FCF) | #56 High ‡ | MISSING | No cash-flow fields in the inventory. | High | L | P1 |

### 6. Charting and technicals

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| C1 | Price chart: candle and area, D/W/M bars, 1M to 10Y, fullscreen | Free | #48 High ‡ | PARTIAL | Every series is downsampled to 160 points (`cache.go:646`). Max 1Y. Candle open is the previous close. No D/W/M switch or fullscreen. | High | M | P0 |
| C2 | Volume histogram | Free (OHLCV legend) | #48 High ‡ | FULL | None (`TradingChart.tsx:275`). | Med | - | - |
| C3 | Server-side indicator engine (RSI, SMA, MACD, ATR, returns) | Free (screener values) | #50 High | FULL | Unit tested on full 1Y bars (`analytics/indicators.go:15-87`). Coverage is D4. | High | - | - |
| C4 | Chart indicator library | Unknown tier † (40+) | #49, #50 High | PARTIAL | SMA20, SMA50, Bollinger and RSI only, computed in the browser on downsampled points (`TradingChart.tsx:79-110`). | High | M | P1 |
| C5 | Drawing tools | Unknown tier † | #49 High (horizontal lines) | MISSING | None. | Med | M | P1 |
| C6 | Corporate-action event markers on the chart | Gated (monthly allowance) | No | PARTIAL | Markers are price moves of 2.2% or more matched to items within 4 days, with a templated explanation (`analytics/indicators.go:89-231`). Not driven by corporate actions. | High | M | P1 |
| C7 | Comparison overlay (stocks, ASPI, sector indices) | Unknown tier † (up to 5) | No | PARTIAL | ASPI only, and it overlays today's intraday ASPI on a daily stock series (`StockProfileDesk.tsx:883`). Needs D3. | High | S | P0 |
| C8 | AI chart analysis | Unknown tier (button seen) | No | MISSING | Not built. | Med | M | P2 |
| C9 | Seasonality (monthly, weekday) | Unknown tier † | #52 High ‡ (monthly-returns heatmap) | MISSING | Not built; needs D2. | Med | S | P2 |
| C10 | Signals tab (RSI, MACD, Bollinger, SMA panels, support and resistance) | Unknown tier † | #49 High | PARTIAL | 5-factor radar and signal cards are client-side clamps; the Catalysts signal reads BULLISH for any high-importance filing (`profile.go:911-1058`). | Med | M | P1 |
| C11 | Order-book depth and buy/sell volume evolution | Unknown tier † | #147 Low ‡ | MISSING | No depth data collected. Pal's source for this was not confirmed. | Med | L | P3 |

### 7. Ownership, crossings, director dealings

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| O1 | Shareholder matrix per stock, quarter by quarter | Gated † | #61 High ‡ | PARTIAL | 11 companies, one snapshot each (D8). | High | L | P1 |
| O2 | Concentration and holder-type split | Gated † | #61 High ‡ | PARTIAL | Donut exists; holder type is a keyword classifier on the name (`investor_profile.go:101-115`). | Med | S | P1 |
| O3 | Foreign holding tracker per stock (weekly, valued in LKR) | Unknown tier † | #33 Medium ‡ | MISSING | Not collected. | High | M | P1 |
| O4 | Market-wide shareholder search | Gated † | No | PARTIAL | Searches the 11 indexed companies (`db/deep_equity.go:262-300`). | High | S | P1 |
| O5 | Holder profile: estimated portfolio value, trend, export | Gated † | No | PARTIAL | Profile page exists. Value is a lower bound from 11 companies; the 365-day trajectory replays today's holdings (`investor_profile.go:380-447`); dividends near zero; no export. | High | M | P1 |
| O6 | Market-level concentration history | Gated † | No | MISSING | Not built. | Low | M | P3 |
| O7 | Crossings: live section and history | Gated | No | PARTIAL | See D9. History view returns 100 rows, a third of one day. | High | M | P0 |
| O8 | Director dealings as a first-class feed | Free | #61 High ‡ (insiders) | PARTIAL | Only an announcement category tag from a keyword match (`profile.go:734-789`); no symbol link, no buy/sell markers. | High | M | P1 |
| O9 | Relationship graph (holders, co-investors, directors) | No | #66 High ‡ | PARTIAL | Top 12 co-holders within indexed companies (`investor_profile.go:449-513`). No director interlocks. | High | M | P2 |
| O10 | Investor leaderboard | No | No | PARTIAL | Every leading investor shows `companyCount: 1` because only 11 companies are indexed. | Med | S | P2 |

### 8. Announcements, filings, calendar

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| A1 | Market-wide announcements feed | Free | #62 High ‡ | FULL | 111 items live (`cse/client.go:438-446`). | High | - | - |
| A2 | Updates filtered by stock, portfolio or watchlist | Free | #117 Medium ‡ | PARTIAL | No announcement carries a symbol, so filters cannot be exact. No portfolio or watchlist filter. | High | M | P1 |
| A3 | Per-company filings list (quarterly, annual, other) | Free | #62 High ‡ | FULL | None (`cse/client.go:534-573`). | High | - | - |
| A4 | Announcement detail: remarks, XD, payment and AGM dates | Free | No | FULL | None (`cse/client.go:461-492`). This is the input the forward calendar and dividend data should use. | High | - | - |
| A5 | Bullish/bearish label per announcement type | Unknown tier † | No | PARTIAL | Keyword tags with a fixed 1 to 3 importance. | Med | S | P1 |
| A6 | Forward events calendar (XD, payment, rights, splits, AGM/EGM, IPO; calendar view; add to Google Calendar) | Free (inference) | #43 High | PARTIAL | Calendar desk lists recent announcements by announcement date (`backfill.go:86-133`). It is a history feed. Event dates show only when a row is expanded. | High | M | P1 |
| A7 | Probable future events | Gated † | No | PARTIAL | Fixed +3, +6 and +12 month offsets with a hardcoded HIGH confidence label (`predictions_workflows_handlers.go:46-160`). | Low | M | P2 |
| A8 | Public per-company summary pages | Free (274 in sitemap) | No | MISSING | Not built. Low value for a self-hosted terminal. | Low | M | P3 |

### 9. AI

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| I1 | AI summary per stock, built from filings | Free | #107 Medium ‡ | PARTIAL | `fmt.Sprintf` template; one paragraph is LLM-written when a key is set (`profile.go:402-466,1060-1163`). | High | M | P1 |
| I2 | Stock AI chat (history, two-stock compare, export) | Gated (daily quota) | #95 High ‡ | PARTIAL | Single-turn, no history. Returns a blank reply with no key (`StockProfileDesk.tsx:195-212`). | High | M | P0 |
| I3 | Screener and whole-market AI chat | Gated † | #95 High ‡ | PARTIAL | Appends an empty message with no key (`CustomScreenerView.tsx:184-203`). AI Chat desk falls back to a keyword template. | Med | S | P0 |
| I4 | Portfolio AI chat | Gated † | #84 Medium ‡ | PARTIAL | Blank with no key (`PortfolioAdvancedPanels.tsx:588-599`). | Med | S | P0 |
| I5 | Hand context to an external assistant | Gated † | No | FULL | `/context?format=md` or JSON (`server.go:540-581,626-671`). No one-click deep link into Claude.ai or ChatGPT. | Med | - | - |
| I6 | Bring-your-own LLM provider | No | #96 High | PARTIAL | OpenAI-compatible only; not exercised in verification. The proxy accepts a caller-supplied base URL. | High | S | P0 |
| I7 | Tool-calling loop over terminal data | No | #97 High | MISSING | Chat gets a fixed context blob. No tools. | High | M | P2 |
| I8 | Persona agents | No | #98 Medium ‡ (count not verified) | PARTIAL | A persona word interpolated into one system prompt (`AIDesk.tsx:23-28`). | Low | M | P3 |
| I9 | Scheduled research runs (morning brief) | No | #99 Medium ‡ | MISSING | Not built. | Med | M | P2 |
| I10 | AI summary of a single filing PDF | Free (via AI Summary) | #107 Medium ‡ | PARTIAL | First 10 pages; template without a key; `PagesRead` hardcoded (`pdf/analyzer.go:36-121`). | Med | S | P1 |
| I11 | AI portfolio diversification by revenue source | Gated † | No | MISSING | Not built. | Low | L | P3 |
| I12 | AI news digest | Unknown tier † | #107 Medium ‡ | MISSING | Not built. | Med | S | P2 |
| I13 | MCP server for outside agents | No | #101 High ‡ | PARTIAL | 4 tools over stdio, separate from the running server and its database (`cmd/mcp/main.go:36-168`). No profile, shareholder, portfolio or screener tools. | High | M | P2 |

### 10. Portfolio, watchlists, simulation

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| PF1 | Portfolio manager: several named portfolios, buy/sell, P&L | Free to LKR 500,000, unlimited on Plus | #73 High ‡ | PARTIAL | One portfolio. `portfolio_holdings` has no user column, so holdings are global (`db/postgres.go:305-335`). | High | M | P0 |
| PF2 | Transaction ledger with fees | Login | #73 High ‡ | FULL | Per user (`api/portfolio_trading_handlers.go:46-121`). | High | - | - |
| PF3 | Corporate actions auto-applied (dividends net of WHT, scrip, splits) | Login † | No | MISSING | Not built. | High | L | P1 |
| PF4 | Broker file imports (ATrad blotter and portfolio, JBS, CSE trade history, template; sync with diff) | Free with daily limit † | #74 High ‡ | PARTIAL | Generic column sniffing, not a tested ATrad format; no deduplication; bad dates become today (`portfolio_trading_handlers.go:124-188,602-701`). | High | M | P1 |
| PF5 | Allocation, sector and benchmark analytics; risk metrics | Login † | #76, #80 High | MISSING | Portfolio desk has no allocation, sector, benchmark or risk panel. | High | M | P1 |
| PF6 | Portfolio value history | Gated † | #76 High | PARTIAL | At most 1Y for 47 symbols; synthesised from current holdings when there is no ledger (`portfolio_trading_handlers.go:191-366`). | Med | S | P1 |
| PF7 | DCA / average-cost calculator | Login † | No | MISSING | Not built. | Low | S | P3 |
| PF8 | Activity statement for the April to March year | Unknown tier † ("not enabled yet" string present) | #75 Medium ‡ | MISSING | Not built. | Med | M | P1 |
| PF9 | Updates and upcoming events for holdings, with estimated dividends | Login † | #81 Medium ‡ | MISSING | Not built; needs A2 and A6. | High | M | P1 |
| PF10 | Monte Carlo, optimisation, stress test, custom index | No | #77-79, #82 Medium | MISSING | Not built. | Low | L | P3 |
| PF11 | Multiple named watchlists | Login † | #37 High ‡ | PARTIAL | One watchlist, global, seeded with 6 symbols (`db/postgres.go:277-302`). | High | S | P1 |
| PF12 | Watchlist columns, heat map, correlation, import/export | Login † (compare within a watchlist) | #38, #40, #41 High | MISSING | Not built. | Med | M | P2 |
| PF13 | Paper trading | No | #146 Medium ‡ | PARTIAL | Fills instantly at any typed limit price; no market-hours, lot or liquidity check; cash and order are two statements with no transaction (`portfolio_trading_handlers.go:368-588`). | Med | M | P2 |
| PF14 | Backtesting | No | #86 Medium ‡ | PARTIAL | Engine is unit tested but runs on the 160-point chart, 1Y, long-only (`analytics/backtest.go:57-216`, `cache.go:729-736`). | Med | S | P0 |

### 11. Alerts and notifications

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| AL1 | Price alerts above/below, with history | Gated by quota † | #39 High | PARTIAL | Evaluated each refresh, but global and one-shot; evaluated twice per refresh (`cache.go:343,347`). | High | S | P0 |
| AL2 | Technical and level alerts (% move, volume spike, 52-week high/low, MA cross, support/resistance) | Gated by quota † | #39 High | MISSING | Not built. | High | M | P1 |
| AL3 | Valuation alerts (near Graham value, low P/E, low P/B) | Gated by quota † | No | MISSING | Not built; needs F9. | Med | S | P1 |
| AL4 | Filing and announcement alerts; public event topics | Gated by quota; topics Free † | #129 High | MISSING | Keyword alert column exists in a migration only. | High | M | P1 |
| AL5 | Crossing alert | Gated by quota † | No | MISSING | Needs D9. | Med | S | P1 |
| AL6 | Bulk alerts across holdings | Plus † | No | MISSING | Not built. | Med | S | P1 |
| AL7 | In-app notification centre / web push | Login (FCM push, PWA on phones) † | #15 High ‡ | PARTIAL | No toast or sound; the alert payload lands in the overview cache (`useMarketStream.ts:15-30`). | High | S | P0 |
| AL8 | External channels (Telegram, WhatsApp, email, webhook) | No | #128 High | MISSING | Webhook dispatch code exists but `webhook_url` is never written or read (`alerts_eval.go:41-43`). | High | M | P2 |
| AL9 | Keyword news monitors | No | #112 High | MISSING | Not built. | Med | M | P2 |

### 12. Macro, market internals, geopolitics

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| MA1 | Macro ticker (FX, CCPI/NCPI, rates, reserves, T-bills, oil, net foreign flow) | Free | #118 Medium ‡ | PARTIAL | USD/LKR from a third-party site labelled "CBSL Indicative"; annual World Bank numbers. No inflation prints, reserves, oil or foreign flow. | High | M | P1 |
| MA2 | Policy rates (OPR, SDFR, SLFR, AWPR) | Free | No | MISSING | Four hardcoded numbers (`predictions_workflows_handlers.go:202-207`). | High | S | P0 |
| MA3 | Treasury yield curve | Free (T-bill yields in ticker) | #53 Low ‡ (yield-curve surface) | MISSING | Seven hardcoded points stamped with today's date and a CBSL source label (`predictions_workflows_handlers.go:165-173`). | High | M | P0 |
| MA4 | World Bank annual indicators | Not found | #118 Medium ‡ | FULL | Six indicators, 10 years (`intel/client.go:40-181`). | Med | - | - |
| MA5 | Market sentiment gauge (Fear and Greed) | Free | #30 Medium | MISSING | Not built. | Med | M | P1 |
| MA6 | Market turnover chart with buy/sell and crossing layers; intraday turnover | Free | No | MISSING | Turnover is a single number. | Med | M | P1 |
| MA7 | Fundamental regimes; industry P/E vs earnings growth | Free | No | MISSING | Not built; needs D5. | Med | M | P2 |
| MA8 | Liquidity, volatility, rotation and pressure views | Unknown tier † | No | MISSING | Not built; needs D2. | Med | M | P1 |
| MA9 | Daily market statistics (foreign purchases and sales, market P/E, P/B, DY, CDS holdings) | Gated † | #33 Medium ‡ | MISSING | Not collected. Net foreign flow is the single most-watched CSE number we do not show. | High | M | P1 |
| MA10 | Sector fundamentals table | Unknown tier † | No | MISSING | Sector index quotes only. | High | M | P1 |
| MA11 | FX, commodities and world markets board | Unknown tier † | #35 High ‡ | MISSING | Not built. | Low | M | P3 |
| MA12 | Food prices and tourism arrivals | Unknown tier † | No | MISSING | Not built. | Low | M | P3 |
| MA13 | Economic calendar (CBSL policy dates, CPI releases, auctions) | No | #120 Medium ‡ | MISSING | Not built. | Med | S | P2 |
| MA14 | Dividend yield vs T-bill spread | No | No | PARTIAL | Real yields minus a hardcoded 8.31%; 1 row (`predictions_workflows_handlers.go:175-197`). | Med | S | P0 |
| MA15 | Policy and geopolitics feed with risk index | No | #124 Low ‡ | PARTIAL | Keyword tone lists (the word "tax" scores negative); index is one linear formula (`intel/impact.go:57-67`). | Low | M | P3 |
| MA16 | Shock to sector to stock scenarios | No | #79 Medium ‡ | PARTIAL | Five hand-written scenarios with fixed tickers (`intel/impact.go:94-216`). | Med | M | P2 |
| MA17 | Sri Lanka map with trade corridors and linked tickers | No | #126 Medium ‡ | PARTIAL | Static coordinates. Three of five scenario ids do not match the backend (`SriLankaGeoMap.tsx:46-52,250`). | Low | S | P0 |
| MA18 | Trade partner visualisation | No | #123 Medium ‡ | MISSING | Not built. | Low | M | P3 |

### 13. News and sentiment

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| N1 | Market news wire, by category | Unknown tier † | #108 High | PARTIAL | See D13. No categories. | High | M | P0 |
| N2 | Company news | Unknown tier † | #64 Medium ‡ | PARTIAL | Google News on the first three words of the name (`macro/client.go:77-114`). | High | M | P1 |
| N3 | Sentiment per story | Unknown tier † | #111 Medium ‡ | PARTIAL | 0.25 per keyword hit; "imf" and "dividend" positive, "inflation" negative (`profile.go:791-841`). | Med | M | P2 |
| N4 | Sentiment trend by category and industry | Gated † | No | PARTIAL | A distribution only, and empty when the wire is down. | Low | M | P3 |
| N5 | Headline to ticker tagging | Unknown tier † (related companies) | #114 High | PARTIAL | Needs the short symbol as a spaced lowercase word; no company-name aliases. | High | M | P1 |
| N6 | Story clustering and de-duplication | No | #110 High ‡ | MISSING | Not built. | Med | M | P2 |
| N7 | User-managed RSS feeds | No | #109 High ‡ | MISSING | Not built. | Med | S | P2 |
| N8 | Audio news player | Free (inference) † | No | MISSING | Not built. | Low | L | P3 |
| N9 | Feed signals (velocity spike, triangulation) | No | #113 Medium | MISSING | Not built. | Low | M | P3 |

### 14. Workspace and UX

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| U1 | Desk navigation with lazy loading | Free (nav dock) | #1 High | FULL | 11 desks. | High | - | - |
| U2 | Command palette with verbs | No | #4, #6 High | FULL | `CommandPalette.tsx:68-120`. | High | - | - |
| U3 | Universal search | Free (symbols) | #5 High ‡ | PARTIAL | Stocks and sectors complete; shareholders cover 11 companies; announcements, filings and news search the latest in-memory lists only. | High | M | P1 |
| U4 | Light and dark themes | Free | #11 High | FULL | None. | Med | - | - |
| U5 | Deep links to a stock or investor | Free (stock) | No | FULL | `App.tsx:80-124`. | Med | - | - |
| U6 | Multi-pane layouts with symbol link groups | No | #1, #9 High | FULL | Four grid layouts, 9 modules. Fixed grids, not free docking. | High | - | - |
| U7 | Pop-out windows with cross-window sync | No | #2 Medium | FULL | Same browser profile and origin only. | Med | - | - |
| U8 | Named saved layouts and role templates | No | #3 High | PARTIAL | One layout in `localStorage`. No named layouts or presets. | Med | S | P2 |
| U9 | Widget-grid dashboard | No | #27 High ‡ | MISSING | Not built. | Med | L | P2 |
| U10 | Keyboard shortcuts beyond the palette | No | #7, #8 High | PARTIAL | `Cmd+K` and `/` only. | Med | S | P2 |
| U11 | Installable PWA and phone layout | Free † | No | MISSING | No manifest or service worker. Phone layout not verified. | High | M | P1 |
| U12 | Onboarding, walkthroughs, in-app help | Free † | #21, #23 Medium | MISSING | Not built. | Med | S | P1 |
| U13 | Sinhala and Tamil UI | Not found | #13 Medium ‡ (pattern only) | MISSING | No i18n layer. | Med | M | P2 |
| U14 | Visual workflow editor | No | #131 Medium ‡ | PARTIAL | Fixed five-node pipeline; the graph does not drive the result; never executed server-side (`WorkflowsDesk.tsx:60-135,215-235`). | Low | L | P3 |
| U15 | Report builder: company tear-sheets, market wraps | No | #151, #152 Medium ‡ | MISSING | Not built. | Med | L | P2 |
| U16 | Share to WhatsApp, X, Telegram, LinkedIn | Free † | No | MISSING | Not built. | Low | S | P3 |

### 15. Platform, accounts, access

| ID | Feature | Pal | Fincept | Ours | Gap | Value | Effort | Pri |
|---|---|---|---|---|---|---|---|---|
| X1 | Sign-in | Google and Yahoo † | #20 Low ‡ | PARTIAL | Google OAuth code path is complete but unconfigured and untested; cookie lacks `Secure` (`api/auth_handlers.go:72-218`). | Med | S | P1 |
| X2 | Per-user data | Login | #22 Medium ‡ | PARTIAL | Screener sections, transactions, paper account and workflows are per user; holdings, watchlist and alerts are global. | High | M | P0 |
| X3 | Access control on write routes | Yes (plan flags and quotas) | #104 Medium ‡ | MISSING | 59 routes, none requires a session; no rate limiting (`server.go:50-108`). | High | M | P0 |
| X4 | Exports: table CSV, chart PNG, portfolio CSV, holder export, chat PDF | Login / Gated † | #16 High | MISSING | Only the Markdown/JSON context export. | High | S | P1 |
| X5 | Documented open REST API | No (none advertised) | No (hosted API is a separate paid product) | FULL | 59 routes under `/api/v1`. | High | - | - |
| X6 | Terminal (TUI) client | No | No | PARTIAL | Five tabs over three endpoints; sparklines for 45 stocks; crossings tab inherits D9 (`tui/main.go:99-130`). | Med | S | P2 |
| X7 | Open source and self-hosted in Docker | No | Yes (AGPL desktop binary) | FULL | Degrades to memory-only without Postgres or Redis. | High | - | - |
| X8 | Broker ratings | Free to read | No | MISSING | Not built. | Low | M | P3 |


Reference features deliberately left out: Pal's billing, plans, referral and student offers (we are open source); Pal's "Analysis mode" button (behaviour not observed); Fincept items tagged N/A or Low for the CSE with no local version (derivatives and F&O, broker and crypto trading, QuantLib suite, AI Quant Lab, notebook editor, spreadsheet, M&A analytics, analyst estimates, maritime, prediction markets, auto-updater, voice, data-mapping and arbitrary connectors).

---

## 4. Where we are ahead

"Ahead" means the capability exists here and is absent or weaker in the reference. Where our own version is PARTIAL, that is stated.

| Capability | vs Pal | vs Fincept | Our status | What keeps it from being a real lead |
|---|---|---|---|---|
| Open source, self-hosted, Docker | Pal is closed and plan-gated | Fincept is open (AGPL) but a desktop binary; daily development moved to a closed Enterprise edition | FULL | No auth on write routes (X3) |
| Open REST API (59 routes) and SSE stream | None advertised | Local data plane; hosted API is a separate paid product | FULL | Unprotected; a profile GET has side effects |
| MCP server | None | Has one (‡), plus a tool loop | PARTIAL | 4 tools, bypasses the server's database and cache, fires a 10-call refresh per overview (I13) |
| Context export for any assistant | Handoff links to Claude.ai and ChatGPT, gated (†) | None | FULL | No one-click handoff |
| TUI client | None | None | PARTIAL | Three endpoints, 45 sparklines, inherits the crossings bug (X6) |
| Multi-view layouts with link groups | None | Full docking system | FULL | Fixed grids; one saved layout |
| Pop-outs with cross-window sync | None | Native multi-window | FULL | Same browser profile only |
| Command palette with verbs | None | Has one | FULL | None |
| Investor profile, leaderboard, co-investor graph | Holder search with portfolio value and trend (†); no leaderboard or graph | Relationship map (‡), not CSE data | PARTIAL | 11 companies indexed; weak name matching (O5, O9, O10) |
| Geopolitics feed, shock scenarios, Sri Lanka map | None | Global geopolitics screen, not Sri Lanka specific | PARTIAL | Keyword tone, hand-written scenarios, scenario id mismatch (MA15 to MA17) |
| Backtesting | None | Far larger workbench (‡) | PARTIAL | Runs on 160 downsampled points (PF14) |
| Paper trading | None | Has an engine (‡) | PARTIAL | Instant fills at any price; not atomic (PF13) |
| Dividend yield vs T-bill spread | None | None | PARTIAL | Hardcoded 8.31% risk-free rate; 1 stock (MA14) |
| Bring-your-own LLM key | Pal's models are not disclosed and usage is quota-limited | Has a wider provider list | PARTIAL | Untested live; caller-supplied base URL (I6) |
| Board of directors on the profile | Not found in the Pal inventory | Officers in the relationship map (‡) | FULL | Names only |

The honest reading: our lead is in architecture and openness. Every analytical lead is a prototype until the data foundation is in place.

---

## 5. P0 list: correctness bugs and data-coverage blockers

### 5.1 Screens that show wrong or fabricated data

| # | Problem | Evidence | Affects |
|---|---|---|---|
| 1 | Crossings equal total volume and trades for 286 of 288 stocks | `backend/internal/cse/client.go:181-182`; `backend/internal/store/cache.go:488-494`; `store/profile.go:889-892` | Movers tab, screener preset, TUI tab, `market_crossings` (288 rows a day), +5 on every Smart Score (D9, O7, P11) |
| 2 | Treasury yield curve is seven hardcoded points, stamped with today's date and a CBSL source label | `backend/internal/api/predictions_workflows_handlers.go:165-173` | Economics desk, `/intel/yields` (MA3) |
| 3 | Policy rates are four hardcoded numbers | `predictions_workflows_handlers.go:202-207` | Economics desk (MA2) |
| 4 | Dividend-yield spread uses a hardcoded 8.31% T-bill rate | `predictions_workflows_handlers.go:175-197` | Spread table, 1 row (MA14) |
| 5 | USD/LKR labelled "CBSL Indicative" but fetched from allratestoday.com | `backend/internal/macro/client.go:36` | Top bar, macro card (MA1) |
| 6 | "EPS" is the latest single filing, not TTM; ROE is not annualised | `store/profile.go:642-673`; `pdf/deep_parser.go:160-176` | KPI cards, P/E, screener P/E (JKH P/E 64.14; VONE 397.7; JINS 163.5) (D6, P2) |
| 7 | PDF parser takes the first two numbers on the first matching line | `pdf/deep_parser.go:97-214,289-299` | JKH revenue LKR 8,400; COMB LKR 14.37; DIST negative LKR 374.8M; YoY badges (D5) |
| 8 | Dividend yield from a regex on announcement remarks | `store/fundamentals.go:18-31,87-109` | 1 of 288 stocks has a yield (D7) |
| 9 | ASPI comparison overlays today's intraday index on a daily stock series | `web/src/components/desks/StockProfileDesk.tsx:883`; `TradingChart.tsx:209-233` | Chart comparison (C7) |
| 10 | All chart series capped at 160 points; overlays, RSI and backtests run on them | `store/cache.go:646,735`; `TradingChart.tsx:79-110`; `ProfileVisuals.tsx:408-490` | SMA, Bollinger, RSI sub-chart, every backtest result (C1, C4, PF14) |
| 11 | Candle open is synthesised from the previous close | `TradingChart.tsx:243-250` | Candlestick view (C1) |
| 12 | Sector labels are a hardcoded map plus name keywords; 43 stocks in the default bucket | `backend/internal/cse/sectors.go:6-131` | Heatmap, peers, sector medians, sector filter, investor sector mix (D1) |
| 13 | Heuristic outputs carry model-like labels ("STRONG BUY BIAS", "HIGH" confidence, BULLISH for any high-importance filing) | `store/profile.go:843-909,911-1058`; `predictions_workflows_handlers.go:46-160` | Smart Score, signal cards, event predictions (P11, C10, A7) |
| 14 | Investor wealth trajectory replays today's holdings over a year | `store/investor_profile.go:380-447` | Investor profile (O5) |
| 15 | Portfolio history is synthesised when there is no ledger (the UI does flag it) | `api/portfolio_trading_handlers.go:216-234` | Portfolio value chart (PF6) |

### 5.2 Functional bugs

| # | Problem | Evidence |
|---|---|---|
| 16 | SSE alert events are sent as `market_update`; the alert payload is written into the overview cache | `backend/internal/api/server.go:617`; `web/src/hooks/useMarketStream.ts:15-20` |
| 17 | Alert webhooks can never fire: `webhook_url` is not written or read, and the UI has no field | `store/alerts_eval.go:41-43`; `db/postgres.go:359-366,376-379` |
| 18 | Alerts are evaluated twice per refresh | `store/cache.go:343,347` |
| 19 | Ask AI drawer, Screener AI and Portfolio AI show blank replies without an LLM key | `StockProfileDesk.tsx:195-212`; `CustomScreenerView.tsx:184-203`; `PortfolioAdvancedPanels.tsx:588-599`; `server.go:496-504` |
| 20 | Map scenario ids do not match the backend, so three of five scenarios render as "mixed" | `web/src/components/SriLankaGeoMap.tsx:46-52,250` |
| 21 | Investor crawl: a request above 40 is clamped to 20 | `store/fundamentals.go:56-58`; `api/investor_handlers.go:50-66` |
| 22 | Paper orders: cash update and order insert are not in one transaction; any limit price is accepted | `api/portfolio_trading_handlers.go:514-564` |
| 23 | ATrad import has no deduplication; unparseable dates become today; positions are appended, not merged | `api/portfolio_trading_handlers.go:124-188,602-701` |
| 24 | Trade dates use the container's UTC clock, not Asia/Colombo | `handlePlacePaperOrder` and portfolio history in `api/portfolio_trading_handlers.go` |
| 25 | A profile GET downloads and parses PDFs inline (up to 2 filings, 12 s each) and writes to the database | `store/profile.go:209-246` |
| 26 | Imported candles are stored but never charted, because charts read from CSE | `api/server.go:211`; `store/backfill.go:137-186` |
| 27 | News wire has one source and returns `null` when it is down | `store/cache.go:243`; `macro/client.go:68-74` |

### 5.3 Data-coverage blockers

| Dataset | Coverage today | Why | Evidence |
|---|---|---|---|
| Technicals | 45 of 288 stocks | Startup backfill for the top 45; in memory; never refreshed | `store/backfill.go:33-71` |
| One-year candle history | 47 symbols with more than 100 candles | Same backfill; daily upsert only adds from today | `store/backfill.go:33-39`; table counts |
| Index history | Same-day only (206 rows) | Nothing fetches or keeps multi-day index data | `index_snapshots` |
| Fundamentals | 22 symbols | Top 20 once, 12 s after start; manual cap 40 | `store/cache.go:108-115`; `store/fundamentals.go:55-215` |
| Quarterly financials | 25 rows, 23 symbols, 17 with EPS | On-demand parsing, up to 8 filings per call, first 36 pages, no OCR | `store/profile.go:349-398`; `pdf/deep_parser.go:61-94` |
| Dividend yield | 1 stock | Regex on remarks | `store/fundamentals.go:18-31` |
| Shareholders | 11 companies, 212 rows | Parsed only for synced or opened stocks | `pdf/deep_parser.go:301-354` |
| Crossings | 1 trade date, 288 rows of total volume | Wrong upstream field | `cse/client.go:181-182` |
| Announcement to symbol link | 0 of 111 | CSE feed gives a company name only | `cse/client.go:438-446` |
| CBSL series | None | No integration | `api/predictions_workflows_handlers.go:165-207` |

### 5.4 Security and multi-user

| # | Problem | Evidence |
|---|---|---|
| 28 | No route requires a session; no rate limiting, including 14 POST and 7 DELETE routes | `backend/internal/api/server.go:50-108` |
| 29 | The LLM proxy accepts a caller-supplied base URL, so the server can be made to POST to arbitrary hosts | `backend/internal/llm/client.go:29-60`; `server.go:484-538` |
| 30 | Holdings, watchlist and alerts are global even with Google sign-in | `db/postgres.go:277-407` |
| 31 | Session cookie has no `Secure` flag; OAuth path untested | `api/auth_handlers.go:72-218` |

---

## 6. Roadmap

### Phase 1: data foundation and bug fixes

Goal: every number on screen is either correct for all 288 stocks or visibly marked as unavailable. No new screens.

| # | Work item | Rows | Effort | Depends on |
|---|---|---|---|---|
| 1.1 | Stop publishing fabricated data: remove or clearly label the hardcoded yield curve, policy rates and 8.31% spread; relabel USD/LKR with its real source; rename heuristic labels ("STRONG BUY BIAS", "HIGH" confidence); correct the README claims listed in our inventory | MA2, MA3, MA14, MA1, P11, A7 | S | None |
| 1.2 | Crossings: find a real source for negotiated trades or remove the tab, preset, TUI tab, table writes and the +5 score bump | D9, O7 | M | None |
| 1.3 | Security master: official CSE industry group per stock, share-class handling, and a company-name to symbol resolver so every announcement and filing carries a symbol | D1, S7, A2 | M | None |
| 1.4 | Full-universe candle backfill for all 288 symbols, nightly append, and persisted index history (ASPI, S&P SL20, sector indices); serve charts from stored candles | D2, D3 | M | None |
| 1.5 | Persist technicals in Postgres for every stock and recompute after each close | D4, S2 | S | 1.4 |
| 1.6 | Chart correctness: remove the 160-point cap for analytics, compute overlays and backtests on daily bars, compare against stored index history, drop or label synthetic candles | C1, C4, C7, PF14 | S | 1.4 |
| 1.7 | Rebuild filing extraction: column-aware table parsing (group vs company, quarter vs cumulative), sanity checks against market cap and prior periods, a review queue for rejects, OCR fallback; store every parsed field with source document and as-of date | D5, D12, F1 | L | 1.3 |
| 1.8 | Derive TTM EPS, annualised ROE and NAVPS from four stored quarters | D6, P2 | M | 1.7 |
| 1.9 | Dividends from the announcement-detail endpoint (already FULL: XD, payment date, remarks) instead of remark regex; build DPS history and trailing yield | D7 | M | 1.3 |
| 1.10 | Shareholder extraction for all companies, per quarter, with holder entity resolution | D8 | L | 1.7 |
| 1.11 | CBSL ingestion: policy rates, T-bill and bond yields, reserves, official FX | D10 | M | None |
| 1.12 | Scheduler: nightly jobs for 1.4 to 1.10, move PDF parsing out of the profile GET, fix the crawl clamp, add an Asia/Colombo trading calendar | D11, D14, P1 | M | 1.4, 1.7 |
| 1.13 | Coverage honesty in the UI: "n/a" states, per-column coverage counts, as-of dates; filters must not drop stocks silently | D12, S8 | S | None |
| 1.14 | News: at least three local sources with fallback and last-known-good | D13, N1 | M | None |
| 1.15 | Alert plumbing: correct SSE event name, in-app toast, persist and read `webhook_url`, single evaluation | M8, AL1, AL7 | S | None |
| 1.16 | Small fixes: AI fallback text without a key, map scenario ids, atomic paper orders with price checks, ATrad deduplication, Colombo trade dates | I2 to I4, MA17, PF13, PF4 | S | None |
| 1.17 | Access control: sessions on write routes, per-user holdings, watchlist and alerts, rate limiting, an allowlist for the LLM base URL, `Secure` cookie | X2, X3, I6, PF1 | M | None |

Exit test: screener P/E, P/B, DY, RSI and 1Y return populated for at least 90% of traded counters, with spot checks of 20 companies against their filings.

### Phase 2: Pal parity

Goal: a retail CSE investor loses nothing by choosing us over Pal's free and Plus tiers.

| # | Work item | Rows | Effort | Depends on |
|---|---|---|---|---|
| 2.1 | Screener parity: full technical and fundamental columns, column packs and view modes, verdict chips against sector medians, SL20 and other presets, CSV export | S2 to S6, S12, X4 | M | Phase 1 |
| 2.2 | Financials tab: quarterly and TTM trend, annual series, ratio library with bank and insurer sets, DuPont, dividend history, cash flow | F1 to F3, F6, F7, F12 | L | 1.7, 1.8, 1.9 |
| 2.3 | Valuation: Graham value with margin of safety, DCF calculator using the CBSL risk-free rate, safety and consistency metrics, valuation snapshot | F4, F9 to F11 | M | 2.2, 1.11 |
| 2.4 | Ownership: quarter-by-quarter shareholder matrix, float proxy, foreign holding tracker, shareholder search across all companies, holder export | O1 to O5, P5 | M | 1.10 |
| 2.5 | Director dealings feed, announcement sentiment labels, corporate-action chart markers | O8, A5, C6 | M | 1.3 |
| 2.6 | Forward events calendar with calendar view, portfolio filter and add-to-calendar | A6 | M | 1.9 |
| 2.7 | Charting: full indicator library from the server engine, D/W/M bars, longer ranges, drawing tools, multi-symbol comparison, fullscreen | C1, C4, C5, C7 | M | 1.6 |
| 2.8 | Portfolio: several named portfolios, corporate actions auto-applied, tested ATrad, JBS and CSE imports with a diff preview, allocation and benchmark analytics, activity statement, holdings-filtered updates | PF1, PF3 to PF6, PF8, PF9 | L | 1.9, 1.17 |
| 2.9 | Watchlists (several, per user), per-stock notes, two-stock compare, peers on official sectors | PF11, P8 to P10 | M | 1.17 |
| 2.10 | Alerts: technical, level, valuation, filing, announcement, crossing and portfolio alerts, with history | AL2 to AL6 | M | 1.15, 2.3 |
| 2.11 | PWA with web push and a phone layout; onboarding and metric explainers | U11, U12, P12, AL7 | M | 1.15 |
| 2.12 | Macro and market internals: macro ticker, net foreign flow and daily market statistics, sector fundamentals table, breadth, liquidity and volatility views, sentiment gauge, turnover chart | MA1, MA5, MA6, MA8 to MA10, M5 | L | 1.4, 1.11 |
| 2.13 | AI summary per stock generated from parsed filings, multi-turn stock chat with history | I1, I2, I10 | M | 1.7 |
| 2.14 | News by company with ticker tagging through the name resolver | N2, N5, P7 | M | 1.3, 1.14 |

### Phase 3: CSE differentiators adapted from Fincept

Goal: things Pal does not have and a single-market terminal can do well.

| # | Work item | Rows | Effort | Depends on |
|---|---|---|---|---|
| 3.1 | MCP server on the shared backend with profile, fundamentals, shareholder, screener, calendar and portfolio tools | I13 | M | Phase 1 |
| 3.2 | Tool-calling AI chat that uses the same tools, with any OpenAI-compatible or local model | I7 | M | 3.1 |
| 3.3 | External alert channels: Telegram, WhatsApp, email, webhook, with test send | AL8 | M | 1.15 |
| 3.4 | Keyword monitors over news and announcements ("rights issue", "CBSL", a ticker) | AL9 | M | 1.14 |
| 3.5 | Scheduled morning brief and AI news digest | I9, I12 | M | 3.2 |
| 3.6 | Ownership graph across all companies with director interlocks; a meaningful investor leaderboard | O9, O10 | M | 1.10 |
| 3.7 | Watchlist analytics: configurable columns, heat map, correlation matrix, import and export | PF12 | M | 1.4 |
| 3.8 | Honest backtesting and paper trading: daily bars, fees, liquidity and price-band limits, no shorting | PF13, PF14 | M | 1.6 |
| 3.9 | News pipeline: clustering and de-duplication, user RSS feeds, better sentiment | N3, N6, N7 | M | 1.14 |
| 3.10 | Workspace: named layouts, role templates (trader, analyst, macro), more shortcuts, widget dashboard | U8 to U10 | L | None |
| 3.11 | Company tear-sheet and weekly market wrap as PDF | U15 | L | 2.2 |
| 3.12 | Seasonality, filing price-reaction map, AI chart read | C8, C9, F8 | M | 1.4, 1.7 |
| 3.13 | Sinhala and Tamil UI | U13 | M | None |
| 3.14 | CBSL and CPI economic calendar; scenario engine driven by live sector sensitivities | MA13, MA16, MA7 | M | 1.11 |
| 3.15 | TUI parity with the web market core | X6 | S | Phase 1 |

### Phase 4: later

| # | Work item | Rows | Effort | Depends on |
|---|---|---|---|---|
| 4.1 | Order-book depth and buy/sell volume evolution, if a lawful data source is confirmed | C11 | L | Source |
| 4.2 | Monte Carlo, optimisation with liquidity limits, stress tests, custom index baskets | PF10 | L | 3.8 |
| 4.3 | Rule-based technical scanner; real workflow execution | S13, U14 | L | 1.5 |
| 4.4 | World markets and FX board, food prices, tourism, trade partners | MA11, MA12, MA18 | M | None |
| 4.5 | Persona agents, AI diversification analysis | I8, I11 | M | 3.2 |
| 4.6 | Public summary pages, share buttons, ticker tape, audio news, broker ratings, DCA calculator | A8, U16, M9, N8, X8, PF7 | M | None |
| 4.7 | Market concentration history, sentiment trend, feed signals, geopolitics tone model | O6, N4, N9, MA15 | M | 1.10, 3.9 |

---

## 7. Caveats about evidence quality

**Pal**

- Most Pal rows are marked † and come from UI strings in Pal's shipped JavaScript. They prove the screen exists in the app, not that it works or is enabled. Some strings may belong to unreleased features ("Statement generation is not enabled yet", "Alerts coming soon").
- Pal was read logged out, behind a browser-integrity overlay that never cleared. No tab, modal or dropdown was opened. Only default views were rendered.
- Plan prices, the number of tiers, which tier unlocks which gated feature, quota numbers and trial length were not captured. "Gated" means a plan flag or quota exists, not a known price.
- "Real-time" is Pal's own claim; a "12h ago" badge was seen outside market hours. Scoring and signal formulas are obfuscated and unknown.
- The source of Pal's order-book depth, 10-year annual data, world markets and FX data is unknown, so C11, F2 and MA11 may not be reproducible from public sources.
- Absence of native apps and of a public API is based on searches, not a definitive check.

**FinceptTerminal**

- Nothing was cloned, built or run. Rows marked ‡ are inferred from file and class names; about 40 source files were read. In-app documentation may overstate.
- Counts in the Fincept material disagree with each other (agents, brokers, widgets, MCP tools). None of our conclusions depends on those counts.
- No Colombo market profile, Sri Lankan news feed or CBSL connector was found in Fincept, so every Fincept row is an idea to adapt, not something that works for the CSE today.
- Which Fincept features need a Fincept account or credits is unclear.

**CSE Monitor**

- Statuses come from source reading, GET requests and read-only SQL on one running instance with the market closed. Row counts (22, 45, 11 and so on) describe that instance and will differ after a sync.
- Not exercised: the Google OAuth round trip, any real LLM call, alert triggering and paper order placement. Those statuses are from code reading.
- EconomyNext returned HTTP 520 during verification. News and sentiment rows may look worse than on a normal day; the single-source design is the real finding.
- A few MISSING statuses (exports, notes, compare, PWA, i18n, portfolio analytics, fullscreen, ticker tape) rest on a text search of `web/src` done for this analysis, not on the inventory. Phone layout was not tested.

**This analysis**

- Merging features across two products involves judgement. Value, effort and priority are estimates for planning, not measurements.
- Effort assumes one developer and that cse.lk and cdn.cse.lk remain reachable with the current polling limits. Sourcing real crossings, foreign holding and daily market statistics is unproven and could move those items later.

---

## 8. Status after Phases 1–4 (2026-12-05)

Re-scored on 2026-12-05 against branch `feature/p4-integration`, which has every Phase 1 to 4 workstream merged except the Sinhala and Tamil UI. Rows U13 and O3 were updated after later work merged. The method follows section 7: source reading of `backend/` and `web/src`, the route table, and read-only SQL on a database restored from the 2026-12-05 seed dump. The status rules are unchanged: a stub is MISSING, and a feature that works but is limited by data its sources do not publish stays PARTIAL. Evidence paths are relative to `backend/internal/` or `web/src/components/` unless they name another top-level folder.

### 8.1 Summary

- **Counts.** Of 176 rows, 164 are FULL (93%), 11 PARTIAL (6%) and 1 MISSING (1%), against 24 / 84 / 68 on 2026-12-04. 145 rows changed status; none moved down. O3 moved from PARTIAL to FULL after the re-score, when daily per-stock foreign holding collection was added.
- **Against Pal.** Of the 138 rows Pal offers: FULL 127, PARTIAL 10, MISSING 1 (was 17 / 68 / 53).
- **Against Fincept.** Of the 129 rows that apply to the CSE: FULL 123, PARTIAL 5, MISSING 1 (was 20 / 66 / 43).
- **Data coverage is no longer the blocker.** In the seed database all 288 traded symbols have a year of daily bars, stored technicals and parsed filing facts; 258 have top-20 shareholder tables (4.6 quarters each on average); 302 share lines have dividend metrics; 22 indices have a year of closes. The coverage figures in section 1 (45, 22, 11 and 1 stocks) no longer apply.
- **What remains** is limited by what CSE and other Sri Lankan sources publish (history depth, order-book depth, broker ratings), by parser scope (ratio breadth, segment revenue), by a few UI gaps (in-app PDF viewer, a phone layout, chart PNG and chat PDF export) and by the Sinhala and Tamil UI, which is on a separate branch. See 8.4.

### 8.2 Scorecard by category

| Category | Rows | FULL | PARTIAL | MISSING | Before (F / P / M) |
|---|---|---|---|---|---|
| 1. Data foundation | 14 | 13 | 1 | 0 | 0 / 11 / 3 |
| 2. Market overview | 9 | 9 | 0 | 0 | 5 / 3 / 1 |
| 3. Screener | 13 | 13 | 0 | 0 | 1 / 10 / 2 |
| 4. Stock profile | 12 | 10 | 2 | 0 | 2 / 7 / 3 |
| 5. Fundamentals and valuation | 12 | 10 | 2 | 0 | 0 / 3 / 9 |
| 6. Charting and technicals | 11 | 10 | 0 | 1 | 2 / 5 / 4 |
| 7. Ownership, crossings, director dealings | 10 | 10 | 0 | 0 | 0 / 8 / 2 |
| 8. Announcements, filings, calendar | 8 | 7 | 1 | 0 | 3 / 4 / 1 |
| 9. AI | 13 | 12 | 1 | 0 | 1 / 8 / 4 |
| 10. Portfolio, watchlists, simulation | 14 | 14 | 0 | 0 | 1 / 6 / 7 |
| 11. Alerts and notifications | 9 | 9 | 0 | 0 | 0 / 2 / 7 |
| 12. Macro, market internals, geopolitics | 18 | 18 | 0 | 0 | 1 / 5 / 12 |
| 13. News and sentiment | 9 | 9 | 0 | 0 | 0 / 5 / 4 |
| 14. Workspace and UX | 16 | 14 | 2 | 0 | 6 / 4 / 6 |
| 15. Platform, accounts, access | 8 | 6 | 2 | 0 | 2 / 3 / 3 |
| **Total** | **176** | **164** | **11** | **1** | 24 / 84 / 68 |

### 8.3 Row-by-row status

"Before" is the status in section 3. Every changed row, and every row still PARTIAL or MISSING, has an evidence pointer; an empty cell means the row was FULL before and is unchanged.

**1. Data foundation**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| D1 | Security master: official sector (GICS group) per stock, share classes, symbol on every announcement | PARTIAL | FULL | Official CSE GICS group, board, share class and shares in issue per line (`refdata/secmaster.go`); name resolver tags announcements with symbols (`refdata/service.go` TagAnnouncements). Seed: 329 of 334 lines have a sector. |
| D2 | Daily price history for the full universe | PARTIAL | PARTIAL | All 288 symbols have a year of daily bars (`prices/service.go`, nightly append and weekly reconcile). Depth stops at the one year CSE's chart API returns; older bars only through `backfill candles-csv`. CSE publishes no open price. |
| D3 | Index history (ASPI, S&P SL20, sector indices) | MISSING | FULL | `index_daily`: ASPI, S&P SL20 and sector indices, a year of closes plus nightly EOD (`prices/jobs.go`, `GET /indices/{code}/history`). |
| D4 | Technical indicators stored for every stock | PARTIAL | FULL | Persisted in `stock_technicals` for all 288 and recomputed after each close (`prices/jobs.go` technicals job). |
| D5 | Filing PDF to structured financials for every counter | PARTIAL | FULL | Column-aware statement parser with unit inference, sanity and cross-period checks, OCR and a review queue (`pdf/statements.go`, `filings/checks.go`, `GET /filings/review`). Seed: facts for 288 symbols; 20-company spot check in `docs/DATA_SPOT_CHECK.md`. |
| D6 | TTM EPS, annualised ROE, NAV per share | PARTIAL | FULL | TTM EPS, annualised ROE and NAVPS derived per field with basis (`filings/derive.go`). |
| D7 | Dividend per share, yield and history | PARTIAL | FULL | Dividends from announcement detail with split restatement and TTM DPS (`refdata/dividends.go`); 302 metric rows in the seed. |
| D8 | Top-20 shareholder lists for all companies, by quarter | PARTIAL | FULL | Top-20 tables walked back through quarterly filings with holder resolution (`holders/`, `backfill ownership`). Seed: 258 of 288 symbols, 4.6 quarters each on average; the rest publish no parsable list. |
| D9 | Crossings (negotiated block trades) | PARTIAL | FULL | Crossing volume is CSE's total minus on-board counters, valued from the trade tape (exact) or volume × price (estimated, labelled) (`cse/crossings`, `market_crossings`). |
| D10 | CBSL data: policy rates, T-bill and bond yields, reserves, official FX | MISSING | FULL | CBSL policy rates, T-bill and bond quotes, reserves, AWPR and USD/LKR from CBSL pages with source and as-of date (`cbsl/`). |
| D11 | Scheduled sync and refresh jobs | PARTIAL | FULL | Cron scheduler on Asia/Colombo time with advisory locks and run history (`jobs/`, `cmd/server/jobs*.go`, `GET /jobs`). |
| D12 | Field-level provenance and an explicit "no data" state | MISSING | FULL | Per-column coverage counts and source dates (`GET /market/coverage`); screener reports stocks excluded for missing data (`screener/query.go`). |
| D13 | News ingestion from several local sources with fallback | PARTIAL | FULL | Several local RSS sources with per-source health and last-known-good (`macro/news.go`, `GET /wire/news/sources`) plus a stored news wire (`store/news_store.go`). |
| D14 | Trading calendar: Asia/Colombo hours, weekdays, holidays | PARTIAL | FULL | CSE trading calendar with holidays and `CSE_EXTRA_HOLIDAYS` (`marketcal/`); polling and jobs key off it. |

**2. Market overview**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| M1 | Index strip: ASPI and S&P SL20 with turnover, volume, trades | FULL | FULL |  |
| M2 | Intraday ASPI chart | FULL | FULL |  |
| M3 | Market status, pulse panel, feed health and status bar | FULL | FULL |  |
| M4 | Top movers: gainers, losers, most active | FULL | FULL |  |
| M5 | Breadth | PARTIAL | FULL | Breadth with % above SMA and stored history (`GET /market/breadth`, `internals/BreadthPanel.tsx`). |
| M6 | Sector index quotes (22 CSE industry groups) | FULL | FULL |  |
| M7 | Sector treemap heatmap | PARTIAL | FULL | Treemap grouped by official sectors with fullscreen (`MarketHeatmap.tsx`). |
| M8 | Live push updates | PARTIAL | FULL | Alerts arrive as `alert_triggered` SSE events per user (`hooks/useMarketStream.ts`). |
| M9 | Scrolling ticker tape | MISSING | FULL | `ticker/TickerTape.tsx`. |

**3. Screener**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| S1 | Full-universe quote table | FULL | FULL |  |
| S2 | Technical columns (sparkline, RSI, returns, SMA gap, ATR, beta, MACD, Bollinger, 52-week position, golden/death cross, VWAP) | PARTIAL | FULL | 1W to 1Y returns, SMA gaps, ATR, beta, MACD, Bollinger %B, 52-week position, crosses and VWAP gap (`screener/metrics.go`). |
| S3 | Fundamental columns (EPS and NAV with YoY, P/E, P/B, ROE, DY, foreign %, float proxy) | PARTIAL | FULL | EPS/NAV with YoY, P/E, P/B, ROE, DY, float proxy and foreign % (from the CSE daily report when recent, else a top-20 lower bound, with its source shown) (`screener/metrics.go`). |
| S4 | Plain-language verdict chips (Cheap / Fair / High vs sector) | PARTIAL | FULL | Verdict chips against official sector medians (`GET /screener/sector-medians`, `screener/medians.go`). |
| S5 | View modes and column packs / configurable columns | MISSING | FULL | Column picker, packs and saved preferences (`screener/ColumnPicker.tsx`, `GET /screener/prefs`). |
| S6 | Preset sections (SL20, turnover surge, crossings, foreign, announcements, financials, top DY, best P/E, best P/B) | PARTIAL | FULL | Server presets incl. SL20, turnover surge, unusual activity, crossings, SMA crosses, announcements, financials, top DY, best P/E and P/B, cheap vs sector (`screener/presets.go`). |
| S7 | Sector filter | PARTIAL | FULL | Official sectors (D1). |
| S8 | Custom saved sections with range filters | PARTIAL | FULL | Server-side query with excluded-for-missing-data counts (`GET /screener/query`). |
| S9 | Weighted Smart Sort across many metrics | PARTIAL | FULL | User-weighted Smart Sort (`screener/SmartSortPanel.tsx`). |
| S10 | Turnover surge and unusual-activity signals | PARTIAL | FULL | Turnover surge, volume spike and unusual-activity signals (`screener/signals.go`), plus per-stock net foreign flow over 1D, 5D and 20D (LKR and % of listed shares) from the CSE daily report (`screener/metrics.go`). |
| S11 | Multi-symbol paste and fuzzy name search | PARTIAL | FULL | Fuzzy search and pasted symbol lists (`screener/search.go`). |
| S12 | Result actions: export CSV, add to watchlist, open in profile | PARTIAL | FULL | CSV export (`screener/csv.ts`), watchlist add and profile link. |
| S13 | Rule-based end-of-day technical scanner | MISSING | FULL | Rule-based end-of-day scanner with saved rules and runs (`scanner/`, `GET /scanner/*`, `eod-scans` job). |

**4. Stock profile**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| P1 | Stock research workspace (tabs/panes) | PARTIAL | FULL | Profile GET no longer downloads PDFs; parsing is a job (`filings` job, `POST /stocks/{symbol}/parse-filings`). |
| P2 | Header KPIs: EPS, P/E, NAV, P/B, ROE, DY on TTM basis | PARTIAL | FULL | TTM basis from D6 and D7. |
| P3 | Company detail: 52-week range, beta, market cap, ISIN | FULL | FULL |  |
| P4 | Board of directors | FULL | FULL |  |
| P5 | Capital line: float proxy and foreign holding value and % | MISSING | FULL | Float proxy from top-20 tables, labelled as an estimate (`holders/matrix.go`, `holders/public_holding.go`). Foreign holding % and value from the CSE daily report, with the top-20 lower bound as a labelled fallback (`store/foreign_holdings.go`). |
| P6 | Filings sidebar with YoY chips and an in-app PDF viewer | PARTIAL | PARTIAL | YoY chips for every parsed filing; no in-app PDF viewer (filings open on cdn.cse.lk). |
| P7 | Per-stock news and updates sidebar | PARTIAL | FULL | Company news tagged through the name resolver (`news/StockNewsPanel.tsx`, `GET /stocks/{symbol}/news`). |
| P8 | Per-stock notes | MISSING | FULL | `research/StockNotes.tsx`, `GET /notes`. |
| P9 | Compare two stocks side by side | MISSING | FULL | Compare desk (`desks/CompareDesk.tsx`, `GET /compare`). |
| P10 | Peers table | PARTIAL | FULL | Peers on official sectors (`filings/peers.go`, `GET /stocks/{symbol}/peers`). |
| P11 | Composite scores (profit, quality, momentum, risk, trend) | PARTIAL | PARTIAL | Still one additive Smart Score, now labelled HEURISTIC (`store/profile.go` computeSmartScore); safety metrics (F11) are separate. No profit/quality/momentum/risk/trend score set. |
| P12 | Metric explainers | PARTIAL | FULL | Metric explainers and glossary (`help/MetricInfo.tsx`, `lib/glossary.ts`). |

**5. Fundamentals and valuation**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| F1 | Quarterly trend: revenue, GP, operating profit, PBT, PAT, EPS, NAVPS, ROE, ROA; TTM and adjusted ratios | PARTIAL | FULL | Quarterly and TTM series from parsed facts (`filings/financials.go`, `financials/FinancialsPanel.tsx`). |
| F2 | Long-run annual series (10Y income statement and balance sheet) | MISSING | FULL | Annual series as far back as CSE hosts filings (up to 9 years in the seed) (`filings/financials.go`). |
| F3 | Ratio library (~80, with bank and insurer sets) | MISSING | PARTIAL | About 48 ratios in corporate, bank and insurer sets (`filings/ratios.go`), against Pal's ~80; limited by the statement lines the parser extracts. |
| F4 | Valuation snapshot vs sector median | PARTIAL | FULL | Valuation against official sector medians (`financials/ValuationPanel.tsx`). |
| F5 | Annual-report anatomy: revenue mix, earnings-flow Sankey, balance-sheet buckets, working-capital cycle | PARTIAL | PARTIAL | Capital and earnings flow diagram from parsed figures (`ProfileVisuals.tsx`); no revenue mix or working-capital cycle because segment notes are not parsed. |
| F6 | DuPont analysis | MISSING | FULL | `financials/DuPontSection.tsx`. |
| F7 | Dividend history view | MISSING | FULL | `financials/DividendsSection.tsx`, `GET /stocks/{symbol}/dividends`. |
| F8 | Price reaction around each filing | MISSING | FULL | Market-adjusted reaction around each filing and result (`research/eventstudy.go`, `studies/FilingReactionsPanel.tsx`). |
| F9 | Graham-style intrinsic value with margin of safety | MISSING | FULL | Graham number and revised formula with margin of safety (`filings/valuation_models.go`). |
| F10 | DCF scenario calculator | MISSING | FULL | Bear/base/bull DCF on TTM free cash flow with the CBSL risk-free rate (`filings/valuation_models.go`, `financials/DCFCalculator.tsx`). |
| F11 | Safety and consistency metrics (earnings power, EPS and NAV hit rate, ROE stability, dividend consistency) | MISSING | FULL | Earnings power, hit rates, ROE stability and dividend consistency, labelled heuristics (`filings/valuation_models.go` Safety). |
| F12 | Cash-flow statement and free cash flow | MISSING | FULL | Operating, investing and financing cash flow and capex parsed (`pdf/fields.go`); filings parsed before the cash-flow parser version are re-read by the nightly job. |

**6. Charting and technicals**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| C1 | Price chart: candle and area, D/W/M bars, 1M to 10Y, fullscreen | PARTIAL | FULL | Daily, weekly and monthly bars, 1D to MAX, fullscreen (`charts/ChartWorkspace.tsx`); depth follows D2. |
| C2 | Volume histogram | FULL | FULL |  |
| C3 | Server-side indicator engine (RSI, SMA, MACD, ATR, returns) | FULL | FULL |  |
| C4 | Chart indicator library | PARTIAL | FULL | Server indicator catalog on full daily bars (`GET /charts/catalog`, `charts/IndicatorPicker.tsx`). |
| C5 | Drawing tools | MISSING | FULL | Saved drawings per symbol (`charts/DrawingLayer.tsx`, `GET /charts/{symbol}/drawings`). |
| C6 | Corporate-action event markers on the chart | PARTIAL | FULL | Markers from stored dividends, splits, filings and company announcements (`prices/events.go`, `GET /charts/{symbol}/events`). |
| C7 | Comparison overlay (stocks, ASPI, sector indices) | PARTIAL | FULL | Stocks, ASPI and sector indices on stored daily closes (`GET /charts/compare`). |
| C8 | AI chart analysis | MISSING | FULL | `charts/AIChartRead.tsx`, `POST /charts/{symbol}/ai-read` (facts-only without a key). |
| C9 | Seasonality (monthly, weekday) | MISSING | FULL | Monthly and weekday seasonality (`research/seasonality.go`). |
| C10 | Signals tab (RSI, MACD, Bollinger, SMA panels, support and resistance) | PARTIAL | FULL | Server-computed signals panel (`charts/TechnicalSignalsPanel.tsx`, `GET /charts/{symbol}/signals`). |
| C11 | Order-book depth and buy/sell volume evolution | MISSING | MISSING | No lawful source: CSE shows the depth ladder only to signed-in users of cse.lk, and collecting it centrally would bypass that gate; needs a licensed feed or CSE's permission (`docs/PHASE4_DATA_SOURCES.md`). |

**7. Ownership, crossings, director dealings**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| O1 | Shareholder matrix per stock, quarter by quarter | PARTIAL | FULL | Quarter-by-quarter matrix (`holders/matrix.go`, `GET /stocks/{symbol}/ownership`). |
| O2 | Concentration and holder-type split | PARTIAL | FULL | Holder categories from a resolved-entity classifier (`holders/category.go`). |
| O3 | Foreign holding tracker per stock (weekly, valued in LKR) | MISSING | FULL | True per-stock foreign holding collected each trading day from the Foreign Holding column of CSE's Daily Market Movements report: % of listed shares, LKR value, net foreign flow over 1D/5D/20D and top net buyers and sellers (`foreign/`, `foreign-holdings` job, `GET /stocks/{symbol}/foreign-holding`, `GET /market/foreign-flows`, `internals/ForeignFlowsPanel.tsx`). History starts when collection started; CSE keeps no archive. |
| O4 | Market-wide shareholder search | PARTIAL | FULL | Search across every parsed company (`holders/search.go`, `GET /ownership/holders`). |
| O5 | Holder profile: estimated portfolio value, trend, export | PARTIAL | FULL | Profile with value trend from each quarter's holdings and CSV export (`holders/trajectory.go`, `GET /investors/export`). |
| O6 | Market-level concentration history | MISSING | FULL | `GET /ownership/concentration-history`, `ownership/MarketConcentration.tsx`. |
| O7 | Crossings: live section and history | PARTIAL | FULL | Real crossings (D9) with stored history. |
| O8 | Director dealings as a first-class feed | PARTIAL | FULL | Parsed director dealing notices with symbol and side (`store/dealings.go`, `GET /insiders/dealings`). |
| O9 | Relationship graph (holders, co-investors, directors) | PARTIAL | FULL | Holder graph with director interlocks (`ownergraph/`, `GET /ownership/graph`, `GET /ownership/interlocks`). |
| O10 | Investor leaderboard | PARTIAL | FULL | Leaderboard across all parsed companies (`store/leaderboard.go`). |

**8. Announcements, filings, calendar**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| A1 | Market-wide announcements feed | FULL | FULL |  |
| A2 | Updates filtered by stock, portfolio or watchlist | PARTIAL | FULL | Announcements carry symbols (D1); calendar scopes for portfolio and watchlist (`desks/CalendarDesk.tsx`); holding updates (`portfolio/EventsPanel.tsx`). |
| A3 | Per-company filings list (quarterly, annual, other) | FULL | FULL |  |
| A4 | Announcement detail: remarks, XD, payment and AGM dates | FULL | FULL |  |
| A5 | Bullish/bearish label per announcement type | PARTIAL | FULL | Rule table of how each notice type is usually read, labelled heuristic (`announce/labels.go`). |
| A6 | Forward events calendar (XD, payment, rights, splits, AGM/EGM, IPO; calendar view; add to Google Calendar) | PARTIAL | FULL | Forward calendar from parsed notices with calendar view, portfolio filter and .ics feeds (`GET /calendar/events`, `/calendar/events.ics`). |
| A7 | Probable future events | PARTIAL | PARTIAL | Projections are still fixed +3/+6/+12-month offsets, now labelled HEURISTIC (`api/predictions_workflows_handlers.go`); announced dates come from A6. |
| A8 | Public per-company summary pages | MISSING | FULL | Server-rendered `/c/{symbol}` pages with sitemap (`api/public_pages.go`, `PUBLIC_PAGES`). |

**9. AI**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| I1 | AI summary per stock, built from filings | PARTIAL | FULL | Summary built from a facts pack of parsed filings (`store/ai_facts.go`); facts only without a key. |
| I2 | Stock AI chat (history, two-stock compare, export) | PARTIAL | FULL | Threads with history, two-stock compare and Markdown export (`GET /ai/threads`, `POST /ai/compare/summary`). |
| I3 | Screener and whole-market AI chat | PARTIAL | FULL | Market chat over the tool layer (`ai/MarketChatPanel.tsx`). |
| I4 | Portfolio AI chat | PARTIAL | FULL | Portfolio scope in the tool-calling chat (`agent/`, portfolio tools). |
| I5 | Hand context to an external assistant | FULL | FULL |  |
| I6 | Bring-your-own LLM provider | PARTIAL | FULL | Any OpenAI-compatible endpoint with a host allowlist (`llm/client.go`, `LLM_ALLOWED_HOSTS`). |
| I7 | Tool-calling loop over terminal data | MISSING | FULL | Tool-calling loop with a step and token budget (`llm/agent.go`, `tools/`). |
| I8 | Persona agents | PARTIAL | FULL | Persona agents with their own tool preferences (`agent/personas.go`, `GET /ai/personas`). |
| I9 | Scheduled research runs (morning brief) | MISSING | FULL | Scheduled morning brief (`ai-briefs` job, `GET /ai/briefs`). |
| I10 | AI summary of a single filing PDF | PARTIAL | FULL | `POST /stocks/{symbol}/filings/summary` from the parsed document. |
| I11 | AI portfolio diversification by revenue source | MISSING | PARTIAL | Diversification report by sector, business line (from stated principal activities), rupee sensitivity and concentration (`diversify/`); revenue by segment is not parsed. |
| I12 | AI news digest | MISSING | FULL | Afternoon news digest in the briefs job. |
| I13 | MCP server for outside agents | PARTIAL | FULL | MCP over HTTP on the running server with per-user tokens, plus a stdio bridge (`mcpserver/`, `cmd/mcp`, `docs/MCP.md`). |

**10. Portfolio, watchlists, simulation**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| PF1 | Portfolio manager: several named portfolios, buy/sell, P&L | PARTIAL | FULL | Named portfolios per user (`GET /portfolios`). |
| PF2 | Transaction ledger with fees | FULL | FULL |  |
| PF3 | Corporate actions auto-applied (dividends net of WHT, scrip, splits) | MISSING | FULL | Dividends net of WHT, splits, bonus and rights applied from stored notices with review (`portfolio/corpactions.go`). |
| PF4 | Broker file imports (ATrad blotter and portfolio, JBS, CSE trade history, template; sync with diff) | PARTIAL | FULL | ATrad blotter and portfolio, JBS, CSE trade history and templates with a diff preview (`portfolio/imports.go`); tested on sample files in `portfolio/testdata`. |
| PF5 | Allocation, sector and benchmark analytics; risk metrics | MISSING | FULL | Allocation, sector, benchmark and risk metrics (`portfolio/risk.go`, `GET /portfolios/{id}/analytics`). |
| PF6 | Portfolio value history | PARTIAL | FULL | Ledger-based value history (`portfolio/history.go`). |
| PF7 | DCA / average-cost calculator | MISSING | FULL | `POST /quant/dca`, `POST /quant/avg-cost`, `quant/DcaPanel.tsx`. |
| PF8 | Activity statement for the April to March year | MISSING | FULL | April-March activity statement with CSV (`portfolio/statement.go`). |
| PF9 | Updates and upcoming events for holdings, with estimated dividends | MISSING | FULL | Upcoming events with estimated dividends (`GET /portfolios/{id}/events`). |
| PF10 | Monte Carlo, optimisation, stress test, custom index | MISSING | FULL | Monte Carlo, optimiser with liquidity cap, stress tests driven by the scenario engine, custom baskets (`quant/`, `store/scenario_source.go`). |
| PF11 | Multiple named watchlists | PARTIAL | FULL | Several named watchlists per user (`GET /watchlists`). |
| PF12 | Watchlist columns, heat map, correlation, import/export | MISSING | FULL | Columns, heat map, correlation, import and export (`watchlist/WatchlistAnalytics.tsx`). |
| PF13 | Paper trading | PARTIAL | FULL | Resting orders, market hours, lot, price-band and liquidity rules (`papertrade/`, `GET /paper/rules`). |
| PF14 | Backtesting | PARTIAL | FULL | Daily bars with fees and liquidity limits, long only (`POST /backtest/honest`). |

**11. Alerts and notifications**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| AL1 | Price alerts above/below, with history | PARTIAL | FULL | Per-user rules with history (`alerts/`, `GET /notifications`). |
| AL2 | Technical and level alerts (% move, volume spike, 52-week high/low, MA cross, support/resistance) | MISSING | FULL | % move, volume spike, levels, round levels, MA cross and RSI kinds (`alerts/rules.go`). |
| AL3 | Valuation alerts (near Graham value, low P/E, low P/B) | MISSING | FULL | Graham, P/E, P/B (absolute and vs sector) and DY kinds. |
| AL4 | Filing and announcement alerts; public event topics | MISSING | FULL | Filing and announcement kinds plus public topics (`GET /alerts/topics`). |
| AL5 | Crossing alert | MISSING | FULL | Crossing kind on real crossings. |
| AL6 | Bulk alerts across holdings | MISSING | FULL | Rules scoped to a portfolio or watchlist. |
| AL7 | In-app notification centre / web push | PARTIAL | FULL | Notification centre and web push (`alerts/NotificationBell.tsx`, `webpush/`). |
| AL8 | External channels (Telegram, WhatsApp, email, webhook) | MISSING | FULL | Telegram, e-mail, WhatsApp (Meta or Twilio) and webhook with test send (`notify/`, `GET /channels`). |
| AL9 | Keyword news monitors | MISSING | FULL | Keyword monitors over news and announcements (`keywords/`, `GET /monitors`). |

**12. Macro, market internals, geopolitics**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| MA1 | Macro ticker (FX, CCPI/NCPI, rates, reserves, T-bills, oil, net foreign flow) | PARTIAL | FULL | Macro ticker: FX, inflation, rates, reserves, T-bills, Brent and net foreign flow, each with source and date (`store/market_internals.go` BuildMacroTicker). |
| MA2 | Policy rates (OPR, SDFR, SLFR, AWPR) | MISSING | FULL | From CBSL (D10). |
| MA3 | Treasury yield curve | MISSING | FULL | From CBSL secondary-market quotes (D10). |
| MA4 | World Bank annual indicators | FULL | FULL |  |
| MA5 | Market sentiment gauge (Fear and Greed) | MISSING | FULL | Composite gauge from stored internals, labelled heuristic (`GET /market/sentiment`). |
| MA6 | Market turnover chart with buy/sell and crossing layers; intraday turnover | MISSING | FULL | Daily turnover with crossing and foreign layers and intraday buckets (`internals/TurnoverPanel.tsx`). |
| MA7 | Fundamental regimes; industry P/E vs earnings growth | MISSING | FULL | Sector regimes, P/E vs earnings growth (`research/regimes.go`). |
| MA8 | Liquidity, volatility, rotation and pressure views | MISSING | FULL | Liquidity, volatility and rotation (`GET /market/internals`). |
| MA9 | Daily market statistics (foreign purchases and sales, market P/E, P/B, DY, CDS holdings) | MISSING | FULL | CSE daily market statistics (`market-stats` job, `GET /market/stats`). |
| MA10 | Sector fundamentals table | MISSING | FULL | `GET /market/sector-fundamentals`. |
| MA11 | FX, commodities and world markets board | MISSING | FULL | CBSL TT rates, FRED indices, World Bank commodities (`worldmkt/`, `GET /world/board`). |
| MA12 | Food prices and tourism arrivals | MISSING | FULL | WFP Colombo food prices and CBSL tourism and food inflation (`GET /world/food-tourism`). |
| MA13 | Economic calendar (CBSL policy dates, CPI releases, auctions) | MISSING | FULL | CBSL, DCS and PDMO release schedules with .ics (`econcal/`, `GET /macro/calendar`). |
| MA14 | Dividend yield vs T-bill spread | PARTIAL | FULL | Yields against the stored 12-month T-bill (`GET /intel/yields`). |
| MA15 | Policy and geopolitics feed with risk index | PARTIAL | FULL | Policy feed and risk index from the stored, clustered news wire, labelled heuristic (`newsintel/risk.go`, `GET /news/policy`). |
| MA16 | Shock to sector to stock scenarios | PARTIAL | FULL | Measured scenario engine (`research/scenario.go`). |
| MA17 | Sri Lanka map with trade corridors and linked tickers | PARTIAL | FULL | Registered offices and scenario ids from the engine (`GET /research/company-locations`). |
| MA18 | Trade partner visualisation | MISSING | FULL | UN Comtrade partners and HS chapters (`GET /world/trade`). |

**13. News and sentiment**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| N1 | Market news wire, by category | PARTIAL | FULL | Stored wire with categories (`newsintel/stories.go`, `desks/NewsDesk.tsx`). |
| N2 | Company news | PARTIAL | FULL | Resolver-tagged company news (P7). |
| N3 | Sentiment per story | PARTIAL | FULL | Lexicon sentiment with optional AI labels (`newsintel/sentiment.go`, `NEWS_AI_LABELS`). |
| N4 | Sentiment trend by category and industry | PARTIAL | FULL | Trend by category and sector (`newsintel/trend.go`). |
| N5 | Headline to ticker tagging | PARTIAL | FULL | Company-name aliases through the resolver (`refdata/service.go` FindMentions). |
| N6 | Story clustering and de-duplication | MISSING | FULL | `newsintel/cluster.go`. |
| N7 | User-managed RSS feeds | MISSING | FULL | User RSS feeds with validation and a private-network guard (`store/news_userfeeds.go`). |
| N8 | Audio news player | MISSING | FULL | Browser speech synthesis (`news/AudioNewsPlayer.tsx`). |
| N9 | Feed signals (velocity spike, triangulation) | MISSING | FULL | Velocity and triangulation signals (`newsintel/signals.go`). |

**14. Workspace and UX**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| U1 | Desk navigation with lazy loading | FULL | FULL | 17 desks. |
| U2 | Command palette with verbs | FULL | FULL |  |
| U3 | Universal search | PARTIAL | FULL | Stocks, sectors, all parsed shareholders, stored filings, announcements and news (`GET /search`). |
| U4 | Light and dark themes | FULL | FULL |  |
| U5 | Deep links to a stock or investor | FULL | FULL |  |
| U6 | Multi-pane layouts with symbol link groups | FULL | FULL |  |
| U7 | Pop-out windows with cross-window sync | FULL | FULL |  |
| U8 | Named saved layouts and role templates | PARTIAL | FULL | Named layouts and role templates (`GET /workspace/templates`). |
| U9 | Widget-grid dashboard | MISSING | FULL | `desks/DashboardDesk.tsx`. |
| U10 | Keyboard shortcuts beyond the palette | PARTIAL | FULL | Configurable shortcuts and overlay (`workspace/ShortcutsOverlay.tsx`). |
| U11 | Installable PWA and phone layout | MISSING | PARTIAL | Installable PWA with web push (`public/manifest.webmanifest`, `public/sw.js`); on a phone the desks stack and scroll, with no layout designed for small screens. |
| U12 | Onboarding, walkthroughs, in-app help | MISSING | FULL | `help/WelcomeTour.tsx`, `help/HelpPanel.tsx`. |
| U13 | Sinhala and Tamil UI | MISSING | PARTIAL | i18n layer with typed keys and en/si/ta catalogues (3,797 keys each), language saved per user, AI answers in the chosen language (`web/src/lib/i18n/`, `web/src/locales/`, `docs/I18N.md`). PARTIAL because the translations are machine-assisted and await native-speaker review, and some server text (errors, delivery messages) is still English. |
| U14 | Visual workflow editor | PARTIAL | FULL | Graph editor executed server-side (`workflow/engine.go`, `automation/WorkflowEditor.tsx`). |
| U15 | Report builder: company tear-sheets, market wraps | MISSING | FULL | Tear-sheet and weekly wrap as PDF (`reports/`). |
| U16 | Share to WhatsApp, X, Telegram, LinkedIn | MISSING | FULL | `share/ShareMenu.tsx`. |

**15. Platform, accounts, access**

| ID | Feature | Before | Now | Evidence |
|---|---|---|---|---|
| X1 | Sign-in | PARTIAL | FULL | Guest sessions and Google OAuth with Secure cookies (`api/auth_handlers.go`, `COOKIE_SECURE`). |
| X2 | Per-user data | PARTIAL | FULL | Holdings, watchlists, alerts and every user store are per user. |
| X3 | Access control on write routes | MISSING | FULL | Session required on write routes, per-IP rate limits (`api/access.go`, `api/ratelimit.go`). |
| X4 | Exports: table CSV, chart PNG, portfolio CSV, holder export, chat PDF | MISSING | PARTIAL | Screener CSV, statement CSV, holder export, report PDFs and chat Markdown export; no chart PNG and no chat PDF. |
| X5 | Documented open REST API | FULL | FULL |  |
| X6 | Terminal (TUI) client | PARTIAL | FULL | TUI parity with the web market core (`tui/`). |
| X7 | Open source and self-hosted in Docker | FULL | FULL |  |
| X8 | Broker ratings | MISSING | PARTIAL | Users can log broker calls they receive (`research/BrokerCallsPanel.tsx`); CSE brokers publish no public ratings feed to aggregate. |

### 8.4 Still partial or missing, and why

**Limited by what sources publish**

- **C11 Order-book depth (MISSING).** CSE shows the depth ladder only to signed-in users of its own site, and collecting it centrally for every user of a deployment would bypass that gate. Without a licensed feed or written permission from CSE there is no lawful source (`docs/PHASE4_DATA_SOURCES.md`), so the item is left out rather than scraped.
- **D2 Price history depth (PARTIAL).** CSE's chart API returns about one year of daily bars and no open price. Older history can be loaded from CSV files with `backfill candles-csv`; nothing longer is fetched.
- **X8 Broker ratings (PARTIAL).** CSE brokers do not publish ratings in a public feed. Users can keep their own log of broker calls; nothing is aggregated or invented.

**Limited by parser scope**

- **F3 Ratio library (PARTIAL).** About 48 ratios across corporate, bank and insurer sets, against Pal's ~80. More ratios need more statement lines (segment, notes, per-share details) than the statement parser reads today.
- **F5 Annual-report anatomy (PARTIAL).** The earnings-flow diagram uses parsed figures, but revenue mix and the working-capital cycle need segment and notes tables, which are not parsed.
- **I11 Diversification by revenue source (PARTIAL).** The report splits holdings by sector, by business line from each company's stated principal activities, by rupee sensitivity and by concentration. Revenue by segment is not parsed, so it is not a revenue-weighted split.

**Heuristics kept on purpose**

- **A7 Probable future events (PARTIAL).** Projections are fixed offsets from the latest disclosure and are labelled HEURISTIC. Announced dates (XD, payment, AGM, rights) come from parsed notices in the A6 calendar instead.
- **P11 Composite scores (PARTIAL).** One additive Smart Score, labelled as a heuristic tally. The safety and consistency metrics (F11) cover quality; a separate set of profit, momentum, risk and trend scores was not built.

**UI gaps**

- **P6 In-app PDF viewer (PARTIAL).** Filings open on cdn.cse.lk in a new tab; there is no viewer inside the app.
- **U11 Phone layout (PARTIAL).** The app installs as a PWA and receives web push, but on a phone the desktop panes stack and scroll; there is no layout designed for small screens.
- **X4 Exports (PARTIAL).** Screener CSV, statement CSV, holder export, report PDFs and chat Markdown exist; chart PNG and chat PDF do not.

**In progress elsewhere**

- **U13 Sinhala and Tamil UI (PARTIAL).** Merged after this re-score: every desk is translated through `t()` and the language is saved per user, but the catalogues are machine-assisted and need review by native speakers, and server error and delivery text is still English (see `docs/I18N.md`).

### 8.5 Limits of this re-score

- Statuses come from code reading, the route table, the test suites (backend tests pass with and without a test database) and SQL on the seed database. The seed predates the cash-flow parser version, so F12 data appears only after the nightly filings job re-reads stored filings.
- Not exercised end to end here: the Google OAuth round trip, real LLM calls, delivery through Telegram, e-mail, WhatsApp and web push, and broker imports against live files from every broker (PF4 is tested on representative sample files in `portfolio/testdata`).
- Pal and Fincept were not re-checked; their columns are as recorded on 2026-12-04.
