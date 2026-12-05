import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Plane, ShoppingBasket } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { extrasApi, type FoodTourism } from "@/lib/api/extras";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { GapsList } from "./WorldMarketsPanel";
import { MiniLine, SourceLine, fmtMonth, fmtValue, unitLabel } from "./worldFormat";

const tooltipStyle = {
  background: "var(--popover)",
  border: "1px solid var(--border)",
  borderRadius: "6px",
  fontSize: "11px",
  fontFamily: "var(--font-mono)",
};

function Kpi({ label, value, tone }: { label: string; value: string; tone?: string }) {
  return (
    <div className="rounded-md border border-border bg-secondary/40 px-2.5 py-1.5">
      <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{label}</div>
      <div className={cn("font-mono text-[13px] font-semibold tabular", tone)}>{value}</div>
    </div>
  );
}

/**
 * One bar slot per calendar month from the first to the last stored month
 * (at most `max`), so months CBSL never stated show as gaps, not as
 * neighbouring bars.
 */
function monthAxis(series: { date: string; value: number }[], max: number) {
  if (series.length === 0) return [];
  const byKey = new Map(series.map((p) => [p.date.slice(0, 7), p.value]));
  const first = new Date(`${series[0].date.slice(0, 7)}-01T00:00:00Z`);
  const last = new Date(`${series[series.length - 1].date.slice(0, 7)}-01T00:00:00Z`);
  const out: { month: string; arrivals: number | null }[] = [];
  for (let d = new Date(last); d >= first && out.length < max; d.setUTCMonth(d.getUTCMonth() - 1)) {
    const key = d.toISOString().slice(0, 7);
    out.unshift({ month: fmtMonth(`${key}-01`), arrivals: byKey.get(key) ?? null });
  }
  return out;
}

function TourismCard({ d }: { d: FoodTourism }) {
  const tx = d.tourism;
  const data = useMemo(() => monthAxis(tx.series, 24), [tx.series]);
  return (
    <Card className="flex h-full flex-col">
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <Plane className="h-4 w-4 text-sky-500" />
        <h4 className="text-[12.5px] font-semibold">Tourist arrivals</h4>
        <Badge variant="outline">monthly</Badge>
      </div>
      {tx.latest ? (
        <div className="flex flex-1 flex-col gap-2 p-3">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <Kpi label={fmtMonth(tx.latest.date)} value={fmtNum(tx.latest.value, 0)} />
            <Kpi label="vs prior month" value={tx.momPct != null ? `${fmtSign(tx.momPct)}%` : "n/a"} tone={deltaTone(tx.momPct)} />
            <Kpi label="vs a year ago" value={tx.yoyPct != null ? `${fmtSign(tx.yoyPct)}%` : "n/a"} tone={deltaTone(tx.yoyPct)} />
            <Kpi label={tx.ytd != null ? `Jan–${fmtMonth(tx.latest.date).split(" ")[0]}` : "Year to date"} value={tx.ytd != null ? fmtNum(tx.ytd, 0) : "n/a"} />
          </div>
          <div className="min-h-[150px] flex-1">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={data} margin={{ top: 4, right: 4, bottom: 0, left: 0 }}>
                <CartesianGrid strokeDasharray="3 3" opacity={0.15} vertical={false} />
                <XAxis dataKey="month" tick={{ fontSize: 9.5, fill: "currentColor", opacity: 0.65 }} tickLine={false} axisLine={false} />
                <YAxis tick={{ fontSize: 9.5, fill: "currentColor", opacity: 0.65 }} tickLine={false} axisLine={false} width={44}
                  tickFormatter={(v: number) => `${Math.round(v / 1000)}k`} />
                <Tooltip contentStyle={tooltipStyle} formatter={(v) => [fmtNum(Number(v), 0), "Arrivals"]} />
                <Bar dataKey="arrivals" fill="#0ea5e9" radius={[2, 2, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
          <p className="text-[10.5px] text-muted-foreground">
            Months appear as CBSL states them in the weekly highlights; a month never stated there stays missing rather than estimated.
          </p>
        </div>
      ) : (
        <div className="flex-1 p-3 text-xs text-muted-foreground">n/a: {tx.reason ?? "no data"}</div>
      )}
      <SourceLine source={tx.source} url={tx.sourceUrl} className="border-t border-border px-3 py-1.5" />
    </Card>
  );
}

function FoodInflationCard({ d }: { d: FoodTourism }) {
  const f = d.foodInflation;
  const data = useMemo(() => {
    const m = new Map<string, { month: string; food?: number; nonFood?: number }>();
    f.food.forEach((p) => m.set(p.date, { ...(m.get(p.date) ?? { month: fmtMonth(p.date) }), food: p.value }));
    f.nonFood.forEach((p) => m.set(p.date, { ...(m.get(p.date) ?? { month: fmtMonth(p.date) }), nonFood: p.value }));
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([, v]) => v);
  }, [f.food, f.nonFood]);
  const last = f.food[f.food.length - 1];
  const lastNF = f.nonFood[f.nonFood.length - 1];
  return (
    <Card className="flex h-full flex-col">
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <ShoppingBasket className="h-4 w-4 text-amber-500" />
        <h4 className="text-[12.5px] font-semibold">CCPI food inflation</h4>
        <Badge variant="outline">year-on-year</Badge>
      </div>
      {last ? (
        <div className="flex flex-1 flex-col gap-2 p-3">
          <div className="grid grid-cols-2 gap-2">
            <Kpi label={`Food, ${fmtMonth(last.date)}`} value={`${fmtNum(last.value, 1)}%`} />
            <Kpi label={`Non-food, ${fmtMonth(lastNF?.date)}`} value={lastNF ? `${fmtNum(lastNF.value, 1)}%` : "n/a"} />
          </div>
          <div className="min-h-[150px] flex-1">
            {data.length >= 2 ? (
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={data} margin={{ top: 4, right: 8, bottom: 0, left: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" opacity={0.15} vertical={false} />
                  <XAxis dataKey="month" tick={{ fontSize: 9.5, fill: "currentColor", opacity: 0.65 }} tickLine={false} axisLine={false} />
                  <YAxis tick={{ fontSize: 9.5, fill: "currentColor", opacity: 0.65 }} tickLine={false} axisLine={false} width={34} unit="%" />
                  <Tooltip contentStyle={tooltipStyle} />
                  <Line dataKey="food" name="Food" stroke="#f59e0b" strokeWidth={1.8} dot={{ r: 2 }} connectNulls />
                  <Line dataKey="nonFood" name="Non-food" stroke="#64748b" strokeWidth={1.4} dot={{ r: 2 }} connectNulls />
                </LineChart>
              </ResponsiveContainer>
            ) : (
              <div className="grid h-full place-items-center text-[11px] text-muted-foreground">
                One month stored so far; the chart fills in as weekly reports arrive.
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="flex-1 p-3 text-xs text-muted-foreground">n/a: {f.reason ?? "no data"}</div>
      )}
      <SourceLine source={f.source} url={f.sourceUrl} className="border-t border-border px-3 py-1.5" />
    </Card>
  );
}

function RetailCard({ d }: { d: FoodTourism }) {
  const r = d.retail;
  return (
    <Card className="flex h-full flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-border px-3 py-2">
        <h4 className="text-[12.5px] font-semibold">Retail food prices, {r.market}</h4>
        <Badge variant="outline">monthly</Badge>
        {r.stale && <Badge variant="negative">stale · {r.asOf}</Badge>}
      </div>
      {r.items.length === 0 ? (
        <div className="flex-1 p-3 text-xs text-muted-foreground">n/a: {r.reason ?? "no data"}</div>
      ) : (
        <div className="max-h-[340px] flex-1 overflow-y-auto px-3 py-1">
          <table className="w-full border-collapse text-[11.5px]">
            <thead className="sticky top-0 bg-card">
              <tr className="text-left font-mono text-[9.5px] uppercase text-muted-foreground">
                <th className="py-1 font-medium">Item</th>
                <th className="py-1 text-right font-medium">Price</th>
                <th className="py-1 text-right font-medium">MoM</th>
                <th className="py-1 text-right font-medium">YoY</th>
                <th className="py-1 text-center font-medium">2y</th>
              </tr>
            </thead>
            <tbody>
              {r.items.map((it) => (
                <tr key={it.seriesId} className="border-b border-border/50 last:border-0" title={`${it.commodity} (${it.category}), as of ${it.asOf}`}>
                  <td className="py-1 pr-2">{it.commodity}</td>
                  <td className="py-1 pr-2 text-right font-mono tabular">
                    {fmtValue(it.price, it.unit)} <span className="text-[9.5px] text-muted-foreground">{unitLabel(it.unit)}</span>
                  </td>
                  <td className={cn("py-1 pr-2 text-right font-mono tabular", deltaTone(it.momPct))}>{it.momPct != null ? `${fmtSign(it.momPct, 1)}%` : "n/a"}</td>
                  <td className={cn("py-1 pr-2 text-right font-mono tabular", deltaTone(it.yoyPct))}>{it.yoyPct != null ? `${fmtSign(it.yoyPct, 1)}%` : "n/a"}</td>
                  <td className="py-1 text-center"><MiniLine points={it.history.slice(-24)} width={56} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {r.stale && r.reason && <p className="px-3 pb-1 text-[10.5px] text-amber-600 dark:text-amber-400">{r.reason}</p>}
      <SourceLine source={r.source} url={r.sourceUrl} asOf={r.asOf} className="border-t border-border px-3 py-1.5" />
    </Card>
  );
}

function GlobalFoodCard({ d }: { d: FoodTourism }) {
  return (
    <Card className="flex h-full flex-col">
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <h4 className="text-[12.5px] font-semibold">World prices of Sri Lanka&apos;s food and crop trade</h4>
        <Badge variant="outline">monthly</Badge>
      </div>
      {d.global.every((g) => g.value == null) ? (
        <div className="flex-1 p-3 text-xs text-muted-foreground">n/a: not synced yet (world-commodities job).</div>
      ) : (
        <div className="flex flex-1 flex-col px-3 py-1">
          <div className="flex-1">
          <table className="h-full w-full border-collapse text-[11.5px]">
            <tbody>
              {d.global.map((it) => (
                <tr key={it.id} className="border-b border-border/50 last:border-0" title={`${it.label}: ${it.asOfBasis}. Source: ${it.source}`}>
                  <td className="py-1.5 pr-2">{it.label}</td>
                  <td className="py-1.5 pr-2 text-right font-mono tabular">
                    {fmtValue(it.value, it.unit)} <span className="text-[9.5px] text-muted-foreground">{unitLabel(it.unit)}</span>
                  </td>
                  <td className={cn("py-1.5 pr-2 text-right font-mono tabular", deltaTone(it.changePct))}>
                    {it.changePct != null ? `${fmtSign(it.changePct, 1)}%` : "n/a"}
                  </td>
                  <td className="py-1.5 pr-2 text-center"><MiniLine points={it.spark} width={64} /></td>
                  <td className="py-1.5 text-right font-mono text-[10px] text-muted-foreground">{fmtMonth(it.asOf)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
          <p className="py-1.5 text-[10.5px] text-muted-foreground">
            Tea is the Colombo auction average; change is against the previous month.
          </p>
        </div>
      )}
      <SourceLine source="World Bank Pink Sheet (CC BY 4.0)" url="https://www.worldbank.org/en/research/commodity-markets" className="border-t border-border px-3 py-1.5" />
    </Card>
  );
}

/** Tourist arrivals, food inflation and food prices (MA12). */
export function FoodTourismPanel() {
  const q = useQuery({ queryKey: ["world-food-tourism"], queryFn: extrasApi.foodTourism, staleTime: 30 * 60_000 });
  if (q.isLoading) {
    return (
      <div className="grid grid-cols-1 gap-2 xl:grid-cols-2">
        <Skeleton className="h-[280px] w-full" />
        <Skeleton className="h-[280px] w-full" />
      </div>
    );
  }
  if (q.isError || !q.data) {
    return (
      <Card>
        <div className="p-3 text-xs text-rose-500">Food prices and tourism unavailable: {(q.error as Error)?.message}</div>
      </Card>
    );
  }
  const d = q.data;
  return (
    <div className="flex flex-col gap-2">
      <div className="grid grid-cols-1 items-stretch gap-2 xl:grid-cols-2">
        <TourismCard d={d} />
        <FoodInflationCard d={d} />
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2 xl:grid-cols-2">
        <RetailCard d={d} />
        <GlobalFoodCard d={d} />
      </div>
      <Card>
        <GapsList gaps={d.gaps} title="Food and tourism data not available in machine-readable form" />
      </Card>
    </div>
  );
}
