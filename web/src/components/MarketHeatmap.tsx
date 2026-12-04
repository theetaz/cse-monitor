import { useMemo, useState } from "react";
import type { StockQuote } from "@/lib/api";
import { formatLKR, formatPct, formatPrice } from "@/lib/format";

interface MarketHeatmapProps {
  stocks: StockQuote[];
  onSelectStock: (symbol: string) => void;
}

type SizeMetric = "marketCap" | "turnover";

function pctTileStyle(pct: number): string {
  if (pct >= 3) return "bg-emerald-600 text-white border-emerald-400/40";
  if (pct >= 1.2) return "bg-emerald-700/90 text-emerald-50 border-emerald-500/35";
  if (pct > 0.1) return "bg-emerald-900/80 text-emerald-100 border-emerald-600/30";
  if (pct <= -3) return "bg-rose-600 text-white border-rose-400/40";
  if (pct <= -1.2) return "bg-rose-700/90 text-rose-50 border-rose-500/35";
  if (pct < -0.1) return "bg-rose-900/80 text-rose-100 border-rose-600/30";
  return "bg-zinc-700/85 text-zinc-100 border-zinc-500/30 dark:bg-zinc-800 dark:text-zinc-200";
}

export function MarketHeatmap({ stocks, onSelectStock }: MarketHeatmapProps) {
  const [metric, setMetric] = useState<SizeMetric>("marketCap");
  const [hovered, setHovered] = useState<StockQuote | null>(null);

  const sectorGroups = useMemo(() => {
    const map = new Map<string, { sector: string; totalWeight: number; avgPct: number; items: StockQuote[] }>();
    for (const st of stocks) {
      const w = metric === "marketCap" ? st.marketCap : st.turnover;
      if (!w || w <= 0) continue;
      const sec = st.sector || "Other CSE Equities";
      let grp = map.get(sec);
      if (!grp) {
        grp = { sector: sec, totalWeight: 0, avgPct: 0, items: [] };
        map.set(sec, grp);
      }
      grp.totalWeight += w;
      grp.items.push(st);
    }

    const groups = Array.from(map.values()).map((g) => {
      g.items.sort((a, b) =>
        metric === "marketCap" ? b.marketCap - a.marketCap : b.turnover - a.turnover
      );
      let weightedPct = 0;
      for (const it of g.items) {
        const w = metric === "marketCap" ? it.marketCap : it.turnover;
        weightedPct += it.pct * (w / g.totalWeight);
      }
      g.avgPct = weightedPct;
      return g;
    });

    groups.sort((a, b) => b.totalWeight - a.totalWeight);
    return groups.slice(0, 14);
  }, [stocks, metric]);

  const grandTotal = useMemo(
    () => sectorGroups.reduce((acc, g) => acc + g.totalWeight, 0) || 1,
    [sectorGroups]
  );

  return (
    <div className="flex h-full min-h-0 flex-col border border-border bg-card">
      {/* Header & Legend */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-3 py-1.5">
        <div className="flex items-center gap-2">
          <span className="border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase text-amber-600 dark:text-amber-400">
            HEATMAP
          </span>
          <span className="font-mono text-[11px] font-semibold uppercase tracking-wider text-foreground">
            CSE GICS Sector Treemap
          </span>
          <div className="ml-2 flex items-center border border-border bg-background">
            {(
              [
                { id: "marketCap", label: "Market Cap" },
                { id: "turnover", label: "Turnover" },
              ] as const
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => setMetric(opt.id)}
                className={`px-2 py-0.5 font-mono text-[10px] transition-colors ${
                  metric === opt.id
                    ? "bg-amber-500 font-semibold text-black"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        {/* Fixed-width hover telemetry + color legend */}
        <div className="flex items-center gap-3 font-mono text-[10px] tabular">
          <div className="hidden min-w-[230px] text-right text-muted-foreground md:block">
            {hovered ? (
              <span>
                <span className="font-semibold text-foreground">{hovered.symbol}</span> · LKR{" "}
                {formatPrice(hovered.price)} ·{" "}
                <span className={hovered.pct >= 0 ? "text-emerald-500" : "text-rose-500"}>
                  {formatPct(hovered.pct)}
                </span>{" "}
                · {metric === "marketCap" ? formatLKR(hovered.marketCap) : formatLKR(hovered.turnover)}
              </span>
            ) : (
              <span>Hover tile for telemetry · Click to open profile</span>
            )}
          </div>
          <div className="flex items-center gap-1">
            <span className="bg-rose-600 px-1 py-0.5 text-[9px] text-white">-3%</span>
            <span className="bg-rose-900/80 px-1 py-0.5 text-[9px] text-rose-100">-1%</span>
            <span className="bg-zinc-700 px-1 py-0.5 text-[9px] text-zinc-100">0%</span>
            <span className="bg-emerald-900/80 px-1 py-0.5 text-[9px] text-emerald-100">+1%</span>
            <span className="bg-emerald-600 px-1 py-0.5 text-[9px] text-white">+3%</span>
          </div>
        </div>
      </div>

      {/* Responsive Sector Block Grid */}
      <div className="flex-1 overflow-y-auto p-2">
        <div className="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-3">
          {sectorGroups.map((grp) => {
            const share = (grp.totalWeight / grandTotal) * 100;
            const visibleItems = grp.items.slice(0, 12);
            const spanClass = share >= 16 ? "md:col-span-2" : "";
            return (
              <div
                key={grp.sector}
                className={`flex flex-col border border-border bg-background/60 p-1.5 ${spanClass}`}
              >
                <div className="mb-1 flex items-center justify-between gap-2 px-0.5 font-mono text-[10px]">
                  <span className="truncate font-semibold uppercase tracking-wider text-foreground">
                    {grp.sector}
                  </span>
                  <span
                    className={`shrink-0 font-semibold tabular ${
                      grp.avgPct >= 0 ? "text-emerald-500" : "text-rose-500"
                    }`}
                  >
                    {formatPct(grp.avgPct)} · {share.toFixed(1)}%
                  </span>
                </div>

                <div className="flex flex-1 flex-wrap gap-1">
                  {visibleItems.map((st) => {
                    const w = metric === "marketCap" ? st.marketCap : st.turnover;
                    const rel = Math.max(10, Math.min(100, (w / grp.totalWeight) * 100));
                    const flexGrow = Math.max(1, Math.round(rel * 2));
                    const minW = rel >= 25 ? "min-w-[96px]" : rel >= 10 ? "min-w-[68px]" : "min-w-[54px]";
                    const minH = rel >= 28 ? "min-h-[62px]" : "min-h-[46px]";

                    return (
                      <button
                        key={st.symbol}
                        type="button"
                        onMouseEnter={() => setHovered(st)}
                        onMouseLeave={() => setHovered(null)}
                        onClick={() => onSelectStock(st.symbol)}
                        style={{ flexGrow }}
                        className={`flex flex-col items-center justify-center border px-1.5 py-1 text-center transition-transform hover:z-10 hover:brightness-110 active:scale-[0.98] ${minW} ${minH} ${pctTileStyle(
                          st.pct
                        )}`}
                      >
                        <span className="font-mono text-[11px] font-bold leading-tight">
                          {st.shortSymbol}
                        </span>
                        <span className="font-mono text-[9.5px] leading-tight opacity-95 tabular">
                          {st.pct >= 0 ? "+" : ""}
                          {st.pct.toFixed(1)}%
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
