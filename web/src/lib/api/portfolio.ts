// Named portfolios, ledger, corporate actions, imports, analytics, activity
// statement and holdings events (backend: internal/api/portfolio_books_handlers.go).
import { fetchJSON } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";
import { t, tDynamic } from "@/lib/i18n";

export interface Portfolio {
  id: number;
  name: string;
  isDefault: boolean;
  whtPct: number | null;
  effectiveWhtPct: number;
  createdAt: string;
  updatedAt: string;
}

export interface PortfolioTotals {
  marketValue: number;
  cost: number;
  unrealised: number;
  unrealisedPct: number | null;
  realised: number;
  dividends: number;
  dividendsPending: number;
  scripValue: number;
  wht: number;
  fees: number;
  invested: number;
  dayChange: number;
  totalReturn: number;
  totalReturnPct: number | null;
  openPositions: number;
  missingPrices: number;
}

export interface PortfolioHolding {
  symbol: string;
  name?: string;
  sector?: string;
  sectorSource?: string;
  shares: number;
  avgCost: number;
  cost: number;
  price: number | null;
  marketValue: number;
  unrealised: number;
  unrealisedPct: number | null;
  dayChange: number;
  realised: number;
  dividends: number;
  dividendsPending: number;
  scripValue: number;
  wht: number;
  fees: number;
  invested: number;
  totalReturn: number;
  weight: number | null;
  firstDate: string;
  priceMissing?: boolean;
  /** Set when the price is not the live last traded price, e.g. "close 2026-12-04". */
  priceSource?: string;
}

export type ActionKind = "cash_dividend" | "scrip_dividend" | "split" | "bonus" | "rights";

export interface LedgerEntry {
  date: string;
  type: "BUY" | "SELL" | ActionKind;
  symbol: string;
  tradeId?: number;
  actionId?: number;
  status?: "applied" | "reversed";
  auto?: boolean;
  source?: string;
  note?: string;
  payDate?: string;
  pending?: boolean;
  entitled: boolean;
  sharesBefore: number;
  sharesDelta: number;
  sharesAfter: number;
  price?: number;
  gross: number;
  fees?: number;
  whtPct?: number;
  wht?: number;
  net: number;
  costDelta: number;
  realised?: number;
  warning?: string;
}

export interface CorporateAction {
  id: number;
  symbol: string;
  kind: ActionKind;
  exDate: string;
  payDate?: string;
  dps?: number;
  ratioHeld?: number;
  factor?: number;
  price?: number;
  shares?: number;
  whtPct?: number;
  status: "applied" | "reversed";
  auto: boolean;
  sourceKey?: string;
  note?: string;
}

export interface PortfolioSummary {
  portfolio: Portfolio;
  asOf: string;
  marketOpen: boolean;
  holdings: PortfolioHolding[];
  closed: PortfolioHolding[];
  totals: PortfolioTotals;
  ledger: LedgerEntry[];
  actions: CorporateAction[];
  appliedNow: number;
  warnings: string[];
  defaultWhtPct: number;
  whtSource: string;
  feeRatePct: number;
  priceBasis: string;
  costBasis: string;
  ledgerCount: number;
  corporateBasis: string;
}

export interface PortfolioListResponse {
  portfolios: (Portfolio & { totals: PortfolioTotals })[];
  personal: boolean;
  defaultWhtPct: number;
  whtSource: string;
}

export interface HistoryPoint {
  date: string;
  marketValue: number;
  cost: number;
  realised: number;
  dividends: number;
  invested: number;
  totalPnl: number;
  returnPct: number;
  flow: number;
  income: number;
  stalePrices?: number;
}

export interface HistoryResponse {
  portfolio: Portfolio;
  series: HistoryPoint[];
  basis: string;
  empty?: boolean;
  reason?: string;
}

export interface AllocationSlice {
  key: string;
  label: string;
  marketValue: number;
  weight: number;
  count: number;
  unrealised: number;
}

export interface RiskMetrics {
  observations: number;
  from?: string;
  to?: string;
  periodsPerYear: number;
  cumulativeReturn: number | null;
  annualisedReturn: number | null;
  volatility: number | null;
  maxDrawdown: number | null;
  drawdownPeak?: string;
  drawdownTrough?: string;
  beta: number | null;
  correlation: number | null;
  benchmarkReturn: number | null;
  benchmarkVolatility: number | null;
  riskFreePct: number | null;
  sharpe: number | null;
  notes?: string[];
}

export interface RiskFreeRate {
  ratePct: number;
  label: string;
  asOf: string;
  source: string;
}

export interface BenchPoint {
  date: string;
  portfolio: number | null;
  aspi: number | null;
  sl20: number | null;
}

export interface AnalyticsResponse {
  portfolio: Portfolio;
  totals: PortfolioTotals;
  byStock: AllocationSlice[];
  bySector: AllocationSlice[];
  officialSectorPct: number;
  sectorBasis: string;
  benchmark: BenchPoint[];
  risk: { ASPI: RiskMetrics; SL20: RiskMetrics };
  riskFree: RiskFreeRate | null;
  periodsPerYear: number;
  ranked: PortfolioHolding[];
  riskBasis: string;
  empty: boolean;
}

export interface TaxYear {
  label: string;
  from: string;
  to: string;
}

export interface StatementTotals {
  bought: number;
  sold: number;
  fees: number;
  realisedGain: number;
  dividendsGross: number;
  wht: number;
  dividendsNet: number;
  scripValue: number;
  rightsPaid: number;
}

export interface HoldingLine {
  symbol: string;
  shares: number;
  cost: number;
  avgCost: number;
}

export interface Statement {
  period: TaxYear;
  trades: LedgerEntry[];
  dividends: LedgerEntry[];
  actions: LedgerEntry[];
  opening: HoldingLine[];
  closing: HoldingLine[];
  totals: StatementTotals;
  notes: string[];
}

export interface UpcomingDividend {
  symbol: string;
  kind: "cash" | "scrip";
  period?: string;
  xdDate?: string;
  paymentDate?: string;
  dps?: number;
  shares: number;
  estimatedGross: number | null;
  estimatedNet: number | null;
  estimatedScripShares?: number;
  whtPct: number;
  status: "declared" | "receivable";
  basis: string;
}

export interface HoldingUpdate {
  kind: "announcement" | "filing";
  date: string;
  symbol: string;
  title: string;
  detail?: string;
  url?: string;
  id?: number;
  company?: string;
}

export interface EventsResponse {
  asOf: string;
  upcomingDividends: UpcomingDividend[];
  estimatedNetIncome: number;
  updates: HoldingUpdate[];
  calendar: {
    id: number;
    date: string;
    dateIso: string;
    eventType: string;
    category: string;
    company: string;
    symbol?: string;
    title?: string;
    pdfUrl?: string;
  }[];
  heldSymbols: number;
  basis: string;
}

export interface ImportedTrade {
  line: number;
  date: string;
  symbol: string;
  side: "BUY" | "SELL";
  shares: number;
  price: number;
  fees: number;
  feesEstimated?: boolean;
  ref: string;
  note?: string;
  status: "new" | "duplicate" | "update";
  existingId?: number;
}

export interface SyncLine {
  symbol: string;
  action: "add" | "increase" | "decrease" | "remove" | "unchanged";
  currentShares: number;
  fileShares: number;
  delta: number;
  currentCost: number;
  fileCost: number;
  side?: "BUY" | "SELL";
  price?: number;
  note?: string;
}

export interface ImportPreview {
  format: string;
  formatLabel: string;
  kind: "trades" | "holdings";
  dateOrder?: string;
  trades: ImportedTrade[];
  sync: SyncLine[];
  skipped: { line: number; reason: string }[];
  warnings: string[];
  unknownSymbols: string[];
  counts: Record<string, number>;
  applied?: { inserted?: number; updated?: number; duplicates?: number; adjustments?: number; date?: string };
}

export const IMPORT_FORMATS: { id: string; label: string }[] = [
  { id: "auto", get label() { return t("portfolio.fmt.auto"); } },
  { id: "atrad_blotter", get label() { return t("portfolio.fmt.atrad_blotter"); } },
  { id: "atrad_portfolio", get label() { return t("portfolio.fmt.atrad_portfolio"); } },
  { id: "cse_trades", get label() { return t("portfolio.fmt.cse_trades"); } },
  { id: "jbs", get label() { return t("portfolio.fmt.jbs"); } },
  { id: "template_trades", get label() { return t("portfolio.fmt.template_trades"); } },
  { id: "template_holdings", get label() { return t("portfolio.fmt.template_holdings"); } },
];

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

async function del(url: string): Promise<void> {
  const res = await apiFetch(url, { method: "DELETE" });
  if (!res.ok) throw new Error(await apiErrorMessage(res));
}

const p = (id: number) => `/api/v1/portfolios/${id}`;

export interface TradeInput {
  date: string;
  symbol: string;
  side: "BUY" | "SELL";
  shares: number;
  price: number;
  fees?: number | null;
  note?: string;
}

export interface ActionInput {
  symbol: string;
  kind: ActionKind;
  exDate: string;
  payDate?: string;
  dps?: number;
  newShares?: number;
  heldShares?: number;
  price?: number;
  shares?: number;
  whtPct?: number;
  note?: string;
}

export const portfolioApi = {
  list: () => fetchJSON<PortfolioListResponse>("/api/v1/portfolios"),
  create: (name: string) => fetchJSON<Portfolio>("/api/v1/portfolios", json("POST", { name })),
  update: (id: number, body: { name?: string; makeDefault?: boolean; whtPct?: number | null }) =>
    fetchJSON<Portfolio>(p(id), json("POST", body)),
  remove: (id: number) => del(p(id)),
  summary: (id: number) => fetchJSON<PortfolioSummary>(`${p(id)}/summary`),
  addTrade: (id: number, t: TradeInput) => fetchJSON<unknown>(`${p(id)}/trades`, json("POST", t)),
  deleteTrade: (id: number, tid: number) => del(`${p(id)}/trades/${tid}`),
  move: (id: number, symbol: string, toPortfolioId: number) =>
    fetchJSON<{ moved: number }>(`${p(id)}/move`, json("POST", { symbol, toPortfolioId })),
  addAction: (id: number, a: ActionInput) => fetchJSON<CorporateAction>(`${p(id)}/actions`, json("POST", a)),
  setActionStatus: (id: number, aid: number, status: "applied" | "reversed") =>
    fetchJSON<CorporateAction>(`${p(id)}/actions/${aid}`, json("POST", { status })),
  setActionWHT: (id: number, aid: number, whtPct: number | null) =>
    fetchJSON<CorporateAction>(`${p(id)}/actions/${aid}`, json("POST", { whtPct })),
  deleteAction: (id: number, aid: number) => del(`${p(id)}/actions/${aid}`),
  importPreview: (id: number, file: Blob, format: string) =>
    fetchJSON<ImportPreview>(`${p(id)}/import/preview?format=${encodeURIComponent(format)}`, {
      method: "POST",
      headers: { "Content-Type": "application/octet-stream" },
      body: file,
    }),
  importApply: (id: number, file: Blob, format: string, date?: string) =>
    fetchJSON<ImportPreview>(
      `${p(id)}/import/apply?format=${encodeURIComponent(format)}${date ? `&date=${encodeURIComponent(date)}` : ""}`,
      { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: file }
    ),
  templateUrl: (kind: "trades" | "holdings") => `/api/v1/portfolio/import-template?kind=${kind}`,
  history: (id: number, days?: number) =>
    fetchJSON<HistoryResponse>(`${p(id)}/history${days ? `?days=${days}` : ""}`),
  analytics: (id: number, days?: number) =>
    fetchJSON<AnalyticsResponse>(`${p(id)}/analytics${days ? `?days=${days}` : ""}`),
  statement: (id: number, year?: string) =>
    fetchJSON<{ portfolio: Portfolio; statement: Statement; years: TaxYear[] }>(
      `${p(id)}/statement${year ? `?year=${encodeURIComponent(year)}` : ""}`
    ),
  statementCsvUrl: (id: number, year: string) =>
    `${p(id)}/statement?format=csv&year=${encodeURIComponent(year)}`,
  events: (id: number) => fetchJSON<EventsResponse>(`${p(id)}/events`),
};

export const ACTION_LABELS: Record<string, string> = {
  BUY: "Buy",
  SELL: "Sell",
  cash_dividend: "Cash dividend",
  scrip_dividend: "Scrip dividend",
  split: "Split",
  bonus: "Bonus issue",
  rights: "Rights",
};

/** Ledger entry type in the UI language (English label as the fallback). */
export function actionLabel(type: string): string {
  const en = ACTION_LABELS[type] ?? type;
  if (type === "BUY") return t("common.buy");
  if (type === "SELL") return t("common.sell");
  return tDynamic(`portfolio.act.${type}`, en);
}
