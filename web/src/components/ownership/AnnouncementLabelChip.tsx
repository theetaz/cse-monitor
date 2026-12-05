import type { AnnouncementLabel, Sentiment } from "@/lib/ownership";
import { t } from "@/lib/i18n";

const SENTIMENT_CLASS: Record<Sentiment, string> = {
  positive: "border-emerald-500/35 bg-emerald-500/12 text-emerald-600 dark:text-emerald-400",
  negative: "border-rose-500/35 bg-rose-500/12 text-rose-600 dark:text-rose-400",
  neutral: "border-border bg-muted text-muted-foreground",
};

const SENTIMENT_MARK: Record<Sentiment, string> = {
  positive: "▲",
  negative: "▼",
  neutral: "•",
};

export function sentimentOf(label?: Partial<AnnouncementLabel>): Sentiment {
  const s = label?.sentiment;
  return s === "positive" || s === "negative" ? s : "neutral";
}

/**
 * Event-type chip for an announcement. The colour is a heuristic reading of the event type
 * (how such events are usually read), never a signal; the rule is shown on hover.
 */
export function AnnouncementLabelChip({
  label,
  fallback,
  className = "",
}: {
  label?: AnnouncementLabel;
  fallback?: string;
  className?: string;
}) {
  const sentiment = sentimentOf(label);
  const text = label?.event || fallback || t("ownership.chip.other");
  const title = label
    ? t("ownership.chip.title", { event: label.event, sentiment: label.sentiment, rule: label.rule })
    : t("ownership.chip.noLabel");
  return (
    <span
      title={title}
      className={`inline-flex cursor-help items-center gap-1 border px-1.5 py-0.5 font-mono text-[9px] font-semibold ${SENTIMENT_CLASS[sentiment]} ${className}`}
    >
      <span aria-hidden>{SENTIMENT_MARK[sentiment]}</span>
      {text}
    </span>
  );
}
