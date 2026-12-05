import { useEffect, useMemo, useState } from "react";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { Columns3, Download, Filter, Search, Sigma, Star } from "lucide-react";
import { api } from "@/lib/api";
import {
  screenerApi,
  type PresetInfo,
  type ScreenerPrefs,
  type ScreenerResult,
  type ScreenerSpec,
  type ViewMode,
} from "@/lib/api/screener";
import { useWatchlist } from "@/hooks/useWatchlist";
import { cn } from "@/lib/utils";
import { ColumnPicker } from "./ColumnPicker";
import { SCORE_COLUMN, VIEW_PACKS, columnsFor, metricLabel, viewLabel } from "./columns";
import { useT } from "@/lib/i18n";
import { csvFilename, downloadCSV, toCSV } from "./csv";
import { FilterPanel } from "./FilterPanel";
import { PresetBar } from "./PresetBar";
import { ScreenerTable } from "./ScreenerTable";
import { DEFAULT_SMART_WEIGHTS, SmartSortPanel } from "./SmartSortPanel";

/** Watchlist bulk-add cap, so one click cannot add the whole market. */
const BULK_WATCH_MAX = 50;

const VIEW_ORDER: ViewMode[] = ["overview", "technical", "fundamental", "dividend", "liquidity", "custom"];

interface ScreenerWorkspaceProps {
  spec: ScreenerSpec;
  onSpecChange: (spec: ScreenerSpec) => void;
  prefs: ScreenerPrefs;
  onPrefsChange: (patch: Partial<ScreenerPrefs>) => void;
  sectors: string[];
  onOpen: (symbol: string) => void;
  onResult?: (result: ScreenerResult | undefined) => void;
}

function errText(err: unknown): string | null {
  if (!err) return null;
  return err instanceof Error ? err.message : String(err);
}

export function ScreenerWorkspace({
  spec,
  onSpecChange,
  prefs,
  onPrefsChange,
  sectors,
  onOpen,
  onResult,
}: ScreenerWorkspaceProps) {
  const t = useT();
  const qc = useQueryClient();
  const watch = useWatchlist();
  const [pickerOpen, setPickerOpen] = useState(false);
  const [smartOpen, setSmartOpen] = useState(false);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [search, setSearch] = useState(spec.query ?? "");
  const [bulk, setBulk] = useState<{ busy: boolean; msg?: string }>({ busy: false });

  // Keep the search box in step with a spec loaded from a saved section.
  // Only sync when the query really changed, so a trailing space being typed survives.
  useEffect(() => {
    setSearch((cur) => (cur.trim() === (spec.query ?? "") ? cur : spec.query ?? ""));
  }, [spec.query]);

  // Debounce typing into the server-side fuzzy search / symbol paste.
  useEffect(() => {
    const q = search.trim();
    if (q === (spec.query ?? "")) return;
    const t = setTimeout(() => onSpecChange({ ...spec, query: q || undefined }), 250);
    return () => clearTimeout(t);
  }, [search, spec, onSpecChange]);

  const patch = (p: Partial<ScreenerSpec>) => onSpecChange({ ...spec, ...p });

  const presetsQ = useQuery({ queryKey: ["screener-presets"], queryFn: screenerApi.presets, staleTime: 60_000 });
  const catalogQ = useQuery({ queryKey: ["screener-metrics"], queryFn: screenerApi.metrics, staleTime: Infinity });

  const smartOn = Boolean(spec.smart);
  const resultQ = useQuery({
    queryKey: ["screener-query", spec],
    queryFn: () => screenerApi.query(spec),
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
    staleTime: 10_000,
  });
  const result = resultQ.data?.result;

  useEffect(() => onResult?.(result), [result, onResult]);

  const columns = useMemo(() => {
    const cols = columnsFor(prefs.view, prefs.customColumns);
    return smartOn ? [SCORE_COLUMN, ...cols] : cols;
  }, [prefs.view, prefs.customColumns, smartOn]);

  const rows = useMemo(() => result?.rows ?? [], [result]);

  const coverage = useMemo(() => {
    const out: Record<string, number> = {};
    for (const c of columns) {
      if (!c.sortKey || c.id === "sector" || c.id === "score") continue;
      out[c.id] = rows.filter((r) => c.csv(r) !== undefined && c.csv(r) !== "").length;
    }
    return out;
  }, [columns, rows]);

  const sort = result?.sort ?? spec.sort ?? "turnover";
  const dir = result?.dir ?? spec.dir ?? "desc";

  const onSort = (key: string) => {
    if (key === sort) {
      patch({ sort: key, dir: dir === "desc" ? "asc" : "desc" });
    } else {
      const textual = ["symbol", "name", "sector"].includes(key);
      const lowerBetter = catalogQ.data?.metrics.find((m) => m.key === key)?.better === "lower";
      patch({ sort: key, dir: textual || lowerBetter ? "asc" : "desc" });
    }
  };

  const selectPreset = (p: PresetInfo) => {
    const id = p.id === "all" ? undefined : p.id;
    onSpecChange({ ...spec, preset: id, sort: p.sort, dir: p.dir, smart: undefined });
  };

  const setView = (view: ViewMode) => {
    if (view === "custom" && prefs.customColumns.length === 0 && prefs.view !== "custom") {
      onPrefsChange({ view, customColumns: [...VIEW_PACKS[prefs.view as Exclude<ViewMode, "custom">].columns] });
      setPickerOpen(true);
      return;
    }
    onPrefsChange({ view });
    if (view === "custom") setPickerOpen(true);
  };

  const smartWeights = prefs.smartWeights ?? DEFAULT_SMART_WEIGHTS;
  const toggleSmart = () => {
    if (smartOn) {
      onSpecChange({ ...spec, smart: undefined, sort: "turnover", dir: "desc" });
      setSmartOpen(false);
    } else {
      onSpecChange({ ...spec, smart: { weights: smartWeights }, sort: "score", dir: "desc" });
      setSmartOpen(true);
    }
  };
  const setWeights = (weights: Record<string, number>) => {
    onPrefsChange({ smartWeights: weights });
    onSpecChange({ ...spec, smart: { weights }, sort: "score", dir: "desc" });
  };

  const exportCSV = () => {
    const header = ["Symbol", "Name", ...columns.filter((c) => c.id !== "sparkline").map((c) => c.label)];
    const exportCols = columns.filter((c) => c.id !== "sparkline");
    const body = rows.map((r) => [r.symbol, r.name, ...exportCols.map((c) => c.csv(r))]);
    downloadCSV(csvFilename(`cse-screener-${prefs.view}`), toCSV(header, body));
  };

  const toAdd = rows.filter((r) => !watch.has(r.symbol)).slice(0, BULK_WATCH_MAX);
  const addAllToWatchlist = async () => {
    if (toAdd.length === 0 || bulk.busy) return;
    setBulk({ busy: true });
    let ok = 0;
    let failed = 0;
    for (const r of toAdd) {
      try {
        await api.addWatchlist(r.symbol);
        ok++;
      } catch {
        failed++;
      }
    }
    await qc.invalidateQueries({ queryKey: ["watchlist"] });
    setBulk({ busy: false, msg: failed ? t("screener.ws.addedFailed", { ok, failed }) : t("screener.ws.added", { ok }) });
  };

  const activeFilters =
    (spec.sectors?.length ?? 0) +
    (spec.ranges?.length ?? 0) +
    (spec.signals?.length ?? 0) +
    (spec.verdicts?.length ?? 0) +
    (spec.sl20Only ? 1 : 0) +
    (spec.crossingsOnly ? 1 : 0);

  const err = errText(resultQ.error);
  const excluded = result?.excluded;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b border-border">
        <PresetBar
          presets={presetsQ.data?.presets}
          active={spec.preset}
          loading={presetsQ.isLoading}
          error={errText(presetsQ.error)}
          onSelect={selectPreset}
        />
      </div>

      {/* Search, view modes and result actions */}
      <div className="flex flex-wrap items-center gap-2 border-b border-border px-2.5 py-1.5 font-mono text-[10px]">
        <label className="flex min-w-[220px] flex-1 items-center gap-1 border border-border bg-background px-1.5 py-0.5 focus-within:border-amber-500 md:max-w-[360px]">
          <Search className="h-3 w-3 text-muted-foreground" />
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onPaste={(e) => {
              const text = e.clipboardData.getData("text");
              if (/[\n\r\t]/.test(text)) {
                e.preventDefault();
                setSearch(text.split(/[\s,;|]+/).filter(Boolean).join(", "));
              }
            }}
            placeholder={t("screener.ws.searchPlaceholder")}
            className="w-full bg-transparent text-[11px] text-foreground outline-none"
          />
        </label>

        <div className="flex items-center border border-border">
          {VIEW_ORDER.map((v) => (
            <button
              key={v}
              type="button"
              onClick={() => setView(v)}
              className={cn(
                "border-r border-border px-1.5 py-0.5 last:border-r-0",
                prefs.view === v ? "bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "text-muted-foreground hover:text-foreground"
              )}
            >
              {viewLabel(v)}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={() => setFiltersOpen((o) => !o)}
          title={t("screener.ws.filtersTitle")}
          className={cn(
            "inline-flex items-center gap-1 border px-1.5 py-0.5",
            filtersOpen || activeFilters > 0
              ? "border-amber-500/60 text-amber-600 dark:text-amber-400"
              : "border-border text-muted-foreground hover:text-foreground"
          )}
        >
          <Filter className="h-3 w-3" /> {t("screener.ws.filters")}{activeFilters > 0 ? ` (${activeFilters})` : ""}
        </button>
        <button
          type="button"
          onClick={() => {
            if (prefs.view !== "custom") setView("custom");
            else setPickerOpen((o) => !o);
          }}
          title={t("screener.ws.columnsTitle")}
          className={cn("inline-flex items-center gap-1 border px-1.5 py-0.5", pickerOpen ? "border-sky-500/60 text-sky-600" : "border-border text-muted-foreground hover:text-foreground")}
        >
          <Columns3 className="h-3 w-3" /> {t("screener.ws.columns")}
        </button>
        <button
          type="button"
          onClick={() => (smartOn && !smartOpen ? setSmartOpen(true) : toggleSmart())}
          title={t("screener.ws.smartTitle")}
          className={cn(
            "inline-flex items-center gap-1 border px-1.5 py-0.5",
            smartOn ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-border text-muted-foreground hover:text-foreground"
          )}
        >
          <Sigma className="h-3 w-3" /> {t("screener.ws.smart")}{smartOn ? t("screener.ws.smartOn") : ""}
        </button>
        {smartOn && (
          <button type="button" onClick={toggleSmart} className="text-muted-foreground underline hover:text-foreground">
            {t("screener.ws.off")}
          </button>
        )}

        <div className="ml-auto flex items-center gap-1.5">
          <button
            type="button"
            onClick={exportCSV}
            disabled={rows.length === 0}
            title={t("screener.ws.csvTitle")}
            className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground disabled:opacity-40"
          >
            <Download className="h-3 w-3" /> CSV
          </button>
          <button
            type="button"
            onClick={addAllToWatchlist}
            disabled={toAdd.length === 0 || bulk.busy}
            title={t("screener.ws.watchTitle", { max: BULK_WATCH_MAX })}
            className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground disabled:opacity-40"
          >
            <Star className="h-3 w-3" /> {bulk.busy ? t("screener.ws.adding") : t("screener.ws.watch", { count: toAdd.length })}
          </button>
          {bulk.msg && <span className="text-emerald-600 dark:text-emerald-400">{bulk.msg}</span>}
        </div>
      </div>

      {filtersOpen && <FilterPanel spec={spec} catalog={catalogQ.data} sectors={sectors} onChange={patch} />}

      {pickerOpen && prefs.view === "custom" && (
        <ColumnPicker
          selected={prefs.customColumns}
          onChange={(ids) => onPrefsChange({ customColumns: ids })}
          onClose={() => setPickerOpen(false)}
        />
      )}
      {smartOn && smartOpen && (
        <SmartSortPanel
          catalog={catalogQ.data}
          weights={spec.smart?.weights ?? smartWeights}
          onChange={setWeights}
          onClose={() => setSmartOpen(false)}
          ignored={result?.smart?.ignored}
        />
      )}

      {/* Result status: matched, excluded for missing data, unresolved symbols */}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 border-b border-border bg-muted/30 px-2.5 py-1 font-mono text-[10px]">
        <span className="font-semibold text-foreground tabular">
          {result ? t("screener.ws.matches", { matched: result.matched, total: result.total }) : resultQ.isLoading ? t("screener.ws.loading") : "—"}
        </span>
        {result?.mode === "fuzzy" && <span className="text-muted-foreground">{t("screener.ws.fuzzy")}</span>}
        {result?.mode === "symbols" && <span className="text-muted-foreground">{t("screener.ws.symbolList")}</span>}
        {result?.unresolved && result.unresolved.length > 0 && (
          <span className="text-rose-500">{t("screener.ws.notFound", { symbols: result.unresolved.join(", ") })}</span>
        )}
        {excluded && excluded.total > 0 && (
          <span
            className="tabular text-amber-600 dark:text-amber-400"
            title={t("screener.ws.excludedTitle")}
          >
            {t("screener.ws.excluded", {
              count: excluded.total,
              detail: Object.entries(excluded.byMetric)
                .map(([k, v]) => `${metricLabel(k, catalogQ.data?.metrics.find((m) => m.key === k)?.label ?? k)} ${v}`)
                .join(", "),
            })}
            {!spec.includeNa && (
              <button type="button" onClick={() => patch({ includeNa: true })} className="ml-1 underline">
                {t("screener.ws.include")}
              </button>
            )}
          </span>
        )}
        {spec.includeNa && (spec.ranges?.length ?? 0) > 0 && (
          <span className="text-muted-foreground">{t("screener.ws.naKept")}</span>
        )}
        {result?.preset && <span className="text-muted-foreground">{result.preset.description}</span>}
        {result?.notes?.map((n) => (
          <span key={n} className="text-muted-foreground">
            {n}
          </span>
        ))}
        {resultQ.isFetching && result && <span className="ml-auto text-muted-foreground/60">{t("screener.ws.updating")}</span>}
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        {err && !result ? (
          <div className="p-4 font-mono text-[11px] text-rose-500">{t("screener.ws.unavailable", { error: err })}</div>
        ) : resultQ.isLoading ? (
          <div className="space-y-1 p-3">
            {Array.from({ length: 12 }).map((_, i) => (
              <div key={i} className="h-5 animate-pulse bg-muted/60" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <div className="p-4 font-mono text-[11px] text-muted-foreground">
            {t("screener.ws.noMatch")}
            {excluded && excluded.total > 0 ? t("screener.ws.noMatchExcluded", { count: excluded.total }) : ""}
          </div>
        ) : (
          <ScreenerTable
            rows={rows}
            columns={columns}
            sort={sort}
            dir={dir}
            onSort={onSort}
            onOpen={onOpen}
            isWatched={watch.has}
            onToggleWatch={watch.toggle}
            coverage={coverage}
            total={rows.length}
          />
        )}
      </div>
      {err && result && (
        <div className="border-t border-rose-500/40 px-2.5 py-0.5 font-mono text-[10px] text-rose-500">
          {t("screener.ws.refreshFailed", { error: err })}
        </div>
      )}
    </div>
  );
}

