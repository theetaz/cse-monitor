// Quant lab (Monte Carlo, optimiser, stress, baskets, DCA, average cost), the
// end-of-day scanner and server-side workflows
// (backend: internal/api/quant_handlers.go).
import { fetchJSON } from "@/lib/api";

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: body === undefined ? undefined : JSON.stringify(body),
});

// ---- shared ----

export interface Coverage {
  symbol: string;
  tradedDays: number;
  sessions: number;
  tradedPct: number;
  first?: string;
  last?: string;
}

export interface Exclusion {
  symbol: string;
  reason: string;
}

export interface ScanUniverse {
  scope: "all" | "sl20" | "sector" | "watchlist" | "portfolio" | "symbols";
  sector?: string;
  id?: number;
  symbols?: string[];
}

// ---- Monte Carlo ----

export type MCMethod = "bootstrap" | "block" | "normal";

export interface MCRequest {
  method?: MCMethod;
  paths?: number;
  horizonDays?: number;
  blockLength?: number;
  seed?: number;
  lookbackDays?: number;
}

export interface MCPercentile {
  p: number;
  value: number;
  returnPct: number;
}

export interface MCTail {
  confidence: number;
  varPct: number;
  varLkr: number;
  cvarPct: number;
  cvarLkr: number;
}

export interface MCFanPoint {
  day: number;
  p5: number;
  p25: number;
  p50: number;
  p75: number;
  p95: number;
}

export interface MCResult {
  method: MCMethod;
  paths: number;
  horizonDays: number;
  blockLength?: number;
  seed: number;
  startValue: number;
  simulatedValue: number;
  flatValue: number;
  sampleReturns: number;
  sampleFrom?: string;
  sampleTo?: string;
  dailyMeanPct: number;
  dailyStdPct: number;
  annualVolPct: number;
  meanValue: number;
  meanReturnPct: number;
  percentiles: MCPercentile[];
  probLossPct: number;
  probLoss10Pct: number;
  probLoss20Pct: number;
  probGain10Pct: number;
  tails: MCTail[];
  fan: MCFanPoint[];
  histogram: { from: number; to: number; count: number }[];
  weights: { symbol: string; value: number }[];
  coverage: Coverage[];
  excluded: Exclusion[];
  assumptions: string[];
  warnings?: string[];
}

// ---- optimiser ----

export type Objective = "min_variance" | "max_sharpe" | "risk_parity";

export interface OptimiseRequest {
  objective: Objective;
  maxWeightPct?: number;
  liquidityDays?: number;
  capital?: number;
  riskFreePct?: number | null;
  lookbackDays?: number;
  universe?: ScanUniverse;
}

export interface OptWeight {
  symbol: string;
  weight: number;
  cap: number;
  capReason: "max_weight" | "liquidity";
  binding: boolean;
  liquidityCap?: number;
  expReturnPct: number;
  volPct: number;
  riskContribPct: number;
}

export interface OptPortfolio {
  objective: string;
  label: string;
  expReturnPct: number;
  volPct: number;
  sharpe: number | null;
  investedPct: number;
  cashPct: number;
  weights: OptWeight[];
  notes?: string[];
}

export interface OptTrade {
  symbol: string;
  side: "BUY" | "SELL";
  shares: number;
  price: number;
  value: number;
  estFees: number;
  currentPct: number;
  targetPct: number;
  daysOfAdt: number | null;
}

export interface OptResult {
  objective: Objective;
  target: OptPortfolio;
  alternatives: OptPortfolio[];
  current?: OptPortfolio;
  frontier: { expReturnPct: number; volPct: number; sharpe: number | null }[];
  trades: OptTrade[];
  capital: number;
  maxWeight: number;
  liquidityDays: number;
  riskFreePct: number | null;
  riskFreeLabel?: string;
  shrinkage: number;
  sampleReturns: number;
  sampleFrom?: string;
  sampleTo?: string;
  periodsPerYear: number;
  coverage: Coverage[];
  excluded: Exclusion[];
  assumptions: string[];
  illustration: string;
}

// ---- stress ----

export interface Shock {
  marketPct: number;
  sectorPct?: Record<string, number>;
  stockPct?: Record<string, number>;
}

export interface Scenario {
  id: string;
  name: string;
  description: string;
  source: string;
  hypothetical: boolean;
  shock: Shock;
}

export interface StressWindow {
  from: string;
  to: string;
  sessions: number;
  indexChangePct: number;
}

export interface HoldingImpact {
  symbol: string;
  sector?: string;
  value: number;
  movePct: number;
  impactLkr: number;
  basis: string;
}

export interface StressResult {
  id: string;
  name: string;
  kind: "historical" | "shock";
  description?: string;
  source?: string;
  window?: StressWindow;
  shock?: Shock;
  startValue: number;
  impactLkr: number;
  impactPct: number;
  proxiedPct: number;
  holdings: HoldingImpact[];
  hypothetical: boolean;
}

export interface Sensitivity {
  symbol: string;
  betaMarket: number | null;
  marketObs: number;
  sectorIndex?: string;
  betaSector: number | null;
  sectorObs: number;
}

export interface StressReport {
  asOf: string;
  startValue: number;
  historyFrom?: string;
  historyTo?: string;
  sensitivities: Sensitivity[];
  worstWeeks: StressResult[];
  worstMonths: StressResult[];
  scenarios: StressResult[];
  custom?: StressResult;
  assumptions: string[];
  disclaimer: string;
}

export interface StressRequest {
  windows?: number;
  scenarioIds?: string[];
  custom?: Shock;
  customName?: string;
}

// ---- baskets ----

export type Weighting = "equal" | "mcap" | "float";
export type Rebalance = "none" | "monthly" | "quarterly";

export interface Basket {
  id: number;
  name: string;
  weighting: Weighting;
  rebalance: Rebalance;
  baseDate?: string;
  symbols: string[];
  createdAt?: string;
  updatedAt?: string;
}

export interface BasketConstituent {
  symbol: string;
  weightPct: number;
  returnPct: number | null;
  includedFrom?: string;
  floatPct?: number;
  basis?: string;
}

export interface BasketResult {
  spec: { weighting: Weighting; rebalance: Rebalance; baseDate?: string };
  base: number;
  baseDate?: string;
  to?: string;
  last: number;
  changePct: number;
  points: { date: string; value: number }[];
  constituents: BasketConstituent[];
  excluded: Exclusion[];
  rebalances: number;
  notes: string[];
}

export type BasketInput = Omit<Basket, "id" | "createdAt" | "updatedAt">;

// ---- DCA and average cost ----

export interface AvgCostRequest {
  lots: { shares: number; price: number }[];
  includeFees: boolean;
  marketPrice?: number;
  targetAvg?: number;
  buyPrice?: number;
}

export interface AvgCostResult {
  lots: { shares: number; price: number; consideration: number; fees: number; total: number }[];
  shares: number;
  consideration: number;
  fees: number;
  totalCost: number;
  avgPrice: number;
  avgCost: number;
  breakEven: number;
  marketValue?: number;
  netProceeds?: number;
  unrealisedLkr?: number;
  unrealisedPct?: number;
  sharesToTarget?: number;
  costToTarget?: number;
  newAvgCost?: number;
  targetNote?: string;
  feeBasis: string;
}

export interface DCARequest {
  symbol: string;
  amount: number;
  frequency: "weekly" | "monthly";
  from?: string;
  includeFees: boolean;
}

export interface DCAResult {
  request: DCARequest;
  buys: { date: string; price: number; shares: number; cost: number; fees: number; cashCarry: number; totalShares: number; avgCost: number }[];
  points: { date: string; invested: number; value: number; lumpSum: number }[];
  invested: number;
  shares: number;
  cash: number;
  avgCost: number;
  lastPrice: number;
  lastDate: string;
  value: number;
  returnPct: number;
  lumpSumValue: number;
  lumpSumReturnPct: number;
  lumpSumShares: number;
  assumptions: string[];
}

// ---- scanner ----

export type OperandType = "indicator" | "metric" | "number";

export interface Operand {
  type: OperandType;
  field?: string;
  period?: number;
  key?: string;
  value?: number;
  mult?: number;
}

export type Op = "gt" | "gte" | "lt" | "lte" | "crosses_above" | "crosses_below";

export interface Condition {
  left: Operand;
  op: Op;
  right: Operand;
  within?: number;
}

export interface Rule {
  combine: "all" | "any";
  conditions: Condition[];
}

export interface ScanField {
  key: string;
  label: string;
  group: string;
  unit?: string;
  period?: number;
  minPeriod?: number;
  help?: string;
}

export interface ScreenerMetricRef {
  key: string;
  label: string;
  unit?: string;
  group: string;
}

export interface PresetRef {
  id: string;
  label: string;
  group: string;
  description: string;
}

export interface ScannerCatalog {
  fields: ScanField[];
  metrics: ScreenerMetricRef[];
  ops: { op: Op; label: string }[];
  presets: PresetRef[];
  limits: { conditions: number; within: number; period: number; symbols: number };
}

export interface ScanValue {
  label: string;
  value: number | null;
}

export interface ScanHit {
  symbol: string;
  name?: string;
  date: string;
  close: number;
  changePct: number | null;
  volume: number;
  values: ScanValue[];
}

export interface ScanResult {
  asOf: string;
  rule: string;
  universe: number;
  evaluated: number;
  stale: number;
  noHistory: number;
  insufficient: number;
  matched: number;
  hits: ScanHit[];
  notes: string[];
}

export interface ScannerRule {
  id: number;
  name: string;
  rule: Rule;
  universe: ScanUniverse;
  schedule: "manual" | "after_close";
  alert: boolean;
  push: boolean;
  channels: string[];
  lastRunAt?: string;
  lastMatched?: number;
  createdAt: string;
  updatedAt: string;
}

export type ScannerRuleInput = Pick<ScannerRule, "name" | "rule" | "universe" | "schedule" | "alert" | "push" | "channels">;

export interface ScannerRun {
  id: number;
  ruleId: number;
  trigger: "manual" | "schedule";
  sessionDate?: string;
  asOf?: string;
  matched: number;
  evaluated: number;
  newSymbols: string[];
  alerted: number;
  result?: ScanResult;
  createdAt: string;
}

// ---- workflows ----

export type NodeKind =
  | "source.universe"
  | "source.watchlist"
  | "source.portfolio"
  | "source.screener"
  | "source.symbols"
  | "filter.rule"
  | "transform.rank"
  | "transform.top"
  | "transform.combine"
  | "output.watchlist"
  | "output.alert"
  | "output.notification"
  | "output.report";

export interface NodeSpec {
  kind: NodeKind;
  group: "source" | "filter" | "transform" | "output";
  label: string;
  description: string;
}

export interface WfNode {
  id: string;
  kind: NodeKind;
  label?: string;
  params?: Record<string, unknown>;
  position?: { x: number; y: number };
}

export interface WfEdge {
  id?: string;
  source: string;
  target: string;
}

export interface WfGraph {
  version: number;
  nodes: WfNode[];
  edges: WfEdge[];
}

export interface Workflow {
  id: number;
  name: string;
  description?: string;
  graph: WfGraph;
  schedule: "manual" | "after_close";
  lastRunAt?: string;
  lastStatus?: string;
  invalid?: string;
  createdAt: string;
  updatedAt: string;
}

export interface NodeLog {
  nodeId: string;
  kind: NodeKind;
  label: string;
  status: "ok" | "failed" | "skipped" | "dry_run";
  in: number;
  out: number;
  ms: number;
  message?: string;
}

export interface WfItem {
  symbol: string;
  values?: ScanValue[];
}

export interface WfOutput {
  nodeId: string;
  kind: NodeKind;
  label: string;
  title?: string;
  items: WfItem[];
  applied: boolean;
  message?: string;
}

export interface WorkflowRun {
  id: number;
  workflowId: number;
  trigger: "manual" | "schedule" | "test";
  sessionDate?: string;
  status: "running" | "ok" | "failed";
  dryRun: boolean;
  asOf?: string;
  error?: string;
  log: NodeLog[];
  outputs?: WfOutput[];
  startedAt: string;
  finishedAt?: string;
}

export interface WorkflowRunResult {
  status: "ok" | "failed";
  error?: string;
  asOf?: string;
  dryRun: boolean;
  log: NodeLog[];
  outputs: WfOutput[];
}

const pf = (id: number) => `/api/v1/portfolios/${id}`;

export const quantApi = {
  monteCarlo: (portfolioId: number, req: MCRequest) => fetchJSON<MCResult>(`${pf(portfolioId)}/montecarlo`, json("POST", req)),
  optimise: (portfolioId: number, req: OptimiseRequest) => fetchJSON<OptResult>(`${pf(portfolioId)}/optimise`, json("POST", req)),
  optimiseUniverse: (req: OptimiseRequest) => fetchJSON<OptResult>("/api/v1/quant/optimise", json("POST", req)),
  stress: (portfolioId: number, req: StressRequest) => fetchJSON<StressReport>(`${pf(portfolioId)}/stress`, json("POST", req)),
  scenarios: () => fetchJSON<{ scenarios: Scenario[] }>("/api/v1/quant/scenarios"),
  avgCost: (req: AvgCostRequest) => fetchJSON<AvgCostResult>("/api/v1/quant/avg-cost", json("POST", req)),
  dca: (req: DCARequest) => fetchJSON<DCAResult>("/api/v1/quant/dca", json("POST", req)),

  baskets: () => fetchJSON<{ baskets: Basket[]; personal: boolean }>("/api/v1/baskets"),
  saveBasket: (b: BasketInput, id?: number) =>
    fetchJSON<Basket>(id ? `/api/v1/baskets/${id}` : "/api/v1/baskets", json("POST", b)),
  deleteBasket: (id: number) => fetchJSON<{ deleted: number }>(`/api/v1/baskets/${id}`, { method: "DELETE" }),
  basketSeries: (id: number) => fetchJSON<{ basket: Basket; series: BasketResult }>(`/api/v1/baskets/${id}/series`),
  previewBasket: (b: BasketInput) => fetchJSON<{ basket: Basket; series: BasketResult }>("/api/v1/baskets/preview", json("POST", b)),

  scannerCatalog: () => fetchJSON<ScannerCatalog>("/api/v1/scanner/catalog"),
  scan: (rule: Rule, universe: ScanUniverse) => fetchJSON<ScanResult>("/api/v1/scanner/run", json("POST", { rule, universe })),
  scannerRules: () => fetchJSON<{ rules: ScannerRule[]; personal: boolean }>("/api/v1/scanner/rules"),
  saveScannerRule: (r: ScannerRuleInput, id?: number) =>
    fetchJSON<ScannerRule>(id ? `/api/v1/scanner/rules/${id}` : "/api/v1/scanner/rules", json("POST", r)),
  deleteScannerRule: (id: number) => fetchJSON<{ deleted: number }>(`/api/v1/scanner/rules/${id}`, { method: "DELETE" }),
  runScannerRule: (id: number) => fetchJSON<{ run: ScannerRun; result: ScanResult }>(`/api/v1/scanner/rules/${id}/run`, json("POST")),
  scannerRuns: (id: number) => fetchJSON<{ runs: ScannerRun[] }>(`/api/v1/scanner/rules/${id}/runs`),
  scannerRun: (runId: number) => fetchJSON<ScannerRun>(`/api/v1/scanner/runs/${runId}`),

  workflowCatalog: () =>
    fetchJSON<{ nodes: NodeSpec[]; presets: PresetRef[]; limits: { nodes: number; edges: number } }>("/api/v1/workflows/catalog"),
  workflows: () => fetchJSON<{ workflows: Workflow[]; personal: boolean }>("/api/v1/workflows"),
  saveWorkflow: (w: { name: string; description?: string; graph: WfGraph; schedule: Workflow["schedule"] }, id?: number) =>
    fetchJSON<Workflow>(id ? `/api/v1/workflows/${id}` : "/api/v1/workflows", json("POST", w)),
  deleteWorkflow: (id: number) => fetchJSON<{ deleted: number }>(`/api/v1/workflows/${id}`, { method: "DELETE" }),
  runWorkflow: (id: number, dryRun = false) =>
    fetchJSON<{ run: WorkflowRun; result: WorkflowRunResult }>(`/api/v1/workflows/${id}/run${dryRun ? "?dryRun=1" : ""}`, json("POST")),
  workflowRuns: (id: number) => fetchJSON<{ runs: WorkflowRun[] }>(`/api/v1/workflows/${id}/runs`),
  workflowRun: (runId: number) => fetchJSON<WorkflowRun>(`/api/v1/workflow-runs/${runId}`),
  workflowReportUrl: (runId: number) => `/api/v1/workflow-runs/${runId}/report.csv`,
};
