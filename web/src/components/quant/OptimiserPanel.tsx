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

const OBJECTIVES: { id: Objective; label: string; title: string }[] = [
  { id: "min_variance", label: "Min variance", title: "Lowest volatility for the caps" },
  { id: "max_sharpe", label: "Max Sharpe", title: "Best excess return per unit of risk (uses the CBSL risk-free rate)" },
  { id: "risk_parity", label: "Risk parity", title: "Each stock contributes the same share of risk" },
];

type Mode = "holdings" | "universe";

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
            <CardTitle>Optimiser set-up</CardTitle>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label="Stocks">
              <Segmented
                value={mode}
                options={[
                  { id: "holdings", label: "My holdings" },
                  { id: "universe", label: "A universe" },
                ]}
                onChange={setMode}
              />
            </Field>
            {mode === "holdings" && (
              <label className="flex items-center gap-2 font-mono text-[10.5px] text-muted-foreground">
                <input type="checkbox" checked={addUniverse} onChange={(e) => setAddUniverse(e.target.checked)} />
                Also consider other stocks
              </label>
            )}
            {(mode === "universe" || addUniverse) && <UniversePicker value={universe} onChange={setUniverse} scopes={["symbols", "watchlist", "portfolio", "sector", "sl20"]} />}
            <Field label="Objective">
              <Segmented value={objective} options={OBJECTIVES} onChange={setObjective} />
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label="Max per stock (%)">
                <NumberInput value={maxWeight} onChange={setMaxWeight} min={1} max={100} />
              </Field>
              <Field label="Liquidity cap (days of ADT)">
                <NumberInput value={liqDays} onChange={setLiqDays} min={0} max={250} placeholder="0 = off" />
              </Field>
              <Field label={mode === "holdings" ? "Capital (blank = holdings)" : "Capital (LKR)"}>
                <NumberInput value={capital} onChange={setCapital} min={0} step={100000} />
              </Field>
              <Field label="History sample">
                <select className={selectClass} value={lookback} onChange={(e) => setLookback(Number(e.target.value))}>
                  <option value={365}>Last 1 year</option>
                  <option value={730}>Last 2 years</option>
                  <option value={1825}>Last 5 years</option>
                </select>
              </Field>
            </div>
            <Button variant="default" size="sm" className="w-full" onClick={() => run.mutate()} disabled={run.isPending}>
              {run.isPending ? "Optimising…" : "Optimise"}
            </Button>
            <ErrorLine error={run.error} />
            <p className="font-mono text-[10px] leading-relaxed text-muted-foreground">
              Long only. The liquidity cap stops any position exceeding N days of its average daily turnover (63 sessions), so thinly traded stocks
              cannot dominate. Up to 60 stocks.
            </p>
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>Data used</CardTitle>
            {r && (
              <span className="font-mono text-[10px] text-muted-foreground">
                {r.sampleReturns} returns · {r.sampleFrom} → {r.sampleTo}
              </span>
            )}
          </CardHeader>
          <div className="space-y-2 p-2.5">
            {r ? (
              <>
                <div className="font-mono text-[10.5px] text-muted-foreground">
                  Risk-free: {r.riskFreePct === null ? "n/a (no stored CBSL rate)" : `${fmtNum(r.riskFreePct, 2)}% (${r.riskFreeLabel ?? "CBSL"})`} · shrinkage{" "}
                  {fmtNum(r.shrinkage, 2)}
                </div>
                <CoverageList coverage={r.coverage} excluded={r.excluded} />
              </>
            ) : (
              <EmptyState className="min-h-[80px]">Run the optimiser to see the history used.</EmptyState>
            )}
          </div>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-2.5">
        {run.isPending && <Skeleton className="h-[520px] w-full" />}
        {!run.isPending && !r && (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[420px] flex-1">
              {run.isError ? "The optimiser could not run; see the message on the left." : "Pick the stocks and an objective, then optimise to see target weights, the efficient frontier and illustrative trades."}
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
      value={`${fmtNum(p.volPct, 1)}% vol`}
      sub={`exp. ${signed(p.expReturnPct, 1)} · Sharpe ${p.sharpe === null ? "n/a" : fmtNum(p.sharpe, 2)} · cash ${fmtNum(p.cashPct, 0)}%`}
    />
  );
}

function OptResultView({ r, onInspectStock }: { r: OptResult; onInspectStock: (s: string) => void }) {
  const t = r.target;
  const points = [
    ...r.frontier.map((f) => ({ x: f.volPct, y: f.expReturnPct, kind: "Frontier" })),
  ];
  const marks = [
    { x: t.volPct, y: t.expReturnPct, kind: t.label },
    ...r.alternatives.map((a) => ({ x: a.volPct, y: a.expReturnPct, kind: a.label })),
    ...(r.current ? [{ x: r.current.volPct, y: r.current.expReturnPct, kind: "Current" }] : []),
  ];
  return (
    <>
      <div className="border border-amber-500/40 bg-amber-500/10 px-2.5 py-1 font-mono text-[10.5px] text-amber-700 dark:text-amber-400">{r.illustration}</div>
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        <PortfolioKpis p={t} label={`Target: ${t.label}`} />
        {r.current ? <PortfolioKpis p={r.current} label="Current holdings" /> : <Kpi label="Current holdings" value="n/a" sub="Universe only" />}
        {r.alternatives.slice(0, 2).map((a) => (
          <PortfolioKpis key={a.objective} p={a} label={a.label} />
        ))}
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2.5 2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Card>
          <CardHeader>
            <CardTitle>Efficient frontier (capped, long only)</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">annualised, {fmtNum(r.periodsPerYear, 0)} sessions/yr</span>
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
              <span key={m.kind}>
                ◆ {m.kind}: {fmtNum(m.x, 1)}% vol, {signed(m.y, 1)}
              </span>
            ))}
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Target weights</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">invested {fmtNum(t.investedPct, 1)}%</span>
          </CardHeader>
          <div className="flex-1 overflow-x-auto">
            <table className="w-full font-mono text-[11px] tabular">
              <thead>
                <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                  <th className="px-2.5 py-1 text-left font-normal">Stock</th>
                  <th className="px-2 py-1 text-right font-normal">Weight</th>
                  <th className="px-2 py-1 text-right font-normal">Cap</th>
                  <th className="px-2 py-1 text-right font-normal">Exp. ret</th>
                  <th className="px-2 py-1 text-right font-normal">Vol</th>
                  <th className="px-2.5 py-1 text-right font-normal">Risk %</th>
                </tr>
              </thead>
              <tbody>
                {t.weights.map((w) => (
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
                    <td className={cn("px-2 py-1 text-right", w.binding && "text-amber-600 dark:text-amber-400")} title={w.capReason === "liquidity" ? "Liquidity cap" : "Per-stock cap"}>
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
          {t.notes && t.notes.length > 0 && <Assumptions title="Notes" items={t.notes} />}
          <div className="px-2.5 py-1 font-mono text-[10px] text-muted-foreground">L = liquidity-bound cap · amber = weight sits on its cap</div>
        </Card>
      </div>
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>Illustrative trades to reach the target</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">capital {lkr(r.capital)} · whole shares · CSE fees</span>
        </CardHeader>
        {r.trades.length === 0 ? (
          <EmptyState className="m-2.5">No trades: the holdings already match the target.</EmptyState>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full font-mono text-[11px] tabular">
              <thead>
                <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                  <th className="px-2.5 py-1 text-left font-normal">Stock</th>
                  <th className="px-2 py-1 text-left font-normal">Side</th>
                  <th className="px-2 py-1 text-right font-normal">Shares</th>
                  <th className="px-2 py-1 text-right font-normal">Price</th>
                  <th className="px-2 py-1 text-right font-normal">Value</th>
                  <th className="px-2 py-1 text-right font-normal">Est. fees</th>
                  <th className="px-2 py-1 text-right font-normal">Now → target</th>
                  <th className="px-2.5 py-1 text-right font-normal">Days of ADT</th>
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
