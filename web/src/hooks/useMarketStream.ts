import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { MarketOverview } from "@/lib/api";
import { emitAlert, parseAlertFrame } from "@/lib/alertBus";
import { ensureSession } from "@/lib/session";

function isOverview(v: unknown): v is MarketOverview {
  return (
    typeof v === "object" &&
    v !== null &&
    "aspi" in v &&
    "breadth" in v &&
    "marketStatus" in v
  );
}

export function useMarketStream() {
  const queryClient = useQueryClient();
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    let es: EventSource | null = null;
    let cancelled = false;

    // Open the stream after the session cookie exists so the server can route
    // this user's alert events to it.
    void ensureSession().then((info) => {
      if (cancelled) return;
      if (info.created) {
        // A new guest session replaces the anonymous view of per-user data.
        void queryClient.invalidateQueries();
      }
      es = new EventSource("/api/v1/stream");
      es.onopen = () => setConnected(true);
      es.onerror = () => setConnected(false);

      es.addEventListener("market_update", (ev: MessageEvent) => {
        try {
          const parsed = JSON.parse(ev.data) as { type?: string; payload?: unknown };
          // Only a real overview may replace the cached overview.
          if (parsed.type === "market_update" && isOverview(parsed.payload)) {
            queryClient.setQueryData(["overview"], parsed.payload);
            void queryClient.invalidateQueries({ queryKey: ["stocks"] });
            void queryClient.invalidateQueries({ queryKey: ["health"] });
          }
        } catch {
          // ignore malformed frames
        }
      });

      es.addEventListener("alert_triggered", (ev: MessageEvent) => {
        const notice = parseAlertFrame(ev.data);
        if (notice) emitAlert(notice);
        void queryClient.invalidateQueries({ queryKey: ["alerts"] });
        void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      });
    });

    return () => {
      cancelled = true;
      es?.close();
      setConnected(false);
    };
  }, [queryClient]);

  return { connected };
}
