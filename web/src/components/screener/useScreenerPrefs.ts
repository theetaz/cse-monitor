import { useCallback, useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { screenerApi, type ScreenerPrefs } from "@/lib/api/screener";

const LOCAL_KEY = "cse-monitor-screener-prefs";

export const DEFAULT_PREFS: ScreenerPrefs = { version: 1, view: "overview", customColumns: [] };

function readLocal(): ScreenerPrefs | null {
  try {
    const raw = localStorage.getItem(LOCAL_KEY);
    return raw ? sanitize(JSON.parse(raw)) : null;
  } catch {
    return null;
  }
}

function writeLocal(p: ScreenerPrefs) {
  try {
    localStorage.setItem(LOCAL_KEY, JSON.stringify(p));
  } catch {
    // storage unavailable: the server copy still applies
  }
}

const VIEWS = new Set(["overview", "technical", "fundamental", "dividend", "liquidity", "custom"]);

function sanitize(v: unknown): ScreenerPrefs | null {
  if (!v || typeof v !== "object") return null;
  const o = v as Partial<ScreenerPrefs>;
  const weights: Record<string, number> = {};
  if (o.smartWeights && typeof o.smartWeights === "object") {
    for (const [k, w] of Object.entries(o.smartWeights)) {
      if (typeof w === "number" && Number.isFinite(w)) weights[k] = w;
    }
  }
  return {
    version: 1,
    view: VIEWS.has(String(o.view)) ? (o.view as ScreenerPrefs["view"]) : "overview",
    customColumns: Array.isArray(o.customColumns) ? o.customColumns.filter((c) => typeof c === "string") : [],
    smartWeights: Object.keys(weights).length > 0 ? weights : undefined,
    includeNa: Boolean(o.includeNa),
  };
}

/**
 * Screener view mode, custom columns and Smart Sort weights. Saved on the
 * server per user (guest or Google session) and mirrored to localStorage so
 * the layout survives an offline backend.
 */
export function useScreenerPrefs() {
  const [prefs, setPrefs] = useState<ScreenerPrefs>(() => readLocal() ?? DEFAULT_PREFS);
  const [saveError, setSaveError] = useState<string | null>(null);
  const hydrated = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const remote = useQuery({
    queryKey: ["screener-prefs"],
    queryFn: screenerApi.prefs,
    staleTime: Infinity,
    retry: false,
  });

  useEffect(() => {
    if (hydrated.current || !remote.isSuccess) return;
    hydrated.current = true;
    const server = sanitize(remote.data.prefs);
    if (server) {
      setPrefs(server);
      writeLocal(server);
    }
  }, [remote.isSuccess, remote.data]);

  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);

  const prefsRef = useRef(prefs);
  prefsRef.current = prefs;

  const update = useCallback((patch: Partial<ScreenerPrefs>) => {
    const next: ScreenerPrefs = { ...prefsRef.current, ...patch, version: 1 };
    prefsRef.current = next;
    setPrefs(next);
    writeLocal(next);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      screenerApi
        .savePrefs(next)
        .then(() => setSaveError(null))
        .catch((err: unknown) => setSaveError(err instanceof Error ? err.message : "could not save preferences"));
    }, 800);
  }, []);

  return { prefs, update, saveError, personal: remote.data?.personal ?? false };
}
