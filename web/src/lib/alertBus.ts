// Tiny in-memory event bus for fired price alerts, so the SSE hook can hand
// alerts to the toast layer without either knowing about the other.

export interface AlertNotice {
  /** Unique per notice (alert id plus trigger time). */
  key: string;
  alertId: number;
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
    symbol?: string;
    note?: string;
    triggeredAt?: string;
    triggerMsg?: string;
  };
  message?: string;
  price?: number;
  name?: string;
}

/** Parses an alert_triggered SSE frame; returns null when it is not one. */
export function parseAlertFrame(data: string): AlertNotice | null {
  try {
    const frame = JSON.parse(data) as { type?: string; payload?: AlertFramePayload };
    if (frame.type !== "alert_triggered" || !frame.payload?.alert?.id) return null;
    const { alert, message, price, name } = frame.payload;
    return {
      key: `${alert.id}-${alert.triggeredAt ?? Date.now()}`,
      alertId: alert.id ?? 0,
      symbol: alert.symbol ?? "",
      name,
      message: message || alert.triggerMsg || `${alert.symbol} alert triggered`,
      price,
      note: alert.note,
      triggeredAt: alert.triggeredAt,
    };
  } catch {
    return null;
  }
}
