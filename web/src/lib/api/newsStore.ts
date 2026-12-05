import { fetchJSON, type NewsItem } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";

// Stored, clustered and scored news (backend: internal/newsintel, internal/store/news_*.go).
// Every sentiment value here is a lexicon heuristic unless `sentiment.ai` is present, which is
// an LLM label; the UI must say which.

export interface LexHit {
  term: string;
  weight: number;
}

export interface StoryAILabel {
  clusterKey: string;
  label: "positive" | "neutral" | "negative";
  score: number;
  rationale: string;
  model: string;
  itemCount: number;
  labelledAt: string;
}

export interface StorySentiment {
  score: number;
  label: "positive" | "neutral" | "negative";
  method: string;
  hits: LexHit[] | null;
  ai?: StoryAILabel;
}

export interface StorySource {
  source: string;
  publisher: string;
  title: string;
  link: string;
  published: string;
  feedKind: "wire" | "policy" | "user";
}

export interface StoryTicker {
  symbol: string;
  company: string;
}

export interface StoryView {
  key: string;
  title: string;
  link: string;
  source: string;
  summary?: string;
  firstSeen: string;
  lastSeen: string;
  dateIso: string;
  topic: string;
  theme?: string;
  tickers: StoryTicker[];
  sources: StorySource[];
  items: number;
  independent: number;
  sentiment: StorySentiment;
  flags: string[];
}

export interface NameCount {
  name: string;
  count: number;
}

export interface StoriesPayload {
  count: number;
  stories: StoryView[];
  items: number;
  hours: number;
  topics: NameCount[];
  clusterMethod: string;
  sentimentNote: string;
  stored: boolean;
  asOf: string;
}

export interface StoryBrief {
  key: string;
  title: string;
  link: string;
  firstSeen: string;
  independent: number;
  label: string;
  tickers: string[] | null;
}

export interface VelocitySpike {
  kind: "ticker" | "topic";
  key: string;
  recent: number;
  baselinePerDay: number;
  ratio: number;
  z: number;
  stories: StoryBrief[];
}

export interface TriangulatedStory extends StoryBrief {
  publishers: string[];
  spreadMinutes: number;
}

export interface NewsSignals {
  asOf: string;
  recentFrom: string;
  spikes: VelocitySpike[];
  triangulated: TriangulatedStory[];
  method: string;
  baselineDays: number;
  note?: string;
}

export interface TrendPoint {
  bucket: string;
  mean: number;
  stories: number;
  positive: number;
  negative: number;
  thin: boolean;
}

export interface TrendSeries {
  group: string;
  stories: number;
  mean: number;
  points: TrendPoint[];
}

export interface SentimentTrend {
  by: "category" | "sector";
  bucket: "day" | "week";
  from: string;
  to: string;
  buckets: string[];
  series: TrendSeries[];
  method: string;
}

export interface RiskComponent {
  id: string;
  name: string;
  weight: number;
  value: number | null;
  contribution: number | null;
  detail: string;
  reason?: string;
}

export interface RiskThemeRow {
  theme: string;
  stories: number;
  mean: number;
  negative: number;
}

export interface RiskModel {
  index: number | null;
  label: string;
  reason?: string;
  asOf: string;
  windowDays: number;
  stories: number;
  components: RiskComponent[];
  themes: RiskThemeRow[];
  activeTheme: string;
  method: string;
}

export interface UserFeed {
  id: number;
  url: string;
  title: string;
  siteUrl?: string;
  format: string;
  paused: boolean;
  lastFetchAt?: string;
  lastOkAt?: string;
  lastError?: string;
  failures: number;
  nextFetchAt: string;
  itemCount: number;
  createdAt: string;
}

export interface UserFeedsPayload {
  feeds: UserFeed[];
  personal: boolean;
  stored: boolean;
}

export interface FeedPreview {
  url: string;
  title: string;
  siteUrl?: string;
  format: string;
  items: number;
  sample: NewsItem[];
}

export interface ConcentrationDist {
  n: number;
  median: number | null;
  mean: number | null;
  p25: number | null;
  p75: number | null;
  capWeighted: number | null;
}

export interface QuarterConcentration {
  quarter: string;
  quarterEnd: string;
  companies: number;
  top5: ConcentrationDist;
  top10: ConcentrationDist;
  top20: ConcentrationDist;
  highlyConcentrated: number;
  thin: boolean;
}

export interface ConcentrationHistory {
  quarters: QuarterConcentration[];
  excluded: number;
  method: string;
  unavailable?: string;
}

export interface StoriesParams {
  hours?: number;
  symbol?: string;
  topic?: string;
  kind?: "wire" | "policy" | "";
  limit?: number;
}

function storiesQuery(p: StoriesParams = {}): string {
  const q = new URLSearchParams();
  if (p.hours) q.set("hours", String(p.hours));
  if (p.symbol) q.set("symbol", p.symbol);
  if (p.topic) q.set("topic", p.topic);
  if (p.kind) q.set("kind", p.kind);
  if (p.limit) q.set("limit", String(p.limit));
  const s = q.toString();
  return s ? `?${s}` : "";
}

const json = (body: unknown): RequestInit => ({
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const newsStoreApi = {
  stories: (p?: StoriesParams) => fetchJSON<StoriesPayload>(`/api/v1/news/stories${storiesQuery(p)}`),
  signals: () => fetchJSON<NewsSignals>("/api/v1/news/signals"),
  sentimentTrend: (by: "category" | "sector", bucket: "day" | "week", days: number) =>
    fetchJSON<SentimentTrend>(`/api/v1/news/sentiment-trend?by=${by}&bucket=${bucket}&days=${days}`),
  my: (p?: StoriesParams) => fetchJSON<StoriesPayload>(`/api/v1/news/my${storiesQuery(p)}`),
  feeds: () => fetchJSON<UserFeedsPayload>("/api/v1/news/feeds"),
  validateFeed: (url: string) =>
    fetchJSON<{ ok: true; preview: FeedPreview }>("/api/v1/news/feeds/validate", { method: "POST", ...json({ url }) }),
  addFeed: (url: string) => fetchJSON<UserFeed>("/api/v1/news/feeds", { method: "POST", ...json({ url }) }),
  setFeedPaused: (id: number, paused: boolean) =>
    fetchJSON<UserFeed>(`/api/v1/news/feeds/${id}`, { method: "PATCH", ...json({ paused }) }),
  refreshFeed: (id: number) => fetchJSON<UserFeed>(`/api/v1/news/feeds/${id}/refresh`, { method: "POST" }),
  deleteFeed: async (id: number) => {
    const res = await apiFetch(`/api/v1/news/feeds/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
  },
  concentrationHistory: () => fetchJSON<ConcentrationHistory>("/api/v1/ownership/concentration-history"),
};

/** Human label for a sentiment value with its provenance. */
export function sentimentSource(s: StorySentiment): "AI" | "heuristic" {
  return s.ai ? "AI" : "heuristic";
}
