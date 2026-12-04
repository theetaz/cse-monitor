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
import { TickerLink } from "@/components/TickerLink";
import { api } from "@/lib/api";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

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
                  Sri Lanka Macroeconomic Intelligence (LKA)
                </h2>
                <Badge variant="sky">World Bank Open Data</Badge>
                <Badge variant="amber">CBSL FX</Badge>
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground">
                Multi-year macro trajectory driving Colombo Stock Exchange valuations, earnings, and currency risk.
              </p>
            </div>
          </div>

          {data && data.usdToLkr > 0 && (
            <div className="rounded-md border border-border bg-secondary/50 px-3 py-2 text-right">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">
                CBSL Indicative USD / LKR ({data.fxDate})
              </div>
              <div className="tabular text-lg font-bold text-amber-600 dark:text-amber-400">
                LKR {fmtNum(data.usdToLkr, 2)}
              </div>
            </div>
          )}
        </div>
      </Card>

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
                <span className="text-xs font-semibold">{ind.name}</span>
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
                    {fmtSign(ind.delta)} YoY
                  </span>
                )}
              </div>
              <p className="mt-1.5 line-clamp-2 text-[11px] text-muted-foreground leading-snug">
                {ind.plainNote}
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
              <Badge variant="amber">SERIES</Badge>
              <CardTitle>
                {active?.name || "Macro Indicator"} ({active?.unit})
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
                  name={active?.name || "Value"}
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
              <span>{active.plainNote}</span>
            </div>
          )}
        </Card>

        {/* External Buffer: Foreign Reserves vs Worker Remittances */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="sky">EXTERNAL</Badge>
              <CardTitle>Foreign Reserves vs. Worker Remittances (USD B)</CardTitle>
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
                <Bar dataKey="reserves" name="Foreign Reserves ($B)" fill="#f59e0b" radius={[3, 3, 0, 0]} />
                <Bar dataKey="remittances" name="Remittances ($B)" fill="#10b981" radius={[3, 3, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>

          <div className="mx-3 mb-3 mt-1 flex items-start gap-2 rounded-md border border-border bg-secondary/40 p-2.5 text-[11.5px] text-muted-foreground">
            <Info className="mt-0.5 h-3.5 w-3.5 text-amber-500 shrink-0" />
            <span>
              Foreign reserves and diaspora remittances anchor Sri Lanka&apos;s LKR stability — when both trend upward, sovereign risk declines and foreign investors tend to re-enter CSE blue chips.
            </span>
          </div>
        </Card>
      </div>

      {/* CBSL Sovereign Yield Curve & CSE Dividend Spread */}
      {yieldsQuery.data && (
        <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="positive">CBSL CURVE</Badge>
                <CardTitle>Sri Lanka Treasury Yield Curve &amp; Policy Rates</CardTitle>
              </div>
              <div className="flex flex-wrap gap-2 font-mono text-[10px] tabular">
                <span>OPR {yieldsQuery.data.policyRates.oprPct}%</span>
                <span className="text-muted-foreground">
                  SDFR {yieldsQuery.data.policyRates.sdfrPct}% / SLFR {yieldsQuery.data.policyRates.slfrPct}%
                </span>
                <span className="text-amber-500">AWPR {yieldsQuery.data.policyRates.awprPct}%</span>
              </div>
            </CardHeader>
            <div className="h-[220px] w-full px-3 pt-3">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart
                  data={yieldsQuery.data.curve}
                  margin={{ top: 8, right: 12, left: 0, bottom: 0 }}
                >
                  <defs>
                    <linearGradient id="yieldGrad" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#10b981" stopOpacity={0.28} />
                      <stop offset="100%" stopColor="#10b981" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis
                    dataKey="tenor"
                    tick={{ fontSize: 10, fill: "currentColor", opacity: 0.7 }}
                    tickLine={false}
                    axisLine={false}
                  />
                  <YAxis
                    orientation="right"
                    domain={["auto", "auto"]}
                    tickFormatter={(v) => `${v}%`}
                    tick={{ fontSize: 10, fill: "currentColor", opacity: 0.7 }}
                    tickLine={false}
                    axisLine={false}
                    width={44}
                  />
                  <Tooltip
                    contentStyle={{
                      background: "var(--popover)",
                      border: "1px solid var(--border)",
                      borderRadius: "6px",
                      fontSize: "11px",
                      fontFamily: "var(--font-mono)",
                    }}
                    formatter={(val) => [`${Number(val).toFixed(2)}%`, "Yield"]}
                  />
                  <Area
                    type="monotone"
                    dataKey="yieldPct"
                    stroke="#10b981"
                    strokeWidth={2}
                    fill="url(#yieldGrad)"
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
            <div className="grid grid-cols-4 gap-1 border-t border-border p-2 font-mono text-[10px] sm:grid-cols-7">
              {yieldsQuery.data.curve.map((pt) => (
                <div key={pt.tenor} className="border border-border/60 bg-background/60 p-1.5 text-center">
                  <div className="text-[9px] text-muted-foreground">{pt.tenor.replace(" T-", " ")}</div>
                  <div className="font-bold text-foreground tabular">{pt.yieldPct.toFixed(2)}%</div>
                  <div className="text-[9px] text-emerald-500 tabular">{pt.changeBps} bps</div>
                </div>
              ))}
            </div>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="amber">EQUITY SPREAD</Badge>
                <CardTitle>
                  CSE Dividend Yields vs 364D T-Bill ({yieldsQuery.data.riskFree364DPct}%)
                </CardTitle>
              </div>
            </CardHeader>
            <div className="max-h-[285px] overflow-auto">
              <table className="w-full text-left font-mono text-[11px] tabular">
                <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
                  <tr>
                    <th className="px-3 py-1.5">CSE Equity</th>
                    <th className="px-2 py-1.5 text-right">Price</th>
                    <th className="px-2 py-1.5 text-right">TTM DY %</th>
                    <th className="px-3 py-1.5 text-right">Spread vs 1Y T-Bill</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/40">
                  {yieldsQuery.data.equitySpreads.length === 0 ? (
                    <tr>
                      <td colSpan={4} className="px-3 py-6 text-center text-xs text-muted-foreground">
                        Run Fundamentals Sync to populate TTM dividend yield spreads against 364D T-Bills.
                      </td>
                    </tr>
                  ) : (
                    yieldsQuery.data.equitySpreads.map((sp) => (
                      <tr key={sp.symbol} className="hover:bg-muted/30">
                        <td className="px-3 py-1.5">
                          <TickerLink
                            symbol={sp.symbol}
                            onNavigate={onInspectStock}
                            className="font-semibold text-amber-600 dark:text-amber-400"
                          >
                            {sp.symbol}
                          </TickerLink>
                          <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">
                            {sp.name}
                          </div>
                        </td>
                        <td className="px-2 py-1.5 text-right">{fmtNum(sp.price)}</td>
                        <td className="px-2 py-1.5 text-right font-semibold text-emerald-500">
                          {sp.dividendYield.toFixed(2)}%
                        </td>
                        <td
                          className={`px-3 py-1.5 text-right font-semibold ${
                            sp.spreadPct >= 0 ? "text-emerald-500" : "text-amber-500"
                          }`}
                        >
                          {sp.spreadPct >= 0 ? "+" : ""}
                          {sp.spreadPct.toFixed(2)}%
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
