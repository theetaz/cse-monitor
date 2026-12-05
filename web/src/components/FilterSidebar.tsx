import {
  ArrowDownRight,
  ArrowUpRight,
  Coins,
  Flame,
  Layers,
  Scale,
  Shuffle,
  Star,
  Target,
  TrendingUp,
} from "lucide-react";
import type { SectorQuote } from "@/lib/api";
import { deltaTone, fmtCompact, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { lkrSymbol } from "@/lib/format";
import { useT } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

export type ScreenerPreset =
  | "all"
  | "watchlist"
  | "gainers"
  | "losers"
  | "active"
  | "crossings"
  | "dividend"
  | "best_pe"
  | "best_pb";

interface FilterSidebarProps {
  preset: ScreenerPreset;
  onSelectPreset: (p: ScreenerPreset) => void;
  counts: {
    all: number;
    watchlist: number;
    gainers: number;
    losers: number;
    crossings: number;
    dividend: number;
    bestPe: number;
    bestPb: number;
  };
  sectors: SectorQuote[];
  sectorCounts: Record<string, number>;
  activeSector: string | null;
  onSelectSector: (sectorName: string | null) => void;
}

export function FilterSidebar({
  preset,
  onSelectPreset,
  counts,
  sectors,
  sectorCounts,
  activeSector,
  onSelectSector,
}: FilterSidebarProps) {
  const t = useT();
  const navItems: { id: ScreenerPreset; label: string; count?: number; icon: React.ReactNode }[] = [
    { id: "all", label: t("markets.filters.all"), count: counts.all, icon: <Layers className="h-3.5 w-3.5" /> },
    { id: "watchlist", label: t("markets.filters.watchlist"), count: counts.watchlist, icon: <Star className="h-3.5 w-3.5 text-amber-500" /> },
    { id: "active", label: t("markets.filters.active"), icon: <Flame className="h-3.5 w-3.5 text-orange-500" /> },
    { id: "gainers", label: t("markets.filters.gainers"), count: counts.gainers, icon: <ArrowUpRight className="h-3.5 w-3.5 text-emerald-500" /> },
    { id: "losers", label: t("markets.filters.losers"), count: counts.losers, icon: <ArrowDownRight className="h-3.5 w-3.5 text-rose-500" /> },
    { id: "crossings", label: t("markets.filters.crossings"), count: counts.crossings, icon: <Shuffle className="h-3.5 w-3.5 text-sky-500" /> },
    { id: "dividend", label: t("markets.filters.dividend"), count: counts.dividend, icon: <Coins className="h-3.5 w-3.5 text-emerald-500" /> },
    { id: "best_pe", label: t("markets.filters.bestPe"), count: counts.bestPe, icon: <Target className="h-3.5 w-3.5 text-cyan-500" /> },
    { id: "best_pb", label: t("markets.filters.bestPb"), count: counts.bestPb, icon: <Scale className="h-3.5 w-3.5 text-amber-500" /> },
  ];

  return (
    <aside className="flex flex-col gap-2 rounded-[2px] border border-border bg-card p-2 lg:h-full lg:min-h-0 lg:overflow-hidden">
      <div className="shrink-0">
        <div className="px-2 pb-1.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
          {t("markets.filters.title")}
        </div>
        <div className="flex flex-col gap-0.5">
          {navItems.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => {
                onSelectSector(null);
                onSelectPreset(item.id);
              }}
              className={cn(
                "flex items-center justify-between gap-2 rounded-[2px] px-2 py-1 text-left text-[11.5px] font-medium transition-colors cursor-pointer",
                preset === item.id && !activeSector
                  ? "bg-primary/15 text-foreground border border-primary/40"
                  : "text-muted-foreground hover:bg-accent hover:text-foreground border border-transparent"
              )}
            >
              <span className="flex items-center gap-2 truncate">
                {item.icon}
                <span className="truncate">{item.label}</span>
              </span>
              {item.count !== undefined && (
                <span className="tabular rounded-[2px] bg-secondary px-1.5 py-0.2 text-[10px] text-muted-foreground">
                  {item.count}
                </span>
              )}
            </button>
          ))}
        </div>
      </div>

      <div className="flex flex-1 min-h-0 flex-col border-t border-border pt-2">
        <div className="flex h-5 shrink-0 items-center justify-between px-2 pb-1">
          <span className="inline-flex items-center gap-1 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
            <TrendingUp className="h-3 w-3" /> {t("markets.filters.sectors", { count: sectors.length || "—" })}
          </span>
          <button
            type="button"
            onClick={() => onSelectSector(null)}
            className={cn(
              "font-mono text-[10px] text-primary hover:underline cursor-pointer",
              !activeSector && "invisible pointer-events-none"
            )}
          >
            {t("common.clear")}
          </button>
        </div>
        <div className="flex flex-1 min-h-[220px] lg:min-h-0 flex-col gap-1 overflow-y-auto pr-0.5">
          {sectors.map((sec) => {
            const isSel = activeSector === sec.name;
            const cnt = sectorCounts[sec.name] || 0;
            return (
              <button
                key={sec.sectorId}
                type="button"
                onClick={() => onSelectSector(isSel ? null : sec.name)}
                className={cn(
                  "w-full rounded-[2px] border px-2 py-1 text-left transition-colors cursor-pointer",
                  isSel
                    ? "border-primary/50 bg-primary/12"
                    : "border-transparent bg-secondary/45 hover:bg-accent"
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-[11px] font-medium text-foreground" title={sec.indexName}>
                    {sectorLabel(sec.name)}
                  </span>
                  <span className={cn("tabular text-[10.5px] font-semibold shrink-0", deltaTone(sec.pct))}>
                    {fmtSign(sec.pct)}%
                  </span>
                </div>
                <div className="mt-0.5 flex items-center justify-between font-mono text-[9.5px] text-muted-foreground">
                  <span>
                    {sec.symbol} · {cnt}
                  </span>
                  <span>{lkrSymbol()} {fmtCompact(sec.turnover)}</span>
                </div>
              </button>
            );
          })}
        </div>
      </div>
    </aside>
  );
}
