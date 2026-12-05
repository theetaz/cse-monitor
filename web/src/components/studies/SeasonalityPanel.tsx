import { useMemo } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, PanelState, isNum, num, signed, toneOf } from "@/components/internals/shared";
import { studiesApi, type BucketStat, type MonthCell } from "@/lib/api/studies";
import { NA, shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** Diverging cell colour: green up, red down, intensity up to ±10%. */
function cellStyle(v: number | null | undefined): React.CSSProperties | undefined {
  if (!isNum(v)) return undefined;
  const a = Math.min(Math.abs(v) / 10, 1) * 0.55 + 0.08;
  return { backgroundColor: v >= 0 ? `rgba(16, 185, 129, ${a})` : `rgba(244, 63, 94, ${a})` };
}

function Heatmap({ months }: { months: MonthCell[] }) {
  const years = useMemo(() => {
    const by = new Map<number, Map<number, MonthCell>>();
    for (const m of months) {
      const row = by.get(m.year) ?? new Map<number, MonthCell>();
      row.set(m.month, m);
      by.set(m.year, row);
    }
    return [...by.entries()].sort((a, b) => b[0] - a[0]);
  }, [months]);
  return (
    <div className="overflow-x-auto">
      <table className="w-full table-fixed font-mono text-[10px] tabular">
        <thead className="text-[9px] uppercase text-muted-foreground">
          <tr>
            <th className="w-12 px-1 py-1 text-left">Year</th>
            {MONTHS.map((m) => (
              <th key={m} className="px-0.5 py-1 text-center">
                {m}
              </th>
            ))}
            <th className="w-14 px-1 py-1 text-right">Year</th>
          </tr>
        </thead>
        <tbody>
          {years.map(([year, row]) => {
            let comp = 1;
            let full = 0;
            row.forEach((c) => {
              if (isNum(c.return)) {
                comp *= 1 + c.return / 100;
                full++;
              }
            });
            return (
              <tr key={year}>
                <td className="px-1 py-0.5 font-semibold">{year}</td>
                {MONTHS.map((_, i) => {
                  const c = row.get(i + 1);
                  return (
                    <td key={i} className="p-0.5">
                      <div
                        className={cn("grid h-6 place-items-center border border-border/40 text-[9.5px]", !c && "bg-muted/20", c?.partial && "italic text-muted-foreground")}
                        style={cellStyle(c?.return)}
                        title={c ? (c.partial ? "Partial month: the stored history starts inside it" : `${MONTHS[i]} ${year}: ${signed(c.return, 2, "%")} (${shortDate(c.from)} to ${shortDate(c.to)})`) : "No data"}
                      >
                        {c ? (isNum(c.return) ? signed(c.return, 1) : "·") : ""}
                      </div>
                    </td>
                  );
                })}
                <td className={cn("px-1 py-0.5 text-right font-semibold", toneOf(comp - 1))} title={`${full} full months compounded`}>
                  {full > 0 ? signed((comp - 1) * 100, 1, "%") : NA}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Buckets({ title, rows, min, unit }: { title: string; rows: BucketStat[]; min: number; unit: string }) {
  const maxAbs = Math.max(0.5, ...rows.map((r) => (isNum(r.mean) ? Math.abs(r.mean) : 0)));
  const shown = rows.filter((r) => !r.hidden).length;
  return (
    <div className="min-w-0">
      <div className="mb-1 flex items-center justify-between font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
        <span>{title}</span>
        <span>
          {shown}/{rows.length} shown · need {min} {unit}
        </span>
      </div>
      <table className="w-full font-mono text-[10px] tabular">
        <thead className="text-[8.5px] uppercase text-muted-foreground">
          <tr>
            <th className="px-1 py-0.5 text-left" />
            <th className="px-1 py-0.5 text-left">Mean</th>
            <th className="px-1 py-0.5 text-right">Median</th>
            <th className="px-1 py-0.5 text-right">% up</th>
            <th className="px-1 py-0.5 text-right">t</th>
            <th className="px-1 py-0.5 text-right">n</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-border/30">
          {rows.map((r) => (
            <tr key={r.key} className={cn(r.hidden && "text-muted-foreground")}>
              <td className="w-10 px-1 py-0.5 font-semibold">{r.label}</td>
              <td className="px-1 py-0.5">
                {r.hidden || !isNum(r.mean) ? (
                  <span className="text-[9.5px]" title={`Hidden: ${r.n} observation${r.n === 1 ? "" : "s"}, ${min} needed`}>
                    {NA}
                  </span>
                ) : (
                  <div className="flex items-center gap-1.5">
                    <div className="relative h-2 w-20 shrink-0 bg-muted/40">
                      <div
                        className={cn("absolute top-0 h-2", r.mean >= 0 ? "left-1/2 bg-emerald-500/70" : "right-1/2 bg-rose-500/70")}
                        style={{ width: `${(Math.abs(r.mean) / maxAbs) * 50}%` }}
                      />
                    </div>
                    <span className={toneOf(r.mean)}>{signed(r.mean, 2, "%")}</span>
                  </div>
                )}
              </td>
              <td className={cn("px-1 py-0.5 text-right", !r.hidden && toneOf(r.median))}>{r.hidden ? "" : signed(r.median, 2, "%")}</td>
              <td className="px-1 py-0.5 text-right">{r.hidden ? "" : num(r.positivePct, 0, "%")}</td>
              <td className={cn("px-1 py-0.5 text-right", isNum(r.tStat) && Math.abs(r.tStat) >= 2 && "font-semibold text-foreground")}>
                {r.hidden ? "" : num(r.tStat, 1)}
              </td>
              <td className="px-1 py-0.5 text-right">{r.n}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/**
 * C9: monthly-returns heatmap with month-of-year and weekday averages for
 * the ASPI, a sector index or a stock. Averages with too few observations
 * are hidden and the sample length is stated.
 */
export function SeasonalityPanel({ target, className, toolbar }: { target: string; className?: string; toolbar?: React.ReactNode }) {
  const q = useQuery({
    queryKey: ["seasonality", target],
    queryFn: () => studiesApi.seasonality(target),
    staleTime: 30 * 60_000,
    retry: false,
    placeholderData: keepPreviousData,
  });
  const v = q.data;
  const s = v?.seasonality;
  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex min-w-0 items-center gap-2">
          <Badge variant="amber">C9</Badge>
          <CardTitle>Seasonality</CardTitle>
          {v && (
            <span className="truncate font-mono text-[10px] text-muted-foreground" title={v.name}>
              {v.code} · {v.name || v.kind}
            </span>
          )}
        </div>
        <div className="flex items-center gap-2">
          {toolbar}
          {s && (
            <span className="font-mono text-[10px] text-muted-foreground">
              {num(s.years, 1)}y · {s.sessions} sessions · {s.fullMonths} full months
            </span>
          )}
        </div>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!!s && s.months.length === 0} emptyText="No stored daily closes for this series yet." rows={6}>
        {s && (
          <>
            <div className={cn("p-2", q.isFetching && "opacity-60")}>
              <Heatmap months={s.months} />
            </div>
            <div className="grid grid-cols-1 gap-3 border-t border-border p-2 @3xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]">
              <Buckets title="Month of year" rows={s.monthOfYear} min={s.minMonthObs} unit="years" />
              <Buckets title="Weekday (daily)" rows={s.weekday} min={s.minWeekdayObs} unit="sessions" />
            </div>
          </>
        )}
        <Basis lines={[v?.sampleNote, v?.basis, "t = mean ÷ standard error; |t| ≥ 2 is shown in bold. Monthly returns are close-to-close from the last close of the previous month."]} />
      </PanelState>
    </Card>
  );
}
