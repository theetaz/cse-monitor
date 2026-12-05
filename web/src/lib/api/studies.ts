// Research studies (roadmap 3.12 and 3.14): seasonality (C9), price reaction
// around filings and dividends (F8), sector P/E vs earnings growth regimes
// (MA7), the economic calendar (MA13), the measured scenario engine (MA16)
// and company locations by registered office (MA17). Served by
// backend/internal/api/research_handlers.go from stored data.
import { fetchJSON } from "@/lib/api";

// ---------------------------------------------------------------- seasonality

export interface MonthCell {
  year: number;
  month: number;
  return: number | null;
  partial?: boolean;
  from?: string;
  to?: string;
}

export interface BucketStat {
  key: number;
  label: string;
  n: number;
  mean: number | null;
  median: number | null;
  positivePct: number | null;
  tStat: number | null;
  hidden?: boolean;
}

export interface Seasonality {
  months: MonthCell[];
  monthOfYear: BucketStat[];
  weekday: BucketStat[];
  from?: string;
  to?: string;
  sessions: number;
  fullMonths: number;
  years: number;
  minMonthObs: number;
  minWeekdayObs: number;
}

export interface SectorOption {
  code: string;
  name: string;
}

export interface SeasonalityView {
  kind: "index" | "sector" | "stock";
  code: string;
  name: string;
  seasonality: Seasonality;
  basis: string;
  sampleNote: string;
  sectors: SectorOption[];
}

// ------------------------------------------------------------------ reactions

export interface ReactionDay {
  offset: number;
  date: string;
  ret: number | null;
  mkt: number | null;
  abn: number | null;
  cumAbn: number | null;
  traded: boolean;
}

export interface PathPoint {
  offset: number;
  car: number;
}

export interface Reaction {
  eventDate: string;
  day0?: string;
  days: ReactionDay[];
  preRet: number | null;
  preCar: number | null;
  ret01: number | null;
  car01: number | null;
  ret05: number | null;
  car05: number | null;
  ret020: number | null;
  car020: number | null;
  path: PathPoint[] | null;
  tradedSessions: number;
  complete: boolean;
  reason?: string;
}

export interface EventReaction {
  kind: "results" | "dividend";
  date: string;
  title: string;
  periodEnd?: string;
  status?: string;
  pdfUrl?: string;
  eps?: number | null;
  epsPrior?: number | null;
  epsChangePct?: number | null;
  dps?: number | null;
  dividendKind?: string;
  xdDate?: string;
  reaction: Reaction;
}

export interface AveragePath {
  offset: number;
  car: number;
  n: number;
}

export interface StockReactionsView {
  symbol: string;
  name: string;
  events: EventReaction[];
  avgResults: AveragePath[];
  avgDividends: AveragePath[];
  resultsCount: number;
  dividendCount: number;
  historyFrom: string;
  basis: string;
}

export type ReactionWindow = "car01" | "car05" | "car020";

export interface ResultReaction {
  symbol: string;
  name: string;
  sector?: string;
  marketCap?: number;
  date: string;
  day0: string;
  title: string;
  periodEnd?: string;
  status: string;
  eps?: number | null;
  epsPrior?: number | null;
  epsChangePct?: number | null;
  car01: number | null;
  car05: number | null;
  car020: number | null;
  ret01: number | null;
  preCar: number | null;
  tradedSessions: number;
}

export interface ReactionGroup {
  group: "eps_up" | "eps_down" | "eps_na";
  label: string;
  n: number;
  avgCar: number | null;
  medianCar: number | null;
}

export interface ResultsReactionsView {
  days: number;
  window: ReactionWindow;
  rows: ResultReaction[];
  total: number;
  summary: ReactionGroup[];
  basis: string;
  from: string;
  minTradedSessions: number;
}

// -------------------------------------------------------------------- regimes

export interface SectorGrowth {
  earnings: number;
  priorEarnings: number;
  growthPct: number | null;
  coveragePct: number | null;
  issuers: number;
}

export interface SectorRegime {
  sector: string;
  indexCode?: string;
  marketCap: number;
  pe: number | null;
  peMedian: number | null;
  peCoveragePct: number | null;
  relPe: number | null;
  growth: SectorGrowth;
  peg: number | null;
  return1Y: number | null;
  regime: string;
  reason: string;
}

export interface SectorRegimesView {
  sectors: SectorRegime[];
  marketPe: number | null;
  rule: string;
  basis: string;
  heuristic: boolean;
  thresholds: {
    garpMinGrowth: number;
    garpMaxPeg: number;
    valueRelPe: number;
    expensiveRelPe: number;
    minCoverage: number;
  };
}

// ------------------------------------------------------------------- scenario

export type FactorId = "aspi" | "usdlkr" | "brent" | "opr" | "sector";

export interface FactorInfo {
  id: FactorId;
  label: string;
  unit: "pct" | "bp";
  source: string;
  sourceUrl?: string;
  from?: string;
  to?: string;
  obs: number;
  measured: boolean;
  reason?: string;
  maxMove?: number;
}

export interface Sensitivity {
  beta: number | null;
  se?: number;
  tStat?: number;
  r2?: number;
  n: number;
  basis: "stock" | "sector" | "index" | "none";
  lowConfidence?: boolean;
  reason?: string;
}

export interface Shock {
  factor: FactorId;
  size: number;
  sector?: string;
}

export interface ImpactComponent {
  shock: number;
  impact: number | null;
  sensitivity: Sensitivity;
  path?: string;
}

export interface Impact {
  code: string;
  name: string;
  sector?: string;
  marketCap?: number;
  impact: number | null;
  measured: number;
  unmeasured: number;
  lowConfidence?: boolean;
  sectorLevel?: boolean;
  components: ImpactComponent[];
}

export interface Preset {
  id: string;
  title: string;
  category: string;
  summary: string;
  channels: string[];
  shocks: Shock[];
}

export interface PositionImpact {
  symbol: string;
  name?: string;
  marketValue: number;
  weight: number;
  impact: number | null;
  impactLkr: number | null;
  sectorLevel?: boolean;
  lowConfidence?: boolean;
  reason?: string;
}

export interface PortfolioImpact {
  marketValue: number;
  impactPct: number | null;
  impactLkr: number | null;
  coveredPct: number;
  sectorLevelPct: number;
  positions: PositionImpact[];
}

export interface ScenarioView {
  shocks: Shock[];
  labels: string[];
  aspi: Impact;
  sectors: Impact[];
  stocks: Impact[];
  factors: FactorInfo[];
  basis: string;
  notes?: string[];
  preset?: Preset;
  presets: Preset[];
  sectorOptions: SectorOption[];
  portfolio?: PortfolioImpact;
  portfolioName?: string;
}

export function shockParam(s: Shock): string {
  return s.factor === "sector" ? `sector:${s.sector ?? ""}:${s.size}` : `${s.factor}:${s.size}`;
}

// ------------------------------------------------------------------- calendar

export type CalendarStatus = "official" | "rule" | "estimated";

export interface EconEvent {
  id: string;
  kind: string;
  title: string;
  date: string;
  refPeriod?: string;
  status: CalendarStatus;
  basis: string;
  detail?: string;
  importance: "high" | "medium" | "low";
  agency: string;
  source: string;
  sourceUrl?: string;
}

export interface EconSource {
  source: string;
  urls: string[];
  eventCount: number;
  error?: string;
  fetchedAt: string;
  okAt?: string;
}

export interface EconCalendarView {
  from: string;
  to: string;
  events: EconEvent[];
  sources: EconSource[];
  summary: Record<CalendarStatus, number>;
  coverage: string;
  kindLabels: Record<string, string>;
  statusNotes: Record<CalendarStatus, string>;
  syncing: boolean;
  note?: string;
}

export const CALENDAR_ICS_PATH = "/api/v1/macro/calendar.ics";

// ------------------------------------------------------------------ locations

export interface CompanyLocation {
  companyCode: string;
  symbol?: string;
  name?: string;
  sector?: string;
  marketCap?: number;
  registeredOffice: string;
  district?: string;
  province?: string;
  hub?: string;
  matched?: string;
}

export interface HubSummary {
  hub: string;
  companies: number;
  marketCap: number;
}

export interface CompanyLocationsView {
  companies: CompanyLocation[];
  hubs: HubSummary[];
  districts: Record<string, number>;
  listed: number;
  located: number;
  unmatched: number;
  missing: number;
  basis: string;
}

// ------------------------------------------------------------------------ api

function qs(params: Record<string, string | number | undefined | (string | number)[]>): string {
  const u = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === "") continue;
    if (Array.isArray(v)) v.forEach((x) => u.append(k, String(x)));
    else u.set(k, String(v));
  }
  const s = u.toString();
  return s ? `?${s}` : "";
}

export const studiesApi = {
  seasonality: (target = "") => fetchJSON<SeasonalityView>(`/api/v1/research/seasonality${qs({ target })}`),
  stockReactions: (symbol: string) =>
    fetchJSON<StockReactionsView>(`/api/v1/research/reactions/${encodeURIComponent(symbol)}`),
  resultsReactions: (days: number, window: ReactionWindow, minTraded = 0, limit = 60) =>
    fetchJSON<ResultsReactionsView>(`/api/v1/research/results-reactions${qs({ days, window, minTraded, limit })}`),
  sectorRegimes: () => fetchJSON<SectorRegimesView>("/api/v1/research/sector-regimes"),
  scenario: (opts: { preset?: string; shocks?: Shock[]; portfolio?: number }) =>
    fetchJSON<ScenarioView>(
      `/api/v1/research/scenario${qs({
        preset: opts.shocks && opts.shocks.length > 0 ? undefined : opts.preset,
        shock: (opts.shocks ?? []).map(shockParam),
        portfolio: opts.portfolio,
      })}`,
    ),
  calendar: (from?: string, to?: string) =>
    fetchJSON<EconCalendarView>(`/api/v1/macro/calendar${qs({ from, to })}`),
  companyLocations: () => fetchJSON<CompanyLocationsView>("/api/v1/research/company-locations"),
};
