import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Info, Landmark } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { CBSLYieldsPanel } from "@/components/desks/CBSLYieldsPanel";
import { MacroSnapshotPanel } from "@/components/macro/MacroSnapshotPanel";
import { EconomicCalendarPanel } from "@/components/macro/EconomicCalendarPanel";
import { WorldMarketsPanel } from "@/components/world/WorldMarketsPanel";
import { FoodTourismPanel } from "@/components/world/FoodTourismPanel";
import { TradePartnersPanel } from "@/components/world/TradePartnersPanel";
import { api } from "@/lib/api";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";
import { wbIndicatorName, wbIndicatorNote } from "@/lib/i18n/serverLabels";

export function EconomicsDesk({ onInspectStock }: { onInspectStock?: (sym: string) => void }) {
  const econQuery = useQuery({
    queryKey: ["intel-economics"],
    queryFn: api.economics,
    staleTime: 30 * 60_000,
  });

  const yieldsQuery = useQuery({
    queryKey: ["intel-yields"],
    queryFn: api.cbslYields,
    staleTime: 15 * 60_000,
  });

  const [selectedId, setSelectedId] = useState<string>("NY.GDP.MKTP.KD.ZG");

  const data = econQuery.data;
  const indicators = data?.indicators || [];

  const active = useMemo(() => {
    return indicators.find((i) => i.id === selectedId) || indicators[0];
  }, [indicators, selectedId]);

  const reserves = indicators.find((i) => i.id === "FI.RES.TOTL.CD");
  const remittances = indicators.find((i) => i.id === "BX.TRF.PWKR.CD.DT");

  const externalSeries = useMemo(() => {
    const map = new Map<string, { year: string; reserves?: number; remittances?: number }>();
    reserves?.series?.forEach((p) => {
      map.set(p.year, { ...(map.get(p.year) || { year: p.year }), reserves: p.value });
    });
    remittances?.series?.forEach((p) => {
      map.set(p.year, { ...(map.get(p.year) || { year: p.year }), remittances: p.value });
    });
    return Array.from(map.values()).sort((a, b) => a.year.localeCompare(b.year));
  }, [reserves, remittances]);

  if (econQuery.isLoading) {
    return (
      <div className="flex flex-col gap-2">
        <Skeleton className="h-[68px] w-full" />
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-[112px] w-full" />
          ))}
        </div>
        <div className="grid grid-cols-1 gap-2 xl:grid-cols-2">
          <Skeleton className="h-[320px] w-full" />
          <Skeleton className="h-[320px] w-full" />
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      {/* Header Banner */}
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-4 px-4 py-3">
          <div className="flex items-start gap-3">
            <div className="grid h-9 w-9 shrink-0 place-items-center rounded-lg border border-sky-500/35 bg-sky-500/12 text-sky-500">
              <Landmark className="h-5 w-5" />
            </div>
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-sm font-bold tracking-tight">
                  {t("economics.title")}
                </h2>
                <Badge variant="sky">{t("economics.worldBank")}</Badge>
                {data?.fxOfficial ? <Badge variant="amber">CBSL FX</Badge> : data?.usdToLkr ? <Badge variant="outline">{t("economics.thirdPartyFx")}</Badge> : null}
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground">
                {t("economics.subtitle")}
              </p>
            </div>
          </div>

          {data && data.usdToLkr > 0 && (
            <div className="rounded-md border border-border bg-secondary/50 px-3 py-2 text-right">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">
                {t("economics.fxLabel", { source: data.fxOfficial ? t("economics.cbslSpot") : t("economics.thirdParty"), date: data.fxDate || "n/a" })}
              </div>
              <div className="tabular text-lg font-bold text-amber-600 dark:text-amber-400">
                LKR {fmtNum(data.usdToLkr, 2)}
              </div>
              {data.fxSource && (
                <div className="max-w-[260px] truncate font-mono text-[9.5px] text-muted-foreground" title={data.fxSource}>
                  {data.fxSource}
                </div>
              )}
            </div>
          )}
        </div>
      </Card>

      {/* Live macro series (CBSL, DCS, FRED, CSE) with source and as-of dates */}
      <MacroSnapshotPanel />

      {/* Release dates from CBSL, DCS and PDMO schedules (MA13) */}
      <EconomicCalendarPanel />

      {/* 6 Macro KPI Cards */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
        {indicators.map((ind) => {
          const isSelected = active?.id === ind.id;
          return (
            <button
              key={ind.id}
              type="button"
              onClick={() => setSelectedId(ind.id)}
              className={cn(
                "rounded-lg border p-3 text-left transition-colors cursor-pointer",
                isSelected
                  ? "border-amber-500/45 bg-amber-500/8"
                  : "border-border bg-card hover:bg-accent/60"
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold">{wbIndicatorName(ind)}</span>
                <span className="font-mono text-[10px] text-muted-foreground">
                  {ind.latestYear || "—"}
                </span>
              </div>
              <div className="mt-1.5 flex items-baseline justify-between gap-2">
                <span className="tabular text-xl font-bold">
                  {ind.series?.length ? fmtNum(ind.latestValue) : "—"}{" "}
                  <span className="text-xs font-normal text-muted-foreground">{ind.unit}</span>
                </span>
                {ind.series && ind.series.length >= 2 && (
                  <span className={cn("tabular text-[11px] font-semibold", deltaTone(ind.delta))}>
                    {t("economics.yoy", { delta: fmtSign(ind.delta) })}
                  </span>
                )}
              </div>
              <p className="mt-1.5 line-clamp-2 text-[11px] text-muted-foreground leading-snug">
                {wbIndicatorNote(ind)}
              </p>
            </button>
          );
        })}
      </div>

      {/* Multi-Year Macro Charts */}
      <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
        {/* Selected Indicator Deep-Dive Chart */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="amber">{t("economics.series")}</Badge>
              <CardTitle>
                {(active && wbIndicatorName(active)) || t("economics.macroIndicator")} ({active?.unit})
              </CardTitle>
            </div>
            <span className="font-mono text-[10.5px] text-muted-foreground">
              {active?.source} · {active?.id}
            </span>
          </CardHeader>

          <div className="h-[250px] w-full px-3 pt-3">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={active?.series || []} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="econFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#38bdf8" stopOpacity={0.3} />
                    <stop offset="100%" stopColor="#38bdf8" stopOpacity={0.02} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                <XAxis
                  dataKey="year"
                  tick={{ fontSize: 10.5, fill: "currentColor", opacity: 0.65 }}
                  tickLine={false}
                  axisLine={false}
                />
                <YAxis
                  orientation="right"
                  tick={{ fontSize: 10.5, fill: "currentColor", opacity: 0.65 }}
                  tickLine={false}
                  axisLine={false}
                  width={48}
                />
                <Tooltip
                  contentStyle={{
                    background: "var(--popover)",
                    border: "1px solid var(--border)",
                    borderRadius: "6px",
                    fontSize: "11px",
                    fontFamily: "var(--font-mono)",
                  }}
                />
                <Area
                  type="monotone"
                  dataKey="value"
                  name={(active && wbIndicatorName(active)) || t("common.value")}
                  stroke="#38bdf8"
                  strokeWidth={2}
                  fill="url(#econFill)"
                  isAnimationActive={false}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>

          {active?.plainNote && (
            <div className="mx-3 mb-3 mt-1 flex items-start gap-2 rounded-md border border-border bg-secondary/40 p-2.5 text-[11.5px] text-muted-foreground">
              <Info className="mt-0.5 h-3.5 w-3.5 text-sky-500 shrink-0" />
              <span>{wbIndicatorNote(active)}</span>
            </div>
          )}
        </Card>

        {/* External Buffer: Foreign Reserves vs Worker Remittances */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="sky">{t("economics.external")}</Badge>
              <CardTitle>{t("economics.reservesTitle")}</CardTitle>
            </div>
          </CardHeader>

          <div className="h-[250px] w-full px-3 pt-3">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={externalSeries} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                <XAxis
                  dataKey="year"
                  tick={{ fontSize: 10.5, fill: "currentColor", opacity: 0.65 }}
                  tickLine={false}
                  axisLine={false}
                />
                <YAxis
                  orientation="right"
                  tick={{ fontSize: 10.5, fill: "currentColor", opacity: 0.65 }}
                  tickLine={false}
                  axisLine={false}
                  width={48}
                />
                <Tooltip
                  contentStyle={{
                    background: "var(--popover)",
                    border: "1px solid var(--border)",
                    borderRadius: "6px",
                    fontSize: "11px",
                    fontFamily: "var(--font-mono)",
                  }}
                />
                <Bar dataKey="reserves" name={t("economics.reserves")} fill="#f59e0b" radius={[3, 3, 0, 0]} />
                <Bar dataKey="remittances" name={t("economics.remittances")} fill="#10b981" radius={[3, 3, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>

          <div className="mx-3 mb-3 mt-1 flex items-start gap-2 rounded-md border border-border bg-secondary/40 p-2.5 text-[11.5px] text-muted-foreground">
            <Info className="mt-0.5 h-3.5 w-3.5 text-amber-500 shrink-0" />
            <span>
              {t("economics.reservesNote")}
            </span>
          </div>
        </Card>
      </div>

      {/* CBSL Treasury yield curve, policy rates and dividend-yield spread */}
      {yieldsQuery.data && <CBSLYieldsPanel data={yieldsQuery.data} onInspectStock={onInspectStock} />}
      {yieldsQuery.isError && (
        <Card>
          <div className="p-4 text-xs text-muted-foreground">{t("economics.yieldsErr", { err: String(yieldsQuery.error) })}</div>
        </Card>
      )}

      {/* World markets and FX, food prices and tourism, trade partners (roadmap 4.4) */}
      <WorldMarketsPanel />
      <FoodTourismPanel />
      <TradePartnersPanel onInspectStock={onInspectStock} />
    </div>
  );
}
