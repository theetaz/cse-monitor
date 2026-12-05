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
import { t } from "@/lib/i18n";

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
        <CardTitle>{t("quant.dca.calc")}</CardTitle>
        <label className="flex items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
          <input type="checkbox" checked={fees} onChange={(e) => setFees(e.target.checked)} />{t("quant.dca.inclFees")}</label>
      </CardHeader>
      <div className="space-y-2 p-2.5">
        <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_1.5rem] gap-1.5 font-mono text-[10px] uppercase text-muted-foreground">
          <span>{t("investors.col.shares")}</span>
          <span>{t("quant.dca.priceLkr")}</span>
          <span />
        </div>
        {lots.map((l, i) => (
          <div key={i} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_1.5rem] gap-1.5">
            <NumberInput value={l.shares} min={0} onChange={(v) => setLots(lots.map((x, j) => (j === i ? { ...x, shares: v } : x)))} />
            <NumberInput value={l.price} min={0} step={0.1} onChange={(v) => setLots(lots.map((x, j) => (j === i ? { ...x, price: v } : x)))} />
            <button type="button" title={t("quant.dca.removeLot")} className="text-muted-foreground hover:text-rose-500 disabled:opacity-30" disabled={lots.length <= 1} onClick={() => setLots(lots.filter((_, j) => j !== i))}>
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
        <Button size="xs" onClick={() => setLots([...lots, { shares: "", price: "" }])} disabled={lots.length >= 50}>{t("quant.dca.addLot")}</Button>
        <div className="grid grid-cols-3 gap-2">
          <Field label={t("quant.dca.marketPrice")}>
            <NumberInput value={market} onChange={setMarket} min={0} step={0.1} placeholder="optional" />
          </Field>
          <Field label={t("quant.dca.targetAvg")}>
            <NumberInput value={target} onChange={setTarget} min={0} step={0.1} placeholder="optional" />
          </Field>
          <Field label={t("quant.dca.buyMoreAt")}>
            <NumberInput value={buyAt} onChange={setBuyAt} min={0} step={0.1} placeholder={t("quant.dca.forTarget")} />
          </Field>
        </div>
        <Button variant="default" size="sm" className="w-full" onClick={() => calc.mutate()} disabled={calc.isPending || valid.length === 0}>{t("quant.dca.calculate")}</Button>
        <ErrorLine error={calc.error} />
      </div>
      {r ? (
        <div className="flex flex-1 flex-col border-t border-border">
          <dl className="grid grid-cols-2 gap-x-3 gap-y-1 p-2.5 font-mono text-[11px] tabular">
            <dt className="text-muted-foreground">{t("investors.col.shares")}</dt>
            <dd className="text-right">{fmtNum(r.shares, 0)}</dd>
            <dt className="text-muted-foreground">{t("quant.dca.avgPrice")}</dt>
            <dd className="text-right">{fmtNum(r.avgPrice, 4)}</dd>
            <dt className="text-muted-foreground">{t("quant.dca.avgCostFees")}</dt>
            <dd className="text-right font-semibold">{fmtNum(r.avgCost, 4)}</dd>
            <dt className="text-muted-foreground">{t("quant.dca.totalCost")}</dt>
            <dd className="text-right">{lkr(r.totalCost, 2)}</dd>
            <dt className="text-muted-foreground">{t("quant.dca.feesPaid")}</dt>
            <dd className="text-right">{lkr(r.fees, 2)}</dd>
            <dt className="text-muted-foreground">{t("quant.dca.breakEven")}</dt>
            <dd className="text-right font-semibold text-amber-600 dark:text-amber-400">{fmtNum(r.breakEven, 4)}</dd>
            {r.marketValue !== undefined && (
              <>
                <dt className="text-muted-foreground">{t("quant.dca.netProceeds")}</dt>
                <dd className="text-right">{lkr(r.netProceeds, 2)}</dd>
                <dt className="text-muted-foreground">{t("quant.dca.unrealised")}</dt>
                <dd className={`text-right ${tone(r.unrealisedLkr)}`}>
                  {lkr(r.unrealisedLkr, 2)} ({signed(r.unrealisedPct)})
                </dd>
              </>
            )}
            {r.sharesToTarget !== undefined && (
              <>
                <dt className="text-muted-foreground">{t("quant.dca.sharesToTarget")}</dt>
                <dd className="text-right">{fmtNum(r.sharesToTarget, 0)}</dd>
                <dt className="text-muted-foreground">{t("quant.dca.costOfThose")}</dt>
                <dd className="text-right">{lkr(r.costToTarget, 2)}</dd>
                <dt className="text-muted-foreground">{t("quant.dca.newAvg")}</dt>
                <dd className="text-right">{r.newAvgCost === undefined ? "n/a" : fmtNum(r.newAvgCost, 4)}</dd>
              </>
            )}
          </dl>
          {r.targetNote && <div className="px-2.5 pb-1.5 font-mono text-[10.5px] text-amber-600 dark:text-amber-400">{r.targetNote}</div>}
          <Assumptions title={t("backtest.col.fees")} items={[r.feeBasis]} className="mt-auto" />
        </div>
      ) : (
        <EmptyState className="m-2.5 min-h-[90px] flex-1">{t("quant.dca.calcEmpty")}</EmptyState>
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
          <CardTitle>{t("quant.dca.replay")}</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">{t("quant.dca.replayNote")}</span>
        </CardHeader>
        <div className="grid grid-cols-2 gap-2 p-2.5 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto]">
          <Field label={t("workflows.stock")}>
            <Input className="h-7 text-xs uppercase" list="pf-stocks" value={symbol} onChange={(e) => setSymbol(e.target.value)} placeholder="JKH" />
          </Field>
          <Field label={t("quant.dca.amount")}>
            <NumberInput value={amount} onChange={setAmount} min={1000} step={5000} />
          </Field>
          <Field label={t("quant.dca.every")}>
            <Segmented
              value={freq}
              onChange={setFreq}
              options={[
                { id: "monthly", label: t("calendar.month") },
                { id: "weekly", label: t("common.week") },
              ]}
            />
          </Field>
          <Field label={t("quant.dca.from")}>
            <Input type="date" className="h-7 text-xs" value={from} onChange={(e) => setFrom(e.target.value)} />
          </Field>
          <div className="flex items-end gap-2">
            <label className="flex h-7 items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
              <input type="checkbox" checked={fees} onChange={(e) => setFees(e.target.checked)} />
              fees
            </label>
            <Button variant="default" size="sm" onClick={() => sim.mutate()} disabled={sim.isPending || !symbol.trim() || amount === ""}>
              {sim.isPending ? "…" : t("quant.dca.replayBtn")}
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
          <EmptyState className="m-2.5 min-h-[360px] flex-1">{t("quant.dca.replayEmpty")}</EmptyState>
        </Card>
      )}
      {!sim.isPending && r && (
        <>
          <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
            <Kpi label={t("quant.dca.invested")} value={lkr(r.invested)} sub={t("quant.dca.buys", { count: r.buys.length, cash: lkr(r.cash) })} />
            <Kpi label={t("quant.dca.valueNow")} value={lkr(r.value)} sub={t("quant.dca.sharesAt", { shares: fmtNum(r.shares, 0), lastPrice: fmtNum(r.lastPrice, 2), lastDate: r.lastDate })} />
            <Kpi label={t("quant.dca.return")} value={signed(r.returnPct)} tone={tone(r.returnPct)} sub={t("quant.dca.avgCost", { avgCost: fmtNum(r.avgCost, 2) })} />
            <Kpi label={t("quant.dca.lump")} value={signed(r.lumpSumReturnPct)} tone={tone(r.lumpSumReturnPct)} sub={t("quant.dca.lumpSub", { lkr: lkr(r.lumpSumValue), lumpSumShares: fmtNum(r.lumpSumShares, 0) })} />
          </div>
          <Card>
            <CardHeader>
              <CardTitle>{t("quant.dca.investedVsValue")}</CardTitle>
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
              <CardTitle>{t("quant.dca.purchases")}</CardTitle>
            </CardHeader>
            <div className="max-h-[260px] overflow-auto">
              <table className="w-full font-mono text-[11px] tabular">
                <thead className="sticky top-0 bg-card">
                  <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                    <th className="px-2.5 py-1 text-left font-normal">{t("calendar.date")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("common.price")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("investors.col.shares")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.dca.cost")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("backtest.col.fees")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.dca.totalShares")}</th>
                    <th className="px-2.5 py-1 text-right font-normal">{t("quant.dca.avgCostCol")}</th>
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
            <Assumptions items={[...r.assumptions, t("quant.dca.pastOnly")]} />
          </Card>
        </>
      )}
    </div>
  );
}
