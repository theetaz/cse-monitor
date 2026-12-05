import { useQuery } from "@tanstack/react-query";
import { CalendarClock, ExternalLink, Megaphone } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { portfolioApi } from "@/lib/api/portfolio";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, bookKey, lkr, short } from "./common";

/** Upcoming dividends with estimated income, and recent updates for holdings. */
export function EventsPanel({
  portfolioId,
  onInspectStock,
  compact = false,
  className,
}: {
  portfolioId: number;
  onInspectStock: (symbol: string) => void;
  compact?: boolean;
  className?: string;
}) {
  const q = useQuery({ queryKey: bookKey(portfolioId, "events"), queryFn: () => portfolioApi.events(portfolioId), staleTime: 120_000 });
  if (q.isLoading) return <Skeleton className={cn("h-[260px] w-full", className)} />;
  if (q.isError) return <Card className={cn("p-3 font-mono text-xs text-rose-500", className)}>{(q.error as Error).message}</Card>;
  const d = q.data!;
  const updates = compact ? d.updates.slice(0, 6) : d.updates;
  return (
    <Card className={className}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CalendarClock className="h-3.5 w-3.5 text-amber-500" />
          <CardTitle>Upcoming for your holdings</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">est. net income {lkr(d.estimatedNetIncome)}</span>
      </CardHeader>
      <div className="flex-1 overflow-y-auto">
        {d.heldSymbols === 0 ? (
          <div className="p-2.5">
            <EmptyState>No open positions, so nothing to track yet.</EmptyState>
          </div>
        ) : (
          <>
            {d.upcomingDividends.length === 0 ? (
              <div className="px-2.5 py-2 font-mono text-[11px] text-muted-foreground">No declared dividends ahead for your holdings.</div>
            ) : (
              <div className="divide-y divide-border/50">
                {d.upcomingDividends.map((u, i) => (
                  <button
                    key={`${u.symbol}-${u.xdDate}-${i}`}
                    type="button"
                    title={u.basis}
                    onClick={() => onInspectStock(u.symbol)}
                    className="grid w-full grid-cols-[minmax(0,1fr)_auto] gap-x-2 px-2.5 py-1.5 text-left text-xs hover:bg-accent/60 cursor-pointer"
                  >
                    <span className="flex items-center gap-1.5">
                      <span className="font-mono font-semibold text-amber-600 dark:text-amber-400">{short(u.symbol)}</span>
                      <Badge variant={u.status === "receivable" ? "positive" : "sky"}>{u.status === "receivable" ? "due" : u.kind}</Badge>
                      {u.period && <span className="truncate text-[10.5px] text-muted-foreground">{u.period}</span>}
                    </span>
                    <span className="text-right tabular font-semibold">
                      {u.estimatedNet !== null
                        ? lkr(u.estimatedNet)
                        : u.estimatedScripShares !== undefined
                          ? `~${fmtNum(u.estimatedScripShares, 0)} sh`
                          : "n/a"}
                    </span>
                    <span className="font-mono text-[10.5px] text-muted-foreground">
                      XD {u.xdDate || "n/a"} · pay {u.paymentDate || "n/a"}
                      {u.dps ? ` · LKR ${fmtNum(u.dps, 2)}/sh` : ""}
                    </span>
                    <span className="text-right font-mono text-[10.5px] text-muted-foreground">
                      {fmtNum(u.shares, 0)} sh · WHT {fmtNum(u.whtPct, 0)}%
                    </span>
                  </button>
                ))}
              </div>
            )}
            {d.calendar.length > 0 && (
              <>
                <div className="bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                  Corporate calendar
                </div>
                <div className="divide-y divide-border/50">
                  {d.calendar.map((c) => (
                    <div key={`${c.id}-${c.dateIso}`} className="flex items-center justify-between gap-2 px-2.5 py-1 text-xs">
                      <span className="min-w-0 truncate">
                        <span className="font-mono font-semibold">{c.symbol ? short(c.symbol) : c.company}</span>{" "}
                        <span className="text-muted-foreground">{c.title || c.category}</span>
                      </span>
                      <span className="shrink-0 font-mono text-[10.5px] text-muted-foreground">{c.dateIso}</span>
                    </div>
                  ))}
                </div>
              </>
            )}
            <div className="flex items-center gap-1.5 bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
              <Megaphone className="h-3 w-3" /> Recent updates ({d.updates.length})
            </div>
            {updates.length === 0 ? (
              <div className="px-2.5 py-2 font-mono text-[11px] text-muted-foreground">No announcements or filings for your holdings in the recent feed.</div>
            ) : (
              <div className="divide-y divide-border/50">
                {updates.map((u, i) => (
                  <div key={`${u.kind}-${u.id ?? i}-${u.date}`} className="px-2.5 py-1 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <button type="button" onClick={() => onInspectStock(u.symbol)} className="font-mono font-semibold hover:underline cursor-pointer">
                        {short(u.symbol)}
                      </button>
                      <span className="font-mono text-[10.5px] text-muted-foreground">{u.date}</span>
                    </div>
                    <div className="flex items-start justify-between gap-2">
                      <span className="line-clamp-2 text-muted-foreground">{u.title}</span>
                      {u.url && (
                        <a href={u.url} target="_blank" rel="noreferrer" className="shrink-0 text-muted-foreground hover:text-foreground" aria-label="Open filing">
                          <ExternalLink className="h-3 w-3" />
                        </a>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
      <Basis>
        Estimates use the shares you hold today; entitlement is fixed by the shares held before each XD date. {d.basis}
      </Basis>
    </Card>
  );
}
