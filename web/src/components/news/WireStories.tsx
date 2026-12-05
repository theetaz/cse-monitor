import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { StoryList } from "@/components/news/StoryList";
import { newsStoreApi } from "@/lib/api/newsStore";

/** Wire tab of clustered stories from the stored news (one row per story, all its outlets). */
export function WireStories({ onOpenProfile }: { onOpenProfile?: (symbol: string) => void }) {
  const [symbol, setSymbol] = useState<string | null>(null);
  const q = useQuery({
    queryKey: ["news-stories", "wire-tab", symbol],
    queryFn: () => newsStoreApi.stories({ hours: 72, limit: 40, symbol: symbol ?? undefined }),
    refetchInterval: 300_000,
    staleTime: 60_000,
  });
  return (
    <>
      <div className="px-3 py-1 font-mono text-[9.5px] text-muted-foreground" title={q.data?.clusterMethod}>
        {q.data
          ? `${q.data.count} stories from ${q.data.items} reports · last ${q.data.hours}h · sentiment heuristic unless marked AI${
              q.data.stored ? "" : " · not stored (no database)"
            }`
          : "Stories cluster the same event across outlets"}
      </div>
      <StoryList
        stories={q.data?.stories}
        loading={q.isLoading}
        error={q.isError ? (q.error as Error).message : undefined}
        emptyText={symbol ? `No stories name ${symbol} in the last 72 hours.` : "No stories in the last 72 hours."}
        onOpenProfile={onOpenProfile}
        symbol={symbol}
        onSymbolChange={setSymbol}
        dense
      />
    </>
  );
}
