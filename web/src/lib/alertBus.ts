import { t } from "@/lib/i18n";
import { notificationTitle } from "@/lib/i18n/serverLabels";
// Tiny in-memory event bus for fired price alerts, so the SSE hook can hand
// alerts to the toast layer without either knowing about the other.

export interface AlertNotice {
  /** Unique per notice (event id, else alert id plus trigger time). */
  key: string;
  alertId: number;
  /** Notification-centre event id (alert, topic or test notification). */
  eventId?: number;
  kind?: string;
  source?: string;
  title?: string;
  link?: string;
  symbol: string;
  name?: string;
  message: string;
  price?: number;
  note?: string;
  triggeredAt?: string;
}

type Listener = (notice: AlertNotice) => void;

const listeners = new Set<Listener>();

export function onAlert(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function emitAlert(notice: AlertNotice) {
  listeners.forEach((l) => l(notice));
}

interface AlertFramePayload {
  alert?: {
    id?: number;
    kind?: string;
    symbol?: string;
    note?: string;
    triggeredAt?: string;
    triggerMsg?: string;
  };
  event?: {
    id?: number;
    alertId?: number;
    source?: string;
    kind?: string;
    symbol?: string;
    title?: string;
    message?: string;
    link?: string;
    note?: string;
    createdAt?: string;
    data?: Record<string, unknown>;
  };
  title?: string;
  message?: string;
  price?: number;
  name?: string;
}

/** Parses an alert_triggered SSE frame; returns null when it is not one. */
export function parseAlertFrame(data: string): AlertNotice | null {
  try {
    const frame = JSON.parse(data) as { type?: string; payload?: AlertFramePayload };
    if (frame.type !== "alert_triggered" || !frame.payload) return null;
    const { alert, event, title, message, price, name } = frame.payload;
    if (!event?.id && !alert?.id) return null;
    const symbol = event?.symbol ?? alert?.symbol ?? "";
    const triggeredAt = event?.createdAt ?? alert?.triggeredAt;
    return {
      key: event?.id ? `ev-${event.id}` : `${alert?.id}-${triggeredAt ?? Date.now()}`,
      alertId: alert?.id ?? event?.alertId ?? 0,
      eventId: event?.id,
      kind: event?.kind ?? alert?.kind,
      source: event?.source ?? "alert",
      title: event?.data ? notificationTitle({ title: title || event.title || "", data: event.data }) : title || event?.title,
      link: event?.link,
      symbol,
      name,
      message: message || event?.message || alert?.triggerMsg || t("alerts.kindLbl.triggered", { symbol }),
      price: price || undefined,
      note: event?.note ?? alert?.note,
      triggeredAt,
    };
  } catch {
    return null;
  }
}
