import { fetchJSON, type Announcement, type NewsItem } from "@/lib/api";

// Ticker-tagged news (backend: internal/macro/tagger.go, internal/store/news_tags.go).

export interface NewsTag {
  symbol: string;
  companyCode: string;
  company: string;
  match: string;
  kind: "name" | "alias" | "ticker";
  in: "headline" | "summary";
}

export interface TaggedNewsItem extends NewsItem {
  tags: NewsTag[];
  origin?: "wire" | "search";
}

export interface TickerCount {
  symbol: string;
  company: string;
  count: number;
}

export interface TaggedNewsPayload {
  symbol?: string;
  count: number;
  items: TaggedNewsItem[];
  tickers: TickerCount[];
  archived: number;
  method: string;
}

export interface CompanyNewsPayload {
  symbol: string;
  company: string;
  matchNames: string[];
  media: TaggedNewsItem[];
  announcements: Announcement[];
  searchNote?: string;
  method: string;
  asOf: string;
}

export const newsApi = {
  tagged: (symbol?: string, limit = 150) =>
    fetchJSON<TaggedNewsPayload>(
      `/api/v1/news/tagged?limit=${limit}${symbol ? `&symbol=${encodeURIComponent(symbol)}` : ""}`
    ),
  company: (symbol: string) => fetchJSON<CompanyNewsPayload>(`/api/v1/stocks/${encodeURIComponent(symbol)}/news`),
};
