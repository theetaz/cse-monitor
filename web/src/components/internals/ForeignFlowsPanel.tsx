import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { TickerLink } from "@/components/TickerLink";
import { ownershipApi, type FlowWindow, type ForeignFlowEntry } from "@/lib/ownership";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, PanelState, lkr, num, toneOf } from "./shared";
import { t } from "@/lib/i18n";

const WINDOWS: FlowWindow[] = ["1d", "5d", "20d"];
const windowLabel = (w: FlowWindow) =>
  w === "1d" ? t("markets.int.ff.w1d") : w === "5d" ? t("markets.int.ff.w5d") : t("markets.int.ff.w20d");

function signedLkr(v: number): string {
  return `${v > 0 ? "+" : ""}${lkr(v, false)}`;
}

function FlowTable({ title, rows, tone }: { title: string; rows: ForeignFlowEntry[]; tone: string }) {
  return (
    <div className="flex min-w-0 flex-col">
      <div className={cn("border-b border-border px-2 py-1 font-mono text-[9.5px] font-semibold uppercase tracking-wider", tone)}>{title}</div>
      {rows.length === 0 ? (
        <div className="p-2.5 font-mono text-[10.5px] text-muted-foreground">{t("markets.int.ff.none")}</div>
      ) : (
        <table className="w-full text-left font-mono text-[10.5px] tabular">
          <thead className="text-[9px] uppercase text-muted-foreground">
            <tr>
              <th className="px-2 py-1 font-normal">{t("markets.int.ff.stock")}</th>
              <th className="px-2 py-1 text-right font-normal">{t("markets.int.ff.net")}</th>
              <th className="px-2 py-1 text-right font-normal" title={t("markets.int.ff.pctListedTitle")}>
                {t("markets.int.ff.pctListed")}
              </th>
              <th className="px-2 py-1 text-right font-normal">{t("markets.int.ff.holding")}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/40">
            {rows.map((r) => (
              <tr key={r.symbol} className="hover:bg-muted/30">
                <td className="max-w-0 truncate px-2 py-1" title={r.name}>
                  <TickerLink symbol={r.symbol} />
                </td>
                <td
                  className={cn("px-2 py-1 text-right font-semibold", toneOf(r.netLkr))}
                  title={t("markets.int.ff.sharesTitle", { shares: r.netShares.toLocaleString() })}
                >
                  {signedLkr(r.netLkr)}
                </td>
                <td className={cn("px-2 py-1 text-right", toneOf(r.netPctOfListed))}>{num(r.netPctOfListed, 3, "%")}</td>
                <td className="px-2 py-1 text-right">{num(r.pct, 2, "%")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

/**
 * O3: per-stock net foreign flow from the Foreign Holding column of CSE's
 * Daily Market Movements report (top net buyers and sellers).
 */
export function ForeignFlowsPanel({ className }: { className?: string }) {
  const [window, setWindow] = useState<FlowWindow>("5d");
  const q = useQuery({
    queryKey: ["foreign-flows", window],
    queryFn: () => ownershipApi.foreignFlows(window, 10),
    staleTime: 10 * 60_000,
  });
  const v = q.data;

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">O3</Badge>
          <CardTitle>{t("markets.int.ff.title")}</CardTitle>
        </div>
        <div className="flex items-center gap-2">
          <span className="hidden font-mono text-[10px] text-muted-foreground @md:inline">
            {v?.asOf ? t("markets.int.ff.asOf", { date: shortDate(v.asOf) }) : "CSE"}
          </span>
          <div className="flex items-center border border-border bg-background" role="group" aria-label={t("markets.int.ff.window")}>
            {WINDOWS.map((w) => (
              <button
                key={w}
                type="button"
                onClick={() => setWindow(w)}
                className={cn(
                  "px-1.5 py-0.5 font-mono text-[9.5px] transition-colors",
                  window === w ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
                )}
              >
                {windowLabel(w)}
              </button>
            ))}
          </div>
        </div>
      </CardHeader>
      <PanelState
        loading={q.isLoading}
        error={q.error}
        empty={!v?.available}
        emptyText={v?.reason || t("markets.int.ff.empty")}
        rows={5}
      >
        {v && (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="grid grid-cols-1 divide-y divide-border @2xl:grid-cols-2 @2xl:divide-x @2xl:divide-y-0">
              <FlowTable title={t("markets.int.ff.buyers")} rows={v.buyers} tone="text-emerald-600 dark:text-emerald-400" />
              <FlowTable title={t("markets.int.ff.sellers")} rows={v.sellers} tone="text-rose-600 dark:text-rose-400" />
            </div>
            <Basis
              className="mt-auto"
              lines={[
                t("markets.int.ff.total", { value: signedLkr(v.netLkr), count: v.covered, days: v.dates.length }),
                t("markets.int.ff.basis1"),
                t("markets.int.ff.basis2"),
              ]}
            />
          </div>
        )}
      </PanelState>
    </Card>
  );
}
