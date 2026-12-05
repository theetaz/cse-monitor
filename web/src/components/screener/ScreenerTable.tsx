import { ArrowDown, ArrowUp, ExternalLink, Star } from "lucide-react";
import type { ScreenerRow } from "@/lib/api/screener";
import { TickerLink } from "@/components/TickerLink";
import { cn } from "@/lib/utils";
import { MetricInfo } from "@/components/help/MetricInfo";
import { useT } from "@/lib/i18n";
import { columnLabel, columnTitle, type ScreenerColumn } from "./columns";

interface ScreenerTableProps {
  rows: ScreenerRow[];
  columns: ScreenerColumn[];
  sort: string;
  dir: "asc" | "desc";
  onSort: (key: string) => void;
  onOpen: (symbol: string) => void;
  isWatched: (symbol: string) => boolean;
  onToggleWatch: (symbol: string) => void;
  /** Shown as a column header count, e.g. "P/E 215/288". */
  coverage?: Record<string, number>;
  total?: number;
}

export function ScreenerTable({
  rows,
  columns,
  sort,
  dir,
  onSort,
  onOpen,
  isWatched,
  onToggleWatch,
  coverage,
  total,
}: ScreenerTableProps) {
  const t = useT();
  const header = (label: string, key: string | undefined, align: "left" | "right", title: string, id: string) => {
    const active = key !== undefined && key === sort;
    const cov = coverage?.[id];
    return (
      <th
        key={id}
        title={title}
        onClick={key ? () => onSort(key) : undefined}
        className={cn(
          "whitespace-nowrap px-2 py-1.5",
          align === "right" ? "text-right" : "text-left",
          key && "cursor-pointer select-none hover:text-foreground",
          active && "text-amber-600 dark:text-amber-400"
        )}
      >
        {label}
        <MetricInfo metric={id} className="ml-0.5 align-middle" />
        {active && (dir === "asc" ? <ArrowUp className="ml-0.5 inline h-2.5 w-2.5" /> : <ArrowDown className="ml-0.5 inline h-2.5 w-2.5" />)}
        {cov !== undefined && total && cov < total ? (
          <span className="ml-1 font-normal normal-case opacity-50">
            {cov}/{total}
          </span>
        ) : null}
      </th>
    );
  };

  return (
    <table className="w-full text-left font-mono text-[11px] tabular">
      <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
        <tr>
          <th className="w-6 px-1.5 py-1.5" aria-label={t("screener.table.watchlist")} />
          {header(t("screener.table.symbol"), "symbol", "left", t("screener.table.symbolTitle"), "symbol")}
          {columns.map((c) => header(columnLabel(c), c.sortKey, c.align ?? "right", columnTitle(c), c.id))}
          <th className="w-6 px-1.5 py-1.5" aria-label={t("screener.table.openProfile")} />
        </tr>
      </thead>
      <tbody className="divide-y divide-border/40">
        {rows.map((r) => {
          const watched = isWatched(r.symbol);
          return (
            <tr key={r.symbol} className="group transition-colors hover:bg-muted/40">
              <td className="px-1.5 py-1">
                <button
                  type="button"
                  onClick={() => onToggleWatch(r.symbol)}
                  title={watched ? t("screener.table.removeWatch") : t("screener.table.addWatch")}
                  className="text-muted-foreground hover:text-amber-500"
                >
                  <Star className={cn("h-3 w-3", watched && "fill-amber-500 text-amber-500")} />
                </button>
              </td>
              <td className="px-2 py-1">
                <div className="flex items-center gap-1">
                  <TickerLink symbol={r.symbol} onNavigate={onOpen} className="font-semibold text-foreground hover:text-amber-500">
                    {r.shortSymbol}
                  </TickerLink>
                  {r.shareClass && r.shareClass !== "N" && (
                    <span className="rounded-[2px] border border-border px-0.5 text-[8.5px] text-muted-foreground" title={r.symbol}>
                      {r.shareClass}
                    </span>
                  )}
                  {r.sl20 && (
                    <span className="rounded-[2px] border border-sky-500/40 px-0.5 text-[8.5px] text-sky-600 dark:text-sky-400" title={t("screener.table.sl20")}>
                      SL20
                    </span>
                  )}
                  {r.fundamentalsUnverified && (
                    <span className="text-[9px] text-amber-500" title={t("screener.table.inconsistent")}>
                      ⚠
                    </span>
                  )}
                </div>
                <div className="max-w-[170px] truncate font-sans text-[10px] text-muted-foreground" title={r.name}>
                  {r.name}
                </div>
                {r.missingFilterFields && r.missingFilterFields.length > 0 && (
                  <div className="font-sans text-[9px] text-amber-600 dark:text-amber-400">
                    n/a: {r.missingFilterFields.join(", ")}
                  </div>
                )}
              </td>
              {columns.map((c) => (
                <td key={c.id} className={cn("whitespace-nowrap px-2 py-1", (c.align ?? "right") === "right" ? "text-right" : "text-left")}>
                  {c.cell(r)}
                </td>
              ))}
              <td className="px-1.5 py-1">
                <button
                  type="button"
                  onClick={() => onOpen(r.symbol)}
                  title={t("screener.table.openProfile")}
                  className="text-muted-foreground opacity-40 hover:text-foreground group-hover:opacity-100"
                >
                  <ExternalLink className="h-3 w-3" />
                </button>
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
