import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Maximize2, Minimize2 } from "lucide-react";
import type { StockQuote } from "@/lib/api";
import { formatLKR, formatPct, formatPrice, lkrSymbol } from "@/lib/format";
import { sectorKey } from "@/lib/sectors";
import { squarify, type Rect } from "@/lib/treemap";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

interface MarketHeatmapProps {
  stocks: StockQuote[];
  onSelectStock: (symbol: string) => void;
}

type SizeMetric = "marketCap" | "turnover" | "volume" | "trades";

const METRICS: { id: SizeMetric; label: string }[] = [
  { id: "marketCap", label: "Market Cap" },
  { id: "turnover", label: "Turnover" },
  { id: "volume", label: "Volume" },
  { id: "trades", label: "Trades" },
];

const UNCLASSIFIED = "Unclassified";
const HEADER_H = 15;
const GAP = 2;

function metricValue(st: StockQuote, m: SizeMetric): number {
  const v = st[m];
  return typeof v === "number" && Number.isFinite(v) ? v : 0;
}

function metricText(st: StockQuote, m: SizeMetric): string {
  const v = metricValue(st, m);
  if (m === "marketCap" || m === "turnover") return formatLKR(v);
  return v.toLocaleString("en-US");
}

function pctTileStyle(pct: number): string {
  if (pct >= 3) return "bg-emerald-600 text-white";
  if (pct >= 1.2) return "bg-emerald-700/90 text-emerald-50";
  if (pct > 0.1) return "bg-emerald-900/80 text-emerald-100";
  if (pct <= -3) return "bg-rose-600 text-white";
  if (pct <= -1.2) return "bg-rose-700/90 text-rose-50";
  if (pct < -0.1) return "bg-rose-900/80 text-rose-100";
  return "bg-zinc-700/85 text-zinc-100 dark:bg-zinc-800 dark:text-zinc-200";
}

interface Group {
  key: string;
  sector: string;
  total: number;
  avgPct: number;
  items: StockQuote[];
}

/** Groups stocks by official CSE industry group; heuristic or missing sectors go to Unclassified. */
function groupStocks(stocks: StockQuote[], metric: SizeMetric) {
  const map = new Map<string, Group>();
  let hidden = 0;
  for (const st of stocks) {
    const w = metricValue(st, metric);
    if (w <= 0) {
      hidden++;
      continue;
    }
    const official = st.sector && (st.sectorSource === undefined || st.sectorSource === "cse_company_profile");
    const label = official ? (st.sector as string) : UNCLASSIFIED;
    const key = official ? sectorKey(label) : UNCLASSIFIED;
    let g = map.get(key);
    if (!g) {
      g = { key, sector: label, total: 0, avgPct: 0, items: [] };
      map.set(key, g);
    }
    g.total += w;
    g.items.push(st);
  }
  const groups = Array.from(map.values());
  for (const g of groups) {
    g.avgPct = g.items.reduce((a, it) => a + it.pct * (metricValue(it, metric) / g.total), 0);
  }
  return { groups, hidden };
}

function useElementSize<T extends HTMLElement>() {
  const ref = useRef<T | null>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const update = () => setSize({ w: el.clientWidth, h: el.clientHeight });
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, size] as const;
}

/**
 * M7: squarified treemap of CSE stocks grouped by official industry group,
 * sized by market cap, turnover, volume or trades and coloured by the day's
 * change. Supports fullscreen.
 */
export function MarketHeatmap({ stocks, onSelectStock }: MarketHeatmapProps) {
  const t = useT();
  const metricLabel = (m: SizeMetric) => t(`markets.heatmap.metric.${m}`);
  const [metric, setMetric] = useState<SizeMetric>("marketCap");
  const [hovered, setHovered] = useState<StockQuote | null>(null);
  const [fullscreen, setFullscreen] = useState(false);
  const [overlay, setOverlay] = useState(false); // fallback when the Fullscreen API is unavailable
  const rootRef = useRef<HTMLDivElement | null>(null);
  const [areaRef, size] = useElementSize<HTMLDivElement>();

  const { groups, hidden } = useMemo(() => groupStocks(stocks, metric), [stocks, metric]);
  const grandTotal = useMemo(() => groups.reduce((a, g) => a + g.total, 0), [groups]);

  const layout = useMemo(() => {
    if (size.w <= 0 || size.h <= 0) return [];
    return squarify(groups, (g) => g.total, { x: 0, y: 0, w: size.w, h: size.h }).map(({ item: g, rect }) => {
      const inner: Rect = {
        x: rect.x + GAP,
        y: rect.y + HEADER_H + GAP,
        w: Math.max(0, rect.w - 2 * GAP),
        h: Math.max(0, rect.h - HEADER_H - 2 * GAP),
      };
      const tiles = squarify(g.items, (st) => metricValue(st, metric), inner);
      return { g, rect, tiles };
    });
  }, [groups, metric, size.w, size.h]);

  useEffect(() => {
    const onChange = () => setFullscreen(document.fullscreenElement === rootRef.current);
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  useEffect(() => {
    if (!overlay) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOverlay(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [overlay]);

  const toggleFullscreen = useCallback(() => {
    const el = rootRef.current;
    if (!el) return;
    if (document.fullscreenElement) {
      void document.exitFullscreen();
    } else if (overlay) {
      setOverlay(false);
    } else if (el.requestFullscreen) {
      el.requestFullscreen().catch(() => setOverlay(true));
    } else {
      setOverlay(true);
    }
  }, [overlay]);

  const isFull = fullscreen || overlay;

  return (
    <div
      ref={rootRef}
      className={cn(
        "flex h-full min-h-0 flex-col border border-border bg-card",
        overlay && "fixed inset-0 z-50",
        fullscreen && "bg-background"
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-3 py-1.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase text-amber-600 dark:text-amber-400">
            HEATMAP
          </span>
          <span className="font-mono text-[11px] font-semibold uppercase tracking-wider text-foreground">
            {t("markets.heatmap.groups")}
          </span>
          <div className="flex items-center border border-border bg-background">
            {METRICS.map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => setMetric(opt.id)}
                className={cn(
                  "px-2 py-0.5 font-mono text-[10px] transition-colors",
                  metric === opt.id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
                )}
              >
                {metricLabel(opt.id)}
              </button>
            ))}
          </div>
          <span className="font-mono text-[9.5px] text-muted-foreground">
            {t("markets.heatmap.summary", { groups: groups.length, stocks: stocks.length - hidden })}
            {hidden > 0 ? t("markets.heatmap.hidden", { count: hidden, metric: metricLabel(metric).toLowerCase() }) : ""}
          </span>
        </div>

        <div className="flex items-center gap-3 font-mono text-[10px] tabular">
          <div className="hidden min-w-[260px] text-right text-muted-foreground md:block">
            {hovered ? (
              <span>
                <span className="font-semibold text-foreground">{hovered.symbol}</span> · {lkrSymbol()} {formatPrice(hovered.price)} ·{" "}
                <span className={hovered.pct >= 0 ? "text-emerald-500" : "text-rose-500"}>{formatPct(hovered.pct)}</span> ·{" "}
                {metricText(hovered, metric)}
              </span>
            ) : (
              <span>{t("markets.heatmap.hint")}</span>
            )}
          </div>
          <div className="flex items-center gap-1">
            <span className="bg-rose-600 px-1 py-0.5 text-[9px] text-white">-3%</span>
            <span className="bg-rose-900/80 px-1 py-0.5 text-[9px] text-rose-100">-1%</span>
            <span className="bg-zinc-700 px-1 py-0.5 text-[9px] text-zinc-100">0%</span>
            <span className="bg-emerald-900/80 px-1 py-0.5 text-[9px] text-emerald-100">+1%</span>
            <span className="bg-emerald-600 px-1 py-0.5 text-[9px] text-white">+3%</span>
          </div>
          <button
            type="button"
            onClick={toggleFullscreen}
            title={isFull ? t("markets.heatmap.exitFullscreen") : t("markets.heatmap.fullscreen")}
            className="grid h-5 w-5 place-items-center border border-border text-muted-foreground hover:text-foreground"
          >
            {isFull ? <Minimize2 className="h-3 w-3" /> : <Maximize2 className="h-3 w-3" />}
          </button>
        </div>
      </div>

      <div ref={areaRef} className="relative min-h-[420px] flex-1 overflow-hidden">
        {stocks.length === 0 ? (
          <div className="p-4 font-mono text-[11px] text-muted-foreground">{t("markets.heatmap.waiting")}</div>
        ) : groups.length === 0 ? (
          <div className="p-4 font-mono text-[11px] text-muted-foreground">
            {t("markets.heatmap.noneYet", { metric: metricLabel(metric).toLowerCase() })}
          </div>
        ) : (
          layout.map(({ g, rect, tiles }) => {
            const share = grandTotal > 0 ? (g.total / grandTotal) * 100 : 0;
            return (
              <div
                key={g.key}
                className="absolute overflow-hidden border border-border bg-background/70"
                style={{ left: rect.x, top: rect.y, width: rect.w, height: rect.h }}
                title={t("markets.heatmap.groupTitle", { sector: sectorLabel(g.sector), count: g.items.length, share: share.toFixed(1), change: formatPct(g.avgPct) })}
              >
                <div
                  className="flex items-center justify-between gap-1 overflow-hidden px-1 font-mono text-[9px] leading-none"
                  style={{ height: HEADER_H }}
                >
                  <span className="truncate font-semibold uppercase tracking-wider text-foreground">{sectorLabel(g.sector)}</span>
                  {rect.w > 110 && (
                    <span className={cn("shrink-0 font-semibold tabular", g.avgPct >= 0 ? "text-emerald-500" : "text-rose-500")}>
                      {formatPct(g.avgPct)} · {share.toFixed(1)}%
                    </span>
                  )}
                </div>
                {tiles.map(({ item: st, rect: t }) => {
                  const big = t.w >= 44 && t.h >= 26;
                  return (
                    <button
                      key={st.symbol}
                      type="button"
                      onMouseEnter={() => setHovered(st)}
                      onMouseLeave={() => setHovered(null)}
                      onClick={() => onSelectStock(st.symbol)}
                      title={`${st.symbol} · ${st.name}\n${formatPct(st.pct)} · ${metricText(st, metric)}`}
                      className={cn(
                        "absolute flex flex-col items-center justify-center overflow-hidden border border-black/25 text-center hover:z-10 hover:brightness-125",
                        pctTileStyle(st.pct)
                      )}
                      style={{ left: t.x - rect.x, top: t.y - rect.y, width: Math.max(0, t.w), height: Math.max(0, t.h) }}
                    >
                      {big && (
                        <>
                          <span className="max-w-full truncate px-0.5 font-mono text-[10.5px] font-bold leading-tight">
                            {st.shortSymbol}
                          </span>
                          <span className="font-mono text-[9px] leading-tight opacity-95 tabular">
                            {st.pct >= 0 ? "+" : ""}
                            {st.pct.toFixed(1)}%
                          </span>
                        </>
                      )}
                    </button>
                  );
                })}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
