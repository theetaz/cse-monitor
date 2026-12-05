import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { quantApi, type AvgCostResult, type DCAResult } from "@/lib/api/quant";
import { fmtCompact, fmtNum } from "@/lib/format";
import { EmptyState, ErrorLine, Kpi, lkr } from "@/components/portfolio/common";
import { Assumptions, Field, NumberInput, Segmented, signed, tone } from "./shared";

type Lot = { shares: number | ""; price: number | "" };

/** Average-cost calculator and a DCA replay on stored prices (PF7). */
export function DcaPanel() {
  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[380px_minmax(0,1fr)]">
      <AverageCostCard />
      <DcaCard />
    </div>
  );
}

function AverageCostCard() {
  const [lots, setLots] = useState<Lot[]>([
    { shares: "", price: "" },
    { shares: "", price: "" },
  ]);
  const [fees, setFees] = useState(true);
  const [market, setMarket] = useState<number | "">("");
  const [target, setTarget] = useState<number | "">("");
  const [buyAt, setBuyAt] = useState<number | "">("");
  const valid = lots.filter((l) => l.shares !== "" && l.price !== "" && l.shares > 0 && l.price > 0) as { shares: number; price: number }[];

  const calc = useMutation({
    mutationFn: () =>
      quantApi.avgCost({
        lots: valid,
        includeFees: fees,
        marketPrice: market === "" ? undefined : market,
        targetAvg: target === "" ? undefined : target,
        buyPrice: buyAt === "" ? undefined : buyAt,
      }),
  });
  const r: AvgCostResult | undefined = calc.data;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Average cost calculator</CardTitle>
        <label className="flex items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
          <input type="checkbox" checked={fees} onChange={(e) => setFees(e.target.checked)} />
          include CSE fees
        </label>
      </CardHeader>
      <div className="space-y-2 p-2.5">
        <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_1.5rem] gap-1.5 font-mono text-[10px] uppercase text-muted-foreground">
          <span>Shares</span>
          <span>Price (LKR)</span>
          <span />
        </div>
        {lots.map((l, i) => (
          <div key={i} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_1.5rem] gap-1.5">
            <NumberInput value={l.shares} min={0} onChange={(v) => setLots(lots.map((x, j) => (j === i ? { ...x, shares: v } : x)))} />
            <NumberInput value={l.price} min={0} step={0.1} onChange={(v) => setLots(lots.map((x, j) => (j === i ? { ...x, price: v } : x)))} />
            <button type="button" title="Remove lot" className="text-muted-foreground hover:text-rose-500 disabled:opacity-30" disabled={lots.length <= 1} onClick={() => setLots(lots.filter((_, j) => j !== i))}>
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
        <Button size="xs" onClick={() => setLots([...lots, { shares: "", price: "" }])} disabled={lots.length >= 50}>
          Add lot
        </Button>
        <div className="grid grid-cols-3 gap-2">
          <Field label="Market price">
            <NumberInput value={market} onChange={setMarket} min={0} step={0.1} placeholder="optional" />
          </Field>
          <Field label="Target avg">
            <NumberInput value={target} onChange={setTarget} min={0} step={0.1} placeholder="optional" />
          </Field>
          <Field label="Buy more at">
            <NumberInput value={buyAt} onChange={setBuyAt} min={0} step={0.1} placeholder="for target" />
          </Field>
        </div>
        <Button variant="default" size="sm" className="w-full" onClick={() => calc.mutate()} disabled={calc.isPending || valid.length === 0}>
          Calculate
        </Button>
        <ErrorLine error={calc.error} />
      </div>
      {r ? (
        <div className="flex flex-1 flex-col border-t border-border">
          <dl className="grid grid-cols-2 gap-x-3 gap-y-1 p-2.5 font-mono text-[11px] tabular">
            <dt className="text-muted-foreground">Shares</dt>
            <dd className="text-right">{fmtNum(r.shares, 0)}</dd>
            <dt className="text-muted-foreground">Average price</dt>
            <dd className="text-right">{fmtNum(r.avgPrice, 4)}</dd>
            <dt className="text-muted-foreground">Average cost (with fees)</dt>
            <dd className="text-right font-semibold">{fmtNum(r.avgCost, 4)}</dd>
            <dt className="text-muted-foreground">Total cost</dt>
            <dd className="text-right">{lkr(r.totalCost, 2)}</dd>
            <dt className="text-muted-foreground">Fees paid</dt>
            <dd className="text-right">{lkr(r.fees, 2)}</dd>
            <dt className="text-muted-foreground">Break-even sale price</dt>
            <dd className="text-right font-semibold text-amber-600 dark:text-amber-400">{fmtNum(r.breakEven, 4)}</dd>
            {r.marketValue !== undefined && (
              <>
                <dt className="text-muted-foreground">Net proceeds if sold</dt>
                <dd className="text-right">{lkr(r.netProceeds, 2)}</dd>
                <dt className="text-muted-foreground">Unrealised P&amp;L</dt>
                <dd className={`text-right ${tone(r.unrealisedLkr)}`}>
                  {lkr(r.unrealisedLkr, 2)} ({signed(r.unrealisedPct)})
                </dd>
              </>
            )}
            {r.sharesToTarget !== undefined && (
              <>
                <dt className="text-muted-foreground">Shares to reach target</dt>
                <dd className="text-right">{fmtNum(r.sharesToTarget, 0)}</dd>
                <dt className="text-muted-foreground">Cost of those shares</dt>
                <dd className="text-right">{lkr(r.costToTarget, 2)}</dd>
                <dt className="text-muted-foreground">New average cost</dt>
                <dd className="text-right">{r.newAvgCost === undefined ? "n/a" : fmtNum(r.newAvgCost, 4)}</dd>
              </>
            )}
          </dl>
          {r.targetNote && <div className="px-2.5 pb-1.5 font-mono text-[10.5px] text-amber-600 dark:text-amber-400">{r.targetNote}</div>}
          <Assumptions title="Fees" items={[r.feeBasis]} className="mt-auto" />
        </div>
      ) : (
        <EmptyState className="m-2.5 min-h-[90px] flex-1">Enter your purchase lots to see the average cost and the break-even price after fees.</EmptyState>
      )}
    </Card>
  );
}

function DcaCard() {
  const [symbol, setSymbol] = useState("");
  const [amount, setAmount] = useState<number | "">(25000);
  const [freq, setFreq] = useState<"monthly" | "weekly">("monthly");
  const [from, setFrom] = useState("");
  const [fees, setFees] = useState(true);
  const sim = useMutation({
    mutationFn: () => quantApi.dca({ symbol: symbol.trim(), amount: amount === "" ? 0 : amount, frequency: freq, from: from || undefined, includeFees: fees }),
  });
  const r: DCAResult | undefined = sim.data;
  return (
    <div className="flex min-w-0 flex-col gap-2.5">
      <Card>
        <CardHeader>
          <CardTitle>DCA replay on stored prices</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">fixed amount at each period's first session close</span>
        </CardHeader>
        <div className="grid grid-cols-2 gap-2 p-2.5 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto]">
          <Field label="Stock">
            <Input className="h-7 text-xs uppercase" list="pf-stocks" value={symbol} onChange={(e) => setSymbol(e.target.value)} placeholder="JKH" />
          </Field>
          <Field label="Amount per buy (LKR)">
            <NumberInput value={amount} onChange={setAmount} min={1000} step={5000} />
          </Field>
          <Field label="Every">
            <Segmented
              value={freq}
              onChange={setFreq}
              options={[
                { id: "monthly", label: "Month" },
                { id: "weekly", label: "Week" },
              ]}
            />
          </Field>
          <Field label="From (default 1Y)">
            <Input type="date" className="h-7 text-xs" value={from} onChange={(e) => setFrom(e.target.value)} />
          </Field>
          <div className="flex items-end gap-2">
            <label className="flex h-7 items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
              <input type="checkbox" checked={fees} onChange={(e) => setFees(e.target.checked)} />
              fees
            </label>
            <Button variant="default" size="sm" onClick={() => sim.mutate()} disabled={sim.isPending || !symbol.trim() || amount === ""}>
              {sim.isPending ? "…" : "Replay"}
            </Button>
          </div>
        </div>
        <div className="px-2.5 pb-2">
          <ErrorLine error={sim.error} />
        </div>
      </Card>
      {sim.isPending && <Skeleton className="h-[420px] w-full" />}
      {!sim.isPending && !r && (
        <Card className="flex-1">
          <EmptyState className="m-2.5 min-h-[360px] flex-1">Pick a stock and an amount to replay a regular-purchase plan against investing the same total at the start.</EmptyState>
        </Card>
      )}
      {!sim.isPending && r && (
        <>
          <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
            <Kpi label="Invested" value={lkr(r.invested)} sub={`${r.buys.length} buys · cash left ${lkr(r.cash)}`} />
            <Kpi label="Value now" value={lkr(r.value)} sub={`${fmtNum(r.shares, 0)} shares @ ${fmtNum(r.lastPrice, 2)} (${r.lastDate})`} />
            <Kpi label="DCA return" value={signed(r.returnPct)} tone={tone(r.returnPct)} sub={`avg cost ${fmtNum(r.avgCost, 2)}`} />
            <Kpi label="Lump sum at start" value={signed(r.lumpSumReturnPct)} tone={tone(r.lumpSumReturnPct)} sub={`${lkr(r.lumpSumValue)} · ${fmtNum(r.lumpSumShares, 0)} shares`} />
          </div>
          <Card>
            <CardHeader>
              <CardTitle>Invested vs value</CardTitle>
            </CardHeader>
            <div className="h-[240px] p-2">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={r.points} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                  <YAxis tick={{ fontSize: 10 }} width={52} tickFormatter={(v) => fmtCompact(Number(v))} />
                  <Tooltip contentStyle={{ fontSize: 11 }} formatter={(v) => fmtNum(Number(v), 0)} />
                  <Legend wrapperStyle={{ fontSize: 10 }} />
                  <Line dataKey="value" name="DCA value" stroke="#f59e0b" dot={false} strokeWidth={1.6} isAnimationActive={false} />
                  <Line dataKey="invested" name="Invested" stroke="#94a3b8" type="stepAfter" dot={false} strokeDasharray="3 3" isAnimationActive={false} />
                  <Line dataKey="lumpSum" name="Lump sum" stroke="#38bdf8" dot={false} strokeWidth={1.2} isAnimationActive={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </Card>
          <Card className="flex-1">
            <CardHeader>
              <CardTitle>Purchases</CardTitle>
            </CardHeader>
            <div className="max-h-[260px] overflow-auto">
              <table className="w-full font-mono text-[11px] tabular">
                <thead className="sticky top-0 bg-card">
                  <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                    <th className="px-2.5 py-1 text-left font-normal">Date</th>
                    <th className="px-2 py-1 text-right font-normal">Price</th>
                    <th className="px-2 py-1 text-right font-normal">Shares</th>
                    <th className="px-2 py-1 text-right font-normal">Cost</th>
                    <th className="px-2 py-1 text-right font-normal">Fees</th>
                    <th className="px-2 py-1 text-right font-normal">Total shares</th>
                    <th className="px-2.5 py-1 text-right font-normal">Avg cost</th>
                  </tr>
                </thead>
                <tbody>
                  {r.buys.map((b) => (
                    <tr key={b.date} className="border-b border-border/50">
                      <td className="px-2.5 py-1">{b.date}</td>
                      <td className="px-2 py-1 text-right">{fmtNum(b.price, 2)}</td>
                      <td className="px-2 py-1 text-right">{fmtNum(b.shares, 0)}</td>
                      <td className="px-2 py-1 text-right">{fmtNum(b.cost, 0)}</td>
                      <td className="px-2 py-1 text-right">{fmtNum(b.fees, 0)}</td>
                      <td className="px-2 py-1 text-right">{fmtNum(b.totalShares, 0)}</td>
                      <td className="px-2.5 py-1 text-right">{fmtNum(b.avgCost, 2)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Assumptions items={[...r.assumptions, "Past prices only; not a forecast or advice."]} />
          </Card>
        </>
      )}
    </div>
  );
}
