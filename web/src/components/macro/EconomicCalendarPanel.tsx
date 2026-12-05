import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CalendarPlus, ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, PanelState } from "@/components/internals/shared";
import { CALENDAR_ICS_PATH, studiesApi, type CalendarStatus, type EconEvent } from "@/lib/api/studies";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";
import { fmtDate } from "@/lib/format";

const STATUS_STYLE: Record<CalendarStatus, string> = {
  official: "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
  rule: "border-cyan-500/40 bg-cyan-500/10 text-cyan-700 dark:text-cyan-400",
  estimated: "border-amber-500/50 bg-amber-500/10 text-amber-700 dark:text-amber-400",
};

const STATUS_LABEL: Record<CalendarStatus, string> = { official: "Official", rule: "Rule", estimated: "Estimated" };

const GROUPS: { id: string; label: string; kinds: string[] }[] = [
  { id: "all", label: "All", kinds: [] },
  { id: "policy", label: "Policy", kinds: ["mpc", "mpr_report"] },
  { id: "prices", label: "Inflation", kinds: ["ccpi", "ncpi"] },
  { id: "activity", label: "Activity", kinds: ["gdp", "pmi", "external_sector", "remittances"] },
  { id: "auctions", label: "Auctions", kinds: ["tbill_auction", "tbond_auction"] },
];

function todayColombo(): string {
  return new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Colombo" });
}

function weekday(iso: string): string {
  const d = new Date(`${iso}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? "" : fmtDate(d, { weekday: "short", timeZone: "UTC" });
}

function daysUntil(iso: string, today: string): number {
  return Math.round((Date.parse(`${iso}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000);
}

function StatusChip({ status }: { status: CalendarStatus }) {
  return (
    <span className={cn("border px-1 py-px font-mono text-[8.5px] font-semibold uppercase tracking-wider", STATUS_STYLE[status])}>
      {tDynamic(`economics.cal.status.${status}`, STATUS_LABEL[status])}
    </span>
  );
}

function EventRow({ e, today }: { e: EconEvent; today: string }) {
  const d = daysUntil(e.date, today);
  const past = d < 0;
  return (
    <tr className={cn("align-top hover:bg-muted/30", past && "opacity-55")}>
      <td className="whitespace-nowrap px-2 py-1">
        <div className="font-semibold text-foreground">{shortDate(e.date)}</div>
        <div className="text-[9.5px] text-muted-foreground">
          {weekday(e.date)}
          {d === 0 ? ` · ${t("economics.cal.today")}` : d > 0 && d <= 14 ? ` · ${t("economics.cal.inDays", { count: d })}` : ""}
        </div>
      </td>
      <td className="px-2 py-1">
        <div className="flex flex-wrap items-center gap-1.5">
          {e.importance === "high" && <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-500" title={t("economics.cal.high")} />}
          <span className="font-semibold text-foreground">{e.title}</span>
        </div>
        {e.detail && <div className="text-[9.5px] text-muted-foreground">{e.detail}</div>}
      </td>
      <td className="whitespace-nowrap px-2 py-1 text-muted-foreground">{e.agency}</td>
      <td className="px-2 py-1" title={e.basis}>
        <div className="flex items-center gap-1">
          <StatusChip status={e.status} />
          {e.sourceUrl && (
            <a href={e.sourceUrl} target="_blank" rel="noreferrer" className="text-muted-foreground hover:text-foreground" title={t("economics.cal.source", { url: e.sourceUrl })}>
              <ExternalLink className="h-3 w-3" />
            </a>
          )}
        </div>
        <div className="max-w-[260px] truncate text-[9.5px] text-muted-foreground" title={e.basis}>
          {e.basis}
        </div>
      </td>
    </tr>
  );
}

/**
 * MA13: Sri Lanka economic calendar from the CBSL, DCS and PDMO published
 * schedules, with rule-based and estimated dates labelled, plus an .ics feed.
 */
export function EconomicCalendarPanel({ className }: { className?: string }) {
  const q = useQuery({ queryKey: ["econ-calendar"], queryFn: () => studiesApi.calendar(), staleTime: 15 * 60_000, refetchInterval: (query) => (query.state.data?.syncing || query.state.data?.note ? 30_000 : false) });
  const [group, setGroup] = useState("all");
  const [showPast, setShowPast] = useState(false);
  const [copied, setCopied] = useState(false);
  const today = todayColombo();
  const v = q.data;
  const events = useMemo(() => {
    const kinds = GROUPS.find((g) => g.id === group)?.kinds ?? [];
    return (v?.events ?? []).filter((e) => (kinds.length === 0 || kinds.includes(e.kind)) && (showPast || e.date >= today));
  }, [v, group, showPast, today]);
  const next = useMemo(() => (v?.events ?? []).filter((e) => e.date >= today && e.importance === "high").slice(0, 4), [v, today]);
  const icsURL = typeof window !== "undefined" ? `${window.location.origin}${CALENDAR_ICS_PATH}` : CALENDAR_ICS_PATH;
  const failing = (v?.sources ?? []).filter((s) => s.error);

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA13</Badge>
          <CardTitle>{t("economics.cal.title")}</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">CBSL · DCS · PDMO</span>
        </div>
        <div className="flex flex-wrap items-center gap-1 font-mono text-[10px]">
          {GROUPS.map((g) => (
            <button
              key={g.id}
              type="button"
              onClick={() => setGroup(g.id)}
              className={cn(
                "cursor-pointer border px-1.5 py-0.5 uppercase tracking-wider",
                group === g.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-border text-muted-foreground hover:text-foreground",
              )}
            >
              {tDynamic(`economics.cal.group.${g.id}`, g.label)}
            </button>
          ))}
          <button
            type="button"
            onClick={() => setShowPast((p) => !p)}
            className={cn("cursor-pointer border px-1.5 py-0.5 uppercase tracking-wider", showPast ? "border-primary/50 text-primary" : "border-border text-muted-foreground hover:text-foreground")}
          >
            {t("economics.cal.past")}
          </button>
          <a
            href={CALENDAR_ICS_PATH}
            onClick={(ev) => {
              if (!navigator.clipboard) return;
              ev.preventDefault();
              void navigator.clipboard.writeText(icsURL).then(() => {
                setCopied(true);
                window.setTimeout(() => setCopied(false), 2500);
              });
            }}
            className={cn(
              "inline-flex items-center gap-1 border px-1.5 py-0.5 uppercase tracking-wider",
              copied ? "border-emerald-500/50 text-emerald-600 dark:text-emerald-400" : "border-border text-muted-foreground hover:text-foreground",
            )}
            title={t("economics.cal.icsTitle", { url: icsURL })}
          >
            <CalendarPlus className="h-3 w-3" /> {copied ? t("economics.cal.copied") : t("economics.cal.ics")}
          </a>
        </div>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!!v && v.events.length === 0} emptyText={v?.note || t("economics.cal.noDates")} rows={8}>
        {next.length > 0 && (
          <div className="grid grid-cols-2 gap-1.5 border-b border-border p-2 @2xl:grid-cols-4">
            {next.map((e) => (
              <div key={`${e.source}-${e.id}`} className="min-w-0 border border-border/60 bg-background/60 px-2 py-1.5" title={e.basis}>
                <div className="flex items-center justify-between gap-1">
                  <span className="truncate font-mono text-[9px] uppercase tracking-wider text-muted-foreground">{v?.kindLabels[e.kind] ?? e.kind}</span>
                  <StatusChip status={e.status} />
                </div>
                <div className="font-mono text-[13px] font-bold tabular">{shortDate(e.date)}</div>
                <div className="truncate font-mono text-[9.5px] text-muted-foreground">
                  {weekday(e.date)} · {daysUntil(e.date, today) === 0 ? t("economics.cal.today") : t("economics.cal.inDays", { count: daysUntil(e.date, today) })}
                  {e.refPeriod ? ` · ${e.refPeriod}` : ""}
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="max-h-[420px] min-h-0 flex-1 overflow-auto">
          <table className="w-full text-left font-mono text-[10.5px] tabular">
            <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5">{t("economics.cal.date")}</th>
                <th className="px-2 py-1.5">{t("economics.cal.release")}</th>
                <th className="px-2 py-1.5">{t("economics.cal.agency")}</th>
                <th className="px-2 py-1.5">{t("economics.cal.basis")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {events.map((e) => (
                <EventRow key={`${e.source}-${e.id}`} e={e} today={today} />
              ))}
              {events.length === 0 && (
                <tr>
                  <td colSpan={4} className="px-2 py-3 text-center text-muted-foreground">
                    {t("economics.cal.noReleases")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <Basis
          lines={[
            v ? `${v.coverage} between ${shortDate(v.from)} and ${shortDate(v.to)}.` : undefined,
            v ? `Official: ${v.statusNotes.official} Rule: ${v.statusNotes.rule} Estimated: ${v.statusNotes.estimated}` : undefined,
            failing.length > 0 ? t("economics.cal.failed", { sources: failing.map((s) => s.source).join(", ") }) : undefined,
            v?.note,
          ]}
        />
      </PanelState>
    </Card>
  );
}
