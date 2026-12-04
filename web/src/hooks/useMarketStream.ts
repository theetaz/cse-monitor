import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { MarketOverview } from "@/lib/api";

export function useMarketStream() {
  const queryClient = useQueryClient();
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const es = new EventSource("/api/v1/stream");

    es.onopen = () => setConnected(true);
    es.onerror = () => setConnected(false);

    es.addEventListener("market_update", (ev: MessageEvent) => {
      try {
        const parsed = JSON.parse(ev.data) as { payload?: MarketOverview };
        if (parsed.payload) {
          queryClient.setQueryData(["overview"], parsed.payload);
          void queryClient.invalidateQueries({ queryKey: ["stocks"] });
          void queryClient.invalidateQueries({ queryKey: ["health"] });
        }
      } catch {
        // ignore malformed frames
      }
    });

    es.addEventListener("alert_triggered", () => {
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
    });

    return () => {
      es.close();
      setConnected(false);
    };
  }, [queryClient]);

  return { connected };
}
