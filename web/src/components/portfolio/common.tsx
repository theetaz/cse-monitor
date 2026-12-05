import type { ReactNode } from "react";
import type { QueryClient } from "@tanstack/react-query";
import { Card } from "@/components/ui/card";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Query keys of one portfolio's data share this prefix. */
export const bookKey = (id: number, part: string, ...rest: unknown[]) => ["portfolio-book", id, part, ...rest];

export function invalidateBooks(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: ["portfolio-book"] });
  void qc.invalidateQueries({ queryKey: ["portfolios"] });
  void qc.invalidateQueries({ queryKey: ["portfolio"] });
  void qc.invalidateQueries({ queryKey: ["portfolio-history"] });
}

export const short = (sym: string) => sym.replace(/\.N0000$/, "");

export const lkr = (v: number | null | undefined, dec = 0) =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : `LKR ${fmtNum(v, dec)}`;

export const pctOrNA = (v: number | null | undefined) =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : `${v > 0 ? "+" : ""}${fmtNum(v, 2)}%`;

export function Kpi({
  label,
  value,
  sub,
  tone,
  className,
}: {
  label: string;
  value: ReactNode;
  sub?: ReactNode;
  tone?: string;
  className?: string;
}) {
  return (
    <Card className={cn("p-2.5", className)}>
      <div className="font-mono text-[10px] uppercase text-muted-foreground">{label}</div>
      <div className={cn("mt-0.5 tabular text-lg font-bold leading-tight", tone)}>{value}</div>
      {sub && <div className="mt-0.5 font-mono text-[10.5px] text-muted-foreground">{sub}</div>}
    </Card>
  );
}

export function Basis({ children }: { children: ReactNode }) {
  return <div className="border-t border-border px-2.5 py-1.5 font-mono text-[10px] leading-relaxed text-muted-foreground">{children}</div>;
}

export function EmptyState({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div
      className={cn(
        "flex min-h-[120px] items-center justify-center border border-dashed border-border p-4 text-center font-mono text-xs text-muted-foreground",
        className
      )}
    >
      {children}
    </div>
  );
}

export function ErrorLine({ error }: { error: unknown }) {
  if (!error) return null;
  return <p className="font-mono text-[10.5px] text-rose-500">{(error as Error).message}</p>;
}

export const fieldLabel = "mb-1 block font-mono text-[10px] uppercase text-muted-foreground";
export const selectClass =
  "h-7 w-full rounded-[2px] border border-input bg-background px-2 text-xs text-foreground outline-none focus:border-primary";
