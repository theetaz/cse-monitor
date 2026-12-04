import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CalendarDays, ExternalLink, FileText, Search } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { TickerLink } from "@/components/TickerLink";
import { api, type AnnouncementDetail, type CalendarEvent } from "@/lib/api";
import { cn } from "@/lib/utils";

type FilterType = "all" | CalendarEvent["eventType"];

export function CalendarDesk({ onInspectStock }: { onInspectStock?: (sym: string) => void }) {
  const calQuery = useQuery({
    queryKey: ["wire-calendar"],
    queryFn: api.calendar,
    staleTime: 3 * 60_000,
  });

  const predQuery = useQuery({
    queryKey: ["wire-predictions"],
    queryFn: api.eventPredictions,
    staleTime: 5 * 60_000,
  });

  const [mode, setMode] = useState<"live" | "predictions">("live");
  const [filter, setFilter] = useState<FilterType>("all");
  const [search, setSearch] = useState("");
  const [expandedId, setExpandedId] = useState<number | null>(null);

  const detailQuery = useQuery<AnnouncementDetail>({
    queryKey: ["cal-annc-detail", expandedId],
    queryFn: () => api.announcementDetail(expandedId!),
    enabled: expandedId !== null,
  });

  const events = calQuery.data?.events || [];

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return events.filter((e) => {
      if (filter !== "all" && e.eventType !== filter) return false;
      if (q) {
        return (
          e.company.toLowerCase().includes(q) ||
          e.category.toLowerCase().includes(q) ||
          (e.title || "").toLowerCase().includes(q)
        );
      }
      return true;
    });
  }, [events, filter, search]);

  const counts = useMemo(() => {
    const map: Record<string, number> = { all: events.length, dividend: 0, agm: 0, rights: 0, filing: 0, disclosure: 0 };
    events.forEach((e) => {
      map[e.eventType] = (map[e.eventType] || 0) + 1;
    });
    return map;
  }, [events]);

  const badgeVariant = (t: CalendarEvent["eventType"]) => {
    switch (t) {
      case "dividend":
        return "positive";
      case "rights":
        return "amber";
      case "filing":
        return "sky";
      case "agm":
        return "default";
      default:
        return "outline";
    }
  };

  if (calQuery.isLoading) {
    return (
      <div className="space-y-2">
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-[420px] w-full" />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-2">
            <CalendarDays className="h-3.5 w-3.5 text-primary" />
            <CardTitle>CSE Corporate Events &amp; Heuristic Event Projections</CardTitle>
            <div className="flex items-center border border-border bg-background font-mono text-[10px]">
              <button
                type="button"
                onClick={() => setMode("live")}
                className={`px-2 py-0.5 uppercase cursor-pointer ${
                  mode === "live"
                    ? "bg-amber-500 font-semibold text-black"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Real-Time ({filtered.length})
              </button>
              <button
                type="button"
                onClick={() => setMode("predictions")}
                className={`px-2 py-0.5 uppercase cursor-pointer ${
                  mode === "predictions"
                    ? "bg-amber-500 font-semibold text-black"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Projected, heuristic ({predQuery.data?.count ?? 0})
              </button>
            </div>
          </div>
          <div className="relative w-full sm:w-64">
            <Search className="pointer-events-none absolute left-2 top-1/2 h-3 w-3 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter company or event..."
              className="h-6 pl-7 font-mono text-[11px]"
            />
          </div>
        </CardHeader>

        <div className="flex flex-wrap items-center gap-1 border-b border-border bg-secondary/40 px-2.5 py-1.5">
          {(
            [
              { id: "all", label: "All Events" },
              { id: "dividend", label: "Dividends" },
              { id: "filing", label: "Financial Reports" },
              { id: "rights", label: "Rights & Splits" },
              { id: "agm", label: "AGMs / Meetings" },
              { id: "disclosure", label: "Disclosures" },
            ] as { id: FilterType; label: string }[]
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setFilter(t.id)}
              className={cn(
                "rounded-[2px] border px-2 py-0.5 font-mono text-[10.5px] uppercase cursor-pointer",
                filter === t.id
                  ? "border-primary bg-primary text-primary-foreground font-bold"
                  : "border-border bg-card text-muted-foreground hover:text-foreground"
              )}
            >
              {t.label} ({counts[t.id] || 0})
            </button>
          ))}
        </div>

        {mode === "predictions" ? (
          <div className="divide-y divide-border/50">
            {(predQuery.data?.predictions || []).length === 0 ? (
              <div className="p-8 text-center font-mono text-xs text-muted-foreground">
                No upcoming cadence predictions available yet.
              </div>
            ) : (
              (predQuery.data?.predictions || []).map((p, idx) => (
                <div
                  key={`${p.company}-${p.eventType}-${idx}`}
                  className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 hover:bg-muted/30"
                >
                  <div className="flex flex-wrap items-center gap-2.5">
                    <span className="w-[84px] font-mono text-[11px] font-semibold text-amber-500 tabular">
                      {p.predictedDate}
                    </span>
                    <Badge
                      variant={
                        p.eventType === "dividend"
                          ? "positive"
                          : p.eventType === "earnings"
                            ? "sky"
                            : "outline"
                      }
                    >
                      {p.eventType.toUpperCase()}
                    </Badge>
                    <div>
                      <div className="text-xs font-semibold text-foreground">
                        {p.symbol ? (
                          <TickerLink symbol={p.symbol} onNavigate={onInspectStock}>
                            {p.company}{" "}
                            <span className="ml-1 font-mono text-[10.5px] text-amber-500">
                              ({p.symbol})
                            </span>
                          </TickerLink>
                        ) : (
                          p.company
                        )}
                      </div>
                      <div className="text-[11px] text-muted-foreground">{p.basis}</div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 font-mono text-[10.5px] tabular">
                    <span className="border border-border bg-background px-1.5 py-0.5 text-foreground">
                      In {p.daysAway}d
                    </span>
                    <Badge
                      variant="outline"
                      title="Heuristic: projected from the company's last disclosure date and a typical reporting cadence. Not a confirmed date."
                    >
                      {p.confidence || "HEURISTIC"}
                    </Badge>
                  </div>
                </div>
              ))
            )}
          </div>
        ) : (
        <div className="divide-y divide-border/60">
          {filtered.length === 0 ? (
            <div className="p-8 text-center font-mono text-xs text-muted-foreground">
              No matching corporate calendar events.
            </div>
          ) : (
            filtered.map((ev) => {
              const canExpand = Boolean(ev.announcementId);
              const isOpen = expandedId === ev.announcementId && canExpand;
              return (
                <div key={ev.id} className="px-3 py-2 hover:bg-accent/50">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="font-mono text-[11px] font-semibold text-muted-foreground w-[86px] shrink-0">
                        {ev.dateIso || ev.date}
                      </span>
                      <Badge variant={badgeVariant(ev.eventType)}>{ev.eventType}</Badge>
                      <span className="font-semibold text-xs truncate">{ev.company}</span>
                      <span className="hidden md:inline font-mono text-[10.5px] text-primary truncate">
                        {ev.category}
                      </span>
                    </div>

                    <div className="flex items-center gap-2">
                      {ev.pdfUrl && (
                        <a
                          href={ev.pdfUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex items-center gap-1 rounded-[2px] border border-cyan-500/35 bg-cyan-500/10 px-2 py-0.5 font-mono text-[10px] text-cyan-600 dark:text-cyan-400 hover:bg-cyan-500/20"
                        >
                          <FileText className="h-3 w-3" /> PDF <ExternalLink className="h-2.5 w-2.5" />
                        </a>
                      )}
                      {canExpand && (
                        <button
                          type="button"
                          onClick={() => setExpandedId(isOpen ? null : ev.announcementId!)}
                          className="rounded-[2px] border border-border bg-secondary px-2 py-0.5 font-mono text-[10px] uppercase text-muted-foreground hover:text-foreground cursor-pointer"
                        >
                          {isOpen ? "Hide" : "Details"}
                        </button>
                      )}
                    </div>
                  </div>
                  {ev.title && (
                    <div className="mt-1 pl-[94px] text-[11px] text-muted-foreground">{ev.title}</div>
                  )}
                  {isOpen && (
                    <div className="mt-2 ml-[94px] rounded-[2px] border border-border bg-secondary/50 p-2 font-mono text-[11px] text-foreground">
                      {detailQuery.isLoading ? (
                        "Fetching official CSE disclosure record..."
                      ) : (
                        <div className="space-y-1">
                          <div>{detailQuery.data?.remarks || "Official disclosure on CSE."}</div>
                          <div className="flex flex-wrap gap-3 text-[10px] text-muted-foreground">
                            {detailQuery.data?.xdDate && <span>XD: {detailQuery.data.xdDate}</span>}
                            {detailQuery.data?.recordDate && <span>Record: {detailQuery.data.recordDate}</span>}
                            {detailQuery.data?.paymentDate && <span>Pay: {detailQuery.data.paymentDate}</span>}
                            {detailQuery.data?.agmDate && <span>AGM: {detailQuery.data.agmDate}</span>}
                          </div>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
        )}
      </Card>
    </div>
  );
}
