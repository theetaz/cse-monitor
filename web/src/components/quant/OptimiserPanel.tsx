import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { CartesianGrid, ResponsiveContainer, Scatter, ScatterChart, Tooltip, XAxis, YAxis, ZAxis } from "recharts";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { quantApi, type Objective, type OptPortfolio, type OptResult, type ScanUniverse } from "@/lib/api/quant";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { EmptyState, ErrorLine, Kpi, lkr, selectClass, short } from "@/components/portfolio/common";
import { Assumptions, CoverageList, Field, NumberInput, Segmented, UniversePicker, cleanUniverse, signed } from "./shared";
import { t, tDynamic } from "@/lib/i18n";

const OBJECTIVES: { id: Objective; label: string; title: string }[] = [
  { id: "min_variance", get label() { return t("quant.opt.obj.min_variance"); }, get title() { return t("quant.opt.objTitle.min_variance"); } },
  { id: "max_sharpe", get label() { return t("quant.opt.obj.max_sharpe"); }, get title() { return t("quant.opt.objTitle.max_sharpe"); } },
  { id: "risk_parity", get label() { return t("quant.opt.obj.risk_parity"); }, get title() { return t("quant.opt.objTitle.risk_parity"); } },
];

type Mode = "holdings" | "universe";

/** Objective name in the UI language; the server's English label is the fallback. */
const objLabel = (p: OptPortfolio) => tDynamic(`quant.opt.obj.${p.objective}`, p.label);

/** Long-only optimiser with per-stock and liquidity caps; output is an illustration. */
export function OptimiserPanel({ portfolioId, onInspectStock }: { portfolioId: number; onInspectStock: (s: string) => void }) {
  const [mode, setMode] = useState<Mode>("holdings");
  const [objective, setObjective] = useState<Objective>("min_variance");
  const [maxWeight, setMaxWeight] = useState<number | "">(25);
  const [liqDays, setLiqDays] = useState<number | "">(5);
  const [capital, setCapital] = useState<number | "">("");
  const [lookback, setLookback] = useState(365);
  const [addUniverse, setAddUniverse] = useState(false);
  const [universe, setUniverse] = useState<ScanUniverse>({ scope: "symbols", symbols: [] });

  const run = useMutation({
    mutationFn: () => {
      const req = {
        objective,
        maxWeightPct: maxWeight === "" ? undefined : maxWeight,
        liquidityDays: liqDays === "" ? 0 : liqDays,
        capital: capital === "" ? undefined : capital,
        lookbackDays: lookback,
      };
      if (mode === "universe") return quantApi.optimiseUniverse({ ...req, universe: cleanUniverse(universe) });
      return quantApi.optimise(portfolioId, { ...req, universe: addUniverse ? cleanUniverse(universe) : undefined });
    },
  });
  const r = run.data;

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[340px_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.opt.setup")}</CardTitle>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label={t("quant.opt.stocks")}>
              <Segmented
                value={mode}
                options={[
                  { id: "holdings", label: t("quant.opt.myHoldings") },
                  { id: "universe", label: t("quant.opt.aUniverse") },
                ]}
                onChange={setMode}
              />
            </Field>
            {mode === "holdings" && (
              <label className="flex items-center gap-2 font-mono text-[10.5px] text-muted-foreground">
                <input type="checkbox" checked={addUniverse} onChange={(e) => setAddUniverse(e.target.checked)} />{t("quant.opt.alsoOthers")}</label>
            )}
            {(mode === "universe" || addUniverse) && <UniversePicker value={universe} onChange={setUniverse} scopes={["symbols", "watchlist", "portfolio", "sector", "sl20"]} />}
            <Field label={t("quant.opt.objective")}>
              <Segmented value={objective} options={OBJECTIVES} onChange={setObjective} />
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label={t("quant.opt.maxPer")}>
                <NumberInput value={maxWeight} onChange={setMaxWeight} min={1} max={100} />
              </Field>
              <Field label={t("quant.opt.liqCap")}>
                <NumberInput value={liqDays} onChange={setLiqDays} min={0} max={250} placeholder={t("quant.opt.off")} />
              </Field>
              <Field label={mode === "holdings" ? t("quant.opt.capitalBlank") : t("backtest.capital")}>
                <NumberInput value={capital} onChange={setCapital} min={0} step={100000} />
              </Field>
              <Field label={t("quant.mc.sample")}>
                <select className={selectClass} value={lookback} onChange={(e) => setLookback(Number(e.target.value))}>
                  <option value={365}>{t("quant.mc.last1")}</option>
                  <option value={730}>{t("quant.mc.last2")}</option>
                  <option value={1825}>{t("quant.mc.last5")}</option>
                </select>
              </Field>
            </div>
            <Button variant="default" size="sm" className="w-full" onClick={() => run.mutate()} disabled={run.isPending}>
              {run.isPending ? t("quant.opt.optimising") : t("quant.opt.optimise")}
            </Button>
            <ErrorLine error={run.error} />
            <p className="font-mono text-[10px] leading-relaxed text-muted-foreground">{t("quant.opt.intro")}</p>
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>{t("quant.opt.dataUsed")}</CardTitle>
            {r && (
              <span className="font-mono text-[10px] text-muted-foreground">{t("quant.mc.sampleLine", { sampleReturns: r.sampleReturns, sampleFrom: r.sampleFrom, sampleTo: r.sampleTo })}</span>
            )}
          </CardHeader>
          <div className="space-y-2 p-2.5">
            {r ? (
              <>
                <div className="font-mono text-[10.5px] text-muted-foreground">{t("quant.opt.riskFree", { rf: r.riskFreePct === null ? t("quant.opt.noRf") : `${fmtNum(r.riskFreePct, 2)}% (${r.riskFreeLabel ?? "CBSL"})`, v: " ", shrinkage: fmtNum(r.shrinkage, 2) })}</div>
                <CoverageList coverage={r.coverage} excluded={r.excluded} />
              </>
            ) : (
              <EmptyState className="min-h-[80px]">{t("quant.opt.dataEmpty")}</EmptyState>
            )}
          </div>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-2.5">
        {run.isPending && <Skeleton className="h-[520px] w-full" />}
        {!run.isPending && !r && (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[420px] flex-1">
              {run.isError ? t("quant.opt.failed") : t("quant.opt.empty")}
            </EmptyState>
          </Card>
        )}
        {!run.isPending && r && <OptResultView r={r} onInspectStock={onInspectStock} />}
      </div>
    </div>
  );
}

function PortfolioKpis({ p, label }: { p: OptPortfolio; label: string }) {
  return (
    <Kpi
      label={label}
      value={t("quant.opt.vol", { volPct: fmtNum(p.volPct, 1) })}
      sub={t("quant.opt.kpiSub", { signed: signed(p.expReturnPct, 1), sharpe: p.sharpe === null ? "n/a" : fmtNum(p.sharpe, 2), cashPct: fmtNum(p.cashPct, 0) })}
    />
  );
}

function OptResultView({ r, onInspectStock }: { r: OptResult; onInspectStock: (s: string) => void }) {
  const tg = r.target;
  const points = [
    ...r.frontier.map((f) => ({ x: f.volPct, y: f.expReturnPct, kind: t("quant.opt.frontier") })),
  ];
  const marks = [
    { x: tg.volPct, y: tg.expReturnPct, kind: objLabel(tg) },
    ...r.alternatives.map((a) => ({ x: a.volPct, y: a.expReturnPct, kind: objLabel(a) })),
    ...(r.current ? [{ x: r.current.volPct, y: r.current.expReturnPct, kind: t("quant.opt.current") }] : []),
  ];
  return (
    <>
      <div className="border border-amber-500/40 bg-amber-500/10 px-2.5 py-1 font-mono text-[10.5px] text-amber-700 dark:text-amber-400">{r.illustration}</div>
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        <PortfolioKpis p={tg} label={t("quant.opt.target", { label: objLabel(tg) })} />
        {r.current ? <PortfolioKpis p={r.current} label={t("quant.opt.currentHoldings")} /> : <Kpi label={t("quant.opt.currentHoldings")} value="n/a" sub={t("quant.opt.universeOnly")} />}
        {r.alternatives.slice(0, 2).map((a) => (
          <PortfolioKpis key={a.objective} p={a} label={objLabel(a)} />
        ))}
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2.5 2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.opt.frontierTitle")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{t("quant.opt.annualised", { periodsPerYear: fmtNum(r.periodsPerYear, 0) })}</span>
          </CardHeader>
          <div className="relative min-h-[260px] flex-1">
            <div className="absolute inset-2">
            <ResponsiveContainer width="100%" height="100%">
              <ScatterChart margin={{ top: 6, right: 12, left: 0, bottom: 0 }}>
                <CartesianGrid stroke="currentColor" strokeOpacity={0.08} />
                <XAxis type="number" dataKey="x" name="Volatility" unit="%" tick={{ fontSize: 10 }} domain={["auto", "auto"]} />
                <YAxis type="number" dataKey="y" name="Expected return" unit="%" tick={{ fontSize: 10 }} width={44} domain={["auto", "auto"]} />
                <ZAxis range={[30, 30]} />
                <Tooltip
                  contentStyle={{ fontSize: 11 }}
                  formatter={(v, n) => [`${fmtNum(Number(v), 2)}%`, n]}
                  labelFormatter={() => ""}
                />
                <Scatter name="Frontier" data={points} fill="#94a3b8" line={{ stroke: "#94a3b8", strokeWidth: 1 }} isAnimationActive={false} />
                <Scatter name="Portfolios" data={marks} fill="#f59e0b" shape="diamond" isAnimationActive={false} />
              </ScatterChart>
            </ResponsiveContainer>
            </div>
          </div>
          <div className="flex flex-wrap gap-x-3 px-2.5 pb-1.5 font-mono text-[10px] text-muted-foreground">
            {marks.map((m) => (
              <span key={m.kind}>{t("quant.opt.mark", { kind: m.kind, x: fmtNum(m.x, 1), signed: signed(m.y, 1) })}</span>
            ))}
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.opt.targetWeights")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">invested {fmtNum(tg.investedPct, 1)}%</span>
          </CardHeader>
          <div className="flex-1 overflow-x-auto">
            <table className="w-full font-mono text-[11px] tabular">
              <thead>
                <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                  <th className="px-2.5 py-1 text-left font-normal">{t("workflows.stock")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("investors.col.weight")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("quant.opt.cap")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("quant.opt.expRet")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("chart.vol")}</th>
                  <th className="px-2.5 py-1 text-right font-normal">{t("quant.opt.riskPct")}</th>
                </tr>
              </thead>
              <tbody>
                {tg.weights.map((w) => (
                  <tr key={w.symbol} className="border-b border-border/50">
                    <td className="px-2.5 py-1">
                      <button type="button" className="cursor-pointer hover:text-primary" onClick={() => onInspectStock(w.symbol)}>
                        {short(w.symbol)}
                      </button>
                    </td>
                    <td className="px-2 py-1 text-right">
                      <div className="flex items-center justify-end gap-1.5">
                        <div className="h-1.5 w-12 bg-muted">
                          <div className="h-full bg-amber-500/80" style={{ width: `${Math.min(100, w.weight * 100)}%` }} />
                        </div>
                        {fmtNum(w.weight * 100, 1)}%
                      </div>
                    </td>
                    <td className={cn("px-2 py-1 text-right", w.binding && "text-amber-600 dark:text-amber-400")} title={w.capReason === "liquidity" ? t("quant.opt.liqCapTitle") : t("quant.opt.perStockCap")}>
                      {fmtNum(w.cap * 100, 1)}%{w.capReason === "liquidity" ? " L" : ""}
                    </td>
                    <td className="px-2 py-1 text-right">{signed(w.expReturnPct, 1)}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(w.volPct, 1)}%</td>
                    <td className="px-2.5 py-1 text-right">{fmtNum(w.riskContribPct, 1)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {tg.notes && tg.notes.length > 0 && <Assumptions title={t("common.notes")} items={tg.notes} />}
          <div className="px-2.5 py-1 font-mono text-[10px] text-muted-foreground">{t("quant.opt.legend")}</div>
        </Card>
      </div>
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>{t("quant.opt.trades")}</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">{t("quant.opt.tradesNote", { lkr: lkr(r.capital) })}</span>
        </CardHeader>
        {r.trades.length === 0 ? (
          <EmptyState className="m-2.5">{t("quant.opt.noTrades")}</EmptyState>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full font-mono text-[11px] tabular">
              <thead>
                <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                  <th className="px-2.5 py-1 text-left font-normal">{t("workflows.stock")}</th>
                  <th className="px-2 py-1 text-left font-normal">{t("backtest.col.side")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("investors.col.shares")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("common.price")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("common.value")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("quant.opt.estFees")}</th>
                  <th className="px-2 py-1 text-right font-normal">{t("quant.opt.nowTarget")}</th>
                  <th className="px-2.5 py-1 text-right font-normal">{t("quant.opt.adtDays")}</th>
                </tr>
              </thead>
              <tbody>
                {r.trades.map((tr) => (
                  <tr key={tr.symbol} className="border-b border-border/50">
                    <td className="px-2.5 py-1">{short(tr.symbol)}</td>
                    <td className={cn("px-2 py-1", tr.side === "BUY" ? "text-emerald-600 dark:text-emerald-400" : "text-rose-500")}>{tr.side}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(tr.shares, 0)}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(tr.price, 2)}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(tr.value, 0)}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(tr.estFees, 0)}</td>
                    <td className="px-2 py-1 text-right">
                      {fmtNum(tr.currentPct, 1)}% → {fmtNum(tr.targetPct, 1)}%
                    </td>
                    <td className={cn("px-2.5 py-1 text-right", (tr.daysOfAdt ?? 0) > 5 && "text-amber-600 dark:text-amber-400")}>
                      {tr.daysOfAdt === null ? "n/a" : fmtNum(tr.daysOfAdt, 1)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <Assumptions items={r.assumptions} />
      </Card>
    </>
  );
}
