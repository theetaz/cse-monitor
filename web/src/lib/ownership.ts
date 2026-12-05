// Ownership, holder search, director dealings and announcement label API (Phase 2 items 2.4/2.5).
// Kept apart from lib/api.ts so the shared client stays untouched.
import {
  fetchJSON,
  type Announcement,
  type InvestorProfilePayload,
  type InvestorHolding,
} from "@/lib/api";
import { t } from "@/lib/i18n";

export type HolderCategory =
  | "institution"
  | "individual"
  | "government"
  | "fund"
  | "foreign"
  | "nominee_margin";

export type MatrixMarker = "entered" | "exited" | "increased" | "decreased" | "unchanged";

export interface MatrixCell {
  rank?: number;
  shares: number;
  pct: number;
  marker?: MatrixMarker;
  deltaShares?: number;
}

export interface MatrixHolder {
  key: string;
  name: string;
  type: string;
  category: HolderCategory;
  foreign: boolean;
  rule: string;
  cells: (MatrixCell | null)[];
  latestRank: number;
  latestPct: number;
  inLatest: boolean;
}

export interface CategoryShare {
  category: HolderCategory;
  label: string;
  pct: number;
  count: number;
}

export interface Concentration {
  asOf: string;
  top5Pct: number;
  top10Pct: number;
  top20Pct: number;
  holders: number;
  byCategory: CategoryShare[];
  foreignPct: number;
  label: string;
  labelRule: string;
}

export interface OwnershipMatrix {
  periods: string[];
  sources: string[];
  holders: MatrixHolder[];
  concentration: Concentration[];
}

export interface CapitalLine {
  symbol: string;
  top20AsOf?: string;
  top20Status?: string;
  marketCapLkr?: number;
  floatPct: number | null;
  floatSource?: "filing" | "top20_estimate";
  floatAsOf?: string;
  floatRule?: string;
  floatValueLkr: number | null;
  floatExcluded?: string[];
  publicHolders?: number;
  publicLine?: string;
  publicSourcePdf?: string;
  foreignPct: number | null;
  foreignValueLkr: number | null;
  foreignAsOf?: string;
  foreignRule: string;
  foreignHolders?: string[];
  foreignNote: string;
  reason?: string;
}

export interface ForeignPoint {
  asOf: string;
  pct: number;
  shares: number;
  close: number | null;
  valueLkr: number | null;
  changeShares: number | null;
  estFlowLkr: number | null;
  holders: number;
  tableStatus: string;
  sourcePdf?: string;
}

export interface PublicHoldingPoint {
  asOf: string;
  pct: number;
  holders?: number;
  floatAdjMcapLkr?: number;
  sourcePdf?: string;
}

export type DealingSide = "buy" | "sell" | "other";

export interface DirectorDealing {
  announcementId: number;
  lineId: number;
  symbol: string;
  shortSymbol?: string;
  companyCode: string;
  company: string;
  director: string;
  nature?: string;
  account?: string;
  relatedParty?: string;
  transType: string;
  side: DealingSide;
  quantity: number;
  price: number;
  valueLkr: number;
  documentUrl?: string;
  tradeDate?: string;
  announcedDate?: string;
}

export interface DealingCompanySummary {
  symbol: string;
  shortSymbol: string;
  company: string;
  buyLkr: number;
  sellLkr: number;
  netLkr: number;
  buys: number;
  sells: number;
  directors: number;
  lastDate: string;
}

export interface DealingsSummary {
  buyLkr: number;
  sellLkr: number;
  buys: number;
  sells: number;
  others: number;
  notices: number;
  companies: DealingCompanySummary[];
}

export interface StockOwnershipPayload {
  symbol: string;
  matrix: OwnershipMatrix;
  periodStatus: string[];
  latest?: Concentration;
  capital: CapitalLine;
  foreignTrend: ForeignPoint[];
  foreignTrendNote: string;
  publicHoldings: PublicHoldingPoint[];
  categories: { category: HolderCategory; label: string }[];
  dealings: DirectorDealing[];
  sharesInIssue?: number;
  updatedAt: string;
}

export interface HolderSearchHolding {
  symbol: string;
  company?: string;
  asOf: string;
  rank: number;
  shares: number;
  pct: number;
  valueLkr: number;
}

export interface HolderSearchResult {
  key: string;
  name: string;
  spellings?: string[];
  category: HolderCategory;
  categoryLabel: string;
  foreign: boolean;
  rule: string;
  score: number;
  companyCount: number;
  estValueLkr: number;
  holdings: HolderSearchHolding[];
}

export interface HolderSearchPayload {
  query: string;
  count: number;
  companiesIndexed: number;
  results: HolderSearchResult[];
  basis: string;
}

export interface DealingsPayload {
  count: number;
  dealings: DirectorDealing[];
  summary: DealingsSummary;
  source: string;
}

export type Sentiment = "positive" | "negative" | "neutral";

export interface AnnouncementLabel {
  eventType: string;
  event: string;
  sentiment: Sentiment;
  rule: string;
  heuristic: boolean;
}

export interface LabelledAnnouncement extends Announcement {
  label: AnnouncementLabel;
}

export interface LabelRule {
  eventType: string;
  event: string;
  sentiment: Sentiment | "depends";
  match: string;
  reason: string;
}

// Investor profile fields added in Phase 2 (the base type lives in lib/api.ts).
export interface InvestorHoldingV2 extends InvestorHolding {
  change?: "entered" | "increased" | "decreased" | "unchanged";
  changeShares?: number;
  tableStatus?: string;
  sourcePdfUrl?: string;
}

export interface InvestorFormerHolding {
  symbol: string;
  companyName: string;
  lastAsOf: string;
  lastShares: number;
  lastPct: number;
  currentAsOf: string;
}

export interface InvestorQuarterPoint {
  asOf: string;
  valueLkr: number;
  companies: number;
}

export interface InvestorProfileV2 extends Omit<InvestorProfilePayload, "holdings" | "wealthHistory"> {
  key: string;
  query: string;
  matchScore: number;
  category: HolderCategory;
  categoryRule: string;
  foreign: boolean;
  spellings?: string[];
  holdings: InvestorHoldingV2[];
  formerHoldings: InvestorFormerHolding[];
  wealthHistory: { date: string; valueLkr: number; returnPct: number; companies: number }[];
  wealthBasis: string;
  quarterTrend: InvestorQuarterPoint[];
  companiesIndexed: number;
  valueBasis: string;
}

export const ownershipApi = {
  stockOwnership: (symbol: string) =>
    fetchJSON<StockOwnershipPayload>(`/api/v1/stocks/${encodeURIComponent(symbol)}/ownership`),
  searchHolders: (q: string, limit = 25) =>
    fetchJSON<HolderSearchPayload>(
      `/api/v1/ownership/holders?q=${encodeURIComponent(q)}&limit=${limit}`
    ),
  investorProfile: (name: string) =>
    fetchJSON<InvestorProfileV2>(`/api/v1/investors/profile?name=${encodeURIComponent(name)}`),
  investorExportUrl: (name: string) => `/api/v1/investors/export?name=${encodeURIComponent(name)}`,
  dealings: (params: { symbol?: string; side?: DealingSide | ""; days?: number; limit?: number } = {}) => {
    const q = new URLSearchParams();
    if (params.symbol) q.set("symbol", params.symbol);
    if (params.side) q.set("side", params.side);
    if (params.days) q.set("days", String(params.days));
    if (params.limit) q.set("limit", String(params.limit));
    const qs = q.toString();
    return fetchJSON<DealingsPayload>(`/api/v1/insiders/dealings${qs ? `?${qs}` : ""}`);
  },
  labelledAnnouncements: () =>
    fetchJSON<{ count: number; announcements: LabelledAnnouncement[]; heuristic: boolean }>(
      "/api/v1/announcements/labelled"
    ),
  labelRules: () =>
    fetchJSON<{ rules: LabelRule[]; heuristic: boolean; note: string }>(
      "/api/v1/announcements/label-rules"
    ),
};

export const CATEGORY_ORDER: HolderCategory[] = [
  "institution",
  "individual",
  "government",
  "fund",
  "foreign",
  "nominee_margin",
];

export const CATEGORY_LABEL: Record<HolderCategory, string> = {
  get institution() { return t("ownership.hcat.institution"); },
  get individual() { return t("ownership.hcat.individual"); },
  get government() { return t("ownership.hcat.government"); },
  get fund() { return t("ownership.hcat.fund"); },
  get foreign() { return t("ownership.hcat.foreign"); },
  get nominee_margin() { return t("ownership.hcat.nominee_margin"); },
};

/** Holder category label in the interface language; falls back to the server's English label. */
export function holderCategoryLabel(category: string | undefined, fallback: string): string {
  return (category && CATEGORY_LABEL[category as HolderCategory]) || fallback;
}

export const CATEGORY_COLOR: Record<HolderCategory, string> = {
  institution: "#f59e0b",
  individual: "#38bdf8",
  government: "#10b981",
  fund: "#a855f7",
  foreign: "#f43f5e",
  nominee_margin: "#64748b",
};
