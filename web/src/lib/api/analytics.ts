// Phase 3 analytics: ownership graph and investor ranking, watchlist
// analytics, the honest backtest and resting paper orders
// (backend: internal/api/analytics_handlers.go).
import { fetchJSON } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

// ---- ownership graph ----

export type GraphNodeKind = "company" | "holder" | "director";

export interface GraphNode {
  id: string;
  kind: GraphNodeKind;
  label: string;
  symbol?: string;
  name?: string;
  sector?: string;
  category?: string;
  foreign?: boolean;
  valueLkr: number;
  companies?: number;
  holders?: number;
  directors?: number;
  isDirector?: boolean;
  personKey?: string;
  degree: number;
  depth: number;
  hidden: number;
}

export interface GraphEdge {
  id: string;
  source: string;
  target: string;
  kind: "holds" | "director";
  pct?: number;
  shares?: number;
  valueLkr?: number;
  rank?: number;
  role?: string;
  via?: string;
  asOf?: string;
}

export interface GraphView {
  focus?: string;
  nodes: GraphNode[];
  edges: GraphEdge[];
  truncated: boolean;
  pruned: number;
}

export interface GraphRelated {
  id: string;
  label: string;
  kind: GraphNodeKind;
  shared: number;
  via: string[];
}

export interface GraphResponse {
  basis: string;
  notes: string[];
  stats: Record<string, number>;
  view: GraphView;
  related?: GraphRelated[];
  hubs?: string[];
}

export interface GraphParams {
  focus?: string; // "company:JKH" | "holder:<key>" | "director:<key>" | a node id ("c:..", "h:..", "d:..")
  depth?: number;
  maxNodes?: number;
  perNode?: number;
  minPct?: number;
  categories?: string[];
  directors?: boolean;
  holders?: boolean;
  hubs?: number;
}

export interface Interlock {
  id: string;
  name: string;
  personKey: string;
  companies: string[];
  isHolder: boolean;
  holderName?: string;
}

/** Turns a node id ("c:JKH.N0000") into the focus parameter. */
export function focusParam(id: string): string {
  const [k, ...rest] = id.split(":");
  const v = rest.join(":");
  return k === "c" ? `company:${v}` : k === "h" ? `holder:${v}` : k === "d" ? `director:${v}` : id;
}

// ---- leaderboard ----

export type LeaderboardSort = "value" | "companies" | "qoq" | "qoqDown" | "qoqPct" | "today";

export interface LeaderboardEntry {
  rank: number;
  name: string;
  key: string;
  investorType: string;
  category: string;
  foreign: boolean;
  totalWealthLkr: number;
  todayPnlLkr: number;
  todayPnlPct: number;
  estAnnualDividendLkr: number;
  companyCount: number;
  topSymbol: string;
  topSector: string;
  symbols: string[];
  qoqChangeLkr: number | null;
  qoqChangePct: number | null;
  qoqCompared: number;
  entered: number;
  exited: number;
  enteredLkr: number;
  exitedLkr: number;
  increased: number;
  decreased: number;
  asOfOldest?: string;
  asOfNewest?: string;
}

export interface LeaderboardResponse {
  companiesIndexed: number;
  count: number;
  total: number;
  sort: LeaderboardSort;
  categories: Record<string, number>;
  valueBasis: string;
  qoqBasis: string;
  investors: LeaderboardEntry[];
}

// ---- backtest ----

export type BacktestStrategy = "sma_crossover" | "rsi_mean_reversion" | "buy_and_hold";

export interface HonestBacktestRequest {
  symbol: string;
  strategy: BacktestStrategy;
  initialCapital: number;
  fastPeriod?: number;
  slowPeriod?: number;
  rsiPeriod?: number;
  rsiBuy?: number;
  rsiSell?: number;
  days?: number;
  feePct?: number | null;
  maxAdvPct?: number;
  advWindow?: number;
  priceBandPct?: number;
  execution?: "next_close" | "next_open";
}

export interface HonestTrade {
  date: string;
  signalDate: string;
  side: "BUY" | "SELL";
  shares: number;
  price: number;
  priceBasis: string;
  gross: number;
  fees: number;
  partial: boolean;
  reason: string;
  pnlPct?: number;
}

export interface HonestPoint {
  date: string;
  close: number;
  equity: number;
  buyHold: number;
  aspi: number | null;
  drawdownPct: number;
  shares: number;
}

export interface HonestStats {
  finalEquity: number;
  totalReturnPct: number;
  cagrPct: number | null;
  maxDrawdownPct: number;
  volatilityPct: number | null;
  feesLkr: number;
}

export interface HonestBacktestResult {
  symbol: string;
  strategy: string;
  fromDate: string;
  toDate: string;
  bars: number;
  initialCapital: number;
  strategyStats: HonestStats;
  buyHoldStats: HonestStats;
  aspiStats: HonestStats | null;
  aspiReason?: string;
  aspiFrom?: string;
  trades: HonestTrade[];
  roundTrips: number;
  winRatePct: number | null;
  exposurePct: number;
  blockedNoVolume: number;
  blockedPriceBand: number;
  partialFills: number;
  openFallbacks: number;
  unfilledShares: number;
  curve: HonestPoint[];
  assumptions: string[];
  params: HonestBacktestRequest;
}

// ---- watchlist analytics ----

export interface CorrelationMatrix {
  symbols: string[];
  values: (number | null)[][];
  overlap: number[][];
  returns: number[];
  minOverlap: number;
  from?: string;
  to?: string;
}

export interface CorrelationResponse {
  watchlistId: number;
  name: string;
  days: number;
  matrix: CorrelationMatrix;
  truncated: boolean;
  basis: string;
}

export interface WatchlistImportRow {
  line: number;
  raw: string;
  symbol?: string;
  status: "new" | "duplicate" | "unknown" | "invalid";
  name?: string;
}

export interface WatchlistImportResult {
  watchlistId: number;
  dryRun: boolean;
  added: number;
  counts: Partial<Record<WatchlistImportRow["status"], number>>;
  rows: WatchlistImportRow[];
  note: string;
}

// ---- paper trading ----

export interface PaperOrder {
  id: number;
  symbol: string;
  side: "BUY" | "SELL";
  type: "market" | "limit";
  shares: number;
  limitPrice: number | null;
  validity: "day" | "gtc";
  status: "pending" | "filled" | "cancelled" | "expired" | "rejected";
  sessionDate: string;
  expiresAt: string;
  fillPrice: number | null;
  feesLkr: number | null;
  filledAt: string | null;
  transactionId: number | null;
  reason?: string;
  note?: string;
  createdAt: string;
  updatedAt: string;
}

export interface PaperRules {
  bandPct: number;
  lotSize: number;
  gtcDays: number;
  feePct: number;
  feeSource: string;
  marketOpen: boolean;
  nextOpen: string;
  sessionNote: string;
  rules: string[];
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

export interface PaperSummary {
  account: { userId: string; cashLkr: number; initialCashLkr: number; updatedAt: string };
  equityValue: number;
  totalValue: number;
  totalRetPct: number;
  realizedPnl: number;
  unrealizedPnl: number;
  totalFees: number;
  feeRatePct: number;
  positions: PaperPosition[];
  orders: {
    id: number;
    tradeDate: string;
    symbol: string;
    side: "BUY" | "SELL";
    shares: number;
    price: number;
    feesLkr: number;
    note?: string;
  }[];
  pendingOrders: PaperOrder[];
  reservedCash: number;
  rules: PaperRules;
}

export interface PaperOrderInput {
  symbol: string;
  side: "BUY" | "SELL";
  type: "market" | "limit";
  shares: number;
  limitPrice?: number;
  validity: "day" | "gtc";
  note?: string;
}

function qs(params: Record<string, string | number | boolean | undefined | null>): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === "") continue;
    p.set(k, typeof v === "boolean" ? (v ? "1" : "0") : String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export const analyticsApi = {
  graph: (p: GraphParams) =>
    fetchJSON<GraphResponse>(
      `/api/v1/ownership/graph${qs({
        focus: p.focus,
        depth: p.depth,
        maxNodes: p.maxNodes,
        perNode: p.perNode,
        minPct: p.minPct,
        categories: p.categories?.join(","),
        directors: p.directors,
        holders: p.holders,
        hubs: p.hubs,
      })}`
    ),
  graphSearch: (q: string) =>
    fetchJSON<{ results: GraphNode[] }>(`/api/v1/ownership/graph/search${qs({ q, limit: 12 })}`),
  interlocks: () => fetchJSON<{ interlocks: Interlock[]; count: number; notes: string[]; basis: string }>("/api/v1/ownership/interlocks"),
  leaderboard: (p: { sort: LeaderboardSort; categories: string[]; foreign?: boolean; minCompanies?: number; q?: string; limit?: number; offset?: number }) =>
    fetchJSON<LeaderboardResponse>(
      `/api/v1/investors/leaderboard${qs({
        sort: p.sort,
        category: p.categories.join(","),
        foreign: p.foreign || undefined,
        minCompanies: p.minCompanies || undefined,
        q: p.q?.trim(),
        limit: p.limit,
        offset: p.offset,
      })}`
    ),
  backtest: (req: HonestBacktestRequest) => fetchJSON<HonestBacktestResult>("/api/v1/backtest/honest", json("POST", req)),
  watchlistColumns: (id: number) =>
    fetchJSON<{ watchlistId: number; columns: string[] | null; saved: boolean }>(`/api/v1/watchlists/${id}/columns`),
  saveWatchlistColumns: (id: number, columns: string[]) =>
    fetchJSON<{ columns: string[] }>(`/api/v1/watchlists/${id}/columns`, json("POST", { columns })),
  correlation: (id: number, days: number) =>
    fetchJSON<CorrelationResponse>(`/api/v1/watchlists/${id}/correlation?days=${days}`),
  exportWatchlistUrl: (id: number) => `/api/v1/watchlists/${id}/export`,
  importWatchlist: async (id: number, csv: string, dryRun: boolean): Promise<WatchlistImportResult> => {
    const res = await apiFetch(`/api/v1/watchlists/${id}/import${dryRun ? "?dryRun=1" : ""}`, {
      method: "POST",
      headers: { "Content-Type": "text/csv" },
      body: csv,
    });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
    return res.json();
  },
  paperSummary: () => fetchJSON<PaperSummary>("/api/v1/paper/summary"),
  paperOrders: () => fetchJSON<{ orders: PaperOrder[]; rules: PaperRules }>("/api/v1/paper/orders"),
  placePaperOrder: (o: PaperOrderInput) =>
    fetchJSON<{ order: PaperOrder; transaction: unknown | null }>("/api/v1/paper/orders", json("POST", o)),
  cancelPaperOrder: (id: number) => fetchJSON<PaperOrder>(`/api/v1/paper/orders/${id}`, { method: "DELETE" }),
  resetPaper: (initialCash: number) => fetchJSON<unknown>("/api/v1/paper/reset", json("POST", { initialCash })),
};
