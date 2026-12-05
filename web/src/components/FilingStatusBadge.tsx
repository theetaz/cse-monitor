import type { FilingStatus, QuarterlyFinancial } from "@/lib/api";
import { t } from "@/lib/i18n";

const LABELS: Record<FilingStatus, { text: string; cls: string }> = {
  ok: { get text() { return t("shell.filing.ok"); }, cls: "border-emerald-500/40 text-emerald-600 dark:text-emerald-400" },
  needs_review: { get text() { return t("shell.filing.review"); }, cls: "border-amber-500/50 text-amber-600 dark:text-amber-400" },
  rejected: { get text() { return t("shell.filing.rejected"); }, cls: "border-rose-500/50 text-rose-600 dark:text-rose-400" },
  unsupported: { get text() { return t("shell.filing.unsupported"); }, cls: "border-border text-muted-foreground" },
  no_text: { get text() { return t("shell.filing.scanned"); }, cls: "border-border text-muted-foreground" },
  failed: { get text() { return t("shell.filing.failed"); }, cls: "border-rose-500/50 text-rose-600 dark:text-rose-400" },
  missing: { get text() { return t("shell.filing.missing"); }, cls: "border-border text-muted-foreground" },
};

/** True when a parsed filing has values that may be shown (verified or flagged for review). */
export function isUsableFiling(f: Pick<QuarterlyFinancial, "status">): boolean {
  return !f.status || f.status === "ok" || f.status === "needs_review";
}

/** Short label for the period a row covers, e.g. "3M to 2026-09-30 · group". */
export function filingPeriodLabel(f: QuarterlyFinancial): string {
  if (!f.periodEnd) return f.filingDate || f.uploadedDate;
  const len = f.months ? t("shell.filing.monthsTo", { months: f.months }) : "";
  return `${len}${f.periodEnd}${f.entity ? ` · ${f.entity}` : ""}`;
}

export function FilingStatusBadge({ status, reason }: { status?: FilingStatus; reason?: string }) {
  if (!status) return null;
  const l = LABELS[status] ?? LABELS.unsupported;
  return (
    <span
      title={reason || undefined}
      className={`inline-block border px-1 font-mono text-[8.5px] font-semibold tracking-wider ${l.cls}`}
    >
      {l.text}
    </span>
  );
}
