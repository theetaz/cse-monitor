import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { portfolioApi, type AllocationSlice, type RiskMetrics } from "@/lib/api/portfolio";
import { fmtCompact, fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, bookKey, lkr, pctOrNA, short } from "./common";
import { t } from "@/lib/i18n";

const RANGES = [
  { id: 0, get label() { return t("alerts.all"); } },
  { id: 365, label: "1Y" },
  { id: 182, label: "6M" },
  { id: 91, label: "3M" },
] as const;

function RangePicker({ value, onChange }: { value: number; onChange: (d: number) => void }) {
  return (
    <div className="flex border border-border bg-background font-mono text-[10px]">
      {RANGES.map((r) => (
        <button
          key={r.id}
          type="button"
          onClick={() => onChange(r.id)}
          className={cn("px-1.5 py-0.5 cursor-pointer", value === r.id ? "bg-amber-500/15 text-amber-600 dark:text-amber-400" : "text-muted-foreground")}
        >
          {r.label}
        </button>
      ))}
    </div>
  );
}

/** Daily portfolio value from the ledger; empty state when there is no ledger. */
export function ValueHistoryCard({ portfolioId, className }: { portfolioId: number; className?: string }) {
  const [days, setDays] = useState(0);
  const q = useQuery({ queryKey: bookKey(portfolioId, "history", days), queryFn: () => portfolioApi.history(portfolioId, days || undefined), staleTime: 60_000 });
  const series = q.data?.series ?? [];
  const last = series[series.length - 1];
  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>{t("portfolio.an.valueHistory")}</CardTitle>
        <div className="flex items-center gap-2">
          {last && (
            <span className="font-mono text-[10.5px] tabular text-muted-foreground">{t("portfolio.an.valueLine", { from: series[0].date, to: last.date, value: lkr(last.marketValue), pnl: pctOrNA(last.returnPct) })}</span>
          )}
          <RangePicker value={days} onChange={setDays} />
        </div>
      </CardHeader>
      <div className="relative min-h-[220px] flex-1">
        {q.isLoading ? (
          <Skeleton className="absolute inset-2" />
        ) : q.isError ? (
          <EmptyState className="absolute inset-2 text-rose-500">{(q.error as Error).message}</EmptyState>
        ) : series.length < 2 ? (
          <EmptyState className="absolute inset-2">
            {q.data?.reason ?? t("portfolio.an.notEnough")}
          </EmptyState>
        ) : (
          <div className="absolute inset-2">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={series} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="pfv" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#f59e0b" stopOpacity={0.35} />
                    <stop offset="100%" stopColor="#f59e0b" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                <YAxis tick={{ fontSize: 10 }} width={52} tickFormatter={(v) => fmtCompact(Number(v))} />
                <Tooltip
                  contentStyle={{ fontSize: 11 }}
                  formatter={(v, n) => [fmtNum(Number(v), 0), n === "marketValue" ? t("portfolio.kpi.marketValue") : t("portfolio.an.costBasis")]}
                />
                <Area type="monotone" dataKey="marketValue" stroke="#f59e0b" fill="url(#pfv)" strokeWidth={1.6} isAnimationActive={false} />
                <Area type="stepAfter" dataKey="cost" stroke="#94a3b8" fill="none" strokeDasharray="3 3" strokeWidth={1} isAnimationActive={false} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        )}
      </div>
      <Basis>{q.data?.basis ?? t("portfolio.an.dailyNote")}</Basis>
    </Card>
  );
}

function Bars({ slices, empty }: { slices: AllocationSlice[]; empty: string }) {
  if (slices.length === 0) return <EmptyState>{empty}</EmptyState>;
  const max = Math.max(...slices.map((s) => s.weight));
  return (
    <div className="space-y-1">
      {slices.map((s) => (
        <div key={s.key} className="grid grid-cols-[minmax(0,9rem)_minmax(0,1fr)_4.5rem] items-center gap-2 text-xs">
          <span className="truncate font-mono" title={s.label || s.key}>
            {s.key.includes(".") ? short(s.key) : s.key}
          </span>
          <div className="h-2.5 bg-muted">
            <div className="h-full bg-amber-500/80" style={{ width: `${max > 0 ? (s.weight / max) * 100 : 0}%` }} />
          </div>
          <span className="text-right tabular">{fmtNum(s.weight, 1)}%</span>
        </div>
      ))}
    </div>
  );
}

const RISK_ROWS: { key: keyof RiskMetrics; label: string; fmt: (v: number | null) => string }[] = [
  { key: "cumulativeReturn", get label() { return t("portfolio.an.twr"); }, fmt: pctOrNA },
  { key: "benchmarkReturn", get label() { return t("portfolio.an.benchRet"); }, fmt: pctOrNA },
  { key: "annualisedReturn", get label() { return t("portfolio.an.annRet"); }, fmt: pctOrNA },
  { key: "volatility", get label() { return t("portfolio.an.vol"); }, fmt: (v) => (v === null ? "n/a" : `${fmtNum(v, 2)}%`) },
  { key: "benchmarkVolatility", get label() { return t("portfolio.an.benchVol"); }, fmt: (v) => (v === null ? "n/a" : `${fmtNum(v, 2)}%`) },
  { key: "maxDrawdown", get label() { return t("portfolio.an.maxDd"); }, fmt: pctOrNA },
  { key: "beta", get label() { return t("portfolio.an.beta"); }, fmt: (v) => (v === null ? "n/a" : fmtNum(v, 2)) },
  { key: "correlation", get label() { return t("portfolio.an.corr"); }, fmt: (v) => (v === null ? "n/a" : fmtNum(v, 2)) },
  { key: "sharpe", get label() { return t("portfolio.an.sharpe"); }, fmt: (v) => (v === null ? "n/a" : fmtNum(v, 2)) },
];

export function AnalyticsPanel({ portfolioId }: { portfolioId: number }) {
  const [days, setDays] = useState(0);
  const q = useQuery({
    queryKey: bookKey(portfolioId, "analytics", days),
    queryFn: () => portfolioApi.analytics(portfolioId, days || undefined),
    staleTime: 60_000,
  });
  if (q.isLoading) {
    return (
      <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
        <Skeleton className="h-[300px]" />
        <Skeleton className="h-[300px]" />
      </div>
    );
  }
  if (q.isError) return <Card className="p-4 font-mono text-xs text-rose-500">{(q.error as Error).message}</Card>;
  const d = q.data!;
  const aspi = d.risk.ASPI;
  const sl20 = d.risk.SL20;
  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
      <Card>
        <CardHeader>
          <CardTitle>{t("portfolio.an.vsIndices")}</CardTitle>
          <RangePicker value={days} onChange={setDays} />
        </CardHeader>
        <div className="relative min-h-[280px] flex-1">
          {d.benchmark.length < 2 ? (
            <EmptyState className="absolute inset-2">
              {d.empty ? t("portfolio.an.noTrades") : t("portfolio.an.notEnoughCompare")}
            </EmptyState>
          ) : (
            <div className="absolute inset-2">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={d.benchmark} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                  <YAxis tick={{ fontSize: 10 }} width={40} domain={["auto", "auto"]} />
                  <Tooltip contentStyle={{ fontSize: 11 }} formatter={(v) => fmtNum(Number(v), 2)} />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  <Line type="monotone" dataKey="portfolio" name="Portfolio (time-weighted)" stroke="#f59e0b" dot={false} strokeWidth={1.8} connectNulls isAnimationActive={false} />
                  <Line type="monotone" dataKey="aspi" name="ASPI" stroke="#38bdf8" dot={false} strokeWidth={1.2} connectNulls isAnimationActive={false} />
                  <Line type="monotone" dataKey="sl20" name="S&P SL20" stroke="#a78bfa" dot={false} strokeWidth={1.2} connectNulls isAnimationActive={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>
        <div className="overflow-x-auto border-t border-border">
          <table className="w-full border-collapse text-xs">
            <thead>
              <tr className="bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left">{t("portfolio.an.riskReturn")}</th>
                <th className="px-2 py-1 text-right">{t("portfolio.an.vsAspi")}</th>
                <th className="px-2 py-1 text-right">{t("portfolio.an.vsSl20")}</th>
              </tr>
            </thead>
            <tbody>
              {RISK_ROWS.map((r) => (
                <tr key={r.key} className="border-t border-border/50">
                  <td className="px-2.5 py-1 text-muted-foreground">{r.label}</td>
                  <td className="px-2 py-1 text-right tabular">{r.fmt(aspi[r.key] as number | null)}</td>
                  <td className="px-2 py-1 text-right tabular">{r.fmt(sl20[r.key] as number | null)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Basis>{t("portfolio.an.basis", { obs: aspi.observations, range: aspi.from ? t("portfolio.an.range", { from: aspi.from, to: aspi.to }) : "", dd: aspi.drawdownPeak ? t("portfolio.an.worstDd", { drawdownPeak: aspi.drawdownPeak, drawdownTrough: aspi.drawdownTrough }) : "", rf: d.riskFree ? `${fmtNum(d.riskFree.ratePct, 2)}% ${d.riskFree.label}, ${d.riskFree.asOf} (${d.riskFree.source})` : t("portfolio.an.noRf"), riskBasis: d.riskBasis, notes: [...new Set([...(aspi.notes ?? []), ...(sl20.notes ?? [])])].join(" ") })}</Basis>
      </Card>

      <div className="flex flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{t("portfolio.an.byStock")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{lkr(d.totals.marketValue)}</span>
          </CardHeader>
          <div className="p-2.5">
            <Bars slices={d.byStock} empty={t("portfolio.an.noOpen")} />
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t("portfolio.an.bySector")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{t("portfolio.an.officialPct", { officialSectorPct: fmtNum(d.officialSectorPct, 0) })}</span>
          </CardHeader>
          <div className="p-2.5">
            <Bars slices={d.bySector} empty={t("portfolio.an.noOpen")} />
          </div>
          <Basis>{d.sectorBasis}</Basis>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>{t("portfolio.an.byUnrealised")}</CardTitle>
          </CardHeader>
          <div className="flex-1 overflow-y-auto">
            {d.ranked.length === 0 ? (
              <div className="p-2.5">
                <EmptyState>{t("portfolio.an.noOpen")}</EmptyState>
              </div>
            ) : (
              <table className="w-full border-collapse text-xs">
                <thead>
                  <tr className="bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
                    <th className="px-2.5 py-1 text-left">{t("workflows.stock")}</th>
                    <th className="px-2 py-1 text-right">{t("investors.col.weight")}</th>
                    <th className="px-2 py-1 text-right">{t("portfolio.col.unrealised")}</th>
                    <th className="px-2 py-1 text-right">{t("portfolio.kpi.totalReturn")}</th>
                  </tr>
                </thead>
                <tbody>
                  {d.ranked.map((h) => (
                    <tr key={h.symbol} className="border-t border-border/50">
                      <td className="px-2.5 py-1 font-mono font-semibold">{short(h.symbol)}</td>
                      <td className="px-2 py-1 text-right tabular text-muted-foreground">{h.weight === null ? "n/a" : `${fmtNum(h.weight, 1)}%`}</td>
                      <td className={cn("px-2 py-1 text-right tabular", (h.unrealisedPct ?? 0) >= 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400")}>
                        {pctOrNA(h.unrealisedPct)}
                      </td>
                      <td className="px-2 py-1 text-right tabular">{lkr(h.totalReturn)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </Card>
      </div>
    </div>
  );
}
