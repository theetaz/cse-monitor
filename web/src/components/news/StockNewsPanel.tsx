import { useQuery } from "@tanstack/react-query";
import { ExternalLink, Info } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { newsApi } from "@/lib/api/news";
import { TagChips } from "@/components/news/TaggedNewsList";
import { t } from "@/lib/i18n";

/** Per-stock news sidebar (N2/P7): stories that name the company, by legal name or press alias. */
export function StockNewsPanel({ symbol, onOpenProfile }: { symbol: string; onOpenProfile?: (s: string) => void }) {
  const q = useQuery({ queryKey: ["stock-news", symbol], queryFn: () => newsApi.company(symbol), staleTime: 5 * 60_000 });
  if (q.isLoading) {
    return (
      <div className="space-y-1.5">
        {Array.from({ length: 4 }).map((_, i) => (
          <div key={i} className="space-y-1 border border-border p-2">
            <Skeleton className="h-3 w-5/6" />
            <Skeleton className="h-2.5 w-1/3" />
          </div>
        ))}
      </div>
    );
  }
  if (q.isError || !q.data) {
    return (
      <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-rose-500">
        {t("news.stock.unavailable", { message: (q.error as Error)?.message || t("screener.presets.noResponse") })}
      </div>
    );
  }
  const d = q.data;
  return (
    <div className="space-y-1.5">
      <div className="flex items-start gap-1 border border-border bg-muted/30 px-2 py-1 font-mono text-[9.5px] text-muted-foreground" title={d.method}>
        <Info className="mt-[1px] h-3 w-3 shrink-0" />
        <span>
          {d.matchNames.length > 0 ? t("news.stock.matchedOn", { names: d.matchNames.map((n) => `"${n}"`).join(", ") }) : t("news.stock.matchedTicker")}
          {d.searchNote ? `. ${d.searchNote}` : ""}
        </span>
      </div>
      {d.media.length === 0 ? (
        <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-muted-foreground">
          {t("news.stock.none", { name: d.company || symbol })}
        </div>
      ) : (
        d.media.map((n, i) => (
          <div
            key={`${n.link}-${i}`}
            className="border border-border bg-background/60 p-2 transition-colors hover:border-amber-500/40"
          >
            <a href={n.link} target="_blank" rel="noreferrer" className="flex items-start justify-between gap-2">
              <span className="text-[11.5px] font-medium leading-snug text-foreground hover:text-amber-600 dark:hover:text-amber-400">
                {n.title}
              </span>
              <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground" />
            </a>
            <div className="mt-1 flex items-center justify-between gap-1 font-mono text-[9.5px] text-muted-foreground">
              <TagChips tags={n.tags.filter((tx) => tx.symbol.split(".")[0] !== symbol.split(".")[0])} onOpenProfile={onOpenProfile} />
              <span className="min-w-0 truncate text-right" title={`${n.source} · ${n.dateIso || n.date}`}>
                {n.source} · {n.dateIso || n.date}
                {n.origin === "search" ? ` · ${t("news.stock.search")}` : ""}
              </span>
            </div>
          </div>
        ))
      )}
    </div>
  );
}
