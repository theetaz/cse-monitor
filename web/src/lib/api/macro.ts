// Macro ticker and market internals API (roadmap 2.12): CBSL, DCS and FRED
// macro series, CSE daily market statistics, turnover, breadth, liquidity,
// volatility, sector rotation, the heuristic sentiment gauge and sector
// fundamentals. Every value is served by the Go backend with its source and
// as-of date, or null with a reason.
import { fetchJSON } from "@/lib/api";
import type { MarketBreadth } from "@/lib/api";

export type MacroUnit = "pct" | "lkr_per_usd" | "usd_mn" | "usd_bbl" | "lkr" | "x" | "";

export interface MacroTickerItem {
  id: string;
  label: string;
  value: number | null;
  unit: MacroUnit;
  change?: number | null;
  changeUnit?: "abs" | "bps";
  asOf?: string;
  asOfBasis?: string;
  source: string;
  sourceUrl?: string;
  reason?: string;
}

export interface MacroTicker {
  items: MacroTickerItem[];
  generatedAt: string;
  errors?: string[];
}

export interface DailyMarketStats {
  tradeDate: string;
  marketTurnover: number | null;
  equityTurnover: number | null;
  domesticPurchases: number | null;
  domesticSales: number | null;
  foreignPurchases: number | null;
  foreignSales: number | null;
  shareVolume: number | null;
  shareVolumeDomestic: number | null;
  shareVolumeForeign: number | null;
  trades: number | null;
  tradesDomestic: number | null;
  tradesForeign: number | null;
  listedCompanies: number | null;
  tradedCompanies: number | null;
  marketCap: number | null;
  marketPe: number | null;
  marketPbv: number | null;
  marketDy: number | null;
  cdsHoldingsTotal: number | null;
  cdsHoldingsDomestic: number | null;
  cdsHoldingsForeign: number | null;
  cdsValueTotal: number | null;
  cdsValueDomestic: number | null;
  cdsValueForeign: number | null;
  aspi: number | null;
  spSl20: number | null;
}

export interface MarketStatsRow extends DailyMarketStats {
  netForeign: number | null;
  foreignSharePct: number | null;
  cdsForeignValuePct: number | null;
  fetchedAt: string;
}

export interface MarketStatsView {
  available: boolean;
  reason?: string;
  latest: MarketStatsRow | null;
  history: MarketStatsRow[];
  source: string;
  sourceUrl: string;
  note: string;
  syncedAt?: string;
  error?: string;
}

export interface TurnoverDay {
  date: string;
  turnover: number | null;
  turnoverSource: "cse_stats" | "candles" | "";
  volume: number | null;
  trades: number | null;
  foreignPurchases: number | null;
  foreignSales: number | null;
  netForeign: number | null;
  crossings: number | null;
  aspi: number | null;
}

export interface IntradayBucket {
  time: string;
  turnover: number;
  cumulative: number;
  aspi: number | null;
  carried?: boolean;
}

export interface TurnoverView {
  daily: TurnoverDay[];
  intraday: {
    date: string;
    bucketMinutes: number;
    buckets: IntradayBucket[];
    peak: IntradayBucket | null;
    source: string;
    note?: string;
    reason?: string;
  };
  notes: string[];
}

export interface BreadthPoint {
  date: string;
  advancers: number;
  decliners: number;
  unchanged: number;
  traded: number;
  aboveSma20: number;
  sma20N: number;
  aboveSma50: number;
  sma50N: number;
  aboveSma200: number;
  sma200N: number;
  newHighs52w: number | null;
  newLows52w: number | null;
  highsLowsN: number;
  pctAboveSma20: number | null;
  pctAboveSma50: number | null;
  pctAboveSma200: number | null;
  adLine: number;
}

export interface BreadthView {
  latest: BreadthPoint | null;
  live?: MarketBreadth;
  history: BreadthPoint[];
  basis: string[];
  computedAt?: string;
  reason?: string;
}

export interface SeriesPoint {
  date: string;
  value: number;
}

export interface Concentration {
  date: string;
  total: number;
  traded: number;
  top5Pct: number | null;
  top10Pct: number | null;
  hhi: number | null;
  topSymbols?: string[];
}

export type RotationQuadrant = "leading" | "weakening" | "lagging" | "improving" | "";

export interface SectorRotation {
  code: string;
  sector: string;
  asOf: string;
  return1W: number | null;
  return1M: number | null;
  return3M: number | null;
  rs1M: number | null;
  rs3M: number | null;
  rsMomentum: number | null;
  quadrant?: RotationQuadrant;
  vol20d: number | null;
  vol60d: number | null;
}

export interface InternalsView {
  liquidity: {
    today: Concentration | null;
    todaySource?: string;
    history: Concentration[];
    zeroTurnoverToday: number | null;
    listedOrdinary: number;
    idle5Sessions: number | null;
    medianImpactPerMn: number | null;
    impactBySector: { sector: string; medianImpactPerMn: number | null; stocks: number }[];
    basis: string[];
  };
  volatility: {
    aspiVol20d: number | null;
    aspiVol60d: number | null;
    sl20Vol20d: number | null;
    sl20Vol60d: number | null;
    aspiVol20dHistory: SeriesPoint[];
    asOf?: string;
    basis: string;
  };
  rotation: SectorRotation[];
  pressure: {
    distributionDays: number;
    accumulationDays: number;
    windowSessions: number;
    basis: string;
    heuristic: boolean;
  } | null;
  rotationBasis: string;
  computedAt?: string;
  reason?: string;
}

export interface SentimentComponent {
  id: string;
  label: string;
  score: number | null;
  value: number | null;
  valueLabel: string;
  basis: string;
  asOf?: string;
  reason?: string;
}

export interface SentimentGauge {
  score: number | null;
  band?: string;
  asOf?: string;
  components: SentimentComponent[];
  componentsAvailable: number;
  history: SeriesPoint[];
  heuristic: boolean;
  note: string;
}

export interface SectorFundamentals {
  sector: string;
  indexCode?: string;
  issuers: number;
  lines: number;
  marketCap: number;
  marketCapPct: number | null;
  turnover: number;
  turnoverPct: number | null;
  turnoverSource: string;
  pe: number | null;
  peNote?: string;
  peCoveragePct: number | null;
  peMedian: number | null;
  pb: number | null;
  pbCoveragePct: number | null;
  pbMedian: number | null;
  dy: number | null;
  dyCoveragePct: number | null;
  dyMedian: number | null;
  roe: number | null;
  roeMedian: number | null;
  profitablePct: number | null;
  advancers: number;
  decliners: number;
  return1M: number | null;
  return1Y: number | null;
  return1YFrom?: string;
  returnAsOf?: string;
  medianReturn1Y: number | null;
  valuationPending?: boolean;
}

export interface SectorFundamentalsView {
  sectors: SectorFundamentals[];
  basis: string;
  total: { marketCap: number; turnover: number };
  unclassifiedLines: number;
}

export const macroApi = {
  ticker: () => fetchJSON<MacroTicker>("/api/v1/macro/ticker"),
  marketStats: (days = 120) => fetchJSON<MarketStatsView>(`/api/v1/market/stats?days=${days}`),
  turnover: (days = 120, bucket = 15) =>
    fetchJSON<TurnoverView>(`/api/v1/market/turnover?days=${days}&bucket=${bucket}`),
  breadth: (days = 250) => fetchJSON<BreadthView>(`/api/v1/market/breadth?days=${days}`),
  internals: () => fetchJSON<InternalsView>("/api/v1/market/internals"),
  sentiment: () => fetchJSON<SentimentGauge>("/api/v1/market/sentiment"),
  sectorFundamentals: () => fetchJSON<SectorFundamentalsView>("/api/v1/market/sector-fundamentals"),
};
