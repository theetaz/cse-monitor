import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, PanelState, Stat, lkr, num, toneOf } from "./shared";

/** MA9: CSE daily market statistics with stored history. */
export function MarketStatsPanel({ className }: { className?: string }) {
  const q = useQuery({ queryKey: ["market-stats", 250], queryFn: () => macroApi.marketStats(250), staleTime: 10 * 60_000 });
  const v = q.data;
  const l = v?.latest;
  const history = [...(v?.history ?? [])].reverse();

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA9</Badge>
          <CardTitle>Daily Market Statistics</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {l ? `Session ${shortDate(l.tradeDate)}` : "CSE"}
        </span>
      </CardHeader>
      <PanelState
        loading={q.isLoading}
        error={q.error}
        empty={!v?.available || !l}
        emptyText={v?.reason || "CSE daily market statistics have not been collected yet (market-stats job)."}
        rows={6}
      >
        {l && (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="grid grid-cols-2 gap-1 p-2 @md:grid-cols-4">
              <Stat label="Equity turnover" value={lkr(l.equityTurnover)} sub={`${num(l.trades, 0)} trades`} />
              <Stat label="Share volume" value={num(l.shareVolume, 0)} sub={`${num(l.tradedCompanies, 0)} / ${num(l.listedCompanies, 0)} traded`} />
              <Stat label="Market cap" value={lkr(l.marketCap)} />
              <Stat label="P/E · P/B · DY" value={`${num(l.marketPe, 1)}x · ${num(l.marketPbv, 1)}x`} sub={`DY ${num(l.marketDy, 1, "%")}`} />
              <Stat label="Foreign buying" value={lkr(l.foreignPurchases)} tone="text-emerald-600 dark:text-emerald-400" />
              <Stat label="Foreign selling" value={lkr(l.foreignSales)} tone="text-rose-600 dark:text-rose-400" />
              <Stat label="Net foreign" value={lkr(l.netForeign)} tone={toneOf(l.netForeign)} />
              <Stat
                label="Foreign share"
                value={num(l.foreignSharePct, 1, "%")}
                sub={`CDS foreign ${num(l.cdsForeignValuePct, 1, "%")}`}
                title="Foreign share = (foreign purchases + sales) ÷ (2 × equity turnover). CDS foreign = foreign share of the market value of CDS holdings."
              />
            </div>
            <div className="min-h-0 flex-1 overflow-auto border-t border-border">
              <table className="w-full text-left font-mono text-[10.5px] tabular">
                <thead className="sticky top-0 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                  <tr>
                    <th className="px-2 py-1">Session</th>
                    <th className="px-2 py-1 text-right">Turnover</th>
                    <th className="px-2 py-1 text-right">For. buy</th>
                    <th className="px-2 py-1 text-right">For. sell</th>
                    <th className="px-2 py-1 text-right">Net</th>
                    <th className="px-2 py-1 text-right">P/E</th>
                    <th className="px-2 py-1 text-right">P/B</th>
                    <th className="px-2 py-1 text-right">DY</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/40">
                  {history.map((r) => (
                    <tr key={r.tradeDate} className="hover:bg-muted/30">
                      <td className="px-2 py-1">{shortDate(r.tradeDate)}</td>
                      <td className="px-2 py-1 text-right">{lkr(r.equityTurnover, false)}</td>
                      <td className="px-2 py-1 text-right">{lkr(r.foreignPurchases, false)}</td>
                      <td className="px-2 py-1 text-right">{lkr(r.foreignSales, false)}</td>
                      <td className={cn("px-2 py-1 text-right font-semibold", toneOf(r.netForeign))}>{lkr(r.netForeign, false)}</td>
                      <td className="px-2 py-1 text-right">{num(r.marketPe, 1)}</td>
                      <td className="px-2 py-1 text-right">{num(r.marketPbv, 1)}</td>
                      <td className="px-2 py-1 text-right">{num(r.marketDy, 1)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </PanelState>
      {v && (
        <Basis
          lines={[
            v.note,
            v.error ? `Last fetch failed: ${v.error}` : undefined,
          ]}
        />
      )}
      {v?.source && (
        <div className="border-t border-border px-2.5 py-1 font-mono text-[9.5px] text-muted-foreground">Source: {v.source}</div>
      )}
    </Card>
  );
}
