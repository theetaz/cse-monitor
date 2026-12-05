import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bar, CartesianGrid, ComposedChart, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, PanelState, Stat, axisTick, dayLabel, num, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";

type View = "sma" | "ad" | "hl";

/** M5: advancers/decliners history, % above SMA20/50/200 and 52-week highs/lows. */
export function BreadthPanel({ className }: { className?: string }) {
  const [view, setView] = useState<View>("sma");
  const q = useQuery({ queryKey: ["market-breadth", 250], queryFn: () => macroApi.breadth(250), staleTime: 10 * 60_000 });
  const v = q.data;
  const l = v?.latest;
  const data = useMemo(
    () =>
      (v?.history ?? []).map((p) => ({
        ...p,
        label: dayLabel(p.date),
        net: p.advancers - p.decliners,
        lows: p.newLows52w === null ? null : -p.newLows52w,
      })),
    [v]
  );

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">M5</Badge>
          <CardTitle>{t("markets.int.breadth")}</CardTitle>
        </div>
        <div className="flex items-center border border-border bg-background">
          {(
            [
              { id: "sma", label: t("markets.int.pctAboveSma") },
              { id: "ad", label: t("markets.int.advDec") },
              { id: "hl", label: t("markets.int.hiLo52") },
            ] as const
          ).map((o) => (
            <button
              key={o.id}
              type="button"
              onClick={() => setView(o.id)}
              className={cn(
                "px-1.5 py-0.5 font-mono text-[9.5px]",
                view === o.id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
              )}
            >
              {o.label}
            </button>
          ))}
        </div>
      </CardHeader>
      <PanelState
        loading={q.isLoading}
        error={q.error}
        empty={!l}
        emptyText={v?.reason || t("markets.int.breadthNone")}
        rows={6}
      >
        {l && (
          <>
            <div className="grid grid-cols-2 gap-1 p-2 @sm:grid-cols-3 @3xl:grid-cols-6">
              <Stat
                label={t("markets.int.advDec")}
                value={
                  <>
                    <span className="text-emerald-600 dark:text-emerald-400">{l.advancers}</span>
                    <span className="text-muted-foreground"> / </span>
                    <span className="text-rose-600 dark:text-rose-400">{l.decliners}</span>
                  </>
                }
                sub={t("markets.int.unch", { n: l.unchanged, date: shortDate(l.date) })}
                title={t("markets.int.liveTitle")}
              />
              <Stat
                label={t("markets.int.liveToday")}
                value={
                  v?.live ? (
                    <>
                      <span className="text-emerald-600 dark:text-emerald-400">{v.live.advancers}</span>
                      <span className="text-muted-foreground"> / </span>
                      <span className="text-rose-600 dark:text-rose-400">{v.live.decliners}</span>
                    </>
                  ) : (
                    "n/a"
                  )
                }
                sub={t("markets.int.tradeSummary")}
              />
              <Stat label="> SMA20" value={num(l.pctAboveSma20, 1, "%")} sub={`${l.aboveSma20}/${l.sma20N}`} />
              <Stat label="> SMA50" value={num(l.pctAboveSma50, 1, "%")} sub={`${l.aboveSma50}/${l.sma50N}`} />
              <Stat label="> SMA200" value={num(l.pctAboveSma200, 1, "%")} sub={`${l.aboveSma200}/${l.sma200N}`} />
              <Stat
                label={t("markets.int.hiLoLabel")}
                value={
                  l.newHighs52w === null ? (
                    "n/a"
                  ) : (
                    <>
                      <span className="text-emerald-600 dark:text-emerald-400">{l.newHighs52w}</span>
                      <span className="text-muted-foreground"> / </span>
                      <span className="text-rose-600 dark:text-rose-400">{l.newLows52w}</span>
                    </>
                  )
                }
                sub={l.newHighs52w === null ? t("markets.int.needYear") : t("markets.int.ofWithYear", { n: l.highsLowsN })}
              />
            </div>
            <div className="min-h-[220px] w-full flex-1 px-1">
              <ResponsiveContainer width="100%" height="100%">
                {view === "sma" ? (
                  <LineChart data={data} margin={{ top: 6, right: 8, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                    <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                    <YAxis domain={[0, 100]} tick={axisTick} tickLine={false} axisLine={false} width={34} tickFormatter={(x) => `${x}%`} />
                    <ReferenceLine y={50} stroke="currentColor" opacity={0.25} strokeDasharray="3 3" />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val, name) => [`${num(Number(val), 1)}%`, name]} />
                    <Line dataKey="pctAboveSma20" name="> SMA20" stroke="#38bdf8" dot={false} strokeWidth={1.25} isAnimationActive={false} connectNulls />
                    <Line dataKey="pctAboveSma50" name="> SMA50" stroke="#f59e0b" dot={false} strokeWidth={1.5} isAnimationActive={false} connectNulls />
                    <Line dataKey="pctAboveSma200" name="> SMA200" stroke="#a78bfa" dot={false} strokeWidth={1.5} isAnimationActive={false} connectNulls />
                  </LineChart>
                ) : view === "ad" ? (
                  <ComposedChart data={data} margin={{ top: 6, right: 4, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                    <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                    <YAxis yAxisId="n" tick={axisTick} tickLine={false} axisLine={false} width={34} />
                    <YAxis yAxisId="l" orientation="right" tick={axisTick} tickLine={false} axisLine={false} width={44} />
                    <ReferenceLine yAxisId="n" y={0} stroke="currentColor" opacity={0.25} />
                    <Tooltip contentStyle={tooltipStyle} />
                    <Bar yAxisId="n" dataKey="net" name="Adv − Dec" fill="#f59e0b" fillOpacity={0.6} isAnimationActive={false} />
                    <Line yAxisId="l" dataKey="adLine" name="A/D line" stroke="#38bdf8" dot={false} strokeWidth={1.5} isAnimationActive={false} />
                  </ComposedChart>
                ) : (
                  <ComposedChart data={data} margin={{ top: 6, right: 8, left: 0, bottom: 0 }} stackOffset="sign">
                    <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                    <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                    <YAxis tick={axisTick} tickLine={false} axisLine={false} width={34} />
                    <ReferenceLine y={0} stroke="currentColor" opacity={0.25} />
                    <Tooltip contentStyle={tooltipStyle} formatter={(val, name) => [Math.abs(Number(val)), name]} />
                    <Bar dataKey="newHighs52w" name="New 52W highs" fill="#10b981" stackId="hl" isAnimationActive={false} />
                    <Bar dataKey="lows" name="New 52W lows" fill="#f43f5e" stackId="hl" isAnimationActive={false} />
                  </ComposedChart>
                )}
              </ResponsiveContainer>
            </div>
          </>
        )}
      </PanelState>
      <Basis lines={v?.basis ?? []} />
    </Card>
  );
}
