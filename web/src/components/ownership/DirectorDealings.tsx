import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ArrowDownRight, ArrowUpRight, FileText, UserCheck } from "lucide-react";
import { ownershipApi, type DealingSide, type DirectorDealing } from "@/lib/ownership";
import { formatCompact, formatLKR, formatPrice } from "@/lib/format";
import { TickerLink } from "@/components/TickerLink";
import { Skeleton } from "@/components/ui/skeleton";

const SIDE_CLASS: Record<DealingSide, string> = {
  buy: "border-emerald-500/35 bg-emerald-500/12 text-emerald-600 dark:text-emerald-400",
  sell: "border-rose-500/35 bg-rose-500/12 text-rose-600 dark:text-rose-400",
  other: "border-border bg-muted text-muted-foreground",
};

export function DealingSideBadge({ side, transType }: { side: DealingSide; transType: string }) {
  return (
    <span
      title={transType}
      className={`inline-flex items-center gap-0.5 border px-1 py-[1px] font-mono text-[9px] font-semibold uppercase ${SIDE_CLASS[side] ?? SIDE_CLASS.other}`}
    >
      {side === "buy" ? (
        <ArrowUpRight className="h-2.5 w-2.5" />
      ) : side === "sell" ? (
        <ArrowDownRight className="h-2.5 w-2.5" />
      ) : null}
      {side}
    </span>
  );
}

function accountLabel(d: DirectorDealing) {
  if (d.account === "related") return d.relatedParty ? `Related: ${d.relatedParty}` : "Related interest";
  if (d.account === "own") return "Own account";
  return d.account || "";
}

/** Table of director dealing lines; showCompany adds the company column for market-wide feeds. */
export function DealingsTable({
  rows,
  showCompany,
  onSelectSymbol,
  emptyText,
}: {
  rows: DirectorDealing[];
  showCompany?: boolean;
  onSelectSymbol?: (symbol: string) => void;
  emptyText: string;
}) {
  if (rows.length === 0) {
    return (
      <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-muted-foreground">
        {emptyText}
      </div>
    );
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left font-mono text-[11px] tabular">
        <thead className="border-b border-border bg-muted/30 text-[9.5px] uppercase text-muted-foreground">
          <tr>
            <th className="px-2 py-1.5">Trade date</th>
            {showCompany && <th className="px-2 py-1.5">Company</th>}
            <th className="px-2 py-1.5">Director</th>
            <th className="px-2 py-1.5">Side</th>
            <th className="px-2 py-1.5 text-right">Quantity</th>
            <th className="px-2 py-1.5 text-right">Price</th>
            <th className="px-2 py-1.5 text-right">Value</th>
            <th className="px-2 py-1.5 text-right">Notice</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-border/40">
          {rows.map((d) => (
            <tr key={`${d.announcementId}-${d.lineId}`} className="hover:bg-muted/30">
              <td className="whitespace-nowrap px-2 py-1.5 text-muted-foreground">
                {d.tradeDate || "n/a"}
              </td>
              {showCompany && (
                <td className="px-2 py-1.5">
                  {d.symbol ? (
                    <TickerLink
                      symbol={d.symbol}
                      onNavigate={onSelectSymbol}
                      className="font-bold text-amber-600 dark:text-amber-400"
                    >
                      {d.shortSymbol || d.symbol}
                    </TickerLink>
                  ) : (
                    <span className="font-bold text-muted-foreground">{d.companyCode || "n/a"}</span>
                  )}
                  <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">
                    {d.company}
                  </div>
                </td>
              )}
              <td className="px-2 py-1.5 font-sans text-[11px]">
                <div className="max-w-[220px] truncate font-medium text-foreground" title={d.director}>
                  {d.director}
                </div>
                <div className="max-w-[220px] truncate text-[9.5px] text-muted-foreground" title={d.nature}>
                  {[d.nature, accountLabel(d)].filter(Boolean).join(" · ")}
                </div>
              </td>
              <td className="px-2 py-1.5">
                <DealingSideBadge side={d.side} transType={d.transType} />
              </td>
              <td className="px-2 py-1.5 text-right">{d.quantity ? formatCompact(d.quantity) : "n/a"}</td>
              <td className="px-2 py-1.5 text-right">{d.price ? formatPrice(d.price) : "n/a"}</td>
              <td className="whitespace-nowrap px-2 py-1.5 text-right font-semibold text-foreground">
                {d.valueLkr ? formatLKR(d.valueLkr) : "n/a"}
              </td>
              <td className="whitespace-nowrap px-2 py-1.5 text-right text-muted-foreground">
                {d.documentUrl ? (
                  <a
                    href={d.documentUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-0.5 text-amber-600 hover:underline dark:text-amber-400"
                    title="Company letter to the CSE"
                  >
                    <FileText className="h-3 w-3" />
                    {d.announcedDate || "letter"}
                  </a>
                ) : (
                  d.announcedDate || "n/a"
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const WINDOWS = [
  { days: 30, label: "30D" },
  { days: 90, label: "90D" },
  { days: 365, label: "1Y" },
  { days: 0, label: "All" },
];

/** Market-wide director dealings feed with a per-company net summary. */
export function DirectorDealingsFeed({ onSelectSymbol }: { onSelectSymbol?: (symbol: string) => void }) {
  const [side, setSide] = useState<DealingSide | "">("");
  const [days, setDays] = useState(90);
  const q = useQuery({
    queryKey: ["insider-dealings", side, days],
    queryFn: () => ownershipApi.dealings({ side, days, limit: 500 }),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const data = q.data;
  const s = data?.summary;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-2">
        <div>
          <div className="flex items-center gap-1.5 text-sm font-bold text-foreground">
            <UserCheck className="h-4 w-4 text-sky-500" />
            Director dealings
          </div>
          <p className="font-mono text-[10px] text-muted-foreground">
            {data?.source ?? "CSE “Dealings by Directors” announcements."}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1 font-mono text-[9.5px]">
          {(["", "buy", "sell", "other"] as const).map((v) => (
            <button
              key={v || "all"}
              type="button"
              onClick={() => setSide(v)}
              className={`cursor-pointer border px-1.5 py-0.5 uppercase ${
                side === v
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-500"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              {v || "All"}
            </button>
          ))}
          <span className="mx-1 h-3 w-px bg-border" />
          {WINDOWS.map((w) => (
            <button
              key={w.label}
              type="button"
              onClick={() => setDays(w.days)}
              className={`cursor-pointer border px-1.5 py-0.5 ${
                days === w.days
                  ? "border-sky-500/60 bg-sky-500/15 font-semibold text-sky-500"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              {w.label}
            </button>
          ))}
        </div>
      </div>

      <div className="@container min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
        {q.isError ? (
          <div className="border border-rose-500/40 bg-rose-500/5 p-3 font-mono text-[11px] text-rose-500">
            Could not load director dealings: {(q.error as Error).message}
          </div>
        ) : q.isLoading || !data || !s ? (
          <div className="space-y-2">
            <div className="grid grid-cols-2 gap-2 @2xl:grid-cols-4">
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-14 w-full" />
              ))}
            </div>
            <Skeleton className="h-64 w-full" />
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 gap-2 font-mono @2xl:grid-cols-4">
              <Tile label="Director buys" value={formatLKR(s.buyLkr)} sub={`${s.buys} lines`} tone="text-emerald-500" />
              <Tile label="Director sells" value={formatLKR(s.sellLkr)} sub={`${s.sells} lines`} tone="text-rose-500" />
              <Tile
                label="Net"
                value={`${s.buyLkr - s.sellLkr >= 0 ? "+" : ""}${formatLKR(s.buyLkr - s.sellLkr)}`}
                sub={`${s.others} other lines (gifts, transfers…)`}
                tone={s.buyLkr - s.sellLkr >= 0 ? "text-emerald-500" : "text-rose-500"}
              />
              <Tile label="Notices" value={String(s.notices)} sub={`${s.companies.length} companies`} tone="text-foreground" />
            </div>

            <div className="border border-border bg-background/50">
              <div className="border-b border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10px] font-semibold uppercase text-muted-foreground">
                Net by company ({s.companies.length})
              </div>
              {s.companies.length === 0 ? (
                <div className="p-3 text-center font-mono text-[11px] text-muted-foreground">No dealings in this window.</div>
              ) : (
                <div className="grid grid-cols-[repeat(auto-fit,minmax(210px,1fr))] gap-px bg-border/40">
                  {s.companies.map((c) => (
                    <div key={c.symbol || c.company} className="flex items-center justify-between gap-2 bg-card px-2.5 py-1.5 font-mono text-[11px]">
                      <div className="min-w-0">
                        {c.symbol ? (
                          <TickerLink symbol={c.symbol} onNavigate={onSelectSymbol} className="font-bold text-amber-600 dark:text-amber-400">
                            {c.shortSymbol || c.symbol}
                          </TickerLink>
                        ) : (
                          <span className="font-bold">{c.company}</span>
                        )}
                        <div className="truncate text-[9.5px] text-muted-foreground" title={c.company}>
                          {c.buys} buy · {c.sells} sell · {c.directors} dir · {c.lastDate}
                        </div>
                      </div>
                      <span className={`shrink-0 font-semibold tabular ${c.netLkr >= 0 ? "text-emerald-500" : "text-rose-500"}`}>
                        {c.netLkr >= 0 ? "+" : ""}
                        {formatLKR(c.netLkr)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
              <div className="min-w-0 border border-border bg-background/50">
                <div className="border-b border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10px] font-semibold uppercase text-muted-foreground">
                  Dealing lines ({data.count})
                </div>
                <DealingsTable
                  rows={data.dealings}
                  showCompany
                  onSelectSymbol={onSelectSymbol}
                  emptyText="No director dealings stored for this window. They are read from the CSE wire every two hours on trading days."
                />
              </div>
          </>
        )}
      </div>
    </div>
  );
}

function Tile({ label, value, sub, tone }: { label: string; value: string; sub: string; tone: string }) {
  return (
    <div className="border border-border bg-background/60 p-2.5">
      <div className="text-[9.5px] uppercase text-muted-foreground">{label}</div>
      <div className={`mt-0.5 text-sm font-bold tabular ${tone}`}>{value}</div>
      <div className="text-[10px] text-muted-foreground">{sub}</div>
    </div>
  );
}
