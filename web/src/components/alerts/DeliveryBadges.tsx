import { CHANNEL_LABEL, highlightParts, type DeliveryRecord, type MatchSpan } from "@/lib/api/channels";
import type { AlertEventRecord } from "@/lib/api/alerts";
import { cn } from "@/lib/utils";
import { t, currentLocale } from "@/lib/i18n";

const STATUS_CLS: Record<DeliveryRecord["status"], string> = {
  delivered: "border-emerald-500/35 text-emerald-700 dark:text-emerald-400",
  pending: "border-amber-500/40 text-amber-700 dark:text-amber-400",
  sending: "border-amber-500/40 text-amber-700 dark:text-amber-400",
  failed: "border-rose-500/40 text-rose-600 dark:text-rose-400",
  skipped: "border-border text-muted-foreground",
};

const STATUS_WORD: Record<DeliveryRecord["status"], string> = {
  get delivered() { return t("alerts.db.st.delivered"); },
  get pending() { return t("alerts.db.st.pending"); },
  get sending() { return t("alerts.db.st.sending"); },
  get failed() { return t("alerts.db.st.failed"); },
  get skipped() { return t("alerts.db.st.skipped"); },
};

function describe(d: DeliveryRecord): string {
  const parts = [`${CHANNEL_LABEL[d.channel] ?? d.channel}: ${STATUS_WORD[d.status] ?? d.status}`];
  if (d.attempts) parts.push(t("alerts.db.attempts", { count: d.attempts }));
  if (d.detail) parts.push(d.detail);
  if (d.lastError) parts.push(t("alerts.db.error", { lastError: d.lastError }));
  if (d.nextAttemptAt && d.status === "pending") parts.push(t("alerts.db.nextTry", { time: new Date(d.nextAttemptAt).toLocaleTimeString(currentLocale()) }));
  return parts.join(" · ");
}

/** External delivery status chips for one notification. */
export function DeliveryBadges({ deliveries }: { deliveries?: DeliveryRecord[] }) {
  if (!deliveries?.length) return null;
  return (
    <span className="inline-flex flex-wrap gap-0.5">
      {deliveries.map((d) => (
        <span
          key={d.id}
          title={describe(d)}
          className={cn("rounded-[2px] border px-1 font-mono text-[9px] uppercase leading-[14px] tracking-wide", STATUS_CLS[d.status])}
        >
          {CHANNEL_LABEL[d.channel] ?? d.channel} {STATUS_WORD[d.status]}
        </span>
      ))}
    </span>
  );
}

/** Highlighted text (match spans in UTF-16 offsets). */
export function Highlighted({ text, spans, field = "title" }: { text: string; spans: MatchSpan[]; field?: "title" | "summary" }) {
  return (
    <>
      {highlightParts(text, spans, field).map((p, i) =>
        p.hit ? (
          <mark key={i} title={t("alerts.db.matched", { hit: p.hit })} className="rounded-[2px] bg-primary/25 px-[1px] text-foreground">
            {p.text}
          </mark>
        ) : (
          <span key={i}>{p.text}</span>
        )
      )}
    </>
  );
}

/** Spans stored on a keyword-monitor notification (they index the item title, which starts the message). */
export function monitorSpans(ev: AlertEventRecord): MatchSpan[] | null {
  if (ev.source !== "monitor") return null;
  const spans = ev.data?.spans;
  return Array.isArray(spans) ? (spans as MatchSpan[]) : null;
}
