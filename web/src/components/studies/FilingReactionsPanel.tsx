import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, PanelState, signed, toneOf } from "@/components/internals/shared";
import { studiesApi, type EventReaction } from "@/lib/api/studies";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { EventStudyChart, type StudySeries } from "./EventStudyChart";

function Pct({ v, title }: { v: number | null | undefined; title?: string }) {
  return (
    <td className={cn("px-2 py-1 text-right", toneOf(v))} title={title}>
      {signed(v, 2, "%")}
    </td>
  );
}

function eventKey(e: EventReaction) {
  return `${e.kind}-${e.date}-${e.title}`;
}

/**
 * F8: price reaction around each parsed quarterly filing and dividend
 * announcement of a stock, as returns and abnormal returns against the ASPI,
 * with an event-study chart of the average and the selected event.
 */
export function FilingReactionsPanel({ symbol, className }: { symbol: string; className?: string }) {
  const q = useQuery({ queryKey: ["stock-reactions", symbol], queryFn: () => studiesApi.stockReactions(symbol), staleTime: 10 * 60_000, retry: false });
  const v = q.data;
  const [picked, setPicked] = useState<string | null>(null);
  const selected = useMemo(() => v?.events.find((e) => eventKey(e) === picked) ?? null, [v, picked]);

  const series: StudySeries[] = [];
  if (v && v.avgResults.length > 0) series.push({ key: "results", label: `Avg results (${v.resultsCount})`, color: "var(--primary)", points: v.avgResults });
  if (v && v.avgDividends.length > 0) series.push({ key: "dividends", label: `Avg dividends (${v.dividendCount})`, color: "#06b6d4", points: v.avgDividends });
  if (selected?.reaction.path?.length) {
    series.push({ key: "selected", label: `${selected.kind === "results" ? "Results" : "Dividend"} ${shortDate(selected.date)}`, color: "#e11d48", points: selected.reaction.path, dashed: true });
  }

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">F8</Badge>
          <CardTitle>Price Reaction to Results &amp; Dividends</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          vs ASPI · day −5 to +20{v ? ` · history from ${shortDate(v.historyFrom)}` : ""}
        </span>
      </CardHeader>
      <PanelState
        loading={q.isLoading}
        error={q.error}
        empty={!!v && v.events.length === 0}
        emptyText="No parsed quarterly filing or dividend announcement falls inside the stored price history for this stock."
        rows={6}
      >
        <div className="grid grid-cols-1 gap-0 @4xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]">
          <div className="max-h-[360px] min-h-0 overflow-auto border-b border-border @4xl:border-b-0 @4xl:border-r">
            <table className="w-full text-left font-mono text-[10.5px] tabular">
              <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                <tr>
                  <th className="px-2 py-1.5">Event</th>
                  <th className="px-2 py-1.5 text-right" title="Abnormal return, days −5 to −1">Pre</th>
                  <th className="px-2 py-1.5 text-right" title="Stock return, day 0 to +1">Ret 0/+1</th>
                  <th className="px-2 py-1.5 text-right" title="Cumulative abnormal return vs ASPI, day 0 to +1">CAR 0/+1</th>
                  <th className="px-2 py-1.5 text-right" title="Cumulative abnormal return vs ASPI, day 0 to +5">CAR +5</th>
                  <th className="px-2 py-1.5 text-right" title="Cumulative abnormal return vs ASPI, day 0 to +20">CAR +20</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/40">
                {v?.events.map((e) => {
                  const r = e.reaction;
                  const k = eventKey(e);
                  return (
                    <tr
                      key={k}
                      onClick={() => setPicked((p) => (p === k ? null : k))}
                      className={cn("cursor-pointer align-top hover:bg-muted/30", picked === k && "bg-primary/10")}
                    >
                      <td className="max-w-[260px] px-2 py-1">
                        <div className="flex items-center gap-1.5">
                          <span
                            className={cn(
                              "border px-1 py-px text-[8.5px] font-semibold uppercase",
                              e.kind === "results" ? "border-primary/40 text-primary" : "border-cyan-500/40 text-cyan-600 dark:text-cyan-400",
                            )}
                          >
                            {e.kind === "results" ? "RES" : "DIV"}
                          </span>
                          <span className="font-semibold text-foreground">{shortDate(e.date)}</span>
                          {e.pdfUrl && (
                            <a href={e.pdfUrl} target="_blank" rel="noreferrer" onClick={(ev) => ev.stopPropagation()} className="text-muted-foreground hover:text-foreground" title="Filing PDF">
                              <ExternalLink className="h-3 w-3" />
                            </a>
                          )}
                        </div>
                        <div className="truncate text-[9.5px] text-muted-foreground" title={e.title}>
                          {e.title}
                        </div>
                        {e.kind === "results" && (
                          <div className="text-[9.5px] text-muted-foreground">
                            Quarter EPS YoY <span className={toneOf(e.epsChangePct)}>{signed(e.epsChangePct, 1, "%")}</span>
                          </div>
                        )}
                        {r.reason && <div className="text-[9.5px] text-amber-600 dark:text-amber-400">{r.reason}</div>}
                      </td>
                      <Pct v={r.preCar} />
                      <Pct v={r.ret01} />
                      <Pct v={r.car01} />
                      <Pct v={r.car05} />
                      <Pct v={r.car020} title={r.complete ? undefined : "The +20 horizon is not fully in the stored history yet"} />
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div className="min-w-0 p-2">
            <div className="mb-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
              Cumulative abnormal return {selected ? "· click the row again to clear" : "· click an event to overlay it"}
            </div>
            {series.length > 0 ? (
              <EventStudyChart series={series} height={230} />
            ) : (
              <div className="p-3 text-xs text-muted-foreground">No event has a measurable reaction yet.</div>
            )}
          </div>
        </div>
        <Basis lines={[v?.basis, "Day 0 is the first CSE session on or after the upload or announcement date; events on the same day share the same reaction."]} />
      </PanelState>
    </Card>
  );
}
