import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowRightLeft } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { WatchlistPicker } from "@/components/watchlist/WatchlistPicker";
import { portfolioApi, type Portfolio, type PortfolioSummary } from "@/lib/api/portfolio";
import { deltaBg, deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, Kpi, invalidateBooks, lkr, pctOrNA, short } from "./common";

export function PortfolioKpis({ s }: { s: PortfolioSummary }) {
  const t = s.totals;
  return (
    <div className="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-6">
      <Kpi label="Market value" value={lkr(t.marketValue)} sub={`${t.openPositions} open · cost ${lkr(t.cost)}`} />
      <Kpi
        label="Unrealised P&L"
        value={`LKR ${fmtSign(t.unrealised, 0)}`}
        tone={deltaTone(t.unrealised)}
        sub={pctOrNA(t.unrealisedPct)}
      />
      <Kpi label="Realised P&L" value={`LKR ${fmtSign(t.realised, 0)}`} tone={deltaTone(t.realised)} sub={`fees paid ${lkr(t.fees)}`} />
      <Kpi
        label="Dividends (net)"
        value={lkr(t.dividends)}
        sub={`WHT ${lkr(t.wht)}${t.dividendsPending > 0 ? ` · ${lkr(t.dividendsPending)} pending` : ""}${t.scripValue > 0 ? ` · scrip ${lkr(t.scripValue)}` : ""}`}
      />
      <Kpi
        label="Total return"
        value={`LKR ${fmtSign(t.totalReturn, 0)}`}
        tone={deltaTone(t.totalReturn)}
        sub={`${pctOrNA(t.totalReturnPct)} of ${lkr(t.invested)} invested`}
      />
      <Kpi
        label="Today"
        value={`LKR ${fmtSign(t.dayChange, 0)}`}
        tone={deltaTone(t.dayChange)}
        sub={s.marketOpen ? "market open" : `as of ${s.asOf}`}
      />
    </div>
  );
}

export function HoldingsPanel({
  s,
  portfolios,
  onInspectStock,
  className,
}: {
  s: PortfolioSummary;
  portfolios: Portfolio[];
  onInspectStock: (symbol: string) => void;
  className?: string;
}) {
  const qc = useQueryClient();
  const [moving, setMoving] = useState<string | null>(null);
  const move = useMutation({
    mutationFn: ({ symbol, to }: { symbol: string; to: number }) => portfolioApi.move(s.portfolio.id, symbol, to),
    onSuccess: () => {
      setMoving(null);
      invalidateBooks(qc);
    },
  });
  const others = portfolios.filter((p) => p.id !== s.portfolio.id);

  return (
    <Card className={className}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">{s.portfolio.name}</Badge>
          <CardTitle>Holdings</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {s.totals.missingPrices > 0 ? `${s.totals.missingPrices} without a price, valued at cost · ` : ""}click a row to research
        </span>
      </CardHeader>
      <div className="flex-1 overflow-x-auto">
        <table className="w-full border-collapse text-xs">
          <thead>
            <tr className="border-b border-border bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
              <th className="px-2.5 py-1.5 text-left">Security</th>
              <th className="px-2 py-1.5 text-right">Shares</th>
              <th className="px-2 py-1.5 text-right">Avg cost</th>
              <th className="px-2 py-1.5 text-right">Last</th>
              <th className="px-2 py-1.5 text-right">Value</th>
              <th className="px-2 py-1.5 text-right">Weight</th>
              <th className="px-2 py-1.5 text-right">Unrealised</th>
              <th className="px-2 py-1.5 text-right">Dividends</th>
              <th className="px-2 py-1.5 text-right">Total return</th>
              <th className="px-2 py-1.5" />
            </tr>
          </thead>
          <tbody>
            {s.holdings.length === 0 ? (
              <tr>
                <td colSpan={10} className="p-3">
                  <EmptyState>
                    No open positions. Record a trade, or import an ATrad, JBS or CSE file from the Import tab.
                  </EmptyState>
                </td>
              </tr>
            ) : (
              s.holdings.map((h) => (
                <tr
                  key={h.symbol}
                  onClick={() => onInspectStock(h.symbol)}
                  className="cursor-pointer border-b border-border/50 hover:bg-accent/60"
                >
                  <td className="px-2.5 py-1.5">
                    <div className="font-mono font-bold text-amber-600 dark:text-amber-400">{short(h.symbol)}</div>
                    <div className="max-w-[190px] truncate text-[10.5px] text-muted-foreground">
                      {h.name || h.symbol}
                      {h.sector ? ` · ${h.sector}` : ""}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-right tabular">{fmtNum(h.shares, 0)}</td>
                  <td className="px-2 py-1.5 text-right tabular">{fmtNum(h.avgCost)}</td>
                  <td className="px-2 py-1.5 text-right tabular font-semibold">
                    {h.price === null ? <span className="text-muted-foreground" title="No market price; valued at cost">n/a</span> : fmtNum(h.price)}
                    {h.priceSource && <div className="font-mono text-[9.5px] font-normal text-muted-foreground">{h.priceSource}</div>}
                  </td>
                  <td className="px-2 py-1.5 text-right tabular">{fmtNum(h.marketValue, 0)}</td>
                  <td className="px-2 py-1.5 text-right tabular text-muted-foreground">{h.weight === null ? "n/a" : `${fmtNum(h.weight, 1)}%`}</td>
                  <td className="px-2 py-1.5 text-right">
                    <div className={cn("tabular font-semibold", deltaTone(h.unrealised))}>{fmtSign(h.unrealised, 0)}</div>
                    <span className={cn("inline-block border px-1 tabular text-[10px]", deltaBg(h.unrealisedPct ?? 0))}>
                      {pctOrNA(h.unrealisedPct)}
                    </span>
                  </td>
                  <td className="px-2 py-1.5 text-right tabular">
                    {fmtNum(h.dividends, 0)}
                    {h.dividendsPending > 0 && <div className="text-[10px] text-muted-foreground">+{fmtNum(h.dividendsPending, 0)} due</div>}
                  </td>
                  <td className={cn("px-2 py-1.5 text-right tabular font-semibold", deltaTone(h.totalReturn))}>{fmtSign(h.totalReturn, 0)}</td>
                  <td className="px-2 py-1.5 text-right" onClick={(e) => e.stopPropagation()}>
                    <div className="flex items-center justify-end gap-1">
                      <WatchlistPicker symbol={h.symbol} compact />
                      {others.length > 0 &&
                        (moving === h.symbol ? (
                          <select
                            autoFocus
                            defaultValue=""
                            onBlur={() => setMoving(null)}
                            onChange={(e) => e.target.value && move.mutate({ symbol: h.symbol, to: Number(e.target.value) })}
                            className="h-6 border border-input bg-background px-1 text-[10.5px]"
                          >
                            <option value="" disabled>
                              Move to…
                            </option>
                            {others.map((p) => (
                              <option key={p.id} value={p.id}>
                                {p.name}
                              </option>
                            ))}
                          </select>
                        ) : (
                          <button
                            type="button"
                            title="Move this stock (trades and recorded actions) to another portfolio"
                            onClick={() => setMoving(h.symbol)}
                            className="border border-border p-1 text-muted-foreground hover:text-foreground cursor-pointer"
                          >
                            <ArrowRightLeft className="h-3.5 w-3.5" />
                          </button>
                        ))}
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
        {s.closed.length > 0 && (
          <div className="border-t border-border">
            <div className="bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
              Closed positions
            </div>
            <div className="divide-y divide-border/50">
              {s.closed.map((h) => (
                <div key={h.symbol} className="flex flex-wrap items-center justify-between gap-2 px-2.5 py-1 text-xs">
                  <span className="font-mono font-semibold">{short(h.symbol)}</span>
                  <span className="font-mono text-[11px] text-muted-foreground">
                    realised <span className={deltaTone(h.realised)}>{fmtSign(h.realised, 0)}</span> · dividends {fmtNum(h.dividends, 0)} · since {h.firstDate}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
      {move.isError && <p className="px-2.5 font-mono text-[10.5px] text-rose-500">{(move.error as Error).message}</p>}
      <Basis>
        {s.costBasis} {s.priceBasis} {s.corporateBasis}
      </Basis>
    </Card>
  );
}
