import { useEffect, useMemo, useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Columns3, Download, FileUp, Grid3x3, LayoutGrid, Table2 } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { ColumnPicker } from "@/components/screener/ColumnPicker";
import { ScreenerTable } from "@/components/screener/ScreenerTable";
import { COLUMN_BY_ID, VIEW_PACKS, type ScreenerColumn } from "@/components/screener/columns";
import { csvFilename, downloadCSV, toCSV } from "@/components/screener/csv";
import { analyticsApi, type WatchlistImportResult } from "@/lib/api/analytics";
import { screenerApi, type ScreenerRow } from "@/lib/api/screener";
import type { Watchlist } from "@/lib/api/research";
import { fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

type Tab = "columns" | "heatmap" | "correlation" | "transfer";

interface WatchlistAnalyticsProps {
  list: Watchlist;
  persisted: boolean;
  onOpen: (symbol: string) => void;
  isWatched: (symbol: string) => boolean;
  onToggleWatch: (symbol: string) => void;
}

const DEFAULT_COLUMNS = VIEW_PACKS.overview.columns;

/** Metrics the heat map can colour by: [row field, label, diverging?, decimals]. */
const HEAT_METRICS: { id: keyof ScreenerRow & string; label: string; diverging: boolean; suffix: string }[] = [
  { id: "pct", label: "Day %", diverging: true, suffix: "%" },
  { id: "return1W", label: "1W %", diverging: true, suffix: "%" },
  { id: "return1M", label: "1M %", diverging: true, suffix: "%" },
  { id: "return3M", label: "3M %", diverging: true, suffix: "%" },
  { id: "return1Y", label: "1Y %", diverging: true, suffix: "%" },
  { id: "sma50GapPct", label: "vs SMA50", diverging: true, suffix: "%" },
  { id: "rsi14", label: "RSI 14", diverging: false, suffix: "" },
  { id: "dividendYield", label: "Div. yield", diverging: false, suffix: "%" },
  { id: "pe", label: "P/E", diverging: false, suffix: "" },
  { id: "pos52w", label: "52W position", diverging: false, suffix: "%" },
];

function divergingColor(v: number, scale: number): string {
  const tx = Math.max(-1, Math.min(1, v / (scale || 1)));
  const a = 0.15 + 0.7 * Math.abs(tx);
  return tx >= 0 ? `rgba(16,185,129,${a})` : `rgba(244,63,94,${a})`;
}

function sequentialColor(v: number, lo: number, hi: number): string {
  const tx = hi > lo ? (v - lo) / (hi - lo) : 0.5;
  return `rgba(56,189,248,${0.12 + 0.75 * Math.max(0, Math.min(1, tx))})`;
}

function corrColor(v: number): string {
  const a = 0.1 + 0.8 * Math.min(1, Math.abs(v));
  return v >= 0 ? `rgba(245,158,11,${a})` : `rgba(56,189,248,${a})`;
}

export function WatchlistAnalytics({ list, persisted, onOpen, isWatched, onToggleWatch }: WatchlistAnalyticsProps) {
  const qc = useQueryClient();
  const [tab, setTab] = useState<Tab>("columns");
  const [picking, setPicking] = useState(false);
  const [sort, setSort] = useState("symbol");
  const [dir, setDir] = useState<"asc" | "desc">("asc");
  const [heat, setHeat] = useState<(typeof HEAT_METRICS)[number]["id"]>("pct");
  const [days, setDays] = useState(180);
  const [columns, setColumns] = useState<string[] | null>(null);
  const symbols = list.symbols;

  const colsQuery = useQuery({
    queryKey: ["watchlist-columns", list.id],
    queryFn: () => analyticsApi.watchlistColumns(list.id),
    enabled: persisted,
    staleTime: 300_000,
  });
  useEffect(() => setColumns(null), [list.id]);
  const chosen = columns ?? colsQuery.data?.columns ?? DEFAULT_COLUMNS;
  const saveCols = useMutation({
    mutationFn: (ids: string[]) => analyticsApi.saveWatchlistColumns(list.id, ids),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["watchlist-columns", list.id] }),
  });
  const setChosen = (ids: string[]) => {
    setColumns(ids);
    if (persisted) saveCols.mutate(ids);
  };
  const cols: ScreenerColumn[] = useMemo(
    () => chosen.map((id) => COLUMN_BY_ID[id]).filter((c): c is ScreenerColumn => Boolean(c)),
    [chosen]
  );

  const rowsQuery = useQuery({
    queryKey: ["watchlist-rows", list.id, symbols.join(","), sort, dir],
    queryFn: () => screenerApi.query({ symbols, sort, dir, includeNa: true, limit: 400 }),
    enabled: symbols.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
    refetchInterval: 60_000,
  });
  const rows = useMemo(() => rowsQuery.data?.result.rows ?? [], [rowsQuery.data]);

  const corrQuery = useQuery({
    queryKey: ["watchlist-correlation", list.id, symbols.join(","), days],
    queryFn: () => analyticsApi.correlation(list.id, days),
    enabled: tab === "correlation" && persisted && symbols.length > 1,
    staleTime: 300_000,
  });

  const onSort = (key: string) => {
    if (key === sort) setDir(dir === "asc" ? "desc" : "asc");
    else {
      setSort(key);
      setDir(key === "symbol" || key === "name" || key === "sector" ? "asc" : "desc");
    }
  };

  const exportView = () => {
    const header = ["symbol", "name", ...cols.map((c) => c.label)];
    downloadCSV(
      csvFilename(`watchlist-${list.name.replace(/[^A-Za-z0-9-]+/g, "-")}`),
      toCSV(header, rows.map((r) => [r.symbol, r.name, ...cols.map((c) => c.csv(r))]))
    );
  };

  const tabs: { id: Tab; label: string; icon: typeof Table2 }[] = [
    { id: "columns", label: "Columns", icon: Table2 },
    { id: "heatmap", label: "Heat map", icon: LayoutGrid },
    { id: "correlation", label: "Correlation", icon: Grid3x3 },
    { id: "transfer", label: "Import / export", icon: FileUp },
  ];

  const heatMetric = HEAT_METRICS.find((m) => m.id === heat)!;
  const heatVals = rows.map((r) => r[heat] as number | undefined).filter((v): v is number => v != null && Number.isFinite(v));
  const heatScale = Math.max(1, ...heatVals.map((v) => Math.abs(v)));
  const heatLo = Math.min(...heatVals);
  const heatHi = Math.max(...heatVals);

  return (
    <div data-testid="watchlist-analytics" className="flex min-h-[320px] flex-1 flex-col border border-border bg-card">
      <div className="flex flex-wrap items-center gap-1 border-b border-border bg-muted/30 px-2 py-1 font-mono text-[10px]">
        {tabs.map((tx) => (
          <button
            key={tx.id}
            type="button"
            onClick={() => setTab(tx.id)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1 border px-2 py-0.5 uppercase tracking-wider",
              tab === tx.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-transparent text-muted-foreground hover:text-foreground"
            )}
          >
            <tx.icon className="h-3 w-3" />
            {tx.label}
          </button>
        ))}
        <span className="ml-auto text-muted-foreground">
          {list.name} · {symbols.length} symbols
        </span>
      </div>

      {symbols.length === 0 && tab !== "transfer" ? (
        <div className="p-4 font-mono text-[11px] text-muted-foreground">
          This list is empty. Star stocks in the market table, or import a CSV in the Import / export tab.
        </div>
      ) : tab === "columns" ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="flex flex-wrap items-center gap-1 border-b border-border px-2 py-1 font-mono text-[10px]">
            <span className="text-muted-foreground">Packs:</span>
            {Object.entries(VIEW_PACKS).map(([id, p]) => (
              <button
                key={id}
                type="button"
                onClick={() => setChosen(p.columns)}
                className={cn(
                  "cursor-pointer border px-1.5 py-0.5",
                  p.columns.join() === chosen.join() ? "border-amber-500/60 bg-amber-500/10 text-amber-500" : "border-border text-muted-foreground hover:text-foreground"
                )}
              >
                {p.label}
              </button>
            ))}
            <button
              type="button"
              onClick={() => setPicking(!picking)}
              className={cn("inline-flex cursor-pointer items-center gap-1 border px-1.5 py-0.5", picking ? "border-sky-500/60 text-sky-500" : "border-border text-muted-foreground hover:text-foreground")}
            >
              <Columns3 className="h-3 w-3" /> Choose columns
            </button>
            <button type="button" onClick={exportView} disabled={rows.length === 0} className="inline-flex cursor-pointer items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground disabled:opacity-40">
              <Download className="h-3 w-3" /> CSV of this view
            </button>
            <span className="ml-auto text-muted-foreground">
              {persisted ? (saveCols.isPending ? "Saving…" : "Columns are saved with this list") : "Columns are not saved without a session"}
            </span>
          </div>
          {picking && <ColumnPicker selected={chosen} onChange={setChosen} onClose={() => setPicking(false)} />}
          <div className="min-h-0 flex-1 overflow-auto">
            {rowsQuery.isLoading ? (
              <div className="space-y-1 p-2">
                {symbols.slice(0, 8).map((s) => (
                  <Skeleton key={s} className="h-7 w-full" />
                ))}
              </div>
            ) : rowsQuery.isError ? (
              <div className="p-3 font-mono text-[11px] text-rose-500">{(rowsQuery.error as Error).message}</div>
            ) : (
              <ScreenerTable rows={rows} columns={cols} sort={sort} dir={dir} onSort={onSort} onOpen={onOpen} isWatched={isWatched} onToggleWatch={onToggleWatch} />
            )}
          </div>
        </div>
      ) : tab === "heatmap" ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="flex flex-wrap items-center gap-1 border-b border-border px-2 py-1 font-mono text-[10px]">
            <span className="text-muted-foreground">Colour by:</span>
            {HEAT_METRICS.map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => setHeat(m.id)}
                className={cn("cursor-pointer border px-1.5 py-0.5", heat === m.id ? "border-amber-500/60 bg-amber-500/10 text-amber-500" : "border-border text-muted-foreground hover:text-foreground")}
              >
                {m.label}
              </button>
            ))}
          </div>
          <div className="min-h-0 flex-1 overflow-auto p-2">
            {rowsQuery.isLoading ? (
              <Skeleton className="h-40 w-full" />
            ) : (
              <div className="grid grid-cols-[repeat(auto-fill,minmax(118px,1fr))] gap-1">
                {rows.map((r) => {
                  const v = r[heat] as number | undefined;
                  const has = v != null && Number.isFinite(v);
                  const bg = !has ? "transparent" : heatMetric.diverging ? divergingColor(v!, heatScale) : sequentialColor(v!, heatLo, heatHi);
                  return (
                    <button
                      key={r.symbol}
                      type="button"
                      onClick={() => onOpen(r.symbol)}
                      title={`${r.name}\n${heatMetric.label}: ${has ? fmtNum(v, 2) + heatMetric.suffix : "n/a"}`}
                      className="flex h-16 cursor-pointer flex-col justify-between border border-border p-1.5 text-left font-mono hover:border-amber-500/60"
                      style={{ backgroundColor: bg }}
                    >
                      <span className="text-[11px] font-bold text-foreground">{r.shortSymbol}</span>
                      <span className="text-[10px] text-foreground/90">
                        {has ? (heatMetric.diverging ? `${fmtSign(v, 2)}${heatMetric.suffix}` : `${fmtNum(v, 2)}${heatMetric.suffix}`) : "n/a"}
                      </span>
                      <span className="truncate text-[9px] text-muted-foreground">LKR {fmtNum(r.price, 2)}</span>
                    </button>
                  );
                })}
              </div>
            )}
            <p className="mt-2 font-mono text-[9.5px] text-muted-foreground">
              {heatMetric.diverging
                ? `Green is up and red is down; full colour at ±${fmtNum(heatScale, 1)}${heatMetric.suffix}, the largest move in this list.`
                : "Darker is higher within this list."}{" "}
              n/a means the metric is not available for that stock (for example too little price history or no parsed filings).
            </p>
          </div>
        </div>
      ) : tab === "correlation" ? (
        <CorrelationTab persisted={persisted} symbolsCount={symbols.length} days={days} setDays={setDays} query={corrQuery} onOpen={onOpen} />
      ) : (
        <TransferTab list={list} persisted={persisted} />
      )}
    </div>
  );
}

function CorrelationTab({
  persisted,
  symbolsCount,
  days,
  setDays,
  query,
  onOpen,
}: {
  persisted: boolean;
  symbolsCount: number;
  days: number;
  setDays: (n: number) => void;
  query: ReturnType<typeof useQuery<Awaited<ReturnType<typeof analyticsApi.correlation>>>>;
  onOpen: (symbol: string) => void;
}) {
  const m = query.data?.matrix;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-wrap items-center gap-1 border-b border-border px-2 py-1 font-mono text-[10px]">
        <span className="text-muted-foreground">Window:</span>
        {[90, 180, 365, 730].map((d) => (
          <button
            key={d}
            type="button"
            onClick={() => setDays(d)}
            className={cn("cursor-pointer border px-1.5 py-0.5", days === d ? "border-amber-500/60 bg-amber-500/10 text-amber-500" : "border-border text-muted-foreground hover:text-foreground")}
          >
            {d < 365 ? `${d}D` : `${d / 365}Y`}
          </button>
        ))}
        {m?.from && (
          <span className="ml-auto text-muted-foreground">
            {m.from} → {m.to}
          </span>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-auto p-2">
        {!persisted ? (
          <p className="font-mono text-[11px] text-muted-foreground">Correlation needs a saved watchlist; reload to start a session.</p>
        ) : symbolsCount < 2 ? (
          <p className="font-mono text-[11px] text-muted-foreground">Add at least two stocks to compare their returns.</p>
        ) : query.isLoading ? (
          <Skeleton className="h-48 w-full" />
        ) : query.isError ? (
          <p className="font-mono text-[11px] text-rose-500">{(query.error as Error).message}</p>
        ) : m ? (
          <>
            <table className="border-collapse font-mono text-[10px] tabular">
              <thead>
                <tr>
                  <th className="px-1" />
                  {m.symbols.map((s) => (
                    <th key={s} className="h-16 px-0.5 align-bottom">
                      <span className="inline-block origin-bottom-left translate-x-3 -rotate-45 whitespace-nowrap text-muted-foreground">{s.split(".")[0]}</span>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {m.symbols.map((s, i) => (
                  <tr key={s}>
                    <th className="whitespace-nowrap px-1.5 text-right font-normal">
                      <button type="button" onClick={() => onOpen(s)} className="cursor-pointer text-foreground hover:text-amber-500">
                        {s.split(".")[0]}
                      </button>
                      <span className="ml-1 text-muted-foreground/70" title="usable one-session returns">
                        {m.returns[i]}
                      </span>
                    </th>
                    {m.values[i].map((v, j) => (
                      <td
                        key={j}
                        title={`${s.split(".")[0]} / ${m.symbols[j].split(".")[0]}: ${v === null ? "n/a" : v.toFixed(2)} over ${m.overlap[i][j]} shared returns`}
                        className="h-7 w-10 border border-background text-center text-foreground"
                        style={{ backgroundColor: v === null ? "transparent" : corrColor(v) }}
                      >
                        {v === null ? <span className="text-muted-foreground/50">n/a</span> : v.toFixed(2)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {query.data?.truncated && <p className="mt-1 font-mono text-[9.5px] text-amber-500">Only the first 40 symbols are compared.</p>}
            <p className="mt-2 max-w-3xl font-mono text-[9.5px] text-muted-foreground">
              Amber is positive and blue negative correlation. {query.data?.basis}
            </p>
          </>
        ) : null}
      </div>
    </div>
  );
}

function TransferTab({ list, persisted }: { list: Watchlist; persisted: boolean }) {
  const qc = useQueryClient();
  const fileRef = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [fileName, setFileName] = useState("");
  const [preview, setPreview] = useState<WatchlistImportResult | null>(null);
  const [done, setDone] = useState<WatchlistImportResult | null>(null);

  const previewMut = useMutation({
    mutationFn: () => analyticsApi.importWatchlist(list.id, text, true),
    onSuccess: (r) => {
      setPreview(r);
      setDone(null);
    },
  });
  const applyMut = useMutation({
    mutationFn: () => analyticsApi.importWatchlist(list.id, text, false),
    onSuccess: (r) => {
      setDone(r);
      setPreview(null);
      setText("");
      setFileName("");
      qc.invalidateQueries({ queryKey: ["watchlists"] });
    },
  });

  const onFile = async (f: File | undefined) => {
    if (!f) return;
    if (f.size > 256 * 1024) {
      setFileName(`${f.name} is larger than 256 KB`);
      return;
    }
    setFileName(f.name);
    setText(await f.text());
    setPreview(null);
    setDone(null);
  };

  const statusTone: Record<string, string> = {
    new: "text-emerald-500",
    duplicate: "text-muted-foreground",
    unknown: "text-amber-500",
    invalid: "text-rose-500",
  };
  const result = preview ?? done;

  if (!persisted) {
    return <p className="p-3 font-mono text-[11px] text-muted-foreground">Import and export need a saved watchlist; reload to start a session.</p>;
  }

  return (
    <div className="grid min-h-0 flex-1 grid-cols-1 gap-2 overflow-auto p-2 lg:grid-cols-2">
      <div className="flex flex-col gap-2 border border-border p-2 font-mono text-[10.5px]">
        <div className="font-bold uppercase tracking-wider text-foreground">Import into “{list.name}”</div>
        <p className="text-muted-foreground">
          A CSV with a symbol, ticker or code column, or one symbol per line. Short codes such as JKH become JKH.N0000. Nothing is
          added until you confirm the preview.
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <input ref={fileRef} type="file" accept=".csv,.txt,text/csv,text/plain" className="hidden" onChange={(e) => onFile(e.target.files?.[0])} />
          <button type="button" onClick={() => fileRef.current?.click()} className="inline-flex cursor-pointer items-center gap-1 border border-border px-2 py-1 hover:border-amber-500/50">
            <FileUp className="h-3 w-3" /> Choose file
          </button>
          <span className="text-muted-foreground">{fileName || "or paste below"}</span>
        </div>
        <textarea
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setPreview(null);
          }}
          rows={7}
          placeholder={"symbol\nJKH\nCOMB.N0000\nHNB"}
          className="w-full resize-y border border-border bg-background p-1.5 text-[11px] text-foreground outline-none"
        />
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={!text.trim() || previewMut.isPending}
            onClick={() => previewMut.mutate()}
            className="cursor-pointer border border-sky-500/50 bg-sky-500/10 px-2 py-1 text-sky-500 disabled:opacity-40"
          >
            {previewMut.isPending ? "Checking…" : "Preview"}
          </button>
          <button
            type="button"
            disabled={!preview || !(preview.counts.new ?? 0) || applyMut.isPending}
            onClick={() => applyMut.mutate()}
            className="cursor-pointer border border-amber-500/60 bg-amber-500/15 px-2 py-1 font-semibold text-amber-500 disabled:opacity-40"
          >
            {applyMut.isPending ? "Adding…" : `Add ${preview?.counts.new ?? 0} new`}
          </button>
        </div>
        {(previewMut.error || applyMut.error) && <p className="text-rose-500">{((previewMut.error || applyMut.error) as Error).message}</p>}
      </div>
      <div className="flex min-h-[200px] flex-col gap-2 border border-border p-2 font-mono text-[10.5px]">
        <div className="flex items-center justify-between">
          <span className="font-bold uppercase tracking-wider text-foreground">{done ? "Imported" : preview ? "Preview" : "Export"}</span>
          <a
            href={analyticsApi.exportWatchlistUrl(list.id)}
            className="inline-flex items-center gap-1 border border-border px-2 py-0.5 text-muted-foreground hover:border-amber-500/50 hover:text-foreground"
          >
            <Download className="h-3 w-3" /> Export list CSV
          </a>
        </div>
        {result ? (
          <>
            <div className="flex flex-wrap gap-2">
              {(["new", "duplicate", "unknown", "invalid"] as const).map((k) => (
                <span key={k} className={statusTone[k]}>
                  {result.counts[k] ?? 0} {k}
                </span>
              ))}
              {done && <span className="text-emerald-500">· {done.added} added</span>}
            </div>
            <div className="min-h-0 flex-1 overflow-auto border border-border">
              <table className="w-full text-[10px]">
                <thead className="sticky top-0 bg-muted/80 text-muted-foreground">
                  <tr>
                    <th className="px-1.5 py-1 text-left">Line</th>
                    <th className="px-1.5 py-1 text-left">As written</th>
                    <th className="px-1.5 py-1 text-left">Symbol</th>
                    <th className="px-1.5 py-1 text-left">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/40">
                  {result.rows.map((r) => (
                    <tr key={`${r.line}-${r.raw}`}>
                      <td className="px-1.5 py-0.5 text-muted-foreground">{r.line}</td>
                      <td className="px-1.5 py-0.5">{r.raw}</td>
                      <td className="px-1.5 py-0.5">
                        {r.symbol || "—"}
                        {r.name && <span className="ml-1 text-muted-foreground">{r.name}</span>}
                      </td>
                      <td className={cn("px-1.5 py-0.5", statusTone[r.status])}>{r.status}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="text-[9.5px] text-muted-foreground">{result.note}</p>
          </>
        ) : (
          <p className="text-muted-foreground">
            The export has symbol, name, sector, last price and the date each stock was added. Use “CSV of this view” in the Columns tab
            to export the chosen metric columns instead.
          </p>
        )}
      </div>
    </div>
  );
}
