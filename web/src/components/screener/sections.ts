import { api, type ScreenerFilterSpec, type ScreenerSection } from "@/lib/api";
import type { RangeFilter, SavedSectionFilters, ScreenerSpec, ViewMode } from "@/lib/api/screener";

const LEGACY_SORT: Record<string, string> = {
  turnover: "turnover",
  marketCap: "marketCap",
  pct: "pct",
  pe: "pe",
  pb: "pb",
  dy: "dividendYield",
  rsi: "rsi14",
  ret1y: "return1Y",
};

function isV2(f: unknown): f is SavedSectionFilters {
  return Boolean(f && typeof f === "object" && (f as { v?: unknown }).v === 2 && (f as { spec?: unknown }).spec);
}

/** Convert a version-1 saved section (client-side filter fields) to a server spec. */
export function legacyToSpec(f: ScreenerFilterSpec, sortBy?: string, sortDir?: "asc" | "desc"): ScreenerSpec {
  const ranges: RangeFilter[] = [];
  const add = (metric: string, min?: number, max?: number) => {
    if (min !== undefined || max !== undefined) ranges.push({ metric, min, max });
  };
  add("pe", undefined, f.maxPe);
  add("pb", undefined, f.maxPb);
  add("dividendYield", f.minDy);
  add("rsi14", f.minRsi, f.maxRsi);
  add("return1Y", f.minRet1Y);
  add("turnover", f.minTurnoverM !== undefined ? f.minTurnoverM * 1_000_000 : undefined);
  return {
    sectors: f.sector ? [f.sector] : undefined,
    query: f.query || undefined,
    ranges: ranges.length > 0 ? ranges : undefined,
    crossingsOnly: f.crossingsOnly || undefined,
    sort: (sortBy && LEGACY_SORT[sortBy]) || sortBy || "turnover",
    dir: sortDir ?? "desc",
  };
}

/** Spec, view and columns stored in a saved section (either version). */
export function sectionSpec(sec: ScreenerSection): { spec: ScreenerSpec; view?: ViewMode; columns?: string[] } {
  const f: unknown = sec.filters;
  if (isV2(f)) return { spec: f.spec, view: f.view, columns: f.columns };
  return { spec: legacyToSpec((f ?? {}) as ScreenerFilterSpec, sec.sortBy, sec.sortDir) };
}

/** Save the current screen as a custom section (filters stored as version 2). */
export function saveSection(name: string, spec: ScreenerSpec, view: ViewMode, columns: string[]) {
  const filters: SavedSectionFilters = { v: 2, spec, view, columns: view === "custom" ? columns : undefined };
  return api.createScreenerSection({
    name,
    // The backend stores filters as opaque JSON; v2 carries the full server-side spec.
    filters: filters as unknown as ScreenerFilterSpec,
    sortBy: spec.sort,
    sortDir: spec.dir,
  });
}
