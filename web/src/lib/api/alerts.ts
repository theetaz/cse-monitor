import { fetchJSON } from "@/lib/api";
import { apiFetch } from "@/lib/session";
import type { ChannelName, DeliveryRecord } from "@/lib/api/channels";
import { t } from "@/lib/i18n";

// Alert rules, notification centre, public topics and Web Push devices
// (backend: internal/api/alerts_handlers.go, internal/alerts).

export type AlertKind =
  | "price"
  | "level"
  | "round_level"
  | "pct_move"
  | "volume_spike"
  | "high_52w"
  | "low_52w"
  | "ma_cross"
  | "rsi"
  | "graham"
  | "pe_below"
  | "pb_below"
  | "pe_below_sector"
  | "pb_below_sector"
  | "dy_above"
  | "announcement"
  | "filing"
  | "crossing";

export type AlertScope = "symbol" | "watchlist" | "portfolio" | "market";
export type AlertRepeat = "once" | "every" | "daily";

export interface AlertOption {
  value: string;
  label: string;
}

export interface AlertKindSpec {
  kind: AlertKind;
  group: "price" | "technical" | "valuation" | "event";
  label: string;
  description: string;
  conditions?: AlertOption[];
  threshold: boolean;
  thresholdLabel?: string;
  unit?: string;
  defaultThreshold?: number;
  min: number;
  max?: number;
  scopes: AlertScope[];
  defaultRepeat: AlertRepeat;
  basis: string;
  eventDriven?: boolean;
}

export interface AlertTopic {
  key: string;
  label: string;
  description: string;
  subscribed?: boolean;
}

export interface AlertCatalog {
  kinds: AlertKindSpec[];
  categories: AlertOption[];
  topics: AlertTopic[];
  repeatModes: AlertOption[];
  scopes: AlertOption[];
  limit: number;
  minMarketCrossingValue: number;
  evaluation: string;
}

export interface AlertRule {
  id: number;
  kind: AlertKind;
  scope: AlertScope;
  symbol: string;
  condition: string;
  threshold: number;
  targetPrice: number;
  params: { label?: string };
  repeat: AlertRepeat;
  active: boolean;
  push: boolean;
  note?: string;
  webhookUrl?: string;
  webhookStatus?: string;
  triggerMsg?: string;
  triggered: boolean;
  triggeredAt?: string;
  fireCount: number;
  lastFiredAt?: string;
  createdAt: string;
  summary?: string;
  /** External channels the rule delivers to (besides in-app and push). */
  channels?: ChannelName[];
}

export interface NewAlertRule {
  kind: AlertKind;
  scope: AlertScope;
  symbol?: string;
  condition?: string;
  threshold?: number;
  params?: { label?: string };
  repeat?: AlertRepeat;
  note?: string;
  webhookUrl?: string;
  push?: boolean;
  channels?: ChannelName[];
}

export interface AlertEventRecord {
  id: number;
  alertId?: number;
  source: "alert" | "topic" | "test" | "monitor";
  kind: string;
  symbol?: string;
  title: string;
  message: string;
  value?: number;
  link?: string;
  data?: Record<string, unknown>;
  createdAt: string;
  readAt?: string;
  note?: string;
  /** External delivery attempts (Telegram, e-mail, WhatsApp, webhook). */
  deliveries?: DeliveryRecord[];
}

export interface PushConfig {
  enabled: boolean;
  publicKey?: string;
  reason?: string;
}

export interface PushDevice {
  id: number;
  endpointHost: string;
  userAgent?: string;
  createdAt: string;
  lastSuccessAt?: string;
  lastError?: string;
  failures: number;
}

export interface PushTestResponse {
  event?: AlertEventRecord;
  devices?: { deviceId: number; endpointHost: string; ok: boolean; status?: number; removed?: boolean; error?: string }[];
  pushEnabled: boolean;
  reason?: string;
}

const json = (body: unknown): RequestInit => ({
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const alertsApi = {
  catalog: () => fetchJSON<AlertCatalog>("/api/v1/alerts/catalog"),
  rules: () => fetchJSON<{ alerts: AlertRule[]; personal: boolean; limit: number }>("/api/v1/alerts"),
  create: (rule: NewAlertRule) => fetchJSON<AlertRule>("/api/v1/alerts", { method: "POST", ...json(rule) }),
  update: (id: number, patch: { active?: boolean; push?: boolean; note?: string; repeat?: AlertRepeat; channels?: ChannelName[] }) =>
    fetchJSON<AlertRule>(`/api/v1/alerts/${id}`, { method: "PATCH", ...json(patch) }),
  remove: async (id: number) => {
    const res = await apiFetch(`/api/v1/alerts/${id}`, { method: "DELETE" });
    if (!res.ok && res.status !== 404) throw new Error(`DELETE alert ${res.status}`);
  },
  topics: () => fetchJSON<{ topics: AlertTopic[] }>("/api/v1/alerts/topics"),
  setTopic: (topic: string, subscribed: boolean) =>
    fetchJSON<{ topic: string; subscribed: boolean }>(`/api/v1/alerts/topics/${encodeURIComponent(topic)}`, {
      method: "POST",
      ...json({ subscribed }),
    }),

  notifications: (opts: { limit?: number; before?: number; unread?: boolean } = {}) => {
    const q = new URLSearchParams();
    if (opts.limit) q.set("limit", String(opts.limit));
    if (opts.before) q.set("before", String(opts.before));
    if (opts.unread) q.set("unread", "1");
    return fetchJSON<{ events: AlertEventRecord[]; unread: number }>(`/api/v1/notifications?${q}`);
  },
  unread: () => fetchJSON<{ unread: number }>("/api/v1/notifications/unread"),
  markRead: (ids: number[] | "all") =>
    fetchJSON<{ marked: number; unread: number }>("/api/v1/notifications/read", {
      method: "POST",
      ...json(ids === "all" ? { all: true } : { ids }),
    }),
  clearRead: () => fetchJSON<{ deleted: number }>("/api/v1/notifications", { method: "DELETE" }),

  pushConfig: () => fetchJSON<PushConfig>("/api/v1/push/config"),
  devices: () => fetchJSON<{ devices: PushDevice[] }>("/api/v1/push/subscriptions"),
  addDevice: (sub: PushSubscriptionJSON) =>
    fetchJSON<PushDevice>("/api/v1/push/subscriptions", { method: "POST", ...json(sub) }),
  removeDevice: async (id: number) => {
    const res = await apiFetch(`/api/v1/push/subscriptions/${id}`, { method: "DELETE" });
    if (!res.ok && res.status !== 404) throw new Error(`DELETE device ${res.status}`);
  },
  unsubscribeEndpoint: (endpoint: string) =>
    fetchJSON<{ removed: number }>("/api/v1/push/unsubscribe", { method: "POST", ...json({ endpoint }) }),
  testPush: (deviceId?: number) =>
    fetchJSON<PushTestResponse>("/api/v1/push/test", { method: "POST", ...json(deviceId ? { deviceId } : {}) }),
};

/** Query keys shared by the alert views, the bell and the SSE hook. */
export const alertKeys = {
  rules: ["alerts"] as const,
  catalog: ["alerts-catalog"] as const,
  topics: ["alerts-topics"] as const,
  notifications: ["notifications"] as const,
  unread: ["notifications", "unread"] as const,
  devices: ["push-devices"] as const,
  pushConfig: ["push-config"] as const,
};

/** Short labels for toasts and the bell (the catalog has the full specs). */
export const KIND_LABEL: Record<string, string> = {
  get price() { return t("alerts.kindLbl.price"); },
  get level() { return t("alerts.kindLbl.level"); },
  get round_level() { return t("alerts.kindLbl.round_level"); },
  get pct_move() { return t("alerts.kindLbl.pct_move"); },
  get volume_spike() { return t("alerts.kindLbl.volume_spike"); },
  get high_52w() { return t("alerts.kindLbl.high_52w"); },
  get low_52w() { return t("alerts.kindLbl.low_52w"); },
  get ma_cross() { return t("alerts.kindLbl.ma_cross"); },
  get rsi() { return t("alerts.kindLbl.rsi"); },
  get graham() { return t("alerts.kindLbl.graham"); },
  get pe_below() { return t("alerts.kindLbl.pe_below"); },
  get pb_below() { return t("alerts.kindLbl.pb_below"); },
  get pe_below_sector() { return t("alerts.kindLbl.pe_below_sector"); },
  get pb_below_sector() { return t("alerts.kindLbl.pb_below_sector"); },
  get dy_above() { return t("alerts.kindLbl.dy_above"); },
  get announcement() { return t("alerts.kindLbl.announcement"); },
  get filing() { return t("alerts.kindLbl.filing"); },
  get crossing() { return t("alerts.kindLbl.crossing"); },
  get test() { return t("alerts.kindLbl.test"); },
  get keyword() { return t("alerts.kindLbl.keyword"); },
};

export function eventLabel(ev: { source?: string; kind?: string }): string {
  if (ev.source === "test") return t("alerts.kindLbl.testNotification");
  if (ev.source === "topic") return t("alerts.kindLbl.topic", { kind: KIND_LABEL[ev.kind ?? ""] ?? ev.kind ?? t("alerts.kindLbl.news") });
  if (ev.source === "monitor") return t("alerts.kindLbl.keyword");
  return KIND_LABEL[ev.kind ?? ""] ?? t("alerts.kindLbl.alert");
}
