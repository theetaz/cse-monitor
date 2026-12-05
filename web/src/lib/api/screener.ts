// Screener parity API (roadmap 2.1): server-side screener rows, presets,
// sector medians, per-user preferences and official-sector peers.
import { fetchJSON } from "@/lib/api";

export type VerdictLabel = "cheap" | "fair" | "high";

export interface Verdict {
  label: VerdictLabel;
  value: number;
  median: number;
  relPct: number;
  peers: number;
  sector: string;
}

export interface ScreenerSignal {
  code: string;
  label: string;
  detail: string;
  tone: "up" | "down" | "neutral";
  /** Values in label and detail, for rebuilding them in another language. */
  params?: Record<string, string>;
}

export interface ScreenerRow {
  symbol: string;
  shortSymbol: string;
  name: string;
  sector?: string;
  sectorSource?: string;
  officialSector: boolean;
  sectorLabel?: string;
  shareClass?: string;
  price: number;
  change: number;
  pct: number;
  volume: number;
  trades: number;
  turnover: number;
  marketCap: number;
  crossingVolume: number;
  crossingValue?: number;
  sparkline90d?: number[];
  vwap?: number;
  techAsOf?: string;
  rsi14?: number;
  return1W?: number;
  return1M?: number;
  return3M?: number;
  return6M?: number;
  return1Y?: number;
  sma50GapPct?: number;
  sma200GapPct?: number;
  atr14Pct?: number;
  beta1y?: number;
  macdHist?: number;
  macdBias?: string;
  bollingerPctB?: number;
  high52w?: number;
  low52w?: number;
  pos52w?: number;
  crossState?: "golden_cross" | "death_cross" | "above" | "below";
  crossDate?: string;
  vwap20?: number;
  vwap20GapPct?: number;
  turnoverMedian20?: number;
  turnoverSurge?: number;
  turnoverSurgeNote?: string;
  volumeZ?: number;
  epsTtm?: number;
  epsYoyPct?: number;
  epsYoyBasis?: string;
  navps?: number;
  navYoyPct?: number;
  navYoyBasis?: string;
  pe?: number;
  peBasis?: string;
  pb?: number;
  pbBasis?: string;
  roe?: number;
  roeBasis?: string;
  dividendYield?: number;
  dpsTtm?: number;
  dividendYieldBasis?: string;
  dividendYieldAsOf?: string;
  fundamentalsUnverified?: boolean;
  foreignPct?: number;
  floatPct?: number;
  ownershipAsOf?: string;
  ownershipBasis?: string;
  /** cse_daily (CSE daily report) or top20_estimate (lower bound). */
  foreignSource?: "cse_daily" | "top20_estimate";
  foreignAsOf?: string;
  netForeign1dLkr?: number;
  netForeign5dLkr?: number;
  netForeign20dLkr?: number;
  netForeign20dPct?: number;
  peVerdict?: Verdict;
  pbVerdict?: Verdict;
  dyVerdict?: Verdict;
  signals?: ScreenerSignal[];
  sl20?: boolean;
  lastAnnouncement?: string;
  lastAnnouncementCategory?: string;
  lastFinancial?: string;
  score?: number;
  scoreCoverage?: number;
  match?: number;
  missingFilterFields?: string[];
}

export interface RangeFilter {
  metric: string;
  min?: number;
  max?: number;
}

export interface ScreenerSpec {
  preset?: string;
  sectors?: string[];
  query?: string;
  symbols?: string[];
  ranges?: RangeFilter[];
  signals?: string[];
  crossingsOnly?: boolean;
  sl20Only?: boolean;
  verdicts?: string[];
  includeNa?: boolean;
  sort?: string;
  dir?: "asc" | "desc";
  smart?: { weights: Record<string, number> };
  limit?: number;
}

export interface PresetInfo {
  id: string;
  label: string;
  group: "market" | "activity" | "value" | "events";
  description: string;
  sort: string;
  dir: "asc" | "desc";
  available: boolean;
  unavailable?: string;
  count?: number;
  source?: string;
}

export interface ScreenerResult {
  total: number;
  matched: number;
  rows: ScreenerRow[];
  excluded: { total: number; byMetric: Record<string, number> };
  failed: number;
  mode: "all" | "fuzzy" | "symbols";
  unresolved?: string[];
  preset?: PresetInfo;
  sort: string;
  dir: "asc" | "desc";
  smart?: { weights: Record<string, number>; ignored?: string[]; note: string };
  notes?: string[];
}

export interface ScreenerQueryPayload {
  result: ScreenerResult;
  verdictNote: string;
  signalNote: string;
  capturedAt: string;
}

export interface MetricInfo {
  key: string;
  label: string;
  unit?: string;
  group: string;
  better: "higher" | "lower" | "neutral";
  help?: string;
}

export interface MetricsCatalog {
  metrics: MetricInfo[];
  signals: { code: string; label: string; rule: string }[];
  smartSortNote: string;
  verdictNote: string;
  signalNote: string;
}

export interface Stat {
  median: number;
  n: number;
}

export interface SectorStats {
  sector: string;
  issuers: number;
  pe?: Stat;
  pb?: Stat;
  dividendYield?: Stat;
  roe?: Stat;
  return1Y?: Stat;
  epsYoyPct?: Stat;
  pePositive: number;
}

export interface PeersPayload {
  symbol: string;
  sector?: string;
  sectorSource?: string;
  officialSector: boolean;
  medians?: SectorStats;
  peers: ScreenerRow[];
  note?: string;
  verdictNote: string;
}

export type ViewMode = "overview" | "technical" | "fundamental" | "dividend" | "liquidity" | "custom";

/** Per-user screener preferences stored on the server (POST /api/v1/screener/prefs). */
export interface ScreenerPrefs {
  version: 1;
  view: ViewMode;
  customColumns: string[];
  smartWeights?: Record<string, number>;
  includeNa?: boolean;
}

/** Saved custom section filters (version 2 stores a full server-side spec). */
export interface SavedSectionFilters {
  v: 2;
  spec: ScreenerSpec;
  view?: ViewMode;
  columns?: string[];
}

function specParam(spec: ScreenerSpec): string {
  return encodeURIComponent(JSON.stringify(spec));
}

export const screenerApi = {
  query: (spec: ScreenerSpec) =>
    fetchJSON<ScreenerQueryPayload>(`/api/v1/screener/query?spec=${specParam(spec)}`),
  presets: () => fetchJSON<{ presets: PresetInfo[] }>("/api/v1/screener/presets"),
  metrics: () => fetchJSON<MetricsCatalog>("/api/v1/screener/metrics"),
  sectorMedians: () =>
    fetchJSON<{ sectors: SectorStats[]; minSample: number; note: string; verdictNote: string }>(
      "/api/v1/screener/sector-medians"
    ),
  prefs: () =>
    fetchJSON<{ prefs: ScreenerPrefs | null; personal: boolean; updatedAt?: string }>("/api/v1/screener/prefs"),
  savePrefs: (prefs: ScreenerPrefs) =>
    fetchJSON<{ saved: boolean; updatedAt: string }>("/api/v1/screener/prefs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(prefs),
    }),
  peers: (symbol: string) => fetchJSON<PeersPayload>(`/api/v1/stocks/${encodeURIComponent(symbol)}/peers`),
};
