import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeftRight, Info } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { extrasApi, type TradeEntry, type TradeSide } from "@/lib/api/extras";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { SourceLine, fmtUSDCompact } from "./worldFormat";
import { t } from "@/lib/i18n";

type Flow = "exports" | "imports";

function ShareBar({ pct, tone }: { pct: number; tone: string }) {
  return (
    <div className="h-1.5 w-full rounded-full bg-secondary">
      <div className={cn("h-1.5 rounded-full", tone)} style={{ width: `${Math.min(100, Math.max(1, pct))}%` }} />
    </div>
  );
}

function PartnerList({ side, flow }: { side: TradeSide; flow: Flow }) {
  const max = Math.max(...side.partners.map((p) => p.sharePct), 1);
  return (
    <ol className="flex flex-1 flex-col justify-between gap-1.5">
      {side.partners.map((p, i) => (
        <li key={p.code} className="grid grid-cols-[18px_minmax(0,1fr)_72px_56px] items-center gap-2 text-[11.5px]">
          <span className="font-mono text-[10px] text-muted-foreground">{i + 1}</span>
          <div className="min-w-0">
            <div className="flex items-baseline justify-between gap-2">
              <span className="truncate">{p.name}</span>
              <span className="font-mono text-[10px] text-muted-foreground">{fmtNum(p.sharePct, 1)}%</span>
            </div>
            <ShareBar pct={(p.sharePct / max) * 100} tone={flow === "exports" ? "bg-emerald-500/80" : "bg-sky-500/80"} />
          </div>
          <span className="text-right font-mono tabular">{fmtUSDCompact(p.valueUsd)}</span>
          <span className={cn("text-right font-mono text-[10.5px] tabular", deltaTone(p.yoyPct))}>
            {p.yoyPct != null ? `${fmtSign(p.yoyPct, 1)}%` : "n/a"}
          </span>
        </li>
      ))}
    </ol>
  );
}

function ProductRow({ p, onInspectStock }: { p: TradeEntry; onInspectStock?: (sym: string) => void }) {
  return (
    <tr className="border-b border-border/50 align-top last:border-0">
      <td className="py-1.5 pr-2 font-mono text-[10px] text-muted-foreground">{p.code}</td>
      <td className="py-1.5 pr-2">
        <div className="line-clamp-2 text-[11.5px]" title={p.name}>{p.name}</div>
        {p.exposure && p.exposure.companies.length > 0 && (
          <div className="mt-0.5 flex flex-wrap items-center gap-1" title={t("world.trade.editorial", { theme: p.exposure.theme })}>
            <span className="text-[9.5px] text-muted-foreground">{p.exposure.theme}:</span>
            {p.exposure.companies.map((c) => (
              <button
                key={c.symbol}
                type="button"
                onClick={() => onInspectStock?.(c.symbol)}
                className="border border-border px-1 font-mono text-[9.5px] text-sky-600 hover:bg-accent dark:text-sky-400"
                title={c.name}
              >
                {c.symbol.replace(".N0000", "")}
              </button>
            ))}
          </div>
        )}
      </td>
      <td className="py-1.5 pr-2 text-right font-mono text-[11px] whitespace-nowrap tabular">{fmtUSDCompact(p.valueUsd)}</td>
      <td className="py-1.5 pr-2 text-right font-mono text-[10.5px] text-muted-foreground">{fmtNum(p.sharePct, 1)}%</td>
      <td className={cn("py-1.5 text-right font-mono text-[10.5px] tabular", deltaTone(p.yoyPct))}>
        {p.yoyPct != null ? `${fmtSign(p.yoyPct, 1)}%` : "n/a"}
      </td>
    </tr>
  );
}

/** Sri Lanka's main trade partners and products (MA18). */
export function TradePartnersPanel({ onInspectStock }: { onInspectStock?: (sym: string) => void }) {
  const q = useQuery({ queryKey: ["world-trade"], queryFn: extrasApi.trade, staleTime: 60 * 60_000 });
  const [flow, setFlow] = useState<Flow>("exports");
  const d = q.data;
  const side = d?.[flow];

  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2">
        <div className="flex items-center gap-2">
          <ArrowLeftRight className="h-4 w-4 text-emerald-500" />
          <h3 className="text-[13px] font-semibold">{t("world.trade.title")}</h3>
          {d?.year ? <Badge variant="outline">{d.year}{d.prevYear ? ` vs ${d.prevYear}` : ""}</Badge> : null}
          <Badge variant="sky">UN Comtrade</Badge>
        </div>
        <div className="flex items-center gap-1" role="tablist" aria-label={t("world.trade.flow")}>
          {(["exports", "imports"] as Flow[]).map((f) => (
            <button
              key={f}
              type="button"
              role="tab"
              aria-selected={flow === f}
              onClick={() => setFlow(f)}
              className={cn(
                "border px-2 py-0.5 font-mono text-[10px] capitalize",
                flow === f ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-border text-muted-foreground hover:text-foreground"
              )}
            >
              {f}
            </button>
          ))}
        </div>
      </div>
      {q.isLoading ? (
        <div className="grid grid-cols-1 gap-3 p-3 xl:grid-cols-2">
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-72 w-full" />
        </div>
      ) : q.isError ? (
        <div className="p-3 text-xs text-rose-500">{t("world.trade.unavailable", { message: (q.error as Error).message })}</div>
      ) : !d || !side || d.reason ? (
        <div className="p-3 text-xs text-muted-foreground">n/a: {d?.reason ?? t("world.noData")}</div>
      ) : (
        <>
          <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-3 pt-2 text-[11.5px]">
            <span>{t("world.trade.total", { flow: flow === "exports" ? t("world.trade.exports") : t("world.trade.imports") })}{" "}<span className="font-mono font-semibold">{fmtUSDCompact(side.totalUsd)}</span>
            </span>
            {side.yoyPct != null && (
              <span className={cn("font-mono", deltaTone(side.yoyPct))}>{t("world.trade.yoy", { fmtSign: fmtSign(side.yoyPct, 1), prevYear: d.prevYear })}</span>
            )}
            <span className="text-[10.5px] text-muted-foreground">{t("world.trade.annual")}</span>
          </div>
          <div className="grid grid-cols-1 items-stretch gap-x-6 gap-y-3 p-3 xl:grid-cols-2">
            <div className="flex flex-col">
              <h4 className="mb-1.5 font-mono text-[9.5px] font-semibold uppercase tracking-wider text-primary">{t("world.trade.topPartners", { kind: flow === "exports" ? t("world.trade.destinations") : t("world.trade.origins") })}</h4>
              <PartnerList side={side} flow={flow} />
            </div>
            <div className="flex flex-col">
              <h4 className="mb-1.5 font-mono text-[9.5px] font-semibold uppercase tracking-wider text-primary">{t("world.trade.topProducts")}</h4>
              <table className="w-full border-collapse">
                <tbody>
                  {side.products.slice(0, 12).map((p) => (
                    <ProductRow key={p.code} p={p} onInspectStock={onInspectStock} />
                  ))}
                </tbody>
              </table>
            </div>
          </div>
          <div className="mx-3 mb-2 flex items-start gap-2 rounded-md border border-border bg-secondary/40 p-2 text-[10.5px] text-muted-foreground">
            <Info className="mt-0.5 h-3 w-3 shrink-0 text-amber-500" />
            <span>{d.exposureNote}</span>
          </div>
        </>
      )}
      <SourceLine source={d?.source ?? "UN Comtrade"} url={d?.sourceUrl} asOf={d?.fetchedAt?.slice(0, 10)} className="border-t border-border px-3 py-1.5" />
    </Card>
  );
}
