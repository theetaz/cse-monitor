import type { ReactNode } from "react";
import { AlertTriangle } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { NA } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { currentLocale } from "@/lib/i18n";

/** Recharts tooltip style shared by the internals charts. */
export const tooltipStyle = {
  background: "var(--popover)",
  border: "1px solid var(--border)",
  borderRadius: "2px",
  fontSize: "10.5px",
  fontFamily: "var(--font-mono)",
} as const;

export const axisTick = { fontSize: 9.5, fill: "currentColor", opacity: 0.65 } as const;

export function isNum(v: number | null | undefined): v is number {
  return typeof v === "number" && Number.isFinite(v);
}

/** Number with fixed decimals, or n/a. */
export function num(v: number | null | undefined, dec = 2, suffix = ""): string {
  if (!isNum(v)) return NA;
  return `${v.toLocaleString("en-US", { minimumFractionDigits: dec, maximumFractionDigits: dec })}${suffix}`;
}

/** Signed number with fixed decimals, or n/a. */
export function signed(v: number | null | undefined, dec = 2, suffix = ""): string {
  if (!isNum(v)) return NA;
  return `${v > 0 ? "+" : ""}${num(v, dec)}${suffix}`;
}

/** LKR amount in compact form (K, M, B, T), or n/a. */
export function lkr(v: number | null | undefined, prefix = true): string {
  if (!isNum(v)) return NA;
  const a = Math.abs(v);
  const s =
    a >= 1e12 ? `${(v / 1e12).toFixed(2)}T` : a >= 1e9 ? `${(v / 1e9).toFixed(2)}B` : a >= 1e6 ? `${(v / 1e6).toFixed(1)}M` : a >= 1e3 ? `${(v / 1e3).toFixed(0)}K` : v.toFixed(0);
  return prefix ? `LKR ${s}` : s;
}

export function toneOf(v: number | null | undefined): string {
  if (!isNum(v) || v === 0) return "text-muted-foreground";
  return v > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400";
}

/** "04 Dec" style date label for chart axes. */
export function dayLabel(iso: string): string {
  const d = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(currentLocale(), { day: "2-digit", month: "short", timeZone: "UTC" });
}

/** Small labelled value tile used across the internals panels. */
export function Stat({
  label,
  value,
  sub,
  tone,
  title,
}: {
  label: string;
  value: ReactNode;
  sub?: ReactNode;
  tone?: string;
  title?: string;
}) {
  return (
    <div className="min-w-0 border border-border/60 bg-background/60 px-2 py-1.5" title={title}>
      <div className="truncate font-mono text-[9px] uppercase tracking-wider text-muted-foreground">{label}</div>
      <div className={cn("truncate font-mono text-[13px] font-bold tabular", tone)}>{value}</div>
      {sub !== undefined && <div className="truncate font-mono text-[9.5px] text-muted-foreground tabular">{sub}</div>}
    </div>
  );
}

/** Loading, error and empty states for a panel body. */
export function PanelState({
  loading,
  error,
  empty,
  emptyText,
  rows = 4,
  children,
}: {
  loading: boolean;
  error?: unknown;
  empty?: boolean;
  emptyText?: string;
  rows?: number;
  children: ReactNode;
}) {
  if (loading) {
    return (
      <div className="space-y-1.5 p-2.5">
        {Array.from({ length: rows }).map((_, i) => (
          <Skeleton key={i} className="h-7 w-full" />
        ))}
      </div>
    );
  }
  if (error) {
    return (
      <div className="flex items-start gap-2 p-3 text-xs text-muted-foreground">
        <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-500" />
        <span>Could not load: {error instanceof Error ? error.message : String(error)}</span>
      </div>
    );
  }
  if (empty) {
    return (
      <div className="flex items-start gap-2 p-3 text-xs text-muted-foreground">
        <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
        <span>{emptyText || "No data stored yet."}</span>
      </div>
    );
  }
  return <>{children}</>;
}

/** Footnote listing how values are computed. */
export function Basis({ lines, className }: { lines: (string | undefined)[]; className?: string }) {
  const items = lines.filter(Boolean) as string[];
  if (items.length === 0) return null;
  return (
    <div className={cn("border-t border-border px-2.5 py-1.5 text-[10px] leading-snug text-muted-foreground", className)}>
      {items.map((l, i) => (
        <p key={i}>{l}</p>
      ))}
    </div>
  );
}

export function HeuristicBadge() {
  return (
    <span
      className="border border-amber-500/50 bg-amber-500/10 px-1 py-px font-mono text-[9px] font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400"
      title="Heuristic: a rule-of-thumb reading of recent market data, not a forecast or advice."
    >
      Heuristic
    </span>
  );
}
