import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Area, Bar, BarChart, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { quantApi, type MCMethod, type MCResult } from "@/lib/api/quant";
import { fmtCompact, fmtNum } from "@/lib/format";
import { EmptyState, ErrorLine, Kpi, lkr, selectClass, short } from "@/components/portfolio/common";
import { Assumptions, CoverageList, Field, NumberInput, Segmented, signed, tone } from "./shared";
import { t } from "@/lib/i18n";

const METHODS: { id: MCMethod; label: string; title: string }[] = [
  { id: "bootstrap", get label() { return t("quant.mc.bootstrap"); }, get title() { return t("quant.mc.bootstrapTitle"); } },
  { id: "block", get label() { return t("quant.mc.block"); }, get title() { return t("quant.mc.blockTitle"); } },
  { id: "normal", get label() { return t("quant.mc.parametric"); }, get title() { return t("quant.mc.parametricTitle"); } },
];

/** One-year (or chosen horizon) Monte Carlo of the portfolio's value. */
export function MonteCarloPanel({ portfolioId }: { portfolioId: number }) {
  const [method, setMethod] = useState<MCMethod>("bootstrap");
  const [paths, setPaths] = useState<number | "">(5000);
  const [horizon, setHorizon] = useState<number | "">(242);
  const [block, setBlock] = useState<number | "">(5);
  const [lookback, setLookback] = useState(365);
  const [seed, setSeed] = useState<number | "">("");

  const run = useMutation({
    mutationFn: () =>
      quantApi.monteCarlo(portfolioId, {
        method,
        paths: paths === "" ? undefined : paths,
        horizonDays: horizon === "" ? undefined : horizon,
        blockLength: method === "block" && block !== "" ? block : undefined,
        seed: seed === "" ? undefined : seed,
        lookbackDays: lookback,
      }),
  });
  const r = run.data;

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[320px_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.mc.setup")}</CardTitle>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label={t("quant.mc.method")}>
              <Segmented value={method} options={METHODS} onChange={setMethod} />
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label={t("quant.mc.paths")}>
                <NumberInput value={paths} onChange={setPaths} min={100} max={20000} step={1000} />
              </Field>
              <Field label={t("quant.mc.horizon")}>
                <NumberInput value={horizon} onChange={setHorizon} min={5} max={1260} />
              </Field>
              <Field label={t("quant.mc.sample")}>
                <select className={selectClass} value={lookback} onChange={(e) => setLookback(Number(e.target.value))}>
                  <option value={365}>{t("quant.mc.last1")}</option>
                  <option value={730}>{t("quant.mc.last2")}</option>
                  <option value={1825}>{t("quant.mc.last5")}</option>
                </select>
              </Field>
              {method === "block" ? (
                <Field label={t("quant.mc.blockLen")}>
                  <NumberInput value={block} onChange={setBlock} min={2} max={60} />
                </Field>
              ) : (
                <Field label={t("quant.mc.seed")}>
                  <NumberInput value={seed} onChange={setSeed} min={0} placeholder="random" />
                </Field>
              )}
            </div>
            <Button variant="default" size="sm" className="w-full" onClick={() => run.mutate()} disabled={run.isPending}>
              {run.isPending ? t("backtest.simulating") : t("quant.mc.run")}
            </Button>
            <ErrorLine error={run.error} />
            <p className="font-mono text-[10px] leading-relaxed text-muted-foreground">{t("quant.mc.intro")}</p>
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>{t("quant.mc.sampleTitle")}</CardTitle>
            {r && (
              <span className="font-mono text-[10px] text-muted-foreground">{t("quant.mc.sampleLine", { sampleReturns: r.sampleReturns, sampleFrom: r.sampleFrom, sampleTo: r.sampleTo })}</span>
            )}
          </CardHeader>
          <div className="p-2.5">
            {r ? <CoverageList coverage={r.coverage} excluded={r.excluded} /> : <EmptyState className="min-h-[80px]">{t("quant.mc.sampleEmpty")}</EmptyState>}
          </div>
        </Card>
      </div>

      <div className="flex min-w-0 flex-col gap-2.5">
        {run.isPending && <Skeleton className="h-[520px] w-full" />}
        {!run.isPending && !r && (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[420px] flex-1">
              {run.isError ? t("quant.mc.failed") : t("quant.mc.empty")}
            </EmptyState>
          </Card>
        )}
        {!run.isPending && r && <MCResultView r={r} />}
      </div>
    </div>
  );
}

function MCResultView({ r }: { r: MCResult }) {
  const p = (q: number) => r.percentiles.find((x) => x.p === q);
  const t95 = r.tails.find((t) => t.confidence === 95);
  const t99 = r.tails.find((t) => t.confidence === 99);
  return (
    <>
      <div className="grid grid-cols-2 gap-2.5 md:grid-cols-3 2xl:grid-cols-6">
        <Kpi label={t("quant.mc.startValue")} value={lkr(r.startValue)} sub={r.flatValue > 0 ? t("quant.mc.flat", { lkr: lkr(r.flatValue) }) : t("quant.mc.positions", { count: r.weights.length })} />
        <Kpi label={t("quant.mc.median")} value={lkr(p(50)?.value)} sub={signed(p(50)?.returnPct)} tone={tone(p(50)?.returnPct)} />
        <Kpi label="P(loss)" value={`${fmtNum(r.probLossPct, 1)}%`} sub={`≤ −10%: ${fmtNum(r.probLoss10Pct, 1)}% · ≤ −20%: ${fmtNum(r.probLoss20Pct, 1)}%`} />
        <Kpi label="VaR 95%" value={t95 ? lkr(t95.varLkr) : "n/a"} sub={t95 ? t("quant.mc.ofValue", { varPct: fmtNum(t95.varPct, 2) }) : undefined} tone="text-rose-500" />
        <Kpi label="CVaR 95% / 99%" value={t95 ? lkr(t95.cvarLkr) : "n/a"} sub={t99 ? `99%: ${lkr(t99.cvarLkr)} (${fmtNum(t99.cvarPct, 1)}%)` : undefined} tone="text-rose-500" />
        <Kpi label={t("quant.mc.annVol")} value={`${fmtNum(r.annualVolPct, 1)}%`} sub={t("quant.mc.daily", { dailyStdPct: fmtNum(r.dailyStdPct, 2), signed: signed(r.dailyMeanPct, 3) })} />
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2.5 2xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.mc.fan")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{t("quant.mc.fanNote", { paths: r.paths.toLocaleString(), horizonDays: r.horizonDays, method: r.method })}</span>
          </CardHeader>
          <div className="h-[260px] p-2">
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={r.fan.map((f) => ({ ...f, outer: [f.p5, f.p95], inner: [f.p25, f.p75] }))} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                <XAxis dataKey="day" tick={{ fontSize: 10 }} minTickGap={30} />
                <YAxis tick={{ fontSize: 10 }} width={52} tickFormatter={(v) => fmtCompact(Number(v))} domain={["auto", "auto"]} />
                <Tooltip
                  contentStyle={{ fontSize: 11 }}
                  labelFormatter={(d) => t("quant.mc.session", { d: String(d) })}
                  formatter={(v, n) => [Array.isArray(v) ? `${fmtNum(Number(v[0]), 0)} – ${fmtNum(Number(v[1]), 0)}` : fmtNum(Number(v), 0), n === "outer" ? "5–95%" : n === "inner" ? "25–75%" : t("financials.val.median")]}
                />
                <Area dataKey="outer" stroke="none" fill="#f59e0b" fillOpacity={0.14} isAnimationActive={false} />
                <Area dataKey="inner" stroke="none" fill="#f59e0b" fillOpacity={0.28} isAnimationActive={false} />
                <Line dataKey="p50" stroke="#f59e0b" dot={false} strokeWidth={1.6} isAnimationActive={false} />
              </ComposedChart>
            </ResponsiveContainer>
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.mc.terminal")}</CardTitle>
          </CardHeader>
          <div className="h-[260px] p-2">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={r.histogram.map((b) => ({ ...b, mid: (b.from + b.to) / 2 }))} margin={{ top: 4, right: 8, left: 0, bottom: 0 }} barCategoryGap={1}>
                <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                <XAxis dataKey="mid" tick={{ fontSize: 10 }} tickFormatter={(v) => `${fmtNum(Number(v), 0)}%`} minTickGap={24} />
                <YAxis tick={{ fontSize: 10 }} width={40} />
                <Tooltip
                  contentStyle={{ fontSize: 11 }}
                  labelFormatter={(_, pl) => {
                    const b = pl?.[0]?.payload as { from: number; to: number } | undefined;
                    return b ? t("quant.mc.range", { from: fmtNum(b.from, 1), to: fmtNum(b.to, 1) }) : "";
                  }}
                  formatter={(v) => [Number(v).toLocaleString(), t("quant.mc.pathsShort")]}
                />
                <Bar dataKey="count" fill="#f59e0b" fillOpacity={0.8} isAnimationActive={false} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>
      </div>
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>{t("quant.mc.percentiles", { horizonDays: r.horizonDays })}</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">{t("quant.mc.mean", { lkr: lkr(r.meanValue), signed: signed(r.meanReturnPct) })}</span>
        </CardHeader>
        <div className="overflow-x-auto">
          <table className="w-full font-mono text-[11px] tabular">
            <thead>
              <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left font-normal">{t("quant.mc.percentile")}</th>
                {r.percentiles.map((x) => (
                  <th key={x.p} className="px-2 py-1 text-right font-normal">
                    P{x.p}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              <tr className="border-b border-border/60">
                <td className="px-2.5 py-1 text-muted-foreground">{t("common.value")}</td>
                {r.percentiles.map((x) => (
                  <td key={x.p} className="px-2 py-1 text-right">
                    {fmtCompact(x.value)}
                  </td>
                ))}
              </tr>
              <tr>
                <td className="px-2.5 py-1 text-muted-foreground">{t("quant.mc.return")}</td>
                {r.percentiles.map((x) => (
                  <td key={x.p} className={`px-2 py-1 text-right ${tone(x.returnPct)}`}>
                    {signed(x.returnPct, 1)}
                  </td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
        <div className="px-2.5 py-1.5 font-mono text-[10.5px] text-muted-foreground">{t("quant.mc.weights", { v: " ", list: r.weights.map((w) => `${short(w.symbol)} ${lkr(w.value)}`).join(" · ") })}</div>
        {r.warnings && r.warnings.length > 0 && <Assumptions title={t("quant.mc.warnings")} items={r.warnings} className="text-amber-600 dark:text-amber-400" />}
        <Assumptions items={[...r.assumptions, t("quant.notAdvice")]} />
      </Card>
    </>
  );
}
