import { fetchJSON } from "@/lib/api";
import { apiFetch } from "@/lib/session";
import { t } from "@/lib/i18n";

// External alert channels and keyword monitors (backend:
// internal/api/channels_handlers.go, internal/notify, internal/keywords).
// The server never returns channel targets or provider secrets; labels are masked.

export type ChannelName = "telegram" | "email" | "whatsapp" | "webhook";

export const CHANNELS: ChannelName[] = ["telegram", "email", "whatsapp", "webhook"];

export const CHANNEL_LABEL: Record<ChannelName, string> = {
  telegram: "Telegram",
  get email() { return t("alerts.ch.email"); },
  whatsapp: "WhatsApp",
  webhook: "Webhook",
};

export interface ChannelSettings {
  channel: ChannelName;
  label?: string;
  verified: boolean;
  enabled: boolean;
  pendingLabel?: string;
  codeExpiresAt?: string;
  lastStatus?: string;
  lastSuccessAt?: string;
  lastError?: string;
  failures: number;
  updatedAt: string;
}

export interface ChannelView {
  channel: ChannelName;
  available: boolean;
  reason?: string;
  provider?: string;
  botUsername?: string;
  linked: boolean;
  settings?: ChannelSettings;
}

export interface ChannelsResponse {
  channels: ChannelView[];
  maxPerHour: number;
  personal: boolean;
  link?: { deepLink: string; code: string; bot: string; expiresAt: string };
  sentTo?: string;
  expiresAt?: string;
}

export interface DeliveryRecord {
  id: number;
  eventId: number;
  channel: ChannelName;
  status: "pending" | "sending" | "delivered" | "failed" | "skipped";
  attempts: number;
  nextAttemptAt?: string;
  lastError?: string;
  detail?: string;
  deliveredAt?: string;
  createdAt: string;
}

export interface ChannelTestResult {
  channel: ChannelName;
  ok: boolean;
  detail?: string;
  error?: string;
  at: string;
}

export interface MatchSpan {
  field: "title" | "summary";
  start: number;
  end: number;
  jsStart: number;
  jsEnd: number;
  term: string;
}

export type MonitorSource = "news" | "announcement" | "filing";

export interface KeywordMonitor {
  id: number;
  name: string;
  terms: string[];
  exclude: string[];
  symbols: string[];
  categories: string[];
  mode: "any" | "all";
  sources: MonitorSource[];
  channels: ChannelName[];
  push: boolean;
  active: boolean;
  matchCount: number;
  lastMatchAt?: string;
  createdAt: string;
  updatedAt: string;
}

export interface MonitorInput {
  name?: string;
  terms: string[];
  exclude?: string[];
  symbols?: string[];
  categories?: string[];
  mode?: "any" | "all";
  sources?: MonitorSource[];
  channels?: ChannelName[];
  push?: boolean;
  active?: boolean;
}

export interface MonitorPreset {
  key: string;
  label: string;
  description: string;
  phrases: string[];
}

export interface MonitorPresets {
  presets: MonitorPreset[];
  sources: { value: MonitorSource; label: string }[];
  limits: { monitors: number; terms: number; symbols: number };
  syntax: string;
}

export interface MonitorHit {
  id: number;
  monitorId: number;
  monitorName?: string;
  source: MonitorSource;
  itemKey: string;
  title: string;
  summary?: string;
  link?: string;
  symbol?: string;
  publisher?: string;
  matched: string[];
  spans: MatchSpan[];
  publishedAt?: string;
  backfill: boolean;
  eventId?: number;
  createdAt: string;
}

export interface MonitorPreviewHit {
  source: MonitorSource;
  title: string;
  summary?: string;
  link?: string;
  symbol?: string;
  publisher?: string;
  matched: string[];
  spans: MatchSpan[];
  publishedAt?: string;
  date?: string;
}

const json = (body: unknown): RequestInit => ({
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const channelsApi = {
  list: () => fetchJSON<ChannelsResponse>("/api/v1/channels"),
  linkTelegram: () => fetchJSON<ChannelsResponse>("/api/v1/channels/telegram/link", { method: "POST" }),
  verify: (channel: "email" | "whatsapp", target: string) =>
    fetchJSON<ChannelsResponse>(`/api/v1/channels/${channel}/verify`, {
      method: "POST",
      ...json(channel === "email" ? { address: target } : { phone: target }),
    }),
  confirm: (channel: "email" | "whatsapp", code: string) =>
    fetchJSON<ChannelsResponse>(`/api/v1/channels/${channel}/confirm`, { method: "POST", ...json({ code }) }),
  setWebhook: (url: string) => fetchJSON<ChannelsResponse>("/api/v1/channels/webhook", { method: "PUT", ...json({ url }) }),
  setEnabled: (channel: ChannelName, enabled: boolean) =>
    fetchJSON<ChannelsResponse>(`/api/v1/channels/${channel}`, { method: "PATCH", ...json({ enabled }) }),
  remove: (channel: ChannelName) => fetchJSON<ChannelsResponse>(`/api/v1/channels/${channel}`, { method: "DELETE" }),
  test: (channel: ChannelName) => fetchJSON<ChannelTestResult>(`/api/v1/channels/${channel}/test`, { method: "POST" }),
};

export const monitorsApi = {
  list: () => fetchJSON<{ monitors: KeywordMonitor[]; limit: number; personal: boolean }>("/api/v1/monitors"),
  presets: () => fetchJSON<MonitorPresets>("/api/v1/monitors/presets"),
  create: (m: MonitorInput) => fetchJSON<KeywordMonitor>("/api/v1/monitors", { method: "POST", ...json(m) }),
  update: (id: number, m: MonitorInput) => fetchJSON<KeywordMonitor>(`/api/v1/monitors/${id}`, { method: "PUT", ...json(m) }),
  patch: (id: number, p: { active?: boolean; push?: boolean; channels?: ChannelName[] }) =>
    fetchJSON<KeywordMonitor>(`/api/v1/monitors/${id}`, { method: "PATCH", ...json(p) }),
  remove: async (id: number) => {
    const res = await apiFetch(`/api/v1/monitors/${id}`, { method: "DELETE" });
    if (!res.ok && res.status !== 404) throw new Error(`DELETE monitor ${res.status}`);
  },
  preview: (m: MonitorInput) =>
    fetchJSON<{ hits: MonitorPreviewHit[]; scanned: number }>("/api/v1/monitors/preview", { method: "POST", ...json(m) }),
  hits: (opts: { monitor?: number; before?: number; limit?: number } = {}) => {
    const q = new URLSearchParams();
    if (opts.monitor) q.set("monitor", String(opts.monitor));
    if (opts.before) q.set("before", String(opts.before));
    if (opts.limit) q.set("limit", String(opts.limit));
    return fetchJSON<{ hits: MonitorHit[] }>(`/api/v1/monitors/hits?${q}`);
  },
};

export const channelKeys = {
  channels: ["alert-channels"] as const,
  monitors: ["keyword-monitors"] as const,
  presets: ["keyword-presets"] as const,
  hits: ["keyword-hits"] as const,
};

/** Split text into plain and highlighted parts using UTF-16 spans for one field. */
export function highlightParts(text: string, spans: MatchSpan[], field: "title" | "summary"): { text: string; hit?: string }[] {
  const list = spans.filter((s) => s.field === field && s.jsEnd > s.jsStart).sort((a, b) => a.jsStart - b.jsStart);
  const out: { text: string; hit?: string }[] = [];
  let pos = 0;
  for (const s of list) {
    if (s.jsStart < pos || s.jsEnd > text.length) continue;
    if (s.jsStart > pos) out.push({ text: text.slice(pos, s.jsStart) });
    out.push({ text: text.slice(s.jsStart, s.jsEnd), hit: s.term });
    pos = s.jsEnd;
  }
  if (pos < text.length) out.push({ text: text.slice(pos) });
  return out;
}

/** Comma- or newline-separated input to a clean list. */
export function splitTerms(raw: string): string[] {
  return raw
    .split(/[,\n]/)
    .map((t) => t.trim())
    .filter(Boolean);
}
