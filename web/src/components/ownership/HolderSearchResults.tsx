import { useQuery } from "@tanstack/react-query";
import { CATEGORY_COLOR, ownershipApi } from "@/lib/ownership";
import { formatCompact, formatLKR } from "@/lib/format";
import { InvestorLink } from "@/components/InvestorLink";
import { TickerLink } from "@/components/TickerLink";
import { Skeleton } from "@/components/ui/skeleton";
import { t } from "@/lib/i18n";

/** Market-wide fuzzy shareholder search over every stored top-20 table. */
export function HolderSearchResults({
  query,
  onClear,
  onSelectSymbol,
  onSelectInvestor,
  limit = 12,
}: {
  query: string;
  onClear?: () => void;
  onSelectSymbol?: (symbol: string) => void;
  onSelectInvestor?: (name: string) => void;
  limit?: number;
}) {
  const q = useQuery({
    queryKey: ["holder-search", query, limit],
    queryFn: () => ownershipApi.searchHolders(query, limit),
    enabled: query.trim().length >= 2,
    staleTime: 60_000,
  });
  const results = q.data?.results ?? [];

  return (
    <div className="border border-sky-500/40 bg-sky-500/5 p-2.5">
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
        <span className="font-mono text-[10.5px] font-semibold text-sky-600 dark:text-sky-400">{t("ownership.hs.head", { query: query, companies: q.data?.companiesIndexed ?? "…", count: q.data?.count ?? 0 })}</span>
        {onClear && (
          <button type="button" onClick={onClear} className="cursor-pointer font-mono text-[10px] text-muted-foreground hover:text-foreground">{t("ownership.hs.clear")}</button>
        )}
      </div>
      {query.trim().length < 2 ? (
        <div className="font-mono text-[11px] text-muted-foreground">{t("ownership.hs.twoLetters")}</div>
      ) : q.isError ? (
        <div className="font-mono text-[11px] text-rose-500">{t("ownership.hs.failed", { message: (q.error as Error).message })}</div>
      ) : q.isLoading ? (
        <Skeleton className="h-16 w-full" />
      ) : results.length === 0 ? (
        <div className="font-mono text-[11px] text-muted-foreground">{t("ownership.hs.none")}</div>
      ) : (
        <div className="grid grid-cols-1 gap-1.5 lg:grid-cols-2">
          {results.map((r) => (
            <div key={r.key} className="border border-border bg-card px-2.5 py-1.5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <InvestorLink
                    name={r.name}
                    onNavigate={onSelectInvestor}
                    className="block truncate text-left text-xs font-semibold text-sky-600 dark:text-sky-400"
                  >
                    {r.name}
                  </InvestorLink>
                  <div className="mt-0.5 flex flex-wrap items-center gap-1.5 font-mono text-[9.5px] text-muted-foreground">
                    <span className="inline-flex items-center gap-1" title={t("ownership.hs.rule", { rule: r.rule })}>
                      <span className="h-2 w-2" style={{ backgroundColor: CATEGORY_COLOR[r.category] }} />
                      {r.categoryLabel}
                    </span>
                    <span>· {r.companyCount} co.</span>
                    {r.score < 1 && <span title={t("ownership.hs.scoreTitle")}>{t("ownership.hs.match", { score: (r.score * 100).toFixed(0) })}</span>}
                    {(r.spellings?.length ?? 0) > 1 && (
                      <span title={r.spellings!.join("\n")}>· {r.spellings!.length} spellings</span>
                    )}
                  </div>
                </div>
                <div className="shrink-0 text-right font-mono text-[11px] font-bold tabular text-amber-600 dark:text-amber-400" title={q.data?.basis}>
                  {r.estValueLkr ? formatLKR(r.estValueLkr) : "n/a"}
                </div>
              </div>
              <div className="mt-1 flex flex-wrap gap-1">
                {r.holdings.slice(0, 8).map((h) => (
                  <TickerLink
                    key={h.symbol}
                    symbol={h.symbol}
                    onNavigate={onSelectSymbol}
                    title={t("ownership.hs.holding", { company: h.company ?? h.symbol, rank: h.rank, shares: formatCompact(h.shares), asOf: h.asOf })}
                    className="border border-border px-1 py-[1px] font-mono text-[9.5px] text-foreground hover:border-amber-500/50 hover:no-underline"
                  >
                    {h.symbol.split(".")[0]} <span className="text-sky-500">{h.pct.toFixed(2)}%</span>
                  </TickerLink>
                ))}
                {r.holdings.length > 8 && (
                  <span className="px-1 font-mono text-[9.5px] text-muted-foreground">+{r.holdings.length - 8} more</span>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
