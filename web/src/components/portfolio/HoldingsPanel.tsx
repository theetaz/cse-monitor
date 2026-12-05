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
import { t } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

export function PortfolioKpis({ s }: { s: PortfolioSummary }) {
  const tot = s.totals;
  return (
    <div className="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-6">
      <Kpi label={t("portfolio.kpi.marketValue")} value={lkr(tot.marketValue)} sub={t("portfolio.kpi.openCost", { openPositions: tot.openPositions, lkr: lkr(tot.cost) })} />
      <Kpi
        label={t("quant.dca.unrealised")}
        value={`LKR ${fmtSign(tot.unrealised, 0)}`}
        tone={deltaTone(tot.unrealised)}
        sub={pctOrNA(tot.unrealisedPct)}
      />
      <Kpi label={t("portfolio.kpi.realised")} value={`LKR ${fmtSign(tot.realised, 0)}`} tone={deltaTone(tot.realised)} sub={t("portfolio.kpi.feesPaid", { lkr: lkr(tot.fees) })} />
      <Kpi
        label={t("portfolio.kpi.dividends")}
        value={lkr(tot.dividends)}
        sub={t("portfolio.kpi.wht", { lkr: lkr(tot.wht), pending: tot.dividendsPending > 0 ? t("portfolio.kpi.pending", { lkr: lkr(tot.dividendsPending) }) : "", scrip: tot.scripValue > 0 ? t("portfolio.kpi.scrip", { lkr: lkr(tot.scripValue) }) : "" })}
      />
      <Kpi
        label={t("portfolio.kpi.totalReturn")}
        value={`LKR ${fmtSign(tot.totalReturn, 0)}`}
        tone={deltaTone(tot.totalReturn)}
        sub={t("portfolio.kpi.ofInvested", { pctOrNA: pctOrNA(tot.totalReturnPct), lkr: lkr(tot.invested) })}
      />
      <Kpi
        label={t("calendar.today")}
        value={`LKR ${fmtSign(tot.dayChange, 0)}`}
        tone={deltaTone(tot.dayChange)}
        sub={s.marketOpen ? t("portfolio.kpi.marketOpen") : t("quant.st.asOf", { asOf: s.asOf })}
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
          <CardTitle>{t("portfolio.holdings")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{t("portfolio.clickRow", { missing: s.totals.missingPrices > 0 ? t("portfolio.missingPrices", { missingPrices: s.totals.missingPrices }) : "" })}</span>
      </CardHeader>
      <div className="flex-1 overflow-x-auto">
        <table className="w-full border-collapse text-xs">
          <thead>
            <tr className="border-b border-border bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
              <th className="px-2.5 py-1.5 text-left">{t("portfolio.col.security")}</th>
              <th className="px-2 py-1.5 text-right">{t("investors.col.shares")}</th>
              <th className="px-2 py-1.5 text-right">{t("quant.dca.avgCostCol")}</th>
              <th className="px-2 py-1.5 text-right">{t("portfolio.col.last")}</th>
              <th className="px-2 py-1.5 text-right">{t("common.value")}</th>
              <th className="px-2 py-1.5 text-right">{t("investors.col.weight")}</th>
              <th className="px-2 py-1.5 text-right">{t("portfolio.col.unrealised")}</th>
              <th className="px-2 py-1.5 text-right">{t("calendar.type.dividend")}</th>
              <th className="px-2 py-1.5 text-right">{t("portfolio.kpi.totalReturn")}</th>
              <th className="px-2 py-1.5" />
            </tr>
          </thead>
          <tbody>
            {s.holdings.length === 0 ? (
              <tr>
                <td colSpan={10} className="p-3">
                  <EmptyState>{t("portfolio.noOpen")}</EmptyState>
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
                      {h.sector ? ` · ${sectorLabel(h.sector)}` : ""}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-right tabular">{fmtNum(h.shares, 0)}</td>
                  <td className="px-2 py-1.5 text-right tabular">{fmtNum(h.avgCost)}</td>
                  <td className="px-2 py-1.5 text-right tabular font-semibold">
                    {h.price === null ? <span className="text-muted-foreground" title={t("portfolio.noPriceTitle")}>n/a</span> : fmtNum(h.price)}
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
                            <option value="" disabled>{t("portfolio.moveTo")}</option>
                            {others.map((p) => (
                              <option key={p.id} value={p.id}>
                                {p.name}
                              </option>
                            ))}
                          </select>
                        ) : (
                          <button
                            type="button"
                            title={t("portfolio.moveTitle")}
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
            <div className="bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-muted-foreground">{t("portfolio.closed")}</div>
            <div className="divide-y divide-border/50">
              {s.closed.map((h) => (
                <div key={h.symbol} className="flex flex-wrap items-center justify-between gap-2 px-2.5 py-1 text-xs">
                  <span className="font-mono font-semibold">{short(h.symbol)}</span>
                  <span className="font-mono text-[11px] text-muted-foreground">
                    realised <span className={deltaTone(h.realised)}>{fmtSign(h.realised, 0)}</span>{" "}{t("portfolio.closedMeta", { dividends: fmtNum(h.dividends, 0), firstDate: h.firstDate })}</span>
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
