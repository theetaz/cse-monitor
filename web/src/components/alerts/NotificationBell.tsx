import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, CheckCheck, FileText } from "lucide-react";
import { Button } from "@/components/ui/button";
import { alertKeys, alertsApi, eventLabel, type AlertEventRecord } from "@/lib/api/alerts";
import { openAppLink } from "@/lib/pwa";
import { DeliveryBadges, Highlighted, monitorSpans } from "./DeliveryBadges";
import { cn } from "@/lib/utils";
import { t, currentLocale } from "@/lib/i18n";
import { notificationTitle } from "@/lib/i18n/serverLabels";

export function timeAgo(iso: string | undefined): string {
  if (!iso) return "";
  const ms = new Date(iso).getTime();
  if (!Number.isFinite(ms)) return "";
  const s = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return t("common.justNow");
  const m = Math.round(s / 60);
  if (m < 60) return t("alerts.nb.mAgo", { m });
  const h = Math.round(m / 60);
  if (h < 48) return t("alerts.nb.hAgo", { h });
  return new Date(iso).toLocaleDateString(currentLocale(), { day: "2-digit", month: "short" });
}

export function pdfUrlOf(ev: AlertEventRecord): string | undefined {
  const u = ev.data?.pdfUrl;
  return typeof u === "string" && u.startsWith("https://") ? u : undefined;
}

/** One row of the notification list (bell dropdown and the Alerts desk). */
export function NotificationRow({
  ev,
  onOpen,
  onRead,
}: {
  ev: AlertEventRecord;
  onOpen?: (ev: AlertEventRecord) => void;
  onRead?: (ev: AlertEventRecord) => void;
}) {
  const unread = !ev.readAt;
  const pdf = pdfUrlOf(ev);
  return (
    <li className={cn("group flex gap-2 px-2.5 py-1.5", unread && "bg-primary/[0.06]")}>
      <span className={cn("mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full", unread ? "bg-primary" : "bg-transparent")} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
          <span
            className={cn(
              ev.source === "topic" ? "text-sky-600 dark:text-sky-400" : ev.source === "monitor" ? "text-violet-600 dark:text-violet-400" : "text-amber-600 dark:text-amber-400"
            )}
          >
            {eventLabel(ev)}
          </span>
          {ev.symbol && <span className="truncate">{ev.symbol}</span>}
          <span className="ml-auto shrink-0 normal-case tracking-normal">{timeAgo(ev.createdAt)}</span>
        </div>
        <button
          type="button"
          onClick={() => {
            onOpen?.(ev);
            if (ev.link) openAppLink(ev.link);
          }}
          className="block w-full text-left text-[11.5px] font-semibold text-foreground hover:text-primary"
        >
          {notificationTitle(ev)}
        </button>
        {ev.message && ev.message !== ev.title && (
          <p className="break-words text-[11px] text-muted-foreground">
            {monitorSpans(ev) ? <Highlighted text={ev.message} spans={monitorSpans(ev) ?? []} /> : ev.message}
          </p>
        )}
        <DeliveryBadges deliveries={ev.deliveries} />
        <div className="mt-0.5 flex items-center gap-2 text-[10px]">
          {pdf && (
            <a href={pdf} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-0.5 text-sky-600 hover:underline dark:text-sky-400">
              <FileText className="h-3 w-3" /> PDF
            </a>
          )}
          {ev.note && <span className="truncate text-muted-foreground">{t("alerts.nb.note", { note: ev.note })}</span>}
          {unread && onRead && (
            <button
              type="button"
              onClick={() => onRead(ev)}
              className="ml-auto text-muted-foreground opacity-0 hover:text-foreground focus:opacity-100 group-hover:opacity-100 max-md:opacity-100"
            >
              {t("alerts.bell.markRead")}
            </button>
          )}
        </div>
      </div>
    </li>
  );
}

/** Mark-read mutation shared by the bell and the Alerts desk. */
export function useMarkRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (ids: number[] | "all") => alertsApi.markRead(ids),
    onSuccess: () => qc.invalidateQueries({ queryKey: alertKeys.notifications }),
  });
}

/** Top-bar bell: unread count, the latest notifications and a link to the Alerts desk. */
export function NotificationBell({ onOpenAlerts }: { onOpenAlerts: () => void }) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const unread = useQuery({
    queryKey: alertKeys.unread,
    queryFn: alertsApi.unread,
    refetchInterval: 120_000,
    staleTime: 30_000,
  });
  const list = useQuery({
    queryKey: [...alertKeys.notifications, "bell"],
    queryFn: () => alertsApi.notifications({ limit: 12 }),
    enabled: open,
    staleTime: 10_000,
  });
  const markRead = useMarkRead();

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("pointerdown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const count = unread.data?.unread ?? 0;
  const events = list.data?.events ?? [];

  return (
    <div ref={root} className="relative">
      <Button
        variant="outline"
        size="xs"
        onClick={() => setOpen((o) => !o)}
        className={cn("relative h-5 w-6 rounded-[2px] p-0", count > 0 && "border-primary/60 text-primary")}
        aria-label={count > 0 ? t("alerts.nb.aria", { count: count }) : t("alerts.bell.title")}
        aria-expanded={open}
        title={t("alerts.bell.title")}
        data-tour="bell"
      >
        <Bell className="h-3 w-3" />
        {count > 0 && (
          <span className="absolute -right-1.5 -top-1.5 min-w-[14px] rounded-full bg-primary px-[3px] text-center font-mono text-[8.5px] font-bold leading-[14px] text-primary-foreground">
            {count > 99 ? "99+" : count}
          </span>
        )}
      </Button>
      {open && (
        <div className="terminal-modal fixed inset-x-2 top-9 z-[70] border border-border bg-popover shadow-xl sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-1 sm:w-[360px]">
          <div className="flex items-center justify-between border-b border-border px-2.5 py-1.5">
            <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
              {t("alerts.bell.title")} {count > 0 && <span className="text-primary">{t("alerts.bell.unread", { count })}</span>}
            </span>
            <button
              type="button"
              disabled={count === 0 || markRead.isPending}
              onClick={() => markRead.mutate("all")}
              className="inline-flex items-center gap-1 text-[10.5px] text-muted-foreground enabled:hover:text-foreground disabled:opacity-40"
            >
              <CheckCheck className="h-3 w-3" /> {t("alerts.bell.markAll")}
            </button>
          </div>
          <div className="max-h-[min(60vh,420px)] overflow-y-auto">
            {list.isLoading ? (
              <p className="px-3 py-4 text-[11px] text-muted-foreground">{t("alerts.loading")}</p>
            ) : list.isError ? (
              <p className="px-3 py-4 text-[11px] text-rose-500">{t("alerts.nb.loadError", { message: (list.error as Error).message })}</p>
            ) : events.length === 0 ? (
              <p className="px-3 py-4 text-[11px] text-muted-foreground">
                {t("alerts.bell.empty")}
              </p>
            ) : (
              <ul className="divide-y divide-border/50">
                {events.map((ev) => (
                  <NotificationRow
                    key={ev.id}
                    ev={ev}
                    onOpen={(e) => {
                      if (!e.readAt) markRead.mutate([e.id]);
                      if (e.link) setOpen(false);
                    }}
                    onRead={(e) => markRead.mutate([e.id])}
                  />
                ))}
              </ul>
            )}
          </div>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              onOpenAlerts();
            }}
            className="block w-full border-t border-border px-2.5 py-1.5 text-left font-mono text-[10.5px] uppercase tracking-wider text-primary hover:bg-accent"
          >{t("alerts.nb.openDesk")}</button>
        </div>
      )}
    </div>
  );
}
