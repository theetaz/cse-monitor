// Client for the chart API (/api/v1/charts). Bars, indicators, comparisons,
// events and signals are all computed by the Go backend from stored daily
// candles; the browser only draws them.
import { fetchJSON } from "@/lib/api";

export type ChartInterval = "D" | "W" | "M";
export type ChartStyle = "candles" | "bars" | "line" | "area";

export interface ChartBar {
  t: string;
  /** Real session open, or null when CSE published none. */
  o: number | null;
  h: number;
  l: number;
  c: number;
  v: number;
  provisional?: boolean;
}

export interface IndicatorPoint {
  t: string;
  v: number;
}

export interface IndicatorLine {
  key: string;
  label: string;
  style: "line" | "dashed" | "histogram" | "dots";
  points: IndicatorPoint[];
}

export interface IndicatorResult {
  key: string;
  id: string;
  label: string;
  pane: "price" | "separate";
  params: number[];
  levels?: number[];
  lines: IndicatorLine[];
  note?: string;
}

export interface RangeInfo {
  id: string;
  covered: boolean;
}

export interface ChartMetaInfo {
  source: string;
  historyFrom?: string;
  historyTo?: string;
  dailyBars: number;
  barsWithOpen: number;
  openCoverage: "all" | "partial" | "none";
  ranges: RangeInfo[];
  notes?: string[];
}

export interface ChartResponse {
  symbol: string;
  interval: ChartInterval;
  range: string;
  from?: string;
  to?: string;
  bars: ChartBar[];
  indicators: IndicatorResult[];
  meta: ChartMetaInfo;
}

export interface IndicatorParamDef {
  key: string;
  label: string;
  default: number;
  min: number;
  max: number;
  step: number;
}

export interface IndicatorDef {
  id: string;
  name: string;
  short: string;
  group: "trend" | "momentum" | "volatility" | "volume";
  pane: "price" | "separate";
  params: IndicatorParamDef[];
  lines: { key: string; label: string; style: string }[];
  levels?: number[];
  needsVolume?: boolean;
  description: string;
}

export interface ChartSettings {
  indicators: string[];
  style: ChartStyle;
  interval: ChartInterval;
  range: string;
  showVolume: boolean;
  showEvents: boolean;
  eventKinds: string[];
  compare: string[];
}

export interface ChartCatalog {
  indicators: IndicatorDef[];
  ranges: string[];
  intervals: ChartInterval[];
  eventKinds: string[];
  defaults: ChartSettings;
  maxCompare: number;
}

export interface CompareSeries {
  key: string;
  label: string;
  kind: "stock" | "index" | "basket";
  baseDate?: string;
  baseClose?: number;
  lastClose?: number;
  changePct: number;
  points: IndicatorPoint[];
  note?: string;
}

export interface CompareResponse {
  range: string;
  interval: ChartInterval;
  baseDate?: string;
  to?: string;
  series: CompareSeries[];
  note: string;
}

export interface EventField {
  label: string;
  value: string;
}

export interface ChartEvent {
  id: string;
  date: string;
  kind: string;
  marker: string;
  title: string;
  fields?: EventField[];
  announcementId?: number;
  url?: string;
  source: string;
}

export interface ChartEventsResponse {
  symbol: string;
  events: ChartEvent[];
  sources: Record<string, number | null>;
  notes?: string[];
}

export interface SignalLine {
  key: string;
  label: string;
  style: string;
  points: IndicatorPoint[];
}

export interface SignalReading {
  id: string;
  title: string;
  value: string;
  tone: "positive" | "negative" | "neutral" | "n/a";
  summary: string;
  facts?: EventField[];
  lines?: SignalLine[];
  levels?: number[];
}

export interface PriceLevel {
  kind: "support" | "resistance";
  price: number;
  low: number;
  high: number;
  touches: number;
  lastTouch: string;
  distancePct: number;
}

export interface SignalsResponse {
  symbol: string;
  asOf?: string;
  close?: number;
  bars: number;
  readings: SignalReading[];
  levels: PriceLevel[];
  levelsNote: string;
  heuristic: string;
}

export type DrawingKind = "hline" | "trend" | "rect" | "text";

export interface DrawingPoint {
  t: string;
  p: number;
}

export interface ChartDrawing {
  id: number;
  symbol: string;
  kind: DrawingKind;
  points: DrawingPoint[];
  text?: string;
  color?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface MarketIndexInfo {
  code: string;
  name: string;
  kind: string;
  days: number;
  from?: string;
  to?: string;
}

const enc = encodeURIComponent;

export const chartsApi = {
  catalog: () => fetchJSON<ChartCatalog>("/api/v1/charts/catalog"),
  chart: (symbol: string, range: string, interval: ChartInterval, indicators: string[]) => {
    const qs = new URLSearchParams({ range, interval });
    for (const ind of indicators) qs.append("ind", ind);
    return fetchJSON<ChartResponse>(`/api/v1/charts/${enc(symbol)}?${qs.toString()}`);
  },
  compare: (symbols: string[], range: string, interval: ChartInterval) =>
    fetchJSON<CompareResponse>(
      `/api/v1/charts/compare?${new URLSearchParams({ symbols: symbols.join(","), range, interval }).toString()}`
    ),
  events: (symbol: string) => fetchJSON<ChartEventsResponse>(`/api/v1/charts/${enc(symbol)}/events`),
  signals: (symbol: string) => fetchJSON<SignalsResponse>(`/api/v1/charts/${enc(symbol)}/signals`),
  settings: () =>
    fetchJSON<{ settings: ChartSettings; personal: boolean; saved?: boolean }>("/api/v1/charts/settings"),
  saveSettings: (s: ChartSettings) =>
    fetchJSON<{ settings: ChartSettings }>("/api/v1/charts/settings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(s),
    }),
  drawings: (symbol: string) =>
    fetchJSON<{ drawings: ChartDrawing[]; personal: boolean }>(`/api/v1/charts/${enc(symbol)}/drawings`),
  saveDrawing: (symbol: string, d: Omit<ChartDrawing, "id" | "symbol"> & { id?: number }) =>
    fetchJSON<ChartDrawing>(`/api/v1/charts/${enc(symbol)}/drawings`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(d),
    }),
  deleteDrawing: (symbol: string, id: number) =>
    fetchJSON<{ deleted: number }>(`/api/v1/charts/${enc(symbol)}/drawings/${id}`, { method: "DELETE" }),
  clearDrawings: (symbol: string) =>
    fetchJSON<{ deleted: number }>(`/api/v1/charts/${enc(symbol)}/drawings`, { method: "DELETE" }),
  indices: () => fetchJSON<{ count: number; indices: MarketIndexInfo[] }>("/api/v1/indices"),
};
