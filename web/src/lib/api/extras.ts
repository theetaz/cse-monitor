// Phase 4 extras (roadmap 4.4 and 4.6): world markets and FX board, food
// prices and tourism, trade partners, and private broker-call notes
// (backend: internal/api/extras_handlers.go, internal/worldmkt). Every value
// comes from the Go backend with its source and as-of date, or null with a
// reason.
import { fetchJSON } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";

export interface SeriesPoint {
  date: string;
  value: number;
}

export interface BoardItem {
  id: string;
  label: string;
  group: string;
  unit: string;
  frequency: "daily" | "weekly" | "monthly" | "annual";
  source: string;
  sourceUrl: string;
  asOfBasis: string;
  note?: string;
  derived?: boolean;
  region?: string;
  value: number | null;
  prev?: number | null;
  change?: number | null;
  changePct?: number | null;
  asOf?: string;
  prevAsOf?: string;
  stale?: boolean;
  reason?: string;
  extra?: Record<string, number>;
  spark?: SeriesPoint[];
}

export interface BoardGroup {
  id: string;
  title: string;
  items: BoardItem[];
}

export interface DataGap {
  item: string;
  group: string;
  reason: string;
  checked?: string[];
}

export interface WorldBoard {
  generatedAt: string;
  groups: BoardGroup[];
  gaps: DataGap[];
  note: string;
}

export interface FoodPrice {
  seriesId: string;
  commodity: string;
  category: string;
  unit: string;
  price: number;
  asOf: string;
  momPct?: number | null;
  yoyPct?: number | null;
  history: SeriesPoint[];
}

export interface FoodTourism {
  generatedAt: string;
  tourism: {
    series: SeriesPoint[];
    latest: SeriesPoint | null;
    momPct?: number | null;
    yoyPct?: number | null;
    ytd?: number | null;
    ytdMonths?: number;
    source: string;
    sourceUrl: string;
    reason?: string;
  };
  foodInflation: {
    food: SeriesPoint[];
    nonFood: SeriesPoint[];
    source: string;
    sourceUrl: string;
    reason?: string;
  };
  retail: {
    market: string;
    asOf?: string;
    stale: boolean;
    items: FoodPrice[];
    source: string;
    sourceUrl: string;
    reason?: string;
  };
  global: BoardItem[];
  gaps: DataGap[];
}

export interface ListedCompany {
  symbol: string;
  name: string;
  sector: string;
  marketCap: number;
}

export interface TradeEntry {
  code: string;
  name: string;
  iso3?: string;
  valueUsd: number;
  sharePct: number;
  prevUsd?: number | null;
  yoyPct?: number | null;
  exposure?: { theme: string; companies: ListedCompany[] } | null;
}

export interface TradeSide {
  totalUsd: number | null;
  prevTotalUsd?: number | null;
  yoyPct?: number | null;
  partners: TradeEntry[];
  products: TradeEntry[];
}

export interface TradeView {
  year: number;
  prevYear?: number;
  exports: TradeSide;
  imports: TradeSide;
  source: string;
  sourceUrl: string;
  fetchedAt?: string;
  exposureNote: string;
  reason?: string;
}

export type BrokerRating = "buy" | "accumulate" | "hold" | "reduce" | "sell" | "not_rated";

export interface BrokerCallInput {
  symbol: string;
  broker: string;
  rating: BrokerRating;
  targetPrice: number | null;
  priceAtCall: number | null;
  callDate: string;
  horizon: string;
  sourceUrl: string;
  note: string;
}

export interface BrokerCall extends BrokerCallInput {
  id: number;
  createdAt: string;
  updatedAt: string;
  lastPrice: number | null;
  upsidePct: number | null;
  sinceCallPct: number | null;
  targetReached: boolean | null;
}

export interface BrokerCallList {
  personal: boolean;
  calls: BrokerCall[];
  ratings: BrokerRating[];
  note: string;
}

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const extrasApi = {
  worldBoard: () => fetchJSON<WorldBoard>("/api/v1/world/board"),
  foodTourism: () => fetchJSON<FoodTourism>("/api/v1/world/food-tourism"),
  trade: () => fetchJSON<TradeView>("/api/v1/world/trade"),
  brokerCalls: (symbol?: string) =>
    fetchJSON<BrokerCallList>(`/api/v1/broker-calls${symbol ? `?symbol=${encodeURIComponent(symbol)}` : ""}`),
  createBrokerCall: (body: BrokerCallInput) => fetchJSON<BrokerCall>("/api/v1/broker-calls", json("POST", body)),
  updateBrokerCall: (id: number, body: BrokerCallInput) =>
    fetchJSON<BrokerCall>(`/api/v1/broker-calls/${id}`, json("POST", body)),
  deleteBrokerCall: async (id: number) => {
    const res = await apiFetch(`/api/v1/broker-calls/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
  },
};
