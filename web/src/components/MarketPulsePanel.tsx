import { useMemo } from "react";
import { Activity } from "lucide-react";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { TickerLink } from "@/components/TickerLink";
import type { MarketOverview, StockQuote } from "@/lib/api";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";

interface MarketPulsePanelProps {
  overview?: MarketOverview;
  stocks: StockQuote[];
  loading: boolean;
  onSelectStock: (symbol: string) => void;
}

export function MarketPulsePanel({
  overview,
  stocks,
  loading,
  onSelectStock,
}: MarketPulsePanelProps) {
  const t = useT();
  const { gainers, losers } = useMemo(() => {
    const valid = stocks.filter((s) => s.price > 0 && s.turnover > 0);
    const byDesc = [...valid].sort((a, b) => b.pct - a.pct).slice(0, 4);
    const byAsc = [...valid].sort((a, b) => a.pct - b.pct).slice(0, 4);
    return { gainers: byDesc, losers: byAsc };
  }, [stocks]);

  const breadth = overview?.breadth;
  const total = breadth?.total || 1;
  const advPct = breadth ? Math.round((breadth.advancers / total) * 100) : 50;
  const decPct = breadth ? Math.round((breadth.decliners / total) * 100) : 50;

  return (
    <Card className="shrink-0">
      <CardHeader>
        <div className="flex items-center gap-1.5">
          <Activity className="h-3 w-3 text-primary" />
          <CardTitle>{t("markets.pulse.title")}</CardTitle>
        </div>
        <span className="tabular text-[10px] text-muted-foreground">
          {breadth ? `${breadth.advancers}▲ / ${breadth.decliners}▼` : "—"}
        </span>
      </CardHeader>

      <div className="p-2.5 space-y-2.5">
        {/* Session Breadth Bar */}
        <div>
          <div className="flex items-center justify-between font-mono text-[10px] text-muted-foreground">
            <span>{t("markets.pulse.breadth", { total: breadth?.total ?? "—" })}</span>
            <span className="tabular">
              <strong className="text-emerald-600 dark:text-emerald-400">{advPct}%</strong> {t("markets.pulse.up")} ·{" "}
              <strong className="text-rose-600 dark:text-rose-400">{decPct}%</strong> {t("markets.pulse.down")}
            </span>
          </div>
          <div className="mt-1 flex h-1.5 w-full overflow-hidden bg-muted">
            <div style={{ width: `${advPct}%` }} className="bg-emerald-500 transition-[width] duration-200" />
            <div style={{ width: `${decPct}%` }} className="bg-rose-500 transition-[width] duration-200" />
          </div>
        </div>

        {/* Top Gainers */}
        <div>
          <div className="mb-1 font-mono text-[9.5px] font-bold uppercase tracking-wider text-muted-foreground">
            {t("markets.pulse.gainers")}
          </div>
          <div className="space-y-0.5">
            {loading
              ? Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-[20px] w-full" />)
              : gainers.map((s) => (
                  <TickerLink
                    key={s.symbol}
                    symbol={s.symbol}
                    onNavigate={onSelectStock}
                    className="flex h-[22px] w-full items-center justify-between gap-2 rounded-[2px] px-1.5 text-left font-mono text-[11px] hover:bg-accent hover:no-underline cursor-pointer"
                  >
                    <span className="font-bold text-amber-600 dark:text-amber-400 w-14 shrink-0">
                      {s.shortSymbol}
                    </span>
                    <span className="tabular text-muted-foreground text-[10px] truncate">
                      {fmtNum(s.price)} · {fmtCompact(s.turnover)}
                    </span>
                    <span className={cn("tabular font-semibold shrink-0", deltaTone(s.pct))}>
                      {fmtSign(s.pct)}%
                    </span>
                  </TickerLink>
                ))}
          </div>
        </div>

        {/* Top Losers */}
        <div className="border-t border-border pt-2">
          <div className="mb-1 font-mono text-[9.5px] font-bold uppercase tracking-wider text-muted-foreground">
            {t("markets.pulse.losers")}
          </div>
          <div className="space-y-0.5">
            {loading
              ? Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-[20px] w-full" />)
              : losers.map((s) => (
                  <TickerLink
                    key={s.symbol}
                    symbol={s.symbol}
                    onNavigate={onSelectStock}
                    className="flex h-[22px] w-full items-center justify-between gap-2 rounded-[2px] px-1.5 text-left font-mono text-[11px] hover:bg-accent hover:no-underline cursor-pointer"
                  >
                    <span className="font-bold text-amber-600 dark:text-amber-400 w-14 shrink-0">
                      {s.shortSymbol}
                    </span>
                    <span className="tabular text-muted-foreground text-[10px] truncate">
                      {fmtNum(s.price)} · {fmtCompact(s.turnover)}
                    </span>
                    <span className={cn("tabular font-semibold shrink-0", deltaTone(s.pct))}>
                      {fmtSign(s.pct)}%
                    </span>
                  </TickerLink>
                ))}
          </div>
        </div>
      </div>
    </Card>
  );
}
