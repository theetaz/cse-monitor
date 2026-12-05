import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Newspaper } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { MyFeedsPanel } from "@/components/news/MyFeedsPanel";
import { NewsSignalsPanel } from "@/components/news/NewsSignalsPanel";
import { SentimentTrendChart } from "@/components/news/SentimentTrendChart";
import { StoryList } from "@/components/news/StoryList";
import { newsStoreApi } from "@/lib/api/newsStore";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";

const WINDOWS = [
  { h: 24, label: "24H" },
  { h: 72, label: "72H" },
  { h: 168, label: "7D" },
  { h: 720, label: "30D" },
] as const;

const KINDS = [
  { id: "", label: "All" },
  { id: "wire", label: "Wire" },
  { id: "policy", label: "Policy" },
] as const;

/** News desk: clustered stories, feed signals, sentiment trend and the user's own feeds. */
export function NewsDesk({ onInspectStock }: { onInspectStock?: (symbol: string) => void }) {
  const t = useT();
  const [hours, setHours] = useState<number>(72);
  const [kind, setKind] = useState<"" | "wire" | "policy">("");
  const [topic, setTopic] = useState<string | null>(null);
  const [symbol, setSymbol] = useState<string | null>(null);
  const q = useQuery({
    queryKey: ["news-stories", "desk", hours, kind, topic, symbol],
    queryFn: () =>
      newsStoreApi.stories({ hours, kind, topic: topic ?? undefined, symbol: symbol ?? undefined, limit: 120 }),
    refetchInterval: 300_000,
    staleTime: 60_000,
    placeholderData: (prev) => prev,
  });
  const d = q.data;

  return (
    <div className="grid min-h-0 grid-cols-1 gap-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] xl:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)_340px]">
      <Card className="min-w-0 lg:row-span-2 xl:row-span-1">
        <CardHeader>
          <div className="flex flex-wrap items-center gap-2">
            <Newspaper className="h-3.5 w-3.5 text-primary" />
            <CardTitle>{t("news.title")}</CardTitle>
            <Badge variant="amber" title={d?.clusterMethod}>
              {t("news.clustered")}
            </Badge>
          </div>
          <div className="flex flex-wrap items-center gap-1">
            <div className="inline-flex border border-border bg-background font-mono text-[10px]">
              {KINDS.map((k) => (
                <button
                  key={k.id}
                  type="button"
                  onClick={() => setKind(k.id)}
                  className={cn("px-1.5 py-0.5", kind === k.id ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground")}
                >
                  {t(`news.kind.${k.id || "all"}`)}
                </button>
              ))}
            </div>
            <div className="inline-flex border border-border bg-background font-mono text-[10px]">
              {WINDOWS.map((w) => (
                <button
                  key={w.h}
                  type="button"
                  onClick={() => setHours(w.h)}
                  className={cn("px-1.5 py-0.5", hours === w.h ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground")}
                >
                  {w.label}
                </button>
              ))}
            </div>
          </div>
        </CardHeader>
        <div className="flex flex-wrap items-center gap-1 border-b border-border px-3 py-1.5">
          <span className="font-mono text-[9.5px] uppercase text-muted-foreground">{t("news.topics")}</span>
          {topic && (
            <button
              type="button"
              onClick={() => setTopic(null)}
              className="border border-primary bg-primary px-1 font-mono text-[9.5px] font-semibold text-primary-foreground"
            >
              {topic} ×
            </button>
          )}
          {(d?.topics ?? [])
            .filter((tp) => tp.name !== topic)
            .map((tp) => (
              <button
                key={tp.name}
                type="button"
                onClick={() => setTopic(tp.name)}
                className="border border-border bg-card px-1 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
              >
                {tp.name}
                <span className="ml-0.5 opacity-60">{tp.count}</span>
              </button>
            ))}
        </div>
        <div className="px-3 py-1 font-mono text-[9.5px] text-muted-foreground" title={d?.sentimentNote}>
          {d
            ? t("news.summary", { count: d.count, items: d.items, live: d.stored ? "" : t("news.liveOnly") })
            : " "}
        </div>
        <div className="divide-y divide-border/60 lg:max-h-[calc(100vh-220px)] lg:overflow-y-auto">
          <StoryList
            stories={d?.stories}
            loading={q.isLoading}
            error={q.isError ? (q.error as Error).message : undefined}
            emptyText={symbol ? t("news.noneFor", { symbol }) : t("news.none")}
            onOpenProfile={onInspectStock}
            symbol={symbol}
            onSymbolChange={setSymbol}
          />
        </div>
      </Card>

      <div className="flex min-w-0 flex-col gap-2">
        <SentimentTrendChart chartHeight={300} tableRows={24} />
      </div>

      <div className="flex min-w-0 flex-col gap-2 lg:col-start-2 xl:col-start-auto">
        <NewsSignalsPanel onOpenProfile={onInspectStock} />
        <MyFeedsPanel onOpenProfile={onInspectStock} />
      </div>
    </div>
  );
}
