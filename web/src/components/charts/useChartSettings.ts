import { useCallback, useEffect, useRef } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { chartsApi, type ChartSettings } from "@/lib/api/charts";

// Layout fallback used only until the backend's saved settings arrive (or if
// they cannot be loaded). It mirrors prices.DefaultChartSettings.
export const FALLBACK_SETTINGS: ChartSettings = {
  indicators: ["sma:20", "sma:50"],
  style: "candles",
  interval: "D",
  range: "1Y",
  showVolume: true,
  showEvents: true,
  eventKinds: ["dividend_xd", "dividend_pay", "scrip_xd", "split", "rights", "bonus", "filing", "agm", "egm"],
  compare: [],
};

type SettingsPayload = { settings: ChartSettings; personal: boolean; saved?: boolean };
const KEY = ["chart-settings"];

/**
 * Chart preferences shared by every chart on the page and saved per user on
 * the backend. Changes apply at once (query cache) and are written after a
 * short debounce so dragging through options does not flood the API.
 */
export function useChartSettings() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: KEY, queryFn: chartsApi.settings, staleTime: Infinity, retry: 1 });
  const timer = useRef<number | undefined>(undefined);
  const settings = q.data?.settings ?? FALLBACK_SETTINGS;

  useEffect(() => () => window.clearTimeout(timer.current), []);

  const update = useCallback(
    (patch: Partial<ChartSettings>) => {
      const prev = qc.getQueryData<SettingsPayload>(KEY);
      const next: ChartSettings = { ...(prev?.settings ?? FALLBACK_SETTINGS), ...patch };
      qc.setQueryData<SettingsPayload>(KEY, { settings: next, personal: prev?.personal ?? false, saved: prev?.saved });
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => {
        chartsApi
          .saveSettings(next)
          .then((res) => {
            // Keep the user's latest edits if they changed again in flight.
            const cur = qc.getQueryData<SettingsPayload>(KEY);
            if (cur && JSON.stringify(cur.settings) === JSON.stringify(next)) {
              qc.setQueryData<SettingsPayload>(KEY, { settings: res.settings, personal: true, saved: true });
            }
          })
          .catch(() => {
            /* settings stay applied locally; the next change retries the save */
          });
      }, 600);
    },
    [qc]
  );

  return { settings, update, loading: q.isLoading, personal: q.data?.personal ?? false, error: q.error as Error | null };
}
