import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, PanelState, Stat, axisTick, dayLabel, isNum, lkr, num, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";

type Mode = "daily" | "intraday";
const RANGES = [30, 60, 120, 250] as const;

function Toggle<T extends string | number>({
  value,
  options,
  onChange,
}: {
  value: T;
  options: { id: T; label: string; disabled?: boolean; title?: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <div className="flex items-center border border-border bg-background">
      {options.map((o) => (
        <button
          key={String(o.id)}
          type="button"
          disabled={o.disabled}
          title={o.title}
          onClick={() => onChange(o.id)}
          className={cn(
            "px-1.5 py-0.5 font-mono text-[9.5px] transition-colors disabled:cursor-not-allowed disabled:opacity-40",
            value === o.id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/**
 * MA6: daily equity turnover with crossing and foreign layers where CSE
 * published them, and intraday turnover by time bucket from stored snapshots.
 */
export function TurnoverPanel({ className }: { className?: string }) {
  const [mode, setMode] = useState<Mode>("daily");
  const [days, setDays] = useState<(typeof RANGES)[number]>(120);
  const [bucket, setBucket] = useState(15);
  const [showCross, setShowCross] = useState(true);
  const [showASPI, setShowASPI] = useState(true);

  const q = useQuery({
    queryKey: ["market-turnover", days, bucket],
    queryFn: () => macroApi.turnover(days, bucket),
    staleTime: 5 * 60_000,
  });
  const v = q.data;

  const daily = useMemo(
    () =>
      (v?.daily ?? []).map((d) => ({
        ...d,
        label: dayLabel(d.date),
        turnoverMn: isNum(d.turnover) ? d.turnover / 1e6 : null,
        crossMn: isNum(d.crossings) ? d.crossings / 1e6 : null,
        netForeignMn: isNum(d.netForeign) ? d.netForeign / 1e6 : null,
      })),
    [v]
  );
  const foreignDays = daily.filter((d) => isNum(d.netForeignMn));
  const crossDays = daily.filter((d) => isNum(d.crossMn)).length;
  const withTurnover = daily.filter((d) => isNum(d.turnoverMn));
  const avg20 =
    withTurnover.length > 0
      ? withTurnover.slice(-20).reduce((a, d) => a + (d.turnoverMn ?? 0), 0) / Math.min(20, withTurnover.length)
      : null;
  const last = withTurnover[withTurnover.length - 1];
  const intraday = v?.intraday;
  const buckets = (intraday?.buckets ?? []).map((b) => ({ ...b, turnoverMn: b.turnover / 1e6, cumMn: b.cumulative / 1e6 }));

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA6</Badge>
          <CardTitle>{t("common.turnover")}</CardTitle>
          <Toggle<Mode>
            value={mode}
            onChange={setMode}
            options={[
              { id: "daily", label: t("alerts.desk.repeat.daily") },
              { id: "intraday", label: t("markets.int.to.intraday") },
            ]}
          />
        </div>
        <div className="flex items-center gap-1.5">
          {mode === "daily" ? (
            <>
              <label className="flex items-center gap-1 font-mono text-[9.5px] text-muted-foreground">
                <input type="checkbox" checked={showCross} onChange={(e) => setShowCross(e.target.checked)} className="h-3 w-3 accent-amber-500" />{t("screener.filter.crossings")}</label>
              <label className="flex items-center gap-1 font-mono text-[9.5px] text-muted-foreground">
                <input type="checkbox" checked={showASPI} onChange={(e) => setShowASPI(e.target.checked)} className="h-3 w-3 accent-amber-500" />
                ASPI
              </label>
              <Toggle value={days} onChange={setDays} options={RANGES.map((r) => ({ id: r, label: `${r}D` }))} />
            </>
          ) : (
            <Toggle value={bucket} onChange={setBucket} options={[5, 15, 30, 60].map((b) => ({ id: b, label: `${b}m` }))} />
          )}
        </div>
      </CardHeader>

      <PanelState loading={q.isLoading} error={q.error} empty={!v} rows={6}>
        {mode === "daily" ? (
          <PanelState loading={false} empty={daily.length === 0} emptyText={t("markets.int.to.none")}>
            <div className="grid grid-cols-2 gap-1 p-2 @md:grid-cols-4">
              <Stat label={t("markets.int.to.last")} value={lkr(last?.turnover)} sub={last ? shortDate(last.date) : undefined} />
              <Stat label={t("markets.int.to.avg20")} value={isNum(avg20) ? lkr(avg20 * 1e6) : "n/a"} />
              <Stat
                label={t("markets.int.to.vsAvg")}
                value={isNum(avg20) && last?.turnoverMn ? `${num((last.turnoverMn / avg20) * 100, 0)}%` : "n/a"}
                sub={t("markets.int.to.vsAvgSub")}
              />
              <Stat label={t("markets.int.to.crossDays")} value={`${crossDays}`} sub={t("markets.int.to.ofSessions", { n: daily.length })} />
            </div>
            <div className="min-h-[210px] w-full flex-1 px-1">
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={daily} margin={{ top: 6, right: 4, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                  <YAxis yAxisId="t" tick={axisTick} tickLine={false} axisLine={false} width={42} tickFormatter={(x) => (x >= 1000 ? `${x / 1000}B` : `${x}M`)} />
                  {showASPI && (
                    <YAxis yAxisId="a" orientation="right" tick={axisTick} tickLine={false} axisLine={false} width={46} domain={["auto", "auto"]} />
                  )}
                  <Tooltip
                    contentStyle={tooltipStyle}
                    formatter={(val, name) => {
                      const n = Number(val);
                      if (name === "ASPI") return [num(n, 2), name];
                      return [t("markets.int.to.lkrM", { v: num(n, 1) }), name];
                    }}
                    labelFormatter={(_, p) => {
                      const row = p?.[0]?.payload as (typeof daily)[number] | undefined;
                      return row ? `${shortDate(row.date)} · ${row.turnoverSource === "cse_stats" ? t("markets.int.to.cseStats") : t("markets.int.to.candleSum")}` : "";
                    }}
                  />
                  <Bar yAxisId="t" dataKey="turnoverMn" name="Turnover" fill="#f59e0b" fillOpacity={0.75} isAnimationActive={false}>
                    {daily.map((d) => (
                      <Cell key={d.date} fillOpacity={d.turnoverSource === "cse_stats" ? 1 : 0.8} />
                    ))}
                  </Bar>
                  {showCross && (
                    <Bar yAxisId="t" dataKey="crossMn" name="Crossings" fill="#38bdf8" isAnimationActive={false} />
                  )}
                  {showASPI && (
                    <Line yAxisId="a" dataKey="aspi" name="ASPI" stroke="#a3a3a3" strokeOpacity={0.7} strokeDasharray="3 2" dot={false} strokeWidth={1} isAnimationActive={false} />
                  )}
                </ComposedChart>
              </ResponsiveContainer>
            </div>
            <div className="border-t border-border px-2.5 pt-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
              {t("markets.int.to.foreignHead", { count: foreignDays.length })}
            </div>
            {foreignDays.length === 0 ? (
              <div className="px-2.5 pb-2 text-[10.5px] text-muted-foreground">{t("markets.int.to.foreignNa")}</div>
            ) : (
              <div className="h-[90px] w-full px-1">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={daily} margin={{ top: 4, right: showASPI ? 50 : 4, left: 0, bottom: 0 }}>
                    <XAxis dataKey="label" hide />
                    <YAxis tick={axisTick} tickLine={false} axisLine={false} width={42} />
                    <ReferenceLine y={0} stroke="currentColor" opacity={0.25} />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val) => [t("markets.int.to.lkrM", { v: num(Number(val), 1) }), t("markets.int.netForeign")]} />
                    <Bar dataKey="netForeignMn" name="Net foreign" isAnimationActive={false}>
                      {daily.map((d) => (
                        <Cell key={d.date} fill={(d.netForeignMn ?? 0) >= 0 ? "#10b981" : "#f43f5e"} />
                      ))}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </div>
            )}
          </PanelState>
        ) : (
          <PanelState
            loading={false}
            empty={buckets.length === 0}
            emptyText={intraday?.reason || t("markets.int.to.noIntraday")}
          >
            <div className="grid grid-cols-2 gap-1 p-2 @md:grid-cols-4">
              <Stat label={t("shell.status.session")} value={shortDate(intraday?.date)} />
              <Stat label={t("common.turnover")} value={lkr(buckets[buckets.length - 1]?.cumulative)} sub={t("markets.int.to.cumulative")} />
              <Stat
                label={t("markets.int.to.busiest")}
                value={intraday?.peak ? intraday.peak.time : "n/a"}
                sub={intraday?.peak ? lkr(intraday.peak.turnover) : undefined}
              />
              <Stat label={t("markets.int.to.bucket")} value={`${intraday?.bucketMinutes ?? bucket} min`} sub={t("markets.int.to.bucketSub")} />
            </div>
            <div className="min-h-[300px] w-full flex-1 px-1">
              <ResponsiveContainer width="100%" height="100%">
                <ComposedChart data={buckets} margin={{ top: 6, right: 4, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis dataKey="time" tick={axisTick} tickLine={false} axisLine={false} minTickGap={16} />
                  <YAxis yAxisId="b" tick={axisTick} tickLine={false} axisLine={false} width={42} tickFormatter={(x) => `${x}M`} />
                  <YAxis yAxisId="c" orientation="right" tick={axisTick} tickLine={false} axisLine={false} width={46} tickFormatter={(x) => `${x}M`} />
                  <Tooltip contentStyle={tooltipStyle} formatter={(val, name) => [t("markets.int.to.lkrM", { v: num(Number(val), 1) }), name]} />
                  <Bar yAxisId="b" dataKey="turnoverMn" name="In bucket" isAnimationActive={false}>
                    {buckets.map((b) => (
                      <Cell key={b.time} fill={b.carried ? "#71717a" : "#f59e0b"} />
                    ))}
                  </Bar>
                  <Line yAxisId="c" dataKey="cumMn" name="Cumulative" stroke="#38bdf8" dot={false} strokeWidth={1.5} isAnimationActive={false} />
                </ComposedChart>
              </ResponsiveContainer>
            </div>
          </PanelState>
        )}
      </PanelState>
      <Basis
        lines={
          mode === "daily"
            ? v?.notes ?? []
            : [intraday?.source, intraday?.note, t("markets.int.to.foreignNote")]
        }
      />
    </Card>
  );
}
