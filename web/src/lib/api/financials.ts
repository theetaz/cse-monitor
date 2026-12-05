import { fetchJSON } from "@/lib/api";
import { t } from "@/lib/i18n";

// Financials and valuation views (backend: internal/store/financials.go). Every value may be null
// when its inputs were not parsed; the accompanying reason says why.

export type MetricMap = Record<string, number>;

export interface PeriodRow {
  periodEnd: string;
  months: number;
  label: string;
  fiscalYear: string;
  values: MetricMap;
  ttm?: MetricMap;
  yoy?: MetricMap;
  qoq?: MetricMap;
  basis?: Record<string, string>;
  derived?: string[];
  flagged?: string[];
}

export interface FinancialCoverage {
  quarters: number;
  years: string[];
  firstPeriod?: string;
  lastPeriod?: string;
  documents: number;
  cashFlowYears: number;
}

export interface FinancialStatements {
  symbol: string;
  entity: string;
  layout: string;
  fyeMonth: number;
  revenueLabel: string;
  revenueField: string;
  quarters: PeriodRow[];
  ttm?: PeriodRow;
  annual: PeriodRow[];
  coverage: FinancialCoverage;
  sources?: string[];
  notes?: string[];
}

export interface Ratio {
  key: string;
  label: string;
  unit: string;
  value: number | null;
  formula: string;
  reason?: string;
  note?: string;
  flagged?: boolean;
}

export interface RatioGroup {
  key: string;
  label: string;
  ratios: Ratio[];
}

export interface MarketInputsView {
  price: number | null;
  priceAsOf?: string;
  sharesInIssue: number | null;
  sharesBasis?: string;
  marketCap: number | null;
  marketCapBasis?: string;
  dpsTtm: number | null;
  dpsBasis?: string;
  ordinaryLine: boolean;
}

export interface DuPontRow {
  label: string;
  periodEnd: string;
  netMargin: number | null;
  assetTurnover: number | null;
  equityMultiplier: number | null;
  roe: number | null;
  taxBurden: number | null;
  interestBurden: number | null;
  ebitMargin: number | null;
  reason?: string;
}

export interface DividendYear {
  fiscalYear: string;
  dps: number;
  cashDps: number;
  scripDps: number;
  events: number;
  special?: boolean;
  partial?: boolean;
  eps: number | null;
  payoutPct: number | null;
  price: number | null;
  priceDate?: string;
  yieldPct: number | null;
  note?: string;
}

export interface DividendEventRow {
  fiscalYear: string;
  kind: string;
  periodType: string;
  dps: number | null;
  declaredDps?: number;
  announcedOn?: string;
  xdDate?: string;
  paymentDate?: string;
  recordDate?: string;
  priceBeforeXd: number | null;
  yieldPct: number | null;
  remarks?: string;
}

export interface DividendView {
  years: DividendYear[];
  events: DividendEventRow[];
  basis: string;
  notes?: string[];
}

export interface FinancialsView {
  symbol: string;
  companyName?: string;
  sector?: string;
  statements: FinancialStatements;
  ratioSet: "corporate" | "bank" | "insurer";
  ratioBasis: string;
  ratios: RatioGroup[];
  market: MarketInputsView;
  dupont: DuPontRow[];
  dupontBasis: string;
  dividends: DividendView;
  computedAt: string;
  notes?: string[];
}

export interface RiskFree {
  pct: number | null;
  label?: string;
  basis?: string;
  asOf?: string;
}

export interface GrowthEstimate {
  pct: number;
  basis: string;
  raw?: number;
}

export interface SnapshotMetric {
  key: string;
  label: string;
  unit: string;
  value: number | null;
  median: number | null;
  peers: number;
  percentile: number | null;
  vsMedianPct: number | null;
  position?: "below" | "near" | "above";
  formula: string;
  reason?: string;
}

export interface ValuationSnapshot {
  sector: string;
  sectorKey: string;
  members: number;
  metrics: SnapshotMetric[];
  basis: string;
}

export interface GrahamView {
  eps: number | null;
  navps: number | null;
  price: number | null;
  grahamNumber: number | null;
  grahamNumberFormula: string;
  grahamNumberMarginOfSafety: number | null;
  intrinsicValue: number | null;
  intrinsicFormula: string;
  growth: GrowthEstimate;
  yieldPct: number | null;
  yieldBasis?: string;
  intrinsicMarginOfSafety: number | null;
  reasons?: string[];
  label: string;
}

export interface DCFScenario {
  name: "bear" | "base" | "bull";
  growthPct: number;
  terminalGrowthPct: number;
  discountPct: number;
  years: number;
  valuePerShare: number | null;
  pvExplicit: number | null;
  pvTerminal: number | null;
  upsidePct: number | null;
  reason?: string;
}

export interface DCFView {
  baseKind: "fcf" | "earnings" | "";
  baseLabel: string;
  baseCashFlow: number | null;
  baseBasis?: string;
  fallbackReason?: string;
  fcf: number | null;
  earnings: number | null;
  shares: number;
  price: number;
  riskFree: RiskFree;
  equityRiskPremiumPct: number;
  erpBasis: string;
  growth: GrowthEstimate;
  scenarios: DCFScenario[];
  formula: string;
  label: string;
  reasons?: string[];
}

export interface SafetyMetric {
  key: string;
  label: string;
  value: number | null;
  unit: string;
  detail?: string;
  sample: number;
  reason?: string;
}

export interface SafetyView {
  label: string;
  metrics: SafetyMetric[];
}

export interface ValuationView {
  symbol: string;
  price: number | null;
  market: MarketInputsView;
  riskFree: RiskFree;
  snapshot: ValuationSnapshot | null;
  graham: GrahamView;
  dcf: DCFView;
  safety: SafetyView;
  disclaimer: string;
  computedAt: string;
  notes?: string[];
}

export const financialsApi = {
  financials: (symbol: string) =>
    fetchJSON<FinancialsView>(`/api/v1/stocks/${encodeURIComponent(symbol)}/financials`),
  valuation: (symbol: string) =>
    fetchJSON<ValuationView>(`/api/v1/stocks/${encodeURIComponent(symbol)}/valuation`),
};

/**
 * DCF value per share, the same formula as the backend (filings.DCFValue): the base cash flow
 * grows at g for N years, then a Gordon terminal value grows at gT, all discounted at r.
 */
export function dcfValue(
  base: number,
  shares: number,
  growthPct: number,
  terminalPct: number,
  discountPct: number,
  years: number,
): { perShare: number; pvExplicit: number; pvTerminal: number } | { error: string } {
  if (!(shares > 0)) return { error: t("financials.dcf.errShares") };
  if (!(years >= 1 && years <= 30)) return { error: t("financials.dcf.errYears") };
  const r = discountPct / 100;
  const g = growthPct / 100;
  const gt = terminalPct / 100;
  if (r <= gt) return { error: t("financials.dcf.errRate") };
  if (r <= -1 || g <= -1) return { error: t("financials.dcf.errRange") };
  let cf = base;
  let pvExplicit = 0;
  for (let t = 1; t <= years; t++) {
    cf *= 1 + g;
    pvExplicit += cf / Math.pow(1 + r, t);
  }
  const tv = (cf * (1 + gt)) / (r - gt);
  const pvTerminal = tv / Math.pow(1 + r, years);
  return { perShare: (pvExplicit + pvTerminal) / shares, pvExplicit, pvTerminal };
}
