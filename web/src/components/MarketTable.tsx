import { useMemo, useState } from "react";
import { MetricInfo } from "@/components/help/MetricInfo";
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type SortingState,
} from "@tanstack/react-table";
import { ArrowUpDown, Search, Star } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { TickerLink } from "@/components/TickerLink";
import { Skeleton } from "@/components/ui/skeleton";
import { useQuery } from "@tanstack/react-query";
import { dividendYieldTitle, type StockQuote } from "@/lib/api";
import { NA, coverageApi, countWith, shortDate } from "@/lib/coverage";
import { deltaBg, deltaTone, fmtCompact, fmtNum, fmtSign, rangePct } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { lkrSymbol } from "@/lib/format";
import type { ScreenerPreset } from "./FilterSidebar";
import { sameSector } from "@/lib/sectors";

function MiniSparkline({ data }: { data?: number[] }) {
  if (!data || data.length < 3) {
    return <span className="font-mono text-[10px] text-muted-foreground/50">{NA}</span>;
  }
  const min = Math.min(...data);
  const max = Math.max(...data);
  const span = max - min || 1;
  const w = 66;
  const h = 18;
  const pts = data
    .map((v, i) => {
      const x = (i / (data.length - 1)) * w;
      const y = h - 2 - ((v - min) / span) * (h - 4);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(" ");
  const isUp = data[data.length - 1] >= data[0];
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} className="inline-block align-middle">
      <polyline
        fill="none"
        stroke={isUp ? "#10b981" : "#f43f5e"}
        strokeWidth="1.4"
        points={pts}
      />
    </svg>
  );
}

interface MarketTableProps {
  stocks: StockQuote[];
  loading: boolean;
  preset: ScreenerPreset;
  activeSector?: string | null;
  onClearSector?: () => void;
  selectedSymbol: string;
  compact: boolean;
  isStarred: (sym: string) => boolean;
  onToggleStar: (sym: string) => void;
  onSelectStock: (sym: string) => void;
  onOpenProfile?: (sym: string) => void;
}

export function MarketTable({
  stocks,
  loading,
  preset,
  activeSector,
  onClearSector,
  selectedSymbol,
  compact,
  isStarred,
  onToggleStar,
  onSelectStock,
  onOpenProfile,
}: MarketTableProps) {
  const t = useT();
  const [search, setSearch] = useState("");
  const [sorting, setSorting] = useState<SortingState>([{ id: "turnover", desc: true }]);

  const coverageQuery = useQuery({
    queryKey: ["market-coverage"],
    queryFn: coverageApi.coverage,
    staleTime: 5 * 60_000,
  });
  const coverageNote = useMemo(() => {
    const m = new Map<string, string>();
    for (const f of coverageQuery.data?.fields || []) {
      const span =
        f.oldestAsOf && f.newestAsOf
          ? t("markets.table.coverageSpan", { from: shortDate(f.oldestAsOf), to: shortDate(f.newestAsOf) })
          : "";
      m.set(f.field, t("markets.table.coverage", { label: f.label, count: f.count, total: f.total, note: f.note || "" }) + span);
    }
    return m;
  }, [coverageQuery.data, t]);

  // Per-column coverage over the whole universe, e.g. "P/E 22/288".
  const cov = useMemo(
    () => ({
      total: stocks.length,
      pe: countWith(stocks, "pe"),
      pb: countWith(stocks, "pb"),
      dividendYield: countWith(stocks, "dividendYield"),
      rsi14: countWith(stocks, "rsi14"),
      return1Y: countWith(stocks, "return1Y"),
      sparkline: stocks.filter((s) => (s.sparkline90d?.length ?? 0) >= 3).length,
    }),
    [stocks]
  );

  const { filtered, excludedMissing, presetField } = useMemo(() => {
    let list = stocks;
    let excludedMissing = 0;
    let presetField = "";
    if (activeSector) {
      list = list.filter((s) => sameSector(s.sector, activeSector));
    } else if (preset === "watchlist") {
      list = list.filter((s) => isStarred(s.symbol));
    } else if (preset === "gainers") {
      list = list.filter((s) => s.pct > 0);
    } else if (preset === "losers") {
      list = list.filter((s) => s.pct < 0);
    } else if (preset === "crossings") {
      // Stocks with at least one negotiated crossing this session.
      list = list.filter((s) => s.crossingVolume > 0);
    } else if (preset === "dividend") {
      presetField = "DY";
      excludedMissing = list.filter((s) => s.dividendYield == null).length;
      list = list
        .filter((s) => (s.dividendYield ?? 0) > 0)
        .sort((a, b) => (b.dividendYield ?? 0) - (a.dividendYield ?? 0));
    } else if (preset === "best_pe") {
      presetField = "P/E";
      excludedMissing = list.filter((s) => s.pe == null).length;
      list = list
        .filter((s) => (s.pe ?? 0) > 0)
        .sort((a, b) => (a.pe ?? 999) - (b.pe ?? 999));
    } else if (preset === "best_pb") {
      presetField = "P/B";
      excludedMissing = list.filter((s) => s.pb == null).length;
      list = list
        .filter((s) => (s.pb ?? 0) > 0)
        .sort((a, b) => (a.pb ?? 999) - (b.pb ?? 999));
    }
    const q = search.trim().toLowerCase();
    if (q) {
      list = list.filter(
        (s) =>
          s.symbol.toLowerCase().includes(q) ||
          s.shortSymbol.toLowerCase().includes(q) ||
          s.name.toLowerCase().includes(q) ||
          (s.sector || "").toLowerCase().includes(q)
      );
    }
    return { filtered: list, excludedMissing, presetField };
  }, [stocks, preset, activeSector, search, isStarred]);

  const columns = useMemo<ColumnDef<StockQuote>[]>(
    () => [
      {
        id: "star",
        header: () => null,
        enableSorting: false,
        cell: ({ row }) => {
          const sym = row.original.symbol;
          const active = isStarred(sym);
          return (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onToggleStar(sym);
              }}
              aria-label={t("markets.table.toggleStar", { symbol: sym })}
              className="p-0.5 text-muted-foreground hover:text-amber-500 cursor-pointer"
            >
              <Star
                className={cn(
                  "h-3.5 w-3.5",
                  active && "fill-amber-500 text-amber-500"
                )}
              />
            </button>
          );
        },
      },
      {
        accessorKey: "shortSymbol",
        header: t("markets.col.symbolCompany"),
        cell: ({ row }) => (
          <div className="flex flex-col min-w-[140px] max-w-[230px]">
            <TickerLink
              symbol={row.original.symbol}
              onNavigate={onOpenProfile || onSelectStock}
              className="w-fit font-mono font-semibold text-amber-600 dark:text-amber-400"
            >
              {row.original.shortSymbol}
            </TickerLink>
            <span className="truncate text-[10.5px] text-muted-foreground">{row.original.name}</span>
          </div>
        ),
      },
      {
        accessorKey: "price",
        header: t("markets.col.last", { currency: lkrSymbol() }),
        cell: ({ row }) => (
          <div className="text-right tabular font-semibold">{fmtNum(row.original.price)}</div>
        ),
      },
      {
        accessorKey: "pct",
        header: t("markets.col.chgPct"),
        cell: ({ row }) => (
          <div className="text-right">
            <span
              className={cn(
                "inline-block min-w-[64px] rounded border px-1.5 py-0.5 text-right tabular text-[11px] font-semibold",
                deltaBg(row.original.pct)
              )}
            >
              {fmtSign(row.original.pct)}%
            </span>
          </div>
        ),
      },
      {
        id: "dayRange",
        header: t("markets.col.dayRange"),
        enableSorting: false,
        cell: ({ row }) => {
          const { low, high, price } = row.original;
          const pos = rangePct(price, low, high);
          return (
            <div className="hidden lg:flex flex-col gap-1 min-w-[92px]">
              <div className="flex justify-between tabular text-[10px] text-muted-foreground">
                <span>{fmtNum(low, low >= 100 ? 0 : 1)}</span>
                <span>{fmtNum(high, high >= 100 ? 0 : 1)}</span>
              </div>
              <div className="relative h-1 rounded-full bg-muted">
                <span
                  style={{ left: `${pos}%` }}
                  className="absolute -top-0.5 h-2 w-2 -translate-x-1/2 rounded-full bg-amber-500"
                />
              </div>
            </div>
          );
        },
      },
      {
        id: "sparkline",
        header: () => (
          <span title={coverageNote.get("sparkline90d")}>
            {t("markets.col.trend90")} <span className="font-normal opacity-60">{cov.sparkline}/{cov.total}</span>
          </span>
        ),
        enableSorting: false,
        cell: ({ row }) => (
          <div className="hidden xl:block">
            <MiniSparkline data={row.original.sparkline90d} />
          </div>
        ),
      },
      {
        accessorKey: "rsi14",
        header: () => (
          <span title={coverageNote.get("rsi14")}>
            RSI-14 <span className="font-normal opacity-60">{cov.rsi14}/{cov.total}</span>
          </span>
        ),
        cell: ({ row }) => {
          const rsi = row.original.rsi14;
          if (rsi == null) {
            return <div className="hidden xl:block text-right tabular text-muted-foreground/50">{NA}</div>;
          }
          const tone =
            rsi >= 70
              ? "text-rose-500"
              : rsi <= 30
              ? "text-emerald-500"
              : "text-foreground";
          return <div className={cn("hidden xl:block text-right tabular font-medium", tone)}>{fmtNum(rsi, 0)}</div>;
        },
      },
      {
        accessorKey: "return1Y",
        header: () => (
          <span title={coverageNote.get("return1Y")}>
            {t("markets.col.return1y")} <span className="font-normal opacity-60">{cov.return1Y}/{cov.total}</span>
          </span>
        ),
        cell: ({ row }) => {
          const r = row.original.return1Y;
          if (r == null) {
            return <div className="hidden xl:block text-right tabular text-muted-foreground/50">{NA}</div>;
          }
          return (
            <div className={cn("hidden xl:block text-right tabular font-medium", deltaTone(r))}>
              {fmtSign(r, 1)}%
            </div>
          );
        },
      },
      {
        accessorKey: "dividendYield",
        header: () => (
          <span title={coverageNote.get("dividendYield")}>
            {t("markets.col.dy")} <span className="font-normal opacity-60">{cov.dividendYield}/{cov.total}</span>
          </span>
        ),
        cell: ({ row }) => {
          const dy = row.original.dividendYield;
          if (dy == null) {
            return <div className="hidden 2xl:block text-right tabular text-muted-foreground/50">{NA}</div>;
          }
          return (
            <div
              className="hidden 2xl:block text-right tabular font-medium text-emerald-600 dark:text-emerald-400"
              title={dividendYieldTitle(row.original)}
            >
              {fmtNum(dy, 1)}%
            </div>
          );
        },
      },
      {
        accessorKey: "pe",
        header: () => (
          <span title={coverageNote.get("pe")}>
            P/E <span className="font-normal opacity-60">{cov.pe}/{cov.total}</span>
          </span>
        ),
        cell: ({ row }) => {
          const pe = row.original.pe;
          if (pe == null) {
            return <div className="hidden 2xl:block text-right tabular text-muted-foreground/50">{NA}</div>;
          }
          return <div className="hidden 2xl:block text-right tabular">{fmtNum(pe, 1)}x</div>;
        },
      },
      {
        accessorKey: "volume",
        header: t("markets.col.volume"),
        cell: ({ row }) => (
          <div className="text-right tabular text-muted-foreground">
            {fmtCompact(row.original.volume)}
          </div>
        ),
      },
      {
        accessorKey: "turnover",
        header: t("markets.col.turnover"),
        cell: ({ row }) => (
          <div className="text-right tabular font-medium">
            {fmtCompact(row.original.turnover)}
          </div>
        ),
      },
      {
        accessorKey: "marketCap",
        header: t("markets.col.mktCap"),
        cell: ({ row }) => (
          <div className="hidden sm:block text-right tabular text-muted-foreground">
            {fmtCompact(row.original.marketCap)}
          </div>
        ),
      },
    ],
    [isStarred, onToggleStar, cov, coverageNote, t]
  );

  const table = useReactTable({
    data: filtered,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  return (
    <Card className="flex-1 min-h-[280px] lg:min-h-0">
      <CardHeader>
        <div className="flex items-center gap-2 flex-wrap">
          <Badge variant="amber">{t("markets.table.badge")}</Badge>
          <CardTitle>{t("markets.table.title")}</CardTitle>
          <span className="font-mono text-[11px] text-muted-foreground">
            {t("markets.table.count", { shown: filtered.length, total: stocks.length })}
          </span>
          {excludedMissing > 0 && (
            <span
              className="font-mono text-[10.5px] text-amber-600 dark:text-amber-400"
              title={t("markets.table.excludedTitle", { count: excludedMissing, field: presetField })}
            >
              {t("markets.table.excluded", { count: excludedMissing, field: presetField })}
            </span>
          )}
          {activeSector && (
            <button
              type="button"
              onClick={onClearSector}
              className="inline-flex items-center gap-1 rounded-[2px] border border-primary/40 bg-primary/15 px-1.5 py-0.5 font-mono text-[10px] text-primary hover:bg-primary/25 cursor-pointer"
            >
              {activeSector} ×
            </button>
          )}
        </div>
        <div className="relative w-full sm:w-56">
          <Search className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t("markets.table.filterPlaceholder")}
            className="pl-7 font-mono text-xs"
          />
        </div>
      </CardHeader>

      <div className="flex-1 min-h-0 overflow-auto">
        {loading ? (
          <div className="space-y-2 p-3">
            {Array.from({ length: 8 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full" />
            ))}
          </div>
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 z-10 bg-secondary/95 backdrop-blur-sm">
              {table.getHeaderGroups().map((hg) => (
                <tr key={hg.id} className="border-b border-border">
                  {hg.headers.map((header) => {
                    const isNum = ["price", "pct", "rsi14", "return1Y", "dividendYield", "pe", "volume", "turnover", "marketCap"].includes(
                      header.column.id
                    );
                    const hideSm = header.column.id === "marketCap";
                    const hideLg = header.column.id === "dayRange";
                    const hideXl = ["sparkline", "rsi14", "return1Y"].includes(header.column.id);
                    const hide2xl = ["dividendYield", "pe"].includes(header.column.id);
                    return (
                      <th
                        key={header.id}
                        onClick={header.column.getToggleSortingHandler()}
                        className={cn(
                          "px-2 py-1.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground select-none whitespace-nowrap",
                          header.column.getCanSort() && "cursor-pointer hover:text-foreground",
                          isNum ? "text-right" : "text-left",
                          hideSm && "hidden sm:table-cell",
                          hideLg && "hidden lg:table-cell",
                          hideXl && "hidden xl:table-cell",
                          hide2xl && "hidden 2xl:table-cell"
                        )}
                      >
                        <span className="inline-flex items-center gap-1">
                          {flexRender(header.column.columnDef.header, header.getContext())}
                          <MetricInfo metric={header.column.id} />
                          {header.column.getCanSort() && (
                            <ArrowUpDown className="h-2.5 w-2.5 opacity-50" />
                          )}
                        </span>
                      </th>
                    );
                  })}
                </tr>
              ))}
            </thead>
            <tbody>
              {table.getRowModel().rows.map((row) => {
                const isSelected = row.original.symbol === selectedSymbol;
                return (
                  <tr
                    key={row.id}
                    onClick={() => onSelectStock(row.original.symbol)}
                    className={cn(
                      "border-b border-border/50 transition-colors cursor-pointer",
                      isSelected
                        ? "bg-amber-500/10 shadow-[inset_2px_0_0_#f59e0b]"
                        : "hover:bg-accent/70"
                    )}
                  >
                    {row.getVisibleCells().map((cell) => {
                      const hideSm = cell.column.id === "marketCap";
                      const hideLg = cell.column.id === "dayRange";
                      const hideXl = ["sparkline", "rsi14", "return1Y"].includes(cell.column.id);
                      const hide2xl = ["dividendYield", "pe"].includes(cell.column.id);
                      return (
                        <td
                          key={cell.id}
                          className={cn(
                            "px-2 whitespace-nowrap",
                            compact ? "py-1" : "py-1.5",
                            hideSm && "hidden sm:table-cell",
                            hideLg && "hidden lg:table-cell",
                            hideXl && "hidden xl:table-cell",
                            hide2xl && "hidden 2xl:table-cell"
                          )}
                        >
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>
                      );
                    })}
                  </tr>
                );
              })}
              {table.getRowModel().rows.length === 0 && (
                <tr>
                  <td colSpan={8} className="py-8 text-center text-muted-foreground">
                    {t("markets.table.empty")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        )}
      </div>
    </Card>
  );
}
