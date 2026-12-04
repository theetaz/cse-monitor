export interface IndexQuote {
  value: number;
  high: number;
  low: number;
  change: number;
  pct: number;
  timestamp: number;
}

export interface MarketBreadth {
  advancers: number;
  decliners: number;
  unchanged: number;
  total: number;
}

export interface FXRate {
  pair: string;
  rate: number;
  date: string;
  source: string;
}

export interface ChartPoint {
  t: number;
  date: string;
  p: number;
  h?: number;
  l?: number;
  q?: number;
}

export interface MarketOverview {
  capturedAt: string;
  marketStatus: string;
  isOpen: boolean;
  turnover: number;
  shareVolume: number;
  trades: number;
  tradeDateMs: number;
  aspi: IndexQuote;
  snp: IndexQuote;
  aspiChart: ChartPoint[];
  breadth: MarketBreadth;
  fxUsd?: FXRate;
}

export interface StockQuote {
  id: number;
  symbol: string;
  shortSymbol: string;
  name: string;
  price: number;
  prevClose: number;
  open: number;
  high: number;
  low: number;
  change: number;
  pct: number;
  volume: number;
  trades: number;
  turnover: number;
  marketCap: number;
  crossingVolume: number;
  crossingTrades: number;
  lastTradedTime: number;
  logoUrl?: string;
}

export interface SectorQuote {
  sectorId: number;
  symbol: string;
  name: string;
  indexName: string;
  value: number;
  change: number;
  pct: number;
  prevClose: number;
  turnover: number;
  volume: number;
  trades: number;
}

export interface Announcement {
  id: number;
  announcementId: number;
  date: string;
  dateIso: string;
  timestamp: number;
  category: string;
  company: string;
  symbol?: string;
  remarks?: string;
}

export interface AnnouncementDetail {
  id: number;
  type: string;
  date: string;
  remarks: string;
  recordDate?: string;
  xdDate?: string;
  paymentDate?: string;
  agmDate?: string;
}

export interface FinancialReport {
  id: number;
  type: "annual" | "quarterly" | "filing";
  title: string;
  company?: string;
  symbol?: string;
  uploadedDate: string;
  dateIso?: string;
  pdfUrl: string;
}

export interface NewsItem {
  title: string;
  link: string;
  source: string;
  category?: string;
  date: string;
  dateIso: string;
  summary?: string;
}

export interface Director {
  name: string;
  role?: string;
}

export interface CompanyDetail {
  id: number;
  securityId: number;
  symbol: string;
  name: string;
  isin?: string;
  issueDate?: string;
  quantityIssued: number;
  price: number;
  prevClose: number;
  change: number;
  pct: number;
  high: number;
  low: number;
  wtdHigh: number;
  wtdLow: number;
  mtdHigh: number;
  mtdLow: number;
  ytdHigh: number;
  ytdLow: number;
  p12High: number;
  p12Low: number;
  allHigh: number;
  allLow: number;
  todayVolume: number;
  todayTurnover: number;
  todayTrades: number;
  marketCap: number;
  marketCapPct: number;
  betaAspi: number;
  betaSl20: number;
  businessSummary?: string;
  directors?: Director[];
}

export interface TechnicalSummary {
  rsi14: number;
  rsiLabel: string;
  sma20: number;
  sma50: number;
  sma50DiffPct: number;
  macd: number;
  macdSignal: number;
  macdHist: number;
  macdBias: string;
  atr14Pct: number;
  return1W: number;
  return1M: number;
  return3M: number;
  return1Y: number;
  volumeRatio: number;
  turnoverMedian: number;
  sparkline90d?: number[];
}

export interface CorrelatedEvent {
  id: string;
  dateIso: string;
  t: number;
  price: number;
  movePct: number;
  kind: "spike" | "drop" | "dividend" | "filing" | "news";
  headline: string;
  explanation: string;
  announcements?: Announcement[];
  news?: NewsItem[];
}

export interface StockExplorerPayload {
  symbol: string;
  period: string;
  quote?: StockQuote;
  detail?: CompanyDetail;
  chart: ChartPoint[];
  technicals?: TechnicalSummary;
  events: CorrelatedEvent[];
  announcements: Announcement[];
  financials: FinancialReport[];
  news: NewsItem[];
  capturedAt: string;
}

async function fetchJSON<T>(url: string): Promise<T> {
  const res = await fetch(url);
  if (!res.ok) {
    throw new Error(`API ${res.status}: ${await res.text()}`);
  }
  return res.json() as Promise<T>;
}

export const api = {
  overview: () => fetchJSON<MarketOverview>("/api/v1/market/overview"),
  stocks: () => fetchJSON<{ count: number; stocks: StockQuote[] }>("/api/v1/market/stocks"),
  sectors: () => fetchJSON<{ count: number; sectors: SectorQuote[] }>("/api/v1/market/sectors"),
  wireAnnouncements: () =>
    fetchJSON<{ announcements: Announcement[]; financials: FinancialReport[] }>("/api/v1/wire/announcements"),
  wireNews: () => fetchJSON<{ news: NewsItem[] }>("/api/v1/wire/news"),
  explorer: (symbol: string, period: string) =>
    fetchJSON<StockExplorerPayload>(
      `/api/v1/stocks/${encodeURIComponent(symbol)}/explorer?period=${encodeURIComponent(period)}`
    ),
  announcementDetail: (id: number) => fetchJSON<AnnouncementDetail>(`/api/v1/announcements/${id}`),
  contextText: async (format: "md" | "json", symbol?: string): Promise<string> => {
    const params = new URLSearchParams({ format });
    if (symbol) params.set("symbol", symbol);
    const res = await fetch(`/api/v1/context?${params.toString()}`);
    if (!res.ok) throw new Error(`Context ${res.status}`);
    if (format === "json") {
      return JSON.stringify(await res.json(), null, 2);
    }
    return res.text();
  },
};
