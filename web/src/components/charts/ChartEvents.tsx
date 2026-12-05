import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ExternalLink, X } from "lucide-react";
import { api } from "@/lib/api";
import type { ChartEvent } from "@/lib/api/charts";
import { EVENT_STYLE } from "./chartUtils";
import { t } from "@/lib/i18n";

export function EventKindBadge({ kind }: { kind: string }) {
  const st = EVENT_STYLE[kind];
  return (
    <span
      className="inline-block shrink-0 border px-1 py-px font-mono text-[9.5px] font-semibold uppercase"
      style={{ borderColor: st?.color ?? "#94a3b8", color: st?.color ?? "#94a3b8" }}
    >
      {st?.label ?? kind}
    </span>
  );
}

/** Details of one or more events on a bar, with links to the source filing. */
export function EventCard({ events, pinned, onClose }: { events: ChartEvent[]; pinned: boolean; onClose?: () => void }) {
  return (
    <div className="w-[300px] border border-border bg-card/95 font-mono text-[11px] shadow-lg backdrop-blur">
      <div className="flex items-center justify-between border-b border-border px-2 py-1 text-[10px] uppercase tracking-wider text-muted-foreground">
        <span>{events[0]?.date} · {events.length} event{events.length === 1 ? "" : "s"}</span>
        {pinned ? (
          <button type="button" onClick={onClose} className="hover:text-foreground" title={t("common.close")}>
            <X className="h-3 w-3" />
          </button>
        ) : (
          <span className="normal-case tracking-normal">{t("chart.ev.clickPin")}</span>
        )}
      </div>
      <div className="max-h-[320px] divide-y divide-border/60 overflow-auto">
        {events.map((ev) => (
          <EventDetail key={ev.id} ev={ev} interactive={pinned} />
        ))}
      </div>
    </div>
  );
}

function EventDetail({ ev, interactive }: { ev: ChartEvent; interactive: boolean }) {
  const [open, setOpen] = useState(false);
  const detail = useQuery({
    queryKey: ["announcement", ev.announcementId],
    queryFn: () => api.announcementDetail(ev.announcementId as number),
    enabled: open && !!ev.announcementId,
    staleTime: 30 * 60_000,
  });
  return (
    <div className="space-y-1 px-2 py-1.5">
      <div className="flex items-start gap-1.5">
        <EventKindBadge kind={ev.kind} />
        <span className="font-sans text-[11.5px] font-semibold leading-tight text-foreground">{ev.title}</span>
      </div>
      {ev.fields && ev.fields.length > 0 && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-2 gap-y-0.5 text-[10.5px]">
          {ev.fields.map((f) => (
            <div key={f.label} className="contents">
              <dt className="text-muted-foreground">{f.label}</dt>
              <dd className="text-foreground">{f.value}</dd>
            </div>
          ))}
        </dl>
      )}
      <div className="flex flex-wrap items-center gap-2 text-[10px] text-muted-foreground">
        <span>source: {ev.source}</span>
        {interactive && ev.announcementId ? (
          <button type="button" className="text-sky-500 hover:underline" onClick={() => setOpen((o) => !o)}>
            {open ? t("chart.ev.hideAnn") : t("chart.ev.viewAnn")}
          </button>
        ) : null}
        {interactive && ev.url ? (
          <a href={ev.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-0.5 text-sky-500 hover:underline">{t("portfolio.ev.openFiling")}{" "}<ExternalLink className="h-2.5 w-2.5" />
          </a>
        ) : null}
      </div>
      {open && (
        <div className="border-l-2 border-sky-500/40 pl-2 text-[10.5px]">
          {detail.isLoading ? (
            <span className="text-muted-foreground">{t("chart.ev.loadingAnn")}</span>
          ) : detail.isError ? (
            <span className="text-rose-500">{t("chart.ev.annError")}</span>
          ) : detail.data ? (
            <div className="space-y-0.5">
              <div className="text-muted-foreground">
                {detail.data.type} · {detail.data.date}
              </div>
              {detail.data.remarks ? (
                <p className="whitespace-pre-wrap font-sans text-[11px] text-foreground">{detail.data.remarks}</p>
              ) : (
                <span className="text-muted-foreground">{t("chart.ev.noRemarks")}</span>
              )}
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}

/** Compact list of the events inside the chart's date range. */
export function ChartEventList({
  events,
  loading,
  error,
  notes,
  onSelect,
}: {
  events: ChartEvent[];
  loading: boolean;
  error: boolean;
  notes?: string[];
  onSelect: (ev: ChartEvent) => void;
}) {
  const sorted = [...events].sort((a, b) => b.date.localeCompare(a.date));
  return (
    <div className="border border-border bg-background/50">
      <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 font-mono text-[10.5px] font-semibold uppercase tracking-wider">
        <span>{t("chart.ev.inRange", { count: events.length })}</span>
        <span className="font-normal normal-case tracking-normal text-muted-foreground">{t("chart.ev.fromCse")}</span>
      </div>
      {loading ? (
        <div className="px-3 py-3 font-mono text-xs text-muted-foreground">{t("chart.ev.loading")}</div>
      ) : error ? (
        <div className="px-3 py-3 font-mono text-xs text-rose-500">{t("chart.ev.error")}</div>
      ) : sorted.length === 0 ? (
        <div className="px-3 py-3 font-mono text-xs text-muted-foreground">{t("chart.ev.none")}</div>
      ) : (
        <div className="max-h-[260px] divide-y divide-border/50 overflow-auto">
          {sorted.map((ev) => (
            <button
              key={ev.id}
              type="button"
              onClick={() => onSelect(ev)}
              className="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-muted/40"
            >
              <span className="w-[74px] shrink-0 font-mono text-[10.5px] text-muted-foreground">{ev.date}</span>
              <EventKindBadge kind={ev.kind} />
              <span className="truncate text-[11.5px] text-foreground">{ev.title}</span>
            </button>
          ))}
        </div>
      )}
      {notes && notes.length > 0 && (
        <div className="border-t border-border px-3 py-1 font-mono text-[10px] text-muted-foreground">{notes.join(" ")}</div>
      )}
    </div>
  );
}
