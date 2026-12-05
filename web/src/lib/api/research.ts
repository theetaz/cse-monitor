// Named watchlists, private stock notes and two-stock compare
// (backend: internal/api/watchlists_notes_handlers.go).
import { fetchJSON } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";

export interface Watchlist {
  id: number;
  name: string;
  isDefault: boolean;
  symbols: string[];
  createdAt: string;
}

export interface StockNote {
  symbol: string;
  body: string;
  exists: boolean;
  personal?: boolean;
  createdAt?: string;
  updatedAt?: string;
}

export interface CompareSide {
  symbol: string;
  name: string;
  sector?: string;
  sectorSource?: string;
  price: number | null;
  /** Set when the price is a stored close rather than the live quote. */
  priceSource?: string;
  change: number | null;
  pct: number | null;
  marketCap: number | null;
  turnover: number;
  valuation: {
    pe?: number | null;
    peBasis?: string;
    pb?: number | null;
    pbBasis?: string;
    dividendYield?: number | null;
    dividendYieldBasis?: string;
    dpsTtm?: number | null;
    unverified?: boolean;
  };
  fundamentals: {
    epsTtm?: number | null;
    epsBasis?: string;
    profitTtm?: number | null;
    navPerShare?: number | null;
    navBasis?: string;
    roe?: number | null;
    roeBasis?: string;
    entity?: string;
    unverified?: boolean;
    navAsOf?: string;
    epsPeriodEnd?: string;
    reason?: string;
  };
  technicals: { rsi14?: number | null; sma50DiffPct?: number | null };
  returns: Record<"1M" | "3M" | "6M" | "YTD" | "1Y", number | null>;
  high52w: number | null;
  low52w: number | null;
  volatility1y: number | null;
  bars: number;
  lastBar?: string;
}

export interface CompareResponse {
  a: CompareSide;
  b: CompareSide;
  series: { date: string; a: number | null; b: number | null }[];
  commonDays: number;
  correlation: number | null;
  basis: string;
}

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

async function del(url: string): Promise<void> {
  const res = await apiFetch(url, { method: "DELETE" });
  if (!res.ok) throw new Error(await apiErrorMessage(res));
}

export const researchApi = {
  watchlists: () => fetchJSON<{ watchlists: Watchlist[]; personal: boolean }>("/api/v1/watchlists"),
  createWatchlist: (name: string, symbols: string[] = []) =>
    fetchJSON<Watchlist>("/api/v1/watchlists", json("POST", { name, symbols })),
  updateWatchlist: (id: number, body: { name?: string; makeDefault?: boolean }) =>
    fetchJSON<{ updated: number }>(`/api/v1/watchlists/${id}`, json("POST", body)),
  deleteWatchlist: (id: number) => del(`/api/v1/watchlists/${id}`),
  addToWatchlist: (id: number, symbol: string) =>
    fetchJSON<{ symbol: string }>(`/api/v1/watchlists/${id}/symbols`, json("POST", { symbol })),
  removeFromWatchlist: (id: number, symbol: string) =>
    del(`/api/v1/watchlists/${id}/symbols/${encodeURIComponent(symbol)}`),
  notes: () => fetchJSON<{ notes: StockNote[]; personal: boolean }>("/api/v1/notes"),
  note: (symbol: string) => fetchJSON<StockNote>(`/api/v1/notes/${encodeURIComponent(symbol)}`),
  saveNote: (symbol: string, body: string) =>
    fetchJSON<StockNote>(`/api/v1/notes/${encodeURIComponent(symbol)}`, json("POST", { body })),
  compare: (a: string, b: string) =>
    fetchJSON<CompareResponse>(`/api/v1/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`),
};
