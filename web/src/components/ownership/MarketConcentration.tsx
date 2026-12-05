import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { newsStoreApi, type ConcentrationDist, type QuarterConcentration } from "@/lib/api/newsStore";
import { SERIES_COLORS, axisTick, chartTooltipStyle } from "@/lib/chartPalette";
import { cn } from "@/lib/utils";

type Basis = "median" | "capWeighted" | "mean";
const TIERS = [
  { key: "top5", label: "Top 5", color: SERIES_COLORS[0] },
  { key: "top10", label: "Top 10", color: SERIES_COLORS[1] },
  { key: "top20", label: "Top 20", color: SERIES_COLORS[2] },
] as const;

const pct = (v: number | null | undefined) => (v == null ? "n/a" : `${v.toFixed(1)}%`);

function pick(d: ConcentrationDist, basis: Basis): number | null {
  return basis === "median" ? d.median : basis === "mean" ? d.mean : d.capWeighted;
}

/** O6: market-level share of voting shares held by each company's top 5/10/20 holders, per quarter. */
export function MarketConcentration() {
  const [basis, setBasis] = useState<Basis>("median");
  const q = useQuery({
    queryKey: ["ownership-concentration-history"],
    queryFn: newsStoreApi.concentrationHistory,
    staleTime: 30 * 60_000,
  });
  const quarters: QuarterConcentration[] = useMemo(() => q.data?.quarters ?? [], [q.data]);
  const rows = useMemo(
    () =>
      // thin quarters (a handful of filers) stay in the table but would distort the line
      quarters.filter((qt) => !qt.thin).map((qt) => ({
        quarter: qt.quarter,
        companies: qt.companies,
        top5: pick(qt.top5, basis),
        top10: pick(qt.top10, basis),
        top20: pick(qt.top20, basis),
      })),
    [quarters, basis]
  );
  const latest = quarters.filter((x) => !x.thin).at(-1) ?? quarters.at(-1);

  return (
    <div className="flex flex-col gap-2 p-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Badge variant="amber">OWN · CONC</Badge>
          <span className="font-mono text-[11px] font-bold uppercase tracking-wider">Market shareholder concentration</span>
        </div>
        <div className="inline-flex border border-border bg-background font-mono text-[10px]">
          {(
            [
              ["median", "Median"],
              ["capWeighted", "Cap-weighted"],
              ["mean", "Mean"],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              onClick={() => setBasis(id)}
              className={cn("px-1.5 py-0.5", basis === id ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground")}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {q.isLoading ? (
        <div className="h-[260px] animate-pulse bg-muted/20" />
      ) : q.isError ? (
        <div className="p-4 font-mono text-[11px] text-amber-600 dark:text-amber-400">
          Concentration history unavailable: {(q.error as Error).message}
        </div>
      ) : quarters.length === 0 ? (
        <div className="p-4 text-center text-xs text-muted-foreground">
          {q.data?.unavailable || "No stored top-20 shareholder tables yet. Index companies from the left rail to build the history."}
        </div>
      ) : (
        <>
          {latest && (
            <div className="grid grid-cols-2 gap-1.5 font-mono sm:grid-cols-4">
              {TIERS.map((tx) => (
                <div key={tx.key} className="border border-border bg-secondary/30 p-2">
                  <div className="flex items-center gap-1 text-[10px] text-muted-foreground">
                    <span className="h-0.5 w-3" style={{ background: tx.color }} />
                    {tx.label} · {latest.quarter}
                  </div>
                  <div className="text-base font-bold">{pct(pick(latest[tx.key], basis))}</div>
                  <div className="text-[9.5px] text-muted-foreground">
                    IQR {pct(latest[tx.key].p25)}–{pct(latest[tx.key].p75)}
                  </div>
                </div>
              ))}
              <div className="border border-border bg-secondary/30 p-2">
                <div className="text-[10px] text-muted-foreground">Top 20 ≥ 90% · {latest.quarter}</div>
                <div className="text-base font-bold">
                  {latest.highlyConcentrated}
                  <span className="text-[11px] font-normal text-muted-foreground"> / {latest.companies}</span>
                </div>
                <div className="text-[9.5px] text-muted-foreground">companies, little free float</div>
              </div>
            </div>
          )}
          <div className="h-[260px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={rows} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                <XAxis dataKey="quarter" tick={axisTick} tickLine={false} axisLine={false} />
                <YAxis
                  orientation="right"
                  domain={[0, 100]}
                  ticks={[0, 25, 50, 75, 100]}
                  tickFormatter={(v) => `${v}%`}
                  tick={axisTick}
                  tickLine={false}
                  axisLine={false}
                  width={40}
                />
                <Tooltip
                  contentStyle={chartTooltipStyle}
                  formatter={(val, name) => [val == null ? "n/a" : `${Number(val).toFixed(1)}%`, String(name)]}
                  labelFormatter={(l, p) => {
                    const n = (p?.[0]?.payload as { companies?: number } | undefined)?.companies;
                    return `${String(l)}${n != null ? ` · ${n} companies` : ""}`;
                  }}
                />
                {TIERS.map((tx) => (
                  <Line
                    key={tx.key}
                    type="linear"
                    dataKey={tx.key}
                    name={tx.label}
                    stroke={tx.color}
                    strokeWidth={2}
                    dot={{ r: 3 }}
                    connectNulls={false}
                    isAnimationActive={false}
                  />
                ))}
              </LineChart>
            </ResponsiveContainer>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full font-mono text-[10.5px]">
              <thead className="text-muted-foreground">
                <tr className="border-b border-border">
                  <th className="px-1.5 py-1 text-left font-normal">Quarter</th>
                  <th className="px-1.5 py-1 text-right font-normal">Companies</th>
                  {TIERS.map((tx) => (
                    <th key={tx.key} className="px-1.5 py-1 text-right font-normal">
                      {tx.label}
                    </th>
                  ))}
                  <th className="px-1.5 py-1 text-right font-normal">Top 20 ≥ 90%</th>
                </tr>
              </thead>
              <tbody>
                {[...quarters].reverse().map((qt) => (
                  <tr key={qt.quarter} className={cn("border-b border-border/40", qt.thin && "text-muted-foreground")}>
                    <td className="px-1.5 py-1">
                      {qt.quarter}
                      {qt.thin && <span title="Fewer than 50 companies filed tables for this quarter"> *thin</span>}
                    </td>
                    <td className="px-1.5 py-1 text-right">{qt.companies}</td>
                    {TIERS.map((tx) => (
                      <td key={tx.key} className="px-1.5 py-1 text-right">
                        {pct(pick(qt[tx.key], basis))}
                      </td>
                    ))}
                    <td className="px-1.5 py-1 text-right">{qt.highlyConcentrated}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="text-[10px] leading-snug text-muted-foreground" title={q.data?.method}>
            Each company's latest top-20 voting-share table in the quarter; per company the top 5, 10 and 20 holdings are summed, then
            the median, mean or market-cap weighted average (today's caps) is taken across companies. * marks quarters with fewer
            than 50 companies and are left out of the chart. {q.data && q.data.excluded > 0 ? `${q.data.excluded} tables summing above 100.5% were left out.` : ""}
          </p>
        </>
      )}
    </div>
  );
}
