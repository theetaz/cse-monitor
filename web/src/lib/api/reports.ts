// Company tear-sheet and weekly market wrap reports
// (backend: internal/api/reports_handlers.go, internal/reports).
import { fetchJSON } from "@/lib/api";

export interface ReportValue {
  label: string;
  value: number | null;
  text?: string;
  unit: "lkr" | "lkrBig" | "pct" | "spct" | "pp" | "x" | "int" | "text";
  basis?: string;
  asOf?: string;
  reason?: string;
}

export interface ReportSource {
  section: string;
  text: string;
  asOf?: string;
  url?: string;
}

export interface ReportTable {
  title: string;
  columns: string[];
  rows: { label: string; unit: ReportValue["unit"]; cells: (number | null)[] }[];
  note?: string;
}

export interface TearSheet {
  symbol: string;
  name: string;
  sector?: string;
  generatedAt: string;
  price: ReportValue;
  change: ReportValue;
  chart: { name: string; points: { date: string; value: number }[] }[];
  chartNote?: string;
  keyMetrics: ReportValue[];
  valuation: {
    graham: ReportValue[];
    dcf: ReportValue[];
    sector?: string;
    sectorMembers: number;
    sectorRows: { label: string; unit: string; value: number | null; median: number | null; percentile: number | null; position?: string; peers: number }[];
    reasons?: string[];
    disclaimer: string;
    available: boolean;
  };
  financials: ReportTable[];
  financialNote?: string;
  dividends: { years: ReportTable | null; events: unknown[]; basis?: string; reason?: string };
  ownership: { asOf?: string; summary: ReportValue[]; top: { rank: number; name: string; pct: number | null; shares: number; foreign: boolean }[]; label?: string; reason?: string };
  announcements: { date: string; category: string; remarks?: string }[];
  announcementsReason?: string;
  sources: ReportSource[];
  notes?: string[];
  disclaimer: string;
  sections: string[];
}

export interface MarketWrap {
  weekStart: string;
  weekEnd: string;
  sessions: string[];
  complete: boolean;
  generatedAt: string;
  indices: { code: string; name: string; close: number | null; weekPct: number | null; weekHigh: number | null; weekLow: number | null; ytdPct: number | null; reason?: string }[];
  aspiChart: { date: string; value: number }[];
  breadth: { weekAdvancers: number; weekDecliners: number; weekUnchanged: number; traded: number; basis: string };
  rotation: { code: string; name: string; weekPct: number | null; relativeToAspiPp: number | null; fourWeekPct: number | null }[];
  movers: { gainers: Mover[]; losers: Mover[]; active: Mover[]; basis: string; universe: number };
  foreign: { purchases: number | null; sales: number | null; net: number | null; sessions: number; reason?: string };
  announcements: { date: string; symbol?: string; company?: string; category: string; remarks?: string }[];
  announcementsNote?: string;
  dividends: { symbol: string; kind: string; dps: number | null; announcedOn?: string; xdDate?: string; paymentDate?: string }[];
  upcoming: UpcomingEvent[];
  sources: ReportSource[];
  notes?: string[];
  disclaimer: string;
  sections: string[];
}

export interface Mover {
  symbol: string;
  name: string;
  close: number;
  weekPct: number;
  turnover: number;
}

export interface UpcomingEvent {
  date: string;
  kind: "xd" | "payment" | "agm" | "holiday";
  symbol?: string;
  text: string;
}

export interface ReportWeek {
  weekStart: string;
  weekEnd: string;
  sessions: number;
  complete: boolean;
}

const enc = encodeURIComponent;

export const reportsApi = {
  tearSheet: (symbol: string) => fetchJSON<TearSheet>(`/api/v1/reports/tearsheet/${enc(symbol)}`),
  tearSheetPdfUrl: (symbol: string) => `/api/v1/reports/tearsheet/${enc(symbol)}/pdf`,
  marketWrap: (week?: string) => fetchJSON<MarketWrap>(`/api/v1/reports/market-wrap${week ? `?week=${enc(week)}` : ""}`),
  marketWrapPdfUrl: (week?: string) => `/api/v1/reports/market-wrap/pdf${week ? `?week=${enc(week)}` : ""}`,
  weeks: () => fetchJSON<{ weeks: ReportWeek[] }>("/api/v1/reports/market-wrap/weeks"),
  upcoming: (days = 14) => fetchJSON<{ events: UpcomingEvent[]; days: number; basis: string }>(`/api/v1/reports/upcoming?days=${days}`),
};

/** Starts a file download of a same-origin URL. */
export function downloadUrl(url: string) {
  const a = document.createElement("a");
  a.href = url;
  a.rel = "noopener";
  a.download = "";
  document.body.appendChild(a);
  a.click();
  a.remove();
}
