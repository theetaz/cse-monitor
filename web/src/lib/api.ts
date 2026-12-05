import { apiErrorMessage, apiFetch, resetSession, type SessionInfo } from "@/lib/session";

export interface IndexQuote {
  value: number;
  high: number;
  low: number;
  change: number;
  pct: number;
  timestamp: number;
}

export interface MarketBreadth {
  advancers: number;
  decliners: number;
  unchanged: number;
  total: number;
}

export interface FXRate {
  pair: string;
  rate: number;
  date: string;
  source: string;
  sourceUrl?: string;
  /** True only when the rate was read from cbsl.gov.lk. */
  official: boolean;
}

export interface ChartPoint {
  t: number;
  date: string;
  p: number;
  h?: number;
  l?: number;
  q?: number;
  /** Session open; absent when CSE did not publish one (all history before the live session). */
  o?: number;
}

/** Provenance of a chart series returned by the explorer and profile endpoints. */
export interface ChartMeta {
  source: "stored_candles" | "cse_live" | "cse_intraday" | string;
  bars: number;
  from?: string;
  to?: string;
  /** Every bar carries a real open price. */
  openAvailable: boolean;
  /** Intraday ticks thinned for display (daily bars are never thinned). */
  downsampled: boolean;
  note?: string;
}

export interface MarketOverview {
  capturedAt: string;
  marketStatus: string;
  isOpen: boolean;
  turnover: number;
  shareVolume: number;
  trades: number;
  tradeDateMs: number;
  aspi: IndexQuote;
  snp: IndexQuote;
  aspiChart: ChartPoint[];
  breadth: MarketBreadth;
  fxUsd?: FXRate;
}

export interface StockQuote {
  id: number;
  symbol: string;
  shortSymbol: string;
  name: string;
  sector?: string;
  price: number;
  prevClose: number;
  open: number;
  high: number;
  low: number;
  change: number;
  pct: number;
  volume: number;
  trades: number;
  turnover: number;
  marketCap: number;
  /** Negotiated (crossing) quantity only; excludes on-board volume. */
  crossingVolume: number;
  crossingTrades: number;
  crossingValue?: number;
  crossingValueSource?: "detailedTrades" | "lastPriceEstimate";
  lastTradedTime: number;
  logoUrl?: string;
  rsi14?: number;
  sma50DiffPct?: number;
  return1M?: number;
  return1Y?: number;
  sparkline90d?: number[];
  epsTtm?: number;
  navPerShare?: number;
  pe?: number;
  pb?: number;
  dividendYield?: number;
  /** Reference data: "cse_company_profile" (official) or "heuristic_fallback". */
  sectorSource?: string;
  shareClass?: string;
  board?: string;
  /** Trailing-twelve-month dividend per share (LKR) behind dividendYield. */
  dpsTtm?: number;
  dividendYieldAsOf?: string;
  dividendYieldBasis?: string;
  /** How P/E and P/B were computed (TTM EPS / NAV per share from parsed filings). */
  peBasis?: string;
  pbBasis?: string;
  fundamentalsUnverified?: boolean;
}

/** Hover text explaining a dividend yield figure, or undefined when there is none. */
export function dividendYieldTitle(s: Pick<StockQuote, "dpsTtm" | "dividendYieldAsOf" | "dividendYieldBasis">): string | undefined {
  if (s.dpsTtm === undefined) return undefined;
  return `TTM DPS LKR ${s.dpsTtm.toFixed(2)} as of ${s.dividendYieldAsOf ?? "n/a"}. ${s.dividendYieldBasis ?? ""}`.trim();
}

export interface CalendarEvent {
  id: number;
  announcementId?: number;
  date: string;
  dateIso: string;
  eventType: "dividend" | "agm" | "rights" | "filing" | "disclosure";
  category: string;
  company: string;
  symbol?: string;
  title?: string;
  pdfUrl?: string;
}

export interface SectorQuote {
  sectorId: number;
  symbol: string;
  name: string;
  indexName: string;
  value: number;
  change: number;
  pct: number;
  prevClose: number;
  turnover: number;
  volume: number;
  trades: number;
}

export interface Announcement {
  id: number;
  announcementId: number;
  date: string;
  dateIso: string;
  timestamp: number;
  category: string;
  company: string;
  symbol?: string;
  /** Set when the symbol was resolved from the company name. */
  symbolSource?: string;
  remarks?: string;
}

export interface AnnouncementDetail {
  id: number;
  type: string;
  date: string;
  remarks: string;
  recordDate?: string;
  xdDate?: string;
  paymentDate?: string;
  agmDate?: string;
}

export interface FinancialReport {
  id: number;
  type: "annual" | "quarterly" | "filing";
  title: string;
  company?: string;
  symbol?: string;
  uploadedDate: string;
  dateIso?: string;
  pdfUrl: string;
}

export interface NewsItem {
  title: string;
  link: string;
  source: string;
  category?: string;
  date: string;
  dateIso: string;
  summary?: string;
  sourceId?: string;
  publishedAt?: string;
}

export interface Director {
  name: string;
  role?: string;
}

export interface CompanyDetail {
  id: number;
  securityId: number;
  symbol: string;
  name: string;
  isin?: string;
  issueDate?: string;
  quantityIssued: number;
  price: number;
  prevClose: number;
  change: number;
  pct: number;
  high: number;
  low: number;
  wtdHigh: number;
  wtdLow: number;
  mtdHigh: number;
  mtdLow: number;
  ytdHigh: number;
  ytdLow: number;
  p12High: number;
  p12Low: number;
  allHigh: number;
  allLow: number;
  todayVolume: number;
  todayTurnover: number;
  todayTrades: number;
  marketCap: number;
  marketCapPct: number;
  betaAspi: number;
  betaSl20: number;
  businessSummary?: string;
  directors?: Director[];
}

export interface TechnicalSummary {
  rsi14: number;
  rsiLabel: string;
  sma20: number;
  sma50: number;
  sma50DiffPct: number;
  macd: number;
  macdSignal: number;
  macdHist: number;
  macdBias: string;
  atr14Pct: number;
  return1W: number;
  return1M: number;
  return3M: number;
  return1Y: number;
  volumeRatio: number;
  turnoverMedian: number;
  sparkline90d?: number[];
  asOfDate?: string;
  bars?: number;
  /** JSON field names without enough history; show them as n/a. */
  unavailable?: string[];
}

export interface CorrelatedEvent {
  id: string;
  dateIso: string;
  t: number;
  price: number;
  movePct: number;
  kind: "spike" | "drop" | "dividend" | "filing" | "news";
  headline: string;
  explanation: string;
  announcements?: Announcement[];
  news?: NewsItem[];
}

export interface StockExplorerPayload {
  symbol: string;
  period: string;
  quote?: StockQuote;
  detail?: CompanyDetail;
  chart: ChartPoint[];
  chartMeta?: ChartMeta;
  /** Stored daily ASPI closes over the chart's dates (daily periods only). */
  benchmark?: ChartPoint[];
  benchmarkLabel?: string;
  technicals?: TechnicalSummary;
  events: CorrelatedEvent[];
  announcements: Announcement[];
  financials: FinancialReport[];
  news: NewsItem[];
  capturedAt: string;
}

export interface MacroPoint {
  year: string;
  value: number;
}

export interface MacroIndicator {
  id: string;
  name: string;
  unit: string;
  source: string;
  latestValue: number;
  latestYear: string;
  prevValue: number;
  delta: number;
  plainNote: string;
  series: MacroPoint[];
}

export interface EconomicsPayload {
  country: string;
  capturedAt: string;
  usdToLkr: number;
  fxDate: string;
  fxSource?: string;
  fxOfficial?: boolean;
  indicators: MacroIndicator[];
}

export interface GeoEvent {
  title: string;
  link: string;
  source: string;
  dateIso: string;
  theme: string;
  tone: "Risk-Off" | "Neutral" | "Constructive";
  toneScore: number;
  sectors: string[];
}

export interface ImpactStock {
  symbol: string;
  short: string;
  name: string;
  direction: "positive" | "negative" | "mixed" | "unmeasured";
  reason: string;
  price: number;
  pct: number;
  /** Modelled return (%) from the scenario engine; null when not measured. */
  impact?: number | null;
  lowConfidence?: boolean;
}

export interface ImpactSector {
  name: string;
  direction: "positive" | "negative" | "mixed" | "unmeasured";
  mechanism: string;
  livePct: number;
  code?: string;
  impact?: number | null;
  lowConfidence?: boolean;
}

export interface ShockScenario {
  id: string;
  title: string;
  category: string;
  severity: "high" | "medium";
  summary: string;
  macroChannels: string[];
  sectors: ImpactSector[];
  stocks: ImpactStock[];
  /** Scenario engine output: shocks applied, modelled ASPI move, caveats. */
  shocks?: string[];
  aspiImpact?: number | null;
  notes?: string[];
  note?: string;
  basis?: string;
}

export interface GeopoliticsPayload {
  capturedAt: string;
  riskIndex: number;
  riskLabel: string;
  activeTheme: string;
  headlineSummary: string;
  events: GeoEvent[];
  scenarios: ShockScenario[];
}

export interface BacktestRequest {
  symbol: string;
  strategy: "sma_crossover" | "rsi_mean_reversion" | "buy_and_hold";
  initialCapital: number;
  feePct: number;
  fastPeriod?: number;
  slowPeriod?: number;
  /** Lookback in calendar days of daily bars (default 365). */
  days?: number;
}

export interface BacktestPoint {
  date: string;
  price: number;
  equity: number;
  benchmark: number;
}

export interface BacktestTrade {
  date: string;
  side: "BUY" | "SELL";
  price: number;
  shares: number;
  value: number;
  reason: string;
  pnlPct?: number;
}

export interface BacktestResult {
  symbol: string;
  strategy: string;
  barsTested: number;
  initialCapital: number;
  finalEquity: number;
  totalReturnPct: number;
  benchmarkReturnPct: number;
  maxDrawdownPct: number;
  winRatePct: number;
  tradeCount: number;
  feePct: number;
  equityCurve: BacktestPoint[];
  trades: BacktestTrade[];
  dataSource?: string;
  fromDate?: string;
  toDate?: string;
}

export interface HealthInfo {
  status: string;
  marketStatus: string;
  isOpen: boolean;
  stockCount: number;
  sectorCount: number;
  database: string;
  redis?: string;
  storedCandles?: number;
  storedSnapshots?: number;
  alertCount?: number;
}

export interface HoldingRecord {
  id: number;
  symbol: string;
  shares: number;
  avgCost: number;
  note?: string;
  createdAt: string;
}

export interface PriceAlertRecord {
  id: number;
  symbol: string;
  condition: "above" | "below";
  targetPrice: number;
  note?: string;
  webhookUrl?: string;
  /** Outcome of the last webhook delivery attempt, e.g. "delivered (HTTP 204, attempt 1)". */
  webhookStatus?: string;
  triggerMsg?: string;
  triggered: boolean;
  triggeredAt?: string;
  createdAt: string;
}

export interface FundamentalRecord {
  symbol: string;
  periodLabel: string;
  revenueLkr?: number;
  netProfitLkr?: number;
  epsTtm?: number;
  navPerShare?: number;
  roePct?: number;
  dividendPerShare?: number;
  summary: string;
  sourcePdfUrl: string;
  updatedAt: string;
}

export interface PDFAnalysisResult {
  record: FundamentalRecord;
  pagesRead: number;
  usedLlm: boolean;
  textExcerpt: string;
}

export interface AIChatResponse {
  usedLlm: boolean;
  llmConfigured?: boolean;
  model?: string;
  reply: string;
  reason?: string;
}

export async function fetchJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await apiFetch(url, init);
  if (!res.ok) {
    throw new Error(await apiErrorMessage(res));
  }
  return res.json() as Promise<T>;
}

export const api = {
  health: () => fetchJSON<HealthInfo>("/api/v1/health"),
  overview: () => fetchJSON<MarketOverview>("/api/v1/market/overview"),
  stocks: () => fetchJSON<{ count: number; stocks: StockQuote[] }>("/api/v1/market/stocks"),
  sectors: () => fetchJSON<{ count: number; sectors: SectorQuote[] }>("/api/v1/market/sectors"),
  wireAnnouncements: () =>
    fetchJSON<{ announcements: Announcement[]; financials: FinancialReport[] }>("/api/v1/wire/announcements"),
  wireNews: () => fetchJSON<{ news: NewsItem[]; sources?: NewsSourceStatus[] }>("/api/v1/wire/news"),
  calendar: () => fetchJSON<{ count: number; events: CalendarEvent[] }>("/api/v1/wire/calendar"),
  geopolitics: () => fetchJSON<GeopoliticsPayload>("/api/v1/intel/geopolitics"),
  economics: () => fetchJSON<EconomicsPayload>("/api/v1/intel/economics"),
  watchlist: () => fetchJSON<{ symbols: string[] }>("/api/v1/watchlist"),
  addWatchlist: (symbol: string) =>
    fetchJSON<{ symbol: string }>("/api/v1/watchlist", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ symbol }),
    }),
  removeWatchlist: async (symbol: string) => {
    const res = await apiFetch(`/api/v1/watchlist/${encodeURIComponent(symbol)}`, { method: "DELETE" });
    if (!res.ok) throw new Error(`DELETE watchlist ${res.status}`);
  },
  portfolio: () => fetchJSON<{ holdings: HoldingRecord[] }>("/api/v1/portfolio"),
  addHolding: (body: { symbol: string; shares: number; avgCost: number; note?: string }) =>
    fetchJSON<HoldingRecord>("/api/v1/portfolio", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  deleteHolding: async (id: number) => {
    const res = await apiFetch(`/api/v1/portfolio/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(`DELETE portfolio ${res.status}`);
  },
  alerts: () => fetchJSON<{ alerts: PriceAlertRecord[] }>("/api/v1/alerts"),
  addAlert: (body: {
    symbol: string;
    condition: "above" | "below";
    targetPrice: number;
    note?: string;
    webhookUrl?: string;
  }) =>
    fetchJSON<PriceAlertRecord>("/api/v1/alerts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  deleteAlert: async (id: number) => {
    const res = await apiFetch(`/api/v1/alerts/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(`DELETE alert ${res.status}`);
  },
  backtest: async (req: BacktestRequest): Promise<BacktestResult> => {
    const res = await apiFetch("/api/v1/backtest", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    });
    if (!res.ok) throw new Error(`Backtest ${res.status}: ${await res.text()}`);
    return res.json() as Promise<BacktestResult>;
  },
  explorer: (symbol: string, period: string) =>
    fetchJSON<StockExplorerPayload>(
      `/api/v1/stocks/${encodeURIComponent(symbol)}/explorer?period=${encodeURIComponent(period)}`
    ),
  fundamentals: (symbol: string) =>
    fetchJSON<{ symbol: string; fundamentals: FundamentalRecord[] }>(
      `/api/v1/stocks/${encodeURIComponent(symbol)}/fundamentals`
    ),
  syncFundamentals: (limit = 25) =>
    fetchJSON<{ status: string; limit: number }>(`/api/v1/fundamentals/sync?limit=${limit}`, {
      method: "POST",
    }),
  importCandlesCsv: async (symbol: string, csvText: string) =>
    fetchJSON<{ symbol: string; imported: number }>(
      `/api/v1/candles/import?symbol=${encodeURIComponent(symbol)}`,
      {
        method: "POST",
        headers: { "Content-Type": "text/csv" },
        body: csvText,
      }
    ),
  analyzePdf: (
    symbol: string,
    body: { title: string; pdfUrl: string; llm?: { baseUrl: string; model: string; apiKey: string } }
  ) =>
    fetchJSON<PDFAnalysisResult>(`/api/v1/stocks/${encodeURIComponent(symbol)}/analyze-pdf`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  aiChat: (body: {
    persona: string;
    symbol: string;
    prompt: string;
    llm?: { baseUrl: string; model: string; apiKey: string };
  }) =>
    fetchJSON<AIChatResponse>("/api/v1/ai/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  announcementDetail: (id: number) => fetchJSON<AnnouncementDetail>(`/api/v1/announcements/${id}`),
  stockProfile: (symbol: string, period = "1Y") =>
    fetchJSON<StockProfilePayload>(
      `/api/v1/stocks/${encodeURIComponent(symbol)}/profile?period=${encodeURIComponent(period)}`
    ),
  parseCompanyFilings: (symbol: string, limit = 4) =>
    fetchJSON<{ symbol: string; parsedDocs: number; shareholders: number }>(
      `/api/v1/stocks/${encodeURIComponent(symbol)}/parse-filings?limit=${limit}`,
      { method: "POST" }
    ),
  stockSummary: (symbol: string, llm?: { baseUrl: string; model: string; apiKey: string }) =>
    fetchJSON<ExecutiveBrief>(`/api/v1/stocks/${encodeURIComponent(symbol)}/summary`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ llm }),
    }),
  marketInsights: () => fetchJSON<MarketInsightsPayload>("/api/v1/insights/market"),
  searchShareholders: (q: string, limit = 60) =>
    fetchJSON<{ query: string; count: number; results: ShareholderRecord[] }>(
      `/api/v1/insights/shareholders?q=${encodeURIComponent(q)}&limit=${limit}`
    ),
  screenerSections: () =>
    fetchJSON<{ sections: ScreenerSection[] }>("/api/v1/screener/sections"),
  createScreenerSection: (body: {
    name: string;
    description?: string;
    filters: ScreenerFilterSpec;
    sortBy?: string;
    sortDir?: "asc" | "desc";
  }) =>
    fetchJSON<ScreenerSection>("/api/v1/screener/sections", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  deleteScreenerSection: (id: number) =>
    fetchJSON<{ deleted: number }>(`/api/v1/screener/sections/${id}`, { method: "DELETE" }),
  portfolioHistory: (account: "real" | "paper" = "real", days = 400) =>
    fetchJSON<{
      account: string;
      days: number;
      syntheticStatic: boolean;
      series: PortfolioHistoryPoint[];
    }>(`/api/v1/portfolio/history?account=${account}&days=${days}`),
  portfolioTransactions: (account: "real" | "paper" = "real") =>
    fetchJSON<{ transactions: PortfolioTransaction[] }>(
      `/api/v1/portfolio/transactions?account=${account}`
    ),
  importATrad: (csvText: string) =>
    fetchJSON<{
      importedTransactions: number;
      duplicateTransactions?: number;
      syncedHoldings: number;
      skippedRows?: number;
    }>(
      "/api/v1/portfolio/import-atrad",
      {
        method: "POST",
        headers: { "Content-Type": "text/plain" },
        body: csvText,
      }
    ),
  paperSummary: () => fetchJSON<PaperSummaryPayload>("/api/v1/paper/summary"),
  placePaperOrder: (body: {
    symbol: string;
    side: "BUY" | "SELL";
    shares: number;
    limitPrice?: number;
    note?: string;
  }) =>
    fetchJSON<PortfolioTransaction>("/api/v1/paper/orders", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  resetPaperAccount: (initialCash = 1_000_000) =>
    fetchJSON<PaperAccount>("/api/v1/paper/reset", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ initialCash }),
    }),
  eventPredictions: () =>
    fetchJSON<{ generatedAt: string; count: number; predictions: PredictedEvent[] }>(
      "/api/v1/wire/predictions"
    ),
  cbslYields: () => fetchJSON<CBSLYieldsPayload>("/api/v1/intel/yields"),
  workflows: () => fetchJSON<{ workflows: SavedWorkflow[] }>("/api/v1/workflows"),
  saveWorkflow: (body: {
    id?: number;
    name: string;
    description?: string;
    graph: Record<string, unknown>;
  }) =>
    fetchJSON<SavedWorkflow>("/api/v1/workflows", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  deleteWorkflow: (id: number) =>
    fetchJSON<{ deleted: number }>(`/api/v1/workflows/${id}`, { method: "DELETE" }),
  authMe: () => fetchJSON<AuthMePayload>("/api/v1/auth/me"),
  logout: async () => {
    const out = await fetchJSON<{ loggedOut: boolean }>("/api/v1/auth/logout", { method: "POST" });
    resetSession();
    return out;
  },
  universalSearch: (q: string) =>
    fetchJSON<UniversalSearchPayload>(`/api/v1/search?q=${encodeURIComponent(q)}`),
  investorLeaderboard: (limit = 80) =>
    fetchJSON<{ companiesIndexed: number; count: number; investors: InvestorSummary[] }>(
      `/api/v1/investors/leaderboard?limit=${limit}`
    ),
  investorProfile: (name: string) =>
    fetchJSON<InvestorProfilePayload>(
      `/api/v1/investors/profile?name=${encodeURIComponent(name)}`
    ),
  crawlInvestors: (limit = 25) =>
    fetchJSON<{ status: string; limit: number }>(`/api/v1/investors/crawl?limit=${limit}`, {
      method: "POST",
    }),
  contextText: async (format: "md" | "json", symbol?: string): Promise<string> => {
    const params = new URLSearchParams({ format });
    if (symbol) params.set("symbol", symbol);
    const res = await fetch(`/api/v1/context?${params.toString()}`);
    if (!res.ok) throw new Error(`Context ${res.status}`);
    if (format === "json") {
      return JSON.stringify(await res.json(), null, 2);
    }
    return res.text();
  },
};

export interface ProfileKPIs {
  eps?: number;
  pe?: number;
  nav?: number;
  pb?: number;
  roe?: number;
  dy?: number;
  note: string;
  /** Provenance of the filing-derived values (absent when a value is unavailable). */
  epsBasis?: string;
  peBasis?: string;
  navBasis?: string;
  pbBasis?: string;
  roeBasis?: string;
  epsPeriodEnd?: string;
  navAsOf?: string;
  entity?: string;
  unverified?: boolean;
  reasons?: string[];
  sources?: string[];
}

export interface ProfileDocument {
  id: number;
  docType: "quarterly" | "annual" | "other";
  title: string;
  filingDate: string;
  uploadedDate: string;
  pdfUrl: string;
  parsed: boolean;
  status?: FilingStatus;
  statusReason?: string;
  periodEnd?: string;
  revenueLkr?: number;
  grossProfitLkr?: number;
  pbtLkr?: number;
  netProfitLkr?: number;
  gpMarginPct?: number;
  npMarginPct?: number;
  eps?: number;
  nav?: number;
  roePct?: number;
  revYoyPct?: number;
  pbtYoyPct?: number;
  npYoyPct?: number;
  epsYoyPct?: number;
}

export type FilingStatus =
  | "ok"
  | "needs_review"
  | "rejected"
  | "unsupported"
  | "no_text"
  | "failed"
  | "missing";

/** One parsed filing: current-period figures of the reporting entity (see backend store.FinancialRow). */
export interface QuarterlyFinancial {
  symbol: string;
  pdfUrl: string;
  docType: string;
  title: string;
  filingDate: string;
  uploadedDate: string;
  periodEnd?: string;
  months?: number;
  entity?: "group" | "company";
  layout?: "corporate" | "bank" | "insurance";
  status?: FilingStatus;
  statusReason?: string;
  revenueLabel?: string;
  flags?: string[];
  revenueLkr?: number;
  grossProfitLkr?: number;
  pbtLkr?: number;
  netProfitLkr?: number;
  gpMarginPct?: number;
  npMarginPct?: number;
  eps?: number;
  nav?: number;
  roePct?: number;
  revYoyPct?: number;
  pbtYoyPct?: number;
  npYoyPct?: number;
  epsYoyPct?: number;
  summaryText?: string;
  parsedAt?: string;
}

export interface ShareholderRecord {
  symbol: string;
  asOfLabel?: string;
  rank: number;
  shareholderName: string;
  shares: number;
  pctHolding: number;
  sourcePdfUrl?: string;
  updatedAt: string;
  holderKey?: string;
  holderType?: string;
  asOfDate?: string;
  status?: "ok" | "needs_review";
}

export interface StockSignal {
  category: "TECHNICAL" | "VALUATION" | "LIQUIDITY" | "CATALYST" | string;
  name: string;
  value: string;
  status: "BULLISH" | "NEUTRAL" | "BEARISH" | string;
  detail: string;
}

export interface EnrichedAnnouncement extends Announcement {
  tag: string;
  tone: "emerald" | "amber" | "sky" | "rose" | "slate" | string;
  importance: number;
}

export interface PeerComparison {
  sector: string;
  peerCount: number;
  sectorMedianPe?: number;
  sectorMedianPb?: number;
  sectorMedianDy?: number;
  sectorMedian1Y?: number;
  peers: StockQuote[];
}

export interface ExecutiveBrief {
  headline: string;
  overview: string;
  financials: string;
  valuation: string;
  catalysts: string[];
  risks: string[];
  usedLlm: boolean;
  generatedAt: string;
}

export interface ScoredNewsItem extends NewsItem {
  sentiment: "POSITIVE" | "NEUTRAL" | "NEGATIVE" | string;
  sentimentScore: number;
  matchedSymbols?: string[];
}

export interface StockProfilePayload {
  symbol: string;
  quote: StockQuote;
  company?: CompanyDetail;
  technicals?: TechnicalSummary;
  kpis: ProfileKPIs;
  smartScore: number;
  smartLabel: string;
  turnoverSurge?: number;
  brief: ExecutiveBrief;
  documents: ProfileDocument[];
  financials: QuarterlyFinancial[];
  signals: StockSignal[];
  shareholders: ShareholderRecord[];
  shareholdersAsOf?: string;
  shareholderPeriods?: string[];
  peers: PeerComparison;
  announcements: EnrichedAnnouncement[];
  news: ScoredNewsItem[];
  events: CorrelatedEvent[];
  chart: ChartPoint[];
  chartMeta?: ChartMeta;
  benchmark?: ChartPoint[];
  benchmarkLabel?: string;
}

export interface CrossingRecord {
  tradeDate: string;
  symbol: string;
  name: string;
  sector?: string;
  price: number;
  crossingVolume: number;
  crossingTrades: number;
  crossingValue: number;
  valueSource?: "detailedTrades" | "lastPriceEstimate" | "";
  capturedAt: string;
}

export interface TurnoverSurgeItem {
  symbol: string;
  shortSymbol: string;
  name: string;
  sector?: string;
  price: number;
  pct: number;
  turnover: number;
  avgTurnover20: number;
  surgeRatio: number;
}

export interface SmartRankedStock extends StockQuote {
  smartScore: number;
  smartLabel: string;
  turnoverSurge?: number;
  factors?: string[];
}

export interface MarketInsightsPayload {
  updatedAt: string;
  crossings: CrossingRecord[];
  turnoverSurge: TurnoverSurgeItem[];
  smartLeaders: SmartRankedStock[];
  mediaFeed: ScoredNewsItem[];
  sentimentDist: {
    positive: number;
    neutral: number;
    negative: number;
  };
}

export interface ScreenerFilterSpec {
  sector?: string;
  maxPe?: number;
  maxPb?: number;
  minDy?: number;
  minRsi?: number;
  maxRsi?: number;
  minRet1Y?: number;
  minTurnoverM?: number;
  crossingsOnly?: boolean;
  query?: string;
}

export interface ScreenerSection {
  id: number;
  userId: string;
  name: string;
  description?: string;
  filters: ScreenerFilterSpec;
  sortBy: string;
  sortDir: "asc" | "desc";
  createdAt: string;
  updatedAt: string;
}

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  avatarUrl?: string;
}

export interface AuthMePayload {
  authenticated: boolean;
  googleEnabled: boolean;
  user: AuthUser | null;
  /** Guest or Google session; "authenticated" refers to Google sign-in only. */
  session?: SessionInfo;
  perUserData?: boolean;
}

export interface UniversalSearchPayload {
  query: string;
  stocks: StockQuote[];
  sectors: SectorQuote[];
  shareholders: ShareholderRecord[];
  announcements: Announcement[];
  filings: FinancialReport[];
  news: NewsItem[];
}

export interface InvestorHolding {
  symbol: string;
  shortSymbol: string;
  companyName: string;
  sector?: string;
  rank: number;
  shares: number;
  pctHolding: number;
  price: number;
  dayChangePct: number;
  return1Y?: number;
  dividendYield?: number;
  positionValueLkr: number;
  todayPnlLkr: number;
  estDividendLkr: number;
  weightPct: number;
  asOfLabel?: string;
}

export interface InvestorSectorSlice {
  sector: string;
  valueLkr: number;
  weightPct: number;
  count: number;
}

export interface InvestorWealthPoint {
  date: string;
  valueLkr: number;
  returnPct: number;
}

export interface CoInvestorLink {
  name: string;
  investorType: string;
  sharedSymbols: string[];
  sharedCount: number;
  totalWealthLkr: number;
}

export interface InvestorSummary {
  name: string;
  investorType: string;
  totalWealthLkr: number;
  todayPnlLkr: number;
  todayPnlPct: number;
  estAnnualDividendLkr: number;
  companyCount: number;
  topSymbol: string;
  topSector: string;
  symbols: string[];
}

export interface InvestorProfilePayload {
  name: string;
  investorType: string;
  totalWealthLkr: number;
  todayPnlLkr: number;
  todayPnlPct: number;
  growth1YPct?: number;
  estAnnualDividendLkr: number;
  companyCount: number;
  avgStakePct: number;
  holdings: InvestorHolding[];
  sectorAllocation: InvestorSectorSlice[];
  wealthHistory: InvestorWealthPoint[];
  coInvestors: CoInvestorLink[];
  updatedAt: string;
}

export interface PortfolioHistoryPoint {
  date: string;
  equityValue: number;
  cashValue: number;
  totalValue: number;
  costBasis: number;
  returnPct: number;
}

export interface PortfolioTransaction {
  id: number;
  userId: string;
  accountType: "real" | "paper";
  tradeDate: string;
  symbol: string;
  side: "BUY" | "SELL";
  shares: number;
  price: number;
  feesLkr: number;
  source: "manual" | "atrad" | "paper";
  note?: string;
  createdAt: string;
}

export interface PaperAccount {
  userId: string;
  cashLkr: number;
  initialCashLkr: number;
  updatedAt: string;
}

export interface PaperPosition {
  symbol: string;
  name: string;
  sector?: string;
  shares: number;
  avgCost: number;
  lastPrice: number;
  marketValue: number;
  costBasis: number;
  unrealizedPnl: number;
  unrealizedPct: number;
}

export interface PaperSummaryPayload {
  account: PaperAccount;
  equityValue: number;
  totalValue: number;
  totalRetPct: number;
  realizedPnl: number;
  unrealizedPnl: number;
  totalFees: number;
  feeRatePct: number;
  positions: PaperPosition[];
  orders: PortfolioTransaction[];
}

export interface PredictedEvent {
  symbol: string;
  company: string;
  eventType: "earnings" | "dividend" | "agm" | string;
  predictedDate: string;
  daysAway: number;
  /** Always "HEURISTIC": dates are a fixed cadence from the last disclosure. */
  confidence: "HEURISTIC" | string;
  basis: string;
}

export interface MacroObservation {
  seriesId: string;
  label: string;
  value: number;
  unit: string;
  asOf: string;
  asOfBasis: string;
  source: string;
  sourceUrl: string;
}

export interface YieldCurvePoint {
  tenor: string;
  instrument: "T-Bill" | "T-Bond" | string;
  series: string;
  days: number;
  maturityDate?: string;
  yieldPct: number;
  buyYieldPct: number;
  sellYieldPct: number;
  prevPct: number | null;
  changeBps: number | null;
}

export interface CBSLYieldsPayload {
  available: boolean;
  reason?: string;
  asOf: string;
  prevAsOf?: string;
  market: string;
  source: string;
  sourceUrl?: string;
  basis: string;
  policyRates: {
    oprPct: number | null;
    sdfrPct: number | null;
    slfrPct: number | null;
    srrPct: number | null;
    awprPct: number | null;
    observations: MacroObservation[];
  };
  riskFree364DPct: number | null;
  riskFreeBasis?: string;
  curve: YieldCurvePoint[];
  equitySpreads: {
    symbol: string;
    name: string;
    sector?: string;
    price: number;
    dividendYield: number;
    dpsTtm?: number;
    yieldAsOf?: string;
    yieldBasis?: string;
    spreadPct: number | null;
  }[];
  spreadCoverage: { withDividendYield: number; total: number };
  lastSyncAt?: string;
  errors?: string[];
}

export interface NewsSourceStatus {
  id: string;
  name: string;
  url: string;
  ok: boolean;
  lastError?: string;
  lastAttempt: string;
  lastSuccess?: string;
  items: number;
  stale: boolean;
  failures: number;
}

export interface SavedWorkflow {
  id: number;
  userId: string;
  name: string;
  description?: string;
  graph: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
}

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  avatarUrl?: string;
}

export interface AuthMePayload {
  authenticated: boolean;
  googleEnabled: boolean;
  user: AuthUser | null;
}

export interface UniversalSearchPayload {
  query: string;
  stocks: StockQuote[];
  sectors: SectorQuote[];
  shareholders: ShareholderRecord[];
  announcements: Announcement[];
  filings: FinancialReport[];
  news: NewsItem[];
}

export interface InvestorHolding {
  symbol: string;
  shortSymbol: string;
  companyName: string;
  sector?: string;
  rank: number;
  shares: number;
  pctHolding: number;
  price: number;
  dayChangePct: number;
  return1Y?: number;
  dividendYield?: number;
  positionValueLkr: number;
  todayPnlLkr: number;
  estDividendLkr: number;
  weightPct: number;
  asOfLabel?: string;
}

export interface InvestorSectorSlice {
  sector: string;
  valueLkr: number;
  weightPct: number;
  count: number;
}

export interface InvestorWealthPoint {
  date: string;
  valueLkr: number;
  returnPct: number;
}

export interface CoInvestorLink {
  name: string;
  investorType: string;
  sharedSymbols: string[];
  sharedCount: number;
  totalWealthLkr: number;
}

export interface InvestorSummary {
  name: string;
  investorType: string;
  totalWealthLkr: number;
  todayPnlLkr: number;
  todayPnlPct: number;
  estAnnualDividendLkr: number;
  companyCount: number;
  topSymbol: string;
  topSector: string;
  symbols: string[];
}

export interface InvestorProfilePayload {
  name: string;
  investorType: string;
  totalWealthLkr: number;
  todayPnlLkr: number;
  todayPnlPct: number;
  growth1YPct?: number;
  estAnnualDividendLkr: number;
  companyCount: number;
  avgStakePct: number;
  holdings: InvestorHolding[];
  sectorAllocation: InvestorSectorSlice[];
  wealthHistory: InvestorWealthPoint[];
  coInvestors: CoInvestorLink[];
  updatedAt: string;
}
