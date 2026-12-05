import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ExternalLink, X } from "lucide-react";
import { TickerLink } from "@/components/TickerLink";
import type { NewsItem } from "@/lib/api";
import { newsApi, type NewsTag, type TaggedNewsItem } from "@/lib/api/news";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";

export function TagChips({
  tags,
  onOpenProfile,
  onFilter,
}: {
  tags: NewsTag[];
  onOpenProfile?: (symbol: string) => void;
  onFilter?: (symbol: string) => void;
}) {
  if (tags.length === 0) return null;
  return (
    <span className="inline-flex flex-wrap gap-1">
      {tags.map((tx) => (
        <span
          key={tx.companyCode}
          title={t("news.tag.matched", { company: tx.company, match: tx.match, kind: tx.kind, where: tDynamic(`news.tag.in.${tx.in}`, tx.in) })}
          className={cn(
            "inline-flex items-center border font-mono text-[9.5px]",
            tx.in === "headline" ? "border-amber-500/45 bg-amber-500/10" : "border-border bg-muted/40"
          )}
        >
          <TickerLink symbol={tx.symbol} onNavigate={onOpenProfile} className="px-1 text-amber-600 dark:text-amber-400">
            {tx.symbol.split(".")[0]}
          </TickerLink>
          {onFilter && (
            <button
              type="button"
              onClick={(e) => {
                e.preventDefault();
                onFilter(tx.symbol);
              }}
              title={t("news.tag.only", { company: tx.company })}
              className="border-l border-border px-0.5 text-muted-foreground hover:text-foreground"
            >
              ⌕
            </button>
          )}
        </span>
      ))}
    </span>
  );
}

function NewsRow({
  n,
  onOpenProfile,
  onFilter,
}: {
  n: TaggedNewsItem | NewsItem;
  onOpenProfile?: (s: string) => void;
  onFilter?: (s: string) => void;
}) {
  const tags = "tags" in n ? n.tags : [];
  return (
    <div className="px-3 py-2 hover:bg-accent/50">
      <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
        <span className="truncate text-sky-600 dark:text-sky-400">
          {n.source} · {n.category || t("help.groups.Market")}
        </span>
        <span className="shrink-0 text-muted-foreground">{n.dateIso || n.date}</span>
      </div>
      <a
        href={n.link}
        target="_blank"
        rel="noopener noreferrer"
        className="mt-0.5 flex items-start justify-between gap-2 text-xs font-medium hover:text-amber-600 dark:hover:text-amber-400"
      >
        <span>{n.title}</span>
        <ExternalLink className="mt-0.5 h-3 w-3 shrink-0 text-muted-foreground" />
      </a>
      {tags.length > 0 && (
        <div className="mt-1">
          <TagChips tags={tags} onOpenProfile={onOpenProfile} onFilter={onFilter} />
        </div>
      )}
    </div>
  );
}

/** News wire with listed companies tagged on each story and a filter by ticker (N5). */
export function TaggedNewsList({
  fallback,
  onOpenProfile,
  emptyNote = "",
}: {
  fallback: NewsItem[];
  onOpenProfile?: (symbol: string) => void;
  emptyNote?: string;
}) {
  const [symbol, setSymbol] = useState<string | null>(null);
  const q = useQuery({
    queryKey: ["news-tagged", symbol],
    queryFn: () => newsApi.tagged(symbol ?? undefined),
    refetchInterval: 300_000,
    staleTime: 60_000,
  });
  const allQ = useQuery({
    queryKey: ["news-tagged", null],
    queryFn: () => newsApi.tagged(),
    staleTime: 60_000,
    enabled: symbol !== null,
  });
  const tickers = (symbol ? allQ.data?.tickers : q.data?.tickers) ?? [];

  if (q.isError && !q.data) {
    return (
      <>
        <div className="px-3 py-1 font-mono text-[10px] text-amber-600 dark:text-amber-400">
          {t("news.tag.unavailable", { message: (q.error as Error).message })}
        </div>
        {fallback.map((n, i) => (
          <NewsRow key={i} n={n} onOpenProfile={onOpenProfile} />
        ))}
        {fallback.length === 0 && (
          <div className="px-3 py-6 text-center text-xs text-muted-foreground">{t("news.tag.noItems", { note: emptyNote })}</div>
        )}
      </>
    );
  }
  const items = q.data?.items ?? (symbol ? [] : fallback);
  return (
    <>
      <div className="flex flex-wrap items-center gap-1 px-3 py-1.5" title={q.data?.method}>
        <span className="font-mono text-[9.5px] uppercase text-muted-foreground">{t("alerts.mon.tickers")}</span>
        {symbol && (
          <button
            type="button"
            onClick={() => setSymbol(null)}
            className="inline-flex items-center gap-0.5 border border-primary bg-primary px-1 font-mono text-[9.5px] font-semibold text-primary-foreground"
          >
            {symbol.split(".")[0]} <X className="h-2.5 w-2.5" />
          </button>
        )}
        {tickers
          .filter((tx) => tx.symbol !== symbol)
          .slice(0, 14)
          .map((tx) => (
            <button
              key={tx.symbol}
              type="button"
              onClick={() => setSymbol(tx.symbol)}
              title={t("news.tag.count", { company: tx.company, count: tx.count })}
              className="border border-border bg-card px-1 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
            >
              {tx.symbol.split(".")[0]}
              <span className="ml-0.5 opacity-60">{tx.count}</span>
            </button>
          ))}
        {tickers.length === 0 && !q.isLoading && (
          <span className="font-mono text-[9.5px] text-muted-foreground">{t("news.tag.noneNamed")}</span>
        )}
      </div>
      {q.isLoading && !q.data ? (
        <div className="px-3 py-4 font-mono text-[11px] text-muted-foreground">{t("news.tag.tagging")}</div>
      ) : items.length === 0 ? (
        <div className="px-3 py-6 text-center text-xs text-muted-foreground">
          {symbol ? t("news.tag.noneFor", { symbol }) : t("news.tag.noItems", { note: emptyNote })}
        </div>
      ) : (
        items.map((n, i) => <NewsRow key={`${n.link}-${i}`} n={n} onOpenProfile={onOpenProfile} onFilter={setSymbol} />)
      )}
    </>
  );
}
