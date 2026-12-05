import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pause, Play, Plus, RefreshCw, Rss, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { StoryList } from "@/components/news/StoryList";
import { newsStoreApi, type FeedPreview, type UserFeed } from "@/lib/api/newsStore";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

function when(iso?: string): string {
  if (!iso) return t("workflows.never");
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return "n/a";
  const m = Math.round((Date.now() - ms) / 60_000);
  if (m < 1) return t("common.justNow");
  if (m < 60) return t("alerts.nb.mAgo", { m });
  if (m < 48 * 60) return t("alerts.nb.hAgo", { h: Math.round(m / 60) });
  return t("news.feeds.dAgo", { d: Math.round(m / 1440) });
}

function FeedRow({ f, busy, onPause, onRefresh, onDelete }: {
  f: UserFeed;
  busy: boolean;
  onPause: () => void;
  onRefresh: () => void;
  onDelete: () => void;
}) {
  const state = f.paused ? t("news.feeds.st.paused") : f.lastError ? t("news.feeds.st.error") : f.lastOkAt ? t("news.feeds.st.ok") : t("news.feeds.st.pending");
  return (
    <li className="px-3 py-1.5">
      <div className="flex items-center justify-between gap-2">
        <span className="min-w-0 truncate text-[11.5px] font-medium" title={f.url}>
          {f.title || f.url}
        </span>
        <span className="flex shrink-0 items-center gap-0.5">
          <Button size="xs" variant="ghost" disabled={busy} onClick={onPause} title={f.paused ? t("news.feeds.resume") : t("news.feeds.pause")}>
            {f.paused ? <Play className="h-3 w-3" /> : <Pause className="h-3 w-3" />}
          </Button>
          <Button size="xs" variant="ghost" disabled={busy || f.paused} onClick={onRefresh} title={t("news.feeds.fetch")}>
            <RefreshCw className={cn("h-3 w-3", busy && "animate-spin")} />
          </Button>
          <Button size="xs" variant="ghost" disabled={busy} onClick={onDelete} title={t("news.feeds.remove")}>
            <Trash2 className="h-3 w-3" />
          </Button>
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-1.5 font-mono text-[9.5px] text-muted-foreground">
        <span
          className={cn(
            "border px-1",
            state === "OK" && "border-emerald-500/40 text-emerald-600 dark:text-emerald-400",
            state === "ERROR" && "border-rose-500/40 text-rose-600 dark:text-rose-400",
            (state === "PAUSED" || state === "PENDING") && "border-border"
          )}
        >
          {state}
        </span>
        <span>{f.format || t("news.feeds.feed")}</span>
        <span>{t("news.feeds.items", { count: f.itemCount })}</span>
        <span title={f.lastFetchAt}>{t("news.feeds.fetched", { when: when(f.lastFetchAt) })}</span>
        {f.failures > 0 && <span>{t("alerts.dev.failures", { count: f.failures })}</span>}
      </div>
      {f.lastError && <div className="truncate font-mono text-[9.5px] text-rose-600 dark:text-rose-400" title={f.lastError}>{f.lastError}</div>}
    </li>
  );
}

/** N7: the user's own RSS/Atom feeds (validated through the backend SSRF guard) and their wire. */
export function MyFeedsPanel({ onOpenProfile }: { onOpenProfile?: (symbol: string) => void }) {
  const qc = useQueryClient();
  const [url, setUrl] = useState("");
  const [preview, setPreview] = useState<FeedPreview | null>(null);
  const [error, setError] = useState("");
  const [symbol, setSymbol] = useState<string | null>(null);

  const feedsQ = useQuery({ queryKey: ["news-user-feeds"], queryFn: newsStoreApi.feeds, staleTime: 30_000 });
  const myQ = useQuery({
    queryKey: ["news-my", symbol],
    queryFn: () => newsStoreApi.my({ hours: 168, limit: 40, symbol: symbol ?? undefined }),
    staleTime: 60_000,
    refetchInterval: 600_000,
    enabled: (feedsQ.data?.feeds.length ?? 0) > 0,
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["news-user-feeds"] });
    qc.invalidateQueries({ queryKey: ["news-my"] });
  };

  const validate = useMutation({
    mutationFn: (u: string) => newsStoreApi.validateFeed(u),
    onMutate: () => {
      setError("");
      setPreview(null);
    },
    onSuccess: (r) => setPreview(r.preview),
    onError: (e: Error) => setError(e.message),
  });
  const add = useMutation({
    mutationFn: (u: string) => newsStoreApi.addFeed(u),
    onSuccess: () => {
      setUrl("");
      setPreview(null);
      setError("");
      refresh();
    },
    onError: (e: Error) => setError(e.message),
  });
  const act = useMutation({
    mutationFn: async (a: { kind: "pause" | "refresh" | "delete"; f: UserFeed }) => {
      if (a.kind === "pause") return newsStoreApi.setFeedPaused(a.f.id, !a.f.paused);
      if (a.kind === "refresh") return newsStoreApi.refreshFeed(a.f.id);
      return newsStoreApi.deleteFeed(a.f.id);
    },
    onSettled: refresh,
    onError: (e: Error) => setError(e.message),
  });

  const feeds = feedsQ.data?.feeds ?? [];
  const stored = feedsQ.data?.stored ?? true;
  const trimmed = url.trim();

  return (
    <Card className="min-w-0">
      <CardHeader>
        <div className="flex flex-wrap items-center gap-2">
          <Rss className="h-3.5 w-3.5 text-primary" />
          <CardTitle>{t("news.feeds.title")}</CardTitle>
          <Badge variant="outline">{feeds.length}/20</Badge>
        </div>
      </CardHeader>
      {!stored ? (
        <div className="px-3 py-4 text-[11px] text-muted-foreground">{t("news.feeds.noStore")}</div>
      ) : (
        <>
          <form
            className="flex gap-1 px-3 pt-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (trimmed) validate.mutate(trimmed);
            }}
          >
            <Input
              value={url}
              onChange={(e) => {
                setUrl(e.target.value);
                setPreview(null);
              }}
              placeholder="https://example.com/feed.xml"
              className="h-7 font-mono text-[11px]"
              aria-label={t("news.feeds.urlLabel")}
            />
            <Button type="submit" size="sm" disabled={!trimmed || validate.isPending}>
              {validate.isPending ? t("alerts.mon.checking") : t("news.feeds.check")}
            </Button>
          </form>
          {error && <div className="px-3 pt-1 font-mono text-[10px] text-rose-600 dark:text-rose-400">{error}</div>}
          {preview && (
            <div className="mx-3 mt-2 border border-border bg-muted/30 p-2">
              <div className="flex items-center justify-between gap-2">
                <span className="min-w-0 truncate text-[11.5px] font-medium">{preview.title}</span>
                <Button size="xs" variant="default" disabled={add.isPending} onClick={() => add.mutate(preview.url)}>
                  <Plus className="h-3 w-3" /> {add.isPending ? t("screener.ws.adding") : t("common.add")}
                </Button>
              </div>
              <div className="font-mono text-[9.5px] text-muted-foreground">
                {preview.format.toUpperCase()} · {preview.items} items
              </div>
              <ul className="mt-1 space-y-0.5">
                {preview.sample.map((s, i) => (
                  <li key={`${s.link}-${i}`} className="truncate text-[10.5px] text-muted-foreground">
                    {s.title}
                  </li>
                ))}
              </ul>
            </div>
          )}
          <p className="px-3 pt-1 text-[10px] leading-snug text-muted-foreground">
            {t("news.feeds.note")}
          </p>
          {feedsQ.isLoading ? (
            <div className="px-3 py-3 font-mono text-[11px] text-muted-foreground">{t("news.feeds.loading")}</div>
          ) : feedsQ.isError ? (
            <div className="px-3 py-3 font-mono text-[11px] text-amber-600 dark:text-amber-400">{t("news.feeds.unavailable", { message: (feedsQ.error as Error).message })}</div>
          ) : feeds.length === 0 ? (
            <div className="px-3 py-3 text-[11px] text-muted-foreground">{t("news.feeds.empty")}</div>
          ) : (
            <ul className="mt-1 divide-y divide-border/60 border-t border-border">
              {feeds.map((f) => (
                <FeedRow
                  key={f.id}
                  f={f}
                  busy={act.isPending && act.variables?.f.id === f.id}
                  onPause={() => act.mutate({ kind: "pause", f })}
                  onRefresh={() => act.mutate({ kind: "refresh", f })}
                  onDelete={() => {
                    if (window.confirm(t("news.feeds.confirmRemove", { name: f.title || f.url }))) act.mutate({ kind: "delete", f });
                  }}
                />
              ))}
            </ul>
          )}
          {feeds.length > 0 && (
            <div className="border-t border-border">
              <div className="px-3 pt-2 font-mono text-[9.5px] uppercase text-muted-foreground">{t("news.feeds.wire")}</div>
              <div className="divide-y divide-border/60">
                <StoryList
                  stories={myQ.data?.stories}
                  loading={myQ.isLoading}
                  error={myQ.isError ? (myQ.error as Error).message : undefined}
                  emptyText={t("news.feeds.emptyWeek")}
                  onOpenProfile={onOpenProfile}
                  symbol={symbol}
                  onSymbolChange={setSymbol}
                  dense
                />
              </div>
            </div>
          )}
        </>
      )}
    </Card>
  );
}
