import type { ReactNode } from "react";
import { AlertTriangle } from "lucide-react";
import { fmtCompact, fmtNum } from "@/lib/format";
import { Skeleton } from "@/components/ui/skeleton";
import { t } from "@/lib/i18n";

export type MetricUnit = "lkr" | "ps" | "pct" | "x";

export interface MetricDef {
  key: string;
  label: string;
  unit: MetricUnit;
  strong?: boolean;
}

/** Formats a value for its unit; null/undefined shows "n/a". */
export function fmtValue(v: number | null | undefined, unit: MetricUnit | string, dec?: number): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "n/a";
  switch (unit) {
    case "lkr":
    case "LKR M":
      return fmtCompact(v);
    case "ps":
    case "LKR":
      return fmtNum(v, dec ?? 2);
    case "pct":
    case "%":
      return `${fmtNum(v, dec ?? 2)}%`;
    case "x":
      return `${fmtNum(v, dec ?? 2)}x`;
    case "days":
      return `${fmtNum(v, dec ?? 0)}d`;
    case "pp":
      return `${fmtNum(v, dec ?? 2)} pp`;
    case "years":
      return `${fmtNum(v, 0)} yr`;
    case "count":
      return fmtNum(v, 0);
    default:
      return fmtNum(v, dec ?? 2);
  }
}

export function fmtChange(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return "n/a";
  return `${v > 0 ? "+" : ""}${fmtNum(v, 1)}%`;
}

export function changeTone(v: number | null | undefined): string {
  if (v === null || v === undefined || v === 0 || Number.isNaN(v)) return "text-muted-foreground";
  return v > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400";
}

export function SegmentedControl<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T;
  options: { id: T; label: string; title?: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <div className="inline-flex flex-wrap border border-border bg-background">
      {options.map((o) => (
        <button
          key={o.id}
          type="button"
          title={o.title}
          onClick={() => onChange(o.id)}
          className={`cursor-pointer px-2 py-0.5 font-mono text-[10px] ${
            value === o.id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Panel({
  title,
  right,
  children,
  className = "",
}: {
  title: ReactNode;
  right?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={`flex min-w-0 flex-col border border-border bg-background/60 ${className}`}>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-2.5 py-1.5">
        <span className="font-mono text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">{title}</span>
        {right}
      </div>
      <div className="min-w-0 flex-1 p-2.5">{children}</div>
    </div>
  );
}

export function Notes({ notes }: { notes?: (string | undefined)[] }) {
  const list = (notes ?? []).filter(Boolean) as string[];
  if (list.length === 0) return null;
  return (
    <ul className="space-y-0.5 font-mono text-[10px] text-muted-foreground">
      {list.map((n) => (
        <li key={n} className="flex gap-1.5">
          <span className="text-amber-500">›</span>
          <span>{n}</span>
        </li>
      ))}
    </ul>
  );
}

export function LoadingBlock() {
  return (
    <div className="space-y-2">
      <Skeleton className="h-5 w-72" />
      <Skeleton className="h-40 w-full" />
      <div className="grid grid-cols-1 gap-2 xl:grid-cols-2">
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-28 w-full" />
      </div>
    </div>
  );
}

export function ErrorBlock({ error, what }: { error: unknown; what: string }) {
  const msg = error instanceof Error ? error.message : String(error);
  return (
    <div className="flex items-start gap-2 border border-rose-500/40 bg-rose-500/10 px-3 py-2 font-mono text-[11px] text-rose-600 dark:text-rose-400">
      <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
      <span>{t("financials.sh.loadError", { what: what, msg: msg })}</span>
    </div>
  );
}

export function EmptyBlock({ children }: { children: ReactNode }) {
  return (
    <div className="border border-dashed border-border px-3 py-6 text-center font-mono text-[11px] text-muted-foreground">
      {children}
    </div>
  );
}

/** "n/a" with the reason on hover, shown in muted text. */
export function NA({ reason }: { reason?: string }) {
  return (
    <span className="cursor-help text-muted-foreground/70" title={reason || t("financials.sh.na")}>
      n/a
    </span>
  );
}

export const tooltipStyle = {
  backgroundColor: "var(--card)",
  borderColor: "var(--border)",
  fontSize: "10.5px",
  fontFamily: "var(--font-mono)",
};
