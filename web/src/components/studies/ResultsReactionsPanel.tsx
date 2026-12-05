import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, PanelState, Stat, signed, toneOf } from "@/components/internals/shared";
import { studiesApi, type ReactionWindow, type ResultReaction } from "@/lib/api/studies";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";

const WINDOWS: { id: ReactionWindow; label: string; title: string }[] = [
  { id: "car01", label: "0/+1", title: "Cumulative abnormal return vs ASPI, day 0 to +1" },
  { id: "car05", label: "+5", title: "Cumulative abnormal return vs ASPI, day 0 to +5" },
  { id: "car020", label: "+20", title: "Cumulative abnormal return vs ASPI, day 0 to +20" },
];

const PERIODS = [30, 90, 180, 365];

function Toggle<T extends string | number>({ value, options, onChange, label }: { value: T; options: { id: T; label: string; title?: string }[]; onChange: (v: T) => void; label: string }) {
  return (
    <div className="flex items-center gap-1 font-mono text-[10px]">
      <span className="uppercase text-muted-foreground">{label}</span>
      {options.map((o) => (
        <button
          key={String(o.id)}
          type="button"
          title={o.title}
          onClick={() => onChange(o.id)}
          className={cn(
            "cursor-pointer border px-1.5 py-0.5 uppercase tracking-wider",
            value === o.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-border text-muted-foreground hover:text-foreground",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

function pick(r: ResultReaction, w: ReactionWindow) {
  return w === "car05" ? r.car05 : w === "car020" ? r.car020 : r.car01;
}

/** F8 market view: the biggest price reactions to quarterly results. */
export function ResultsReactionsPanel({ onInspectStock, className }: { onInspectStock?: (symbol: string) => void; className?: string }) {
  const [days, setDays] = useState(90);
  const [window, setWindow] = useState<ReactionWindow>("car01");
  const [liquid, setLiquid] = useState(false);
  const q = useQuery({
    queryKey: ["results-reactions", days, window, liquid],
    queryFn: () => studiesApi.resultsReactions(days, window, liquid ? 4 : 0, 80),
    staleTime: 10 * 60_000,
    placeholderData: keepPreviousData,
  });
  const v = q.data;
  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">F8</Badge>
          <CardTitle>Biggest Reactions to Results</CardTitle>
          {v && <span className="font-mono text-[10px] text-muted-foreground">{v.total} filings since {shortDate(v.from)}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Toggle label="Period" value={days} onChange={setDays} options={PERIODS.map((d) => ({ id: d, label: d === 365 ? "1Y" : `${d}D` }))} />
          <Toggle label="CAR" value={window} onChange={setWindow} options={WINDOWS} />
          <Toggle
            label="Liquidity"
            value={liquid ? "liquid" : "all"}
            onChange={(x) => setLiquid(x === "liquid")}
            options={[
              { id: "all", label: "All" },
              { id: "liquid", label: "≥4 traded", title: "Only events where the stock traded on at least 4 of the 6 sessions from day 0 to +5" },
            ]}
          />
        </div>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!!v && v.rows.length === 0} emptyText="No parsed quarterly filing with a measurable reaction in this period." rows={8}>
        {v && (
          <div className={cn("grid grid-cols-1 gap-1.5 border-b border-border p-2 @2xl:grid-cols-3", q.isFetching && "opacity-60")}>
            {v.summary.map((g) => (
              <Stat
                key={g.group}
                label={`${g.label} (${g.n})`}
                value={<span className={toneOf(g.avgCar)}>{signed(g.avgCar, 2, "%")}</span>}
                sub={`median ${signed(g.medianCar, 2, "%")} · avg CAR ${WINDOWS.find((w) => w.id === v.window)?.label}`}
                title="Average and median abnormal return over the selected window for filings in each group"
              />
            ))}
          </div>
        )}
        <div className={cn("max-h-[520px] min-h-0 flex-1 overflow-auto", q.isFetching && "opacity-60")}>
          <table className="w-full text-left font-mono text-[10.5px] tabular">
            <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5">Stock</th>
                <th className="px-2 py-1.5">Filing</th>
                <th className="px-2 py-1.5 text-right" title="Quarterly EPS against the same quarter a year earlier">EPS YoY</th>
                <th className="px-2 py-1.5 text-right" title="Abnormal return, days −5 to −1">Pre</th>
                {WINDOWS.map((w) => (
                  <th key={w.id} className={cn("px-2 py-1.5 text-right", w.id === window && "text-primary")} title={w.title}>
                    CAR {w.label}
                  </th>
                ))}
                <th className="px-2 py-1.5 text-right" title="Sessions with a trade from day 0 to +5">Traded</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {v?.rows.map((r) => (
                <tr
                  key={`${r.symbol}-${r.date}-${r.title}`}
                  onClick={onInspectStock ? () => onInspectStock(r.symbol) : undefined}
                  className={cn("align-top hover:bg-muted/30", onInspectStock && "cursor-pointer")}
                >
                  <td className="max-w-[200px] px-2 py-1">
                    <div className="font-semibold text-foreground">{r.symbol}</div>
                    <div className="truncate text-[9.5px] text-muted-foreground" title={r.name}>
                      {r.name || r.sector || ""}
                    </div>
                  </td>
                  <td className="max-w-[260px] px-2 py-1">
                    <div className="text-foreground">{shortDate(r.date)}</div>
                    <div className="truncate text-[9.5px] text-muted-foreground" title={r.title}>
                      {r.title}
                    </div>
                  </td>
                  <td className={cn("px-2 py-1 text-right", toneOf(r.epsChangePct))}>{signed(r.epsChangePct, 1, "%")}</td>
                  <td className={cn("px-2 py-1 text-right", toneOf(r.preCar))}>{signed(r.preCar, 2, "%")}</td>
                  {WINDOWS.map((w) => {
                    const x = pick(r, w.id);
                    return (
                      <td key={w.id} className={cn("px-2 py-1 text-right", toneOf(x), w.id === window && "font-bold")}>
                        {signed(x, 2, "%")}
                      </td>
                    );
                  })}
                  <td className={cn("px-2 py-1 text-right", r.tradedSessions < 4 && "text-amber-600 dark:text-amber-400")}>{r.tradedSessions}/6</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Basis
          lines={[
            v?.basis,
            "Ranked by the size of the selected abnormal return. Thinly traded stocks can show large moves on a single trade; use the liquidity filter to hide them.",
          ]}
        />
      </PanelState>
    </Card>
  );
}
