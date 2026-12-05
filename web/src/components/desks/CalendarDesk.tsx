import { useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  Info,
  LayoutGrid,
  List,
  Rss,
  Search,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { TickerLink } from "@/components/TickerLink";
import {
  calendarICSURL,
  createCalendarFeed,
  eventICSURL,
  fetchCalendar,
  type CalendarQueryParams,
  type CalendarScope,
  type EventType,
  type ForwardEvent,
} from "@/lib/api/events";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";
import { fmtDate } from "@/lib/format";

// Forward corporate events calendar (A6): confirmed dates from CSE notices and estimated results
// dates from filing history, in a month grid or a list, filtered by type and by the user's
// portfolio or watchlist, with .ics downloads and a private subscription feed.

const TYPES: { key: EventType; label: string; cls: string }[] = [
  { key: "dividend", label: "Dividends", cls: "border-emerald-500/45 bg-emerald-500/12 text-emerald-700 dark:text-emerald-400" },
  { key: "rights", label: "Rights", cls: "border-amber-500/45 bg-amber-500/12 text-amber-700 dark:text-amber-400" },
  { key: "split", label: "Splits", cls: "border-violet-500/45 bg-violet-500/12 text-violet-700 dark:text-violet-400" },
  { key: "bonus", label: "Bonus", cls: "border-fuchsia-500/45 bg-fuchsia-500/12 text-fuchsia-700 dark:text-fuchsia-400" },
  { key: "agm", label: "AGM", cls: "border-sky-500/45 bg-sky-500/12 text-sky-700 dark:text-sky-400" },
  { key: "egm", label: "EGM", cls: "border-cyan-500/45 bg-cyan-500/12 text-cyan-700 dark:text-cyan-400" },
  { key: "ipo", label: "Listings", cls: "border-lime-500/45 bg-lime-500/12 text-lime-700 dark:text-lime-400" },
  { key: "debenture", label: "Debentures", cls: "border-orange-500/45 bg-orange-500/12 text-orange-700 dark:text-orange-400" },
  { key: "results", label: "Results (est.)", cls: "border-dashed border-slate-400/60 bg-slate-500/10 text-slate-600 dark:text-slate-300" },
];
const TYPE_CLS = Object.fromEntries(TYPES.map((t) => [t.key, t.cls])) as Record<EventType, string>;
const TYPE_LABEL = Object.fromEntries(TYPES.map((t) => [t.key, t.label])) as Record<EventType, string>;

const SCOPES: { key: CalendarScope; label: string }[] = [
  { key: "all", label: "All companies" },
  { key: "portfolio", label: "My portfolio" },
  { key: "watchlist", label: "My watchlist" },
  { key: "mine", label: "Portfolio + watchlist" },
];

const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const typeLabel = (k: string) => tDynamic(`calendar.type.${k}`, (TYPE_LABEL as Record<string, string>)[k] ?? k);

function iso(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function colomboToday(): string {
  // The CSE calendar runs on Asia/Colombo dates whatever the viewer's time zone.
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Colombo" }).format(new Date());
}

function parseISO(s: string): Date {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y, m - 1, d);
}

function addDays(d: Date, n: number): Date {
  const x = new Date(d);
  x.setDate(x.getDate() + n);
  return x;
}

function monthGrid(month: Date): { start: Date; days: Date[] } {
  const first = new Date(month.getFullYear(), month.getMonth(), 1);
  const offset = (first.getDay() + 6) % 7; // Monday first
  const start = addDays(first, -offset);
  const last = new Date(month.getFullYear(), month.getMonth() + 1, 0);
  const cells = Math.ceil((offset + last.getDate()) / 7) * 7;
  return { start, days: Array.from({ length: cells }, (_, i) => addDays(start, i)) };
}

function TypeBadge({ e }: { e: ForwardEvent }) {
  return (
    <span className={cn("inline-flex items-center border px-1 font-mono text-[9.5px] font-semibold uppercase", TYPE_CLS[e.type])}>
      {e.type === "results" ? t("calendar.est") : typeLabel(e.type)}
    </span>
  );
}

function shortSym(e: ForwardEvent) {
  return (e.symbol || e.companyCode || e.company).split(".")[0];
}

function EventDetail({ e, onInspectStock }: { e: ForwardEvent; onInspectStock?: (s: string) => void }) {
  return (
    <div className="space-y-2 p-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <TypeBadge e={e} />
        {e.estimated && (
          <Badge variant="outline" title={e.basis}>
            {t("calendar.estimate")}
          </Badge>
        )}
      </div>
      <div>
        <div className="text-sm font-semibold text-foreground">{e.title}</div>
        <div className="text-xs text-muted-foreground">
          {e.symbol ? (
            <TickerLink symbol={e.symbol} onNavigate={onInspectStock}>
              {e.company} <span className="font-mono text-amber-500">({e.symbol})</span>
            </TickerLink>
          ) : (
            e.company
          )}
        </div>
      </div>
      <div className="grid grid-cols-[92px_minmax(0,1fr)] gap-x-2 gap-y-0.5 font-mono text-[10.5px]">
        <span className="text-muted-foreground">{e.dateLabel || t("calendar.date")}</span>
        <span className="text-foreground">
          {e.date}
          {e.time ? ` · ${e.time}` : ""}
        </span>
        {e.announcedOn && (
          <>
            <span className="text-muted-foreground">{t("calendar.announced")}</span>
            <span>{e.announcedOn}</span>
          </>
        )}
        <span className="text-muted-foreground">{t("calendar.source")}</span>
        <span className="break-words">{e.source}</span>
        {Object.entries(e.facts || {}).map(([k, v]) => (
          <FactRow key={k} k={k} v={v} />
        ))}
      </div>
      {e.detail && <p className="text-[11px] text-muted-foreground">{e.detail}</p>}
      {e.basis && (
        <p className="border-l-2 border-slate-400/60 bg-muted/30 px-2 py-1 text-[10.5px] text-muted-foreground">{e.basis}</p>
      )}
      <a
        href={eventICSURL(e.id)}
        className="inline-flex items-center gap-1 border border-border bg-secondary px-2 py-0.5 font-mono text-[10px] text-muted-foreground hover:text-foreground"
      >
        <Download className="h-3 w-3" /> {t("calendar.addToCalendar")}
      </a>
    </div>
  );
}

function FactRow({ k, v }: { k: string; v: string }) {
  return (
    <>
      <span className="text-muted-foreground">{k}</span>
      <span className="break-words text-foreground">{v}</span>
    </>
  );
}

function FeedPanel({ scope, types }: { scope: CalendarScope; types: EventType[] }) {
  const [copied, setCopied] = useState(false);
  const m = useMutation({ mutationFn: (rotate: boolean) => createCalendarFeed({ scope: scope === "all" ? "mine" : scope, types, rotate }) });
  const url = m.data ? `${window.location.origin}${m.data.path}` : "";
  return (
    <div className="space-y-1.5 border-b border-border bg-muted/30 px-3 py-2 font-mono text-[10.5px]">
      <div className="text-muted-foreground">
        {t("calendar.feedIntro", {
          scope: scope === "all" || scope === "mine" ? t("calendar.portfolioAndWatchlist") : t(`calendar.scope.${scope}`),
          types: types.length > 0 ? ` (${types.map((ty) => typeLabel(ty)).join(", ")})` : "",
        })}
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        {!m.data ? (
          <button
            type="button"
            onClick={() => m.mutate(false)}
            disabled={m.isPending}
            className="border border-primary bg-primary px-2 py-0.5 font-semibold text-primary-foreground disabled:opacity-50"
          >
            {m.isPending ? t("calendar.creating") : t("calendar.createFeed")}
          </button>
        ) : (
          <>
            <input readOnly value={url} className="min-w-0 flex-1 border border-border bg-card px-1.5 py-0.5 text-[10.5px]" onFocus={(e) => e.target.select()} />
            <button
              type="button"
              onClick={() => {
                void navigator.clipboard?.writeText(url).then(() => setCopied(true));
              }}
              className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5"
            >
              <Copy className="h-3 w-3" /> {copied ? t("calendar.copied") : t("calendar.copy")}
            </button>
            <button
              type="button"
              onClick={() => {
                setCopied(false);
                m.mutate(true);
              }}
              className="border border-border bg-card px-1.5 py-0.5 text-rose-500"
              title={t("calendar.rotateTitle")}
            >
              {t("calendar.rotate")}
            </button>
          </>
        )}
      </div>
      {m.data && <div className="text-[9.5px] text-amber-600 dark:text-amber-400">{m.data.note}</div>}
      {m.isError && <div className="text-rose-500">{(m.error as Error).message}</div>}
    </div>
  );
}

export function CalendarDesk({ onInspectStock }: { onInspectStock?: (sym: string) => void }) {
  const today = colomboToday();
  const [view, setView] = useState<"month" | "list">("month");
  const [month, setMonth] = useState(() => parseISO(today.slice(0, 8) + "01"));
  const [listDays, setListDays] = useState(90);
  const [types, setTypes] = useState<EventType[]>([]);
  const [scope, setScope] = useState<CalendarScope>("all");
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<ForwardEvent | null>(null);
  const [showFeed, setShowFeed] = useState(false);
  const [day, setDay] = useState<string | null>(null);

  const grid = useMemo(() => monthGrid(month), [month]);
  const params: CalendarQueryParams = useMemo(() => {
    if (view === "month") {
      return { from: iso(grid.start), to: iso(grid.days[grid.days.length - 1]), scope };
    }
    return { from: today, to: iso(addDays(parseISO(today), listDays)), scope };
  }, [view, grid, today, listDays, scope]);

  const q = useQuery({
    queryKey: ["forward-calendar", params],
    queryFn: () => fetchCalendar(params),
    placeholderData: keepPreviousData,
    staleTime: 5 * 60_000,
  });
  const data = q.data;

  const visible = useMemo(() => {
    const s = search.trim().toLowerCase();
    return (data?.events ?? []).filter((e) => {
      if (types.length > 0 && !types.includes(e.type)) return false;
      if (!s) return true;
      return (
        e.company.toLowerCase().includes(s) ||
        (e.symbol || "").toLowerCase().includes(s) ||
        e.title.toLowerCase().includes(s) ||
        (e.detail || "").toLowerCase().includes(s)
      );
    });
  }, [data, types, search]);

  const byDate = useMemo(() => {
    const m = new Map<string, ForwardEvent[]>();
    for (const e of visible) {
      const list = m.get(e.date) ?? [];
      list.push(e);
      m.set(e.date, list);
    }
    return m;
  }, [visible]);

  const counts = useMemo(() => {
    const c: Partial<Record<EventType, number>> = {};
    for (const e of data?.events ?? []) c[e.type] = (c[e.type] ?? 0) + 1;
    return c;
  }, [data]);

  const upcoming = useMemo(
    () => (day ? byDate.get(day) ?? [] : visible.filter((e) => e.date >= today).slice(0, 24)),
    [visible, today, day, byDate]
  );
  const toggleType = (t: EventType) => setTypes((cur) => (cur.includes(t) ? cur.filter((x) => x !== t) : [...cur, t]));
  const exportParams: CalendarQueryParams = { ...params, types };
  const personalError = q.error && scope !== "all";

  return (
    <div className="grid min-h-0 grid-cols-1 gap-2 xl:grid-cols-[minmax(0,1fr)_330px]">
      <Card className="min-w-0">
        <CardHeader>
          <div className="flex flex-wrap items-center gap-2">
            <CalendarDays className="h-3.5 w-3.5 text-primary" />
            <CardTitle>{t("calendar.title")}</CardTitle>
            <div className="flex items-center border border-border bg-background font-mono text-[10px]">
              {(
                [
                  { id: "month", label: t("calendar.month"), icon: LayoutGrid },
                  { id: "list", label: t("calendar.list"), icon: List },
                ] as const
              ).map(({ id, label, icon: Icon }) => (
                <button
                  key={id}
                  type="button"
                  onClick={() => setView(id)}
                  className={cn(
                    "inline-flex items-center gap-1 px-2 py-0.5 uppercase cursor-pointer",
                    view === id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
                  )}
                >
                  <Icon className="h-3 w-3" /> {label}
                </button>
              ))}
            </div>
            {view === "month" ? (
              <div className="flex items-center gap-1 font-mono text-[11px]">
                <button
                  type="button"
                  onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1))}
                  className="border border-border p-0.5 text-muted-foreground hover:text-foreground"
                  aria-label={t("calendar.prevMonth")}
                >
                  <ChevronLeft className="h-3 w-3" />
                </button>
                <span className="w-[86px] text-center font-semibold">
                  {fmtDate(month, { month: "short", year: "numeric" })}
                </span>
                <button
                  type="button"
                  onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() + 1, 1))}
                  className="border border-border p-0.5 text-muted-foreground hover:text-foreground"
                  aria-label={t("calendar.nextMonth")}
                >
                  <ChevronRight className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  onClick={() => setMonth(parseISO(today.slice(0, 8) + "01"))}
                  className="border border-border px-1.5 text-[10px] text-muted-foreground hover:text-foreground"
                >
                  {t("calendar.today")}
                </button>
              </div>
            ) : (
              <div className="flex items-center border border-border bg-background font-mono text-[10px]">
                {[30, 90, 180].map((d) => (
                  <button
                    key={d}
                    type="button"
                    onClick={() => setListDays(d)}
                    className={cn("px-2 py-0.5", listDays === d ? "bg-secondary font-semibold text-foreground" : "text-muted-foreground")}
                  >
                    Next {d}d
                  </button>
                ))}
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <select
              value={scope}
              onChange={(e) => setScope(e.target.value as CalendarScope)}
              className="h-6 border border-border bg-background px-1 font-mono text-[10.5px]"
              aria-label={t("calendar.companiesShown")}
            >
              {SCOPES.map((s) => (
                <option key={s.key} value={s.key}>
                  {t(`calendar.scope.${s.key}`)}
                </option>
              ))}
            </select>
            <div className="relative w-40">
              <Search className="pointer-events-none absolute left-2 top-1/2 h-3 w-3 -translate-y-1/2 text-muted-foreground" />
              <Input value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t("calendar.searchPlaceholder")} className="h-6 pl-7 font-mono text-[11px]" />
            </div>
            <a
              href={calendarICSURL(exportParams)}
              title={t("calendar.icsTitle")}
              className="inline-flex h-6 items-center gap-1 border border-border bg-secondary px-2 font-mono text-[10px] text-muted-foreground hover:text-foreground"
            >
              <Download className="h-3 w-3" /> .ics
            </a>
            <button
              type="button"
              onClick={() => setShowFeed((v) => !v)}
              className={cn(
                "inline-flex h-6 items-center gap-1 border px-2 font-mono text-[10px]",
                showFeed ? "border-primary text-primary" : "border-border bg-secondary text-muted-foreground hover:text-foreground"
              )}
            >
              <Rss className="h-3 w-3" /> {t("calendar.subscribe")}
            </button>
          </div>
        </CardHeader>

        {showFeed && <FeedPanel scope={scope} types={types} />}

        <div className="flex flex-wrap items-center gap-1 border-b border-border bg-secondary/40 px-2.5 py-1.5">
          <button
            type="button"
            onClick={() => setTypes([])}
            className={cn(
              "rounded-[2px] border px-2 py-0.5 font-mono text-[10.5px] uppercase cursor-pointer",
              types.length === 0 ? "border-primary bg-primary font-bold text-primary-foreground" : "border-border bg-card text-muted-foreground hover:text-foreground"
            )}
          >
            {t("calendar.allCount", { count: data?.events.length ?? 0 })}
          </button>
          {TYPES.map((ty) => (
            <button
              key={ty.key}
              type="button"
              onClick={() => toggleType(ty.key)}
              className={cn(
                "rounded-[2px] border px-2 py-0.5 font-mono text-[10.5px] uppercase cursor-pointer",
                types.includes(ty.key) ? ty.cls + " font-bold" : "border-border bg-card text-muted-foreground hover:text-foreground"
              )}
            >
              {typeLabel(ty.key)} ({counts[ty.key] ?? 0})
            </button>
          ))}
        </div>

        {(data?.notes?.length ?? 0) > 0 && (
          <div className="border-b border-border px-3 py-1 font-mono text-[10.5px] text-amber-600 dark:text-amber-400">
            {data!.notes!.join(" ")}
          </div>
        )}

        {q.isLoading && !data ? (
          <div className="space-y-2 p-3">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-[380px] w-full" />
          </div>
        ) : q.isError && !data ? (
          <div className="p-6 text-center font-mono text-xs text-rose-500">
            {personalError ? "Your portfolio and watchlist need a session: " : "Calendar unavailable: "}
            {(q.error as Error).message}
          </div>
        ) : view === "month" ? (
          <div className="p-2">
            <div className="grid grid-cols-7 border-l border-t border-border">
              {WEEKDAYS.map((d) => (
                <div key={d} className="border-b border-r border-border bg-muted/40 px-1.5 py-0.5 font-mono text-[9.5px] uppercase text-muted-foreground">
                  {t(`calendar.wd.${d as "Mon"}`)}
                </div>
              ))}
              {grid.days.map((d) => {
                const key = iso(d);
                const evs = byDate.get(key) ?? [];
                const inMonth = d.getMonth() === month.getMonth();
                return (
                  <div
                    key={key}
                    style={{ minHeight: `max(92px, calc((100vh - 300px) / ${grid.days.length / 7}))` }}
                    className={cn(
                      "border-b border-r border-border p-1",
                      inMonth ? "bg-card" : "bg-muted/20 text-muted-foreground",
                      key === today && "ring-1 ring-inset ring-amber-500"
                    )}
                  >
                    <div className="mb-0.5 flex items-center justify-between font-mono text-[10px]">
                      <span className={key === today ? "font-bold text-amber-500" : ""}>{d.getDate()}</span>
                      {evs.length > 4 && <span className="text-[9px] text-muted-foreground">{evs.length}</span>}
                    </div>
                    <div className="space-y-[2px]">
                      {evs.slice(0, 4).map((e) => (
                        <button
                          key={e.id}
                          type="button"
                          onClick={() => setSelected(e)}
                          title={`${e.company}: ${e.title}${e.estimated ? " (estimate)" : ""}`}
                          className={cn(
                            "flex w-full items-center gap-1 truncate border px-1 text-left font-mono text-[9.5px] leading-[15px]",
                            TYPE_CLS[e.type],
                            selected?.id === e.id && "ring-1 ring-foreground"
                          )}
                        >
                          <span className="font-semibold">{shortSym(e)}</span>
                          <span className="truncate opacity-80">{e.dateLabel}</span>
                        </button>
                      ))}
                      {evs.length > 4 && (
                        <button
                          type="button"
                          onClick={() => {
                            setSelected(null);
                            setDay(key);
                          }}
                          className="w-full text-left font-mono text-[9px] text-muted-foreground hover:text-foreground"
                        >
                          +{evs.length - 4} more
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ) : visible.length === 0 ? (
          <div className="p-8 text-center font-mono text-xs text-muted-foreground">{t("calendar.noEvents")}</div>
        ) : (
          <div className="divide-y divide-border/60">
            {[...byDate.entries()].map(([date, evs]) => (
              <div key={date} className="grid grid-cols-[92px_minmax(0,1fr)]">
                <div className={cn("px-3 py-1.5 font-mono text-[11px] font-semibold", date === today ? "text-amber-500" : "text-muted-foreground")}>
                  {date}
                  <div className="text-[9.5px] font-normal">{fmtDate(parseISO(date), { weekday: "short" })}</div>
                </div>
                <div className="divide-y divide-border/40">
                  {evs.map((e) => (
                    <button
                      key={e.id}
                      type="button"
                      onClick={() => setSelected(e)}
                      className={cn(
                        "flex w-full flex-wrap items-center gap-2 px-2 py-1.5 text-left hover:bg-accent/50",
                        selected?.id === e.id && "bg-accent/60"
                      )}
                    >
                      <TypeBadge e={e} />
                      <span className="w-[74px] shrink-0 font-mono text-[11px] font-semibold text-amber-600 dark:text-amber-400">{shortSym(e)}</span>
                      <span className="min-w-0 flex-1 truncate text-xs text-foreground">
                        {e.title}
                        {e.time ? <span className="ml-1 font-mono text-[10px] text-muted-foreground">{e.time}</span> : null}
                      </span>
                      <span className="hidden max-w-[40%] truncate text-[11px] text-muted-foreground lg:inline">{e.detail}</span>
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card className="min-w-0 xl:sticky xl:top-0 xl:self-start">
        <CardHeader>
          <CardTitle>{selected ? t("calendar.event") : day ? t("calendar.eventsOn", { date: day }) : t("calendar.nextUp")}</CardTitle>
          {(selected || day) && (
            <button
              type="button"
              onClick={() => {
                if (selected) setSelected(null);
                else setDay(null);
              }} className="font-mono text-[10px] text-muted-foreground hover:text-foreground">
              {t("calendar.back")}
            </button>
          )}
        </CardHeader>
        {selected ? (
          <EventDetail e={selected} onInspectStock={onInspectStock} />
        ) : upcoming.length === 0 ? (
          <div className="p-4 font-mono text-[11px] text-muted-foreground">{t("calendar.noUpcoming")}</div>
        ) : (
          <div className="max-h-[calc(100vh-420px)] min-h-[240px] divide-y divide-border/50 overflow-y-auto">
            {upcoming.map((e) => (
              <button key={e.id} type="button" onClick={() => setSelected(e)} className="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-accent/50">
                <span className="w-[70px] shrink-0 font-mono text-[10.5px] text-muted-foreground">{e.date.slice(5)}</span>
                <TypeBadge e={e} />
                <span className="font-mono text-[10.5px] font-semibold text-amber-600 dark:text-amber-400">{shortSym(e)}</span>
                <span className="min-w-0 truncate text-[11px]">{e.dateLabel}</span>
              </button>
            ))}
          </div>
        )}
        <div className="space-y-1 border-t border-border px-3 py-2">
          <div className="flex items-center gap-1 font-mono text-[9.5px] uppercase text-muted-foreground">
            <Info className="h-3 w-3" /> {t("calendar.sources")}
          </div>
          {(data?.sources ?? []).map((s) => (
            <div key={s.source} className="font-mono text-[10px] text-muted-foreground">
              <span className="font-semibold text-foreground">
                {s.source} ({s.count})
              </span>{" "}
              {s.note}
            </div>
          ))}
          {data && <div className="font-mono text-[9px] text-muted-foreground">{t("calendar.asOf", { time: data.asOf.slice(0, 16).replace("T", " ") })}</div>}
        </div>
      </Card>
    </div>
  );
}
