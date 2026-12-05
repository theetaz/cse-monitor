import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { newsStoreApi, type SentimentTrend } from "@/lib/api/newsStore";
import { SERIES_COLORS, axisTick, chartTooltipStyle } from "@/lib/chartPalette";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const MAX_LINES = 6;

function Seg<T extends string | number>({
  value,
  options,
  onChange,
}: {
  value: T;
  options: { id: T; label: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <div className="inline-flex border border-border bg-background font-mono text-[10px]">
      {options.map((o) => (
        <button
          key={String(o.id)}
          type="button"
          onClick={() => onChange(o.id)}
          className={cn(
            "px-1.5 py-0.5",
            value === o.id ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground"
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** N4: mean story sentiment over time, by topic category or by official CSE sector (heuristic). */
export function SentimentTrendChart({ chartHeight = 210, tableRows = 10 }: { chartHeight?: number; tableRows?: number }) {
  const [by, setBy] = useState<"category" | "sector">("category");
  const [bucket, setBucket] = useState<"day" | "week">("day");
  const [days, setDays] = useState<number>(30);
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const q = useQuery({
    queryKey: ["news-sentiment-trend", by, bucket, days],
    queryFn: () => newsStoreApi.sentimentTrend(by, bucket, days),
    staleTime: 5 * 60_000,
  });
  const data: SentimentTrend | undefined = q.data;

  // colour follows the group across filters: index in the full, name-sorted group list
  const colorOf = useMemo(() => {
    const names = (data?.series ?? []).map((s) => s.group).sort();
    const m = new Map<string, string>();
    names.forEach((n, i) => m.set(n, SERIES_COLORS[i % SERIES_COLORS.length]));
    return m;
  }, [data]);

  const top = useMemo(() => (data?.series ?? []).slice(0, MAX_LINES), [data]);
  const rows = useMemo(() => {
    if (!data) return [];
    return data.buckets.map((b) => {
      const row: Record<string, number | string | null> = { bucket: b };
      for (const s of top) {
        const p = s.points.find((x) => x.bucket === b);
        row[s.group] = p && p.stories > 0 ? p.mean : null;
        row[`${s.group}__n`] = p?.stories ?? 0;
        row[`${s.group}__thin`] = p?.thin ? 1 : 0;
      }
      return row;
    });
  }, [data, top]);

  const toggle = (g: string) =>
    setHidden((cur) => {
      const next = new Set(cur);
      if (next.has(g)) next.delete(g);
      else next.add(g);
      return next;
    });

  return (
    <Card className="min-w-0">
      <CardHeader>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="amber">SENT · TREND</Badge>
          <CardTitle>{t("news.trend.title")}</CardTitle>
          <Badge variant="outline" title={data?.method}>{t("news.heuristic")}</Badge>
        </div>
        <div className="flex flex-wrap items-center gap-1">
          <Seg value={by} onChange={setBy} options={[{ id: "category", label: t("news.trend.topic") }, { id: "sector", label: t("news.trend.sector") }]} />
          <Seg value={bucket} onChange={setBucket} options={[{ id: "day", label: t("news.trend.day") }, { id: "week", label: t("news.trend.week") }]} />
          <Seg value={days} onChange={setDays} options={[{ id: 30, label: "30D" }, { id: 90, label: "90D" }, { id: 180, label: "180D" }]} />
        </div>
      </CardHeader>
      {q.isLoading ? (
        <div className="h-[230px] animate-pulse bg-muted/20" />
      ) : q.isError ? (
        <div className="px-3 py-6 font-mono text-[11px] text-amber-600 dark:text-amber-400">
          Trend unavailable: {(q.error as Error).message}
        </div>
      ) : !data || top.length === 0 ? (
        <div className="px-3 py-6 text-center text-xs text-muted-foreground">
          {t("news.trend.empty")}
        </div>
      ) : (
        <>
          <div className="flex flex-wrap gap-1 px-3 pt-2">
            {top.map((s) => (
              <button
                key={s.group}
                type="button"
                onClick={() => toggle(s.group)}
                title={`${s.group}: ${s.stories} stories, mean ${s.mean.toFixed(2)}`}
                className={cn(
                  "inline-flex items-center gap-1 border border-border px-1 font-mono text-[9.5px]",
                  hidden.has(s.group) ? "opacity-40" : "text-foreground"
                )}
              >
                <span className="h-0.5 w-3" style={{ background: colorOf.get(s.group) }} />
                {s.group}
              </button>
            ))}
          </div>
          <div className="w-full px-2 pt-1" style={{ height: chartHeight }}>
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={rows} margin={{ top: 6, right: 8, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                <XAxis dataKey="bucket" tick={axisTick} tickLine={false} axisLine={false} tickFormatter={(v: string) => v.slice(5)} minTickGap={18} />
                <YAxis
                  orientation="right"
                  domain={[-1, 1]}
                  ticks={[-1, -0.5, 0, 0.5, 1]}
                  tick={axisTick}
                  tickLine={false}
                  axisLine={false}
                  width={34}
                />
                <ReferenceLine y={0} stroke="currentColor" opacity={0.3} />
                <Tooltip
                  contentStyle={chartTooltipStyle}
                  formatter={(val, name, item) => {
                    const p = item?.payload as Record<string, number> | undefined;
                    const n = p?.[`${String(name)}__n`] ?? 0;
                    const thin = p?.[`${String(name)}__thin`] ? " thin" : "";
                    return [`${Number(val).toFixed(2)} (${n} stor${n === 1 ? "y" : "ies"}${thin})`, String(name)];
                  }}
                />
                {top
                  .filter((s) => !hidden.has(s.group))
                  .map((s) => (
                    <Line
                      key={s.group}
                      type="linear"
                      dataKey={s.group}
                      stroke={colorOf.get(s.group)}
                      strokeWidth={2}
                      dot={{ r: 2 }}
                      activeDot={{ r: 4 }}
                      connectNulls={false}
                      isAnimationActive={false}
                    />
                  ))}
              </LineChart>
            </ResponsiveContainer>
          </div>
          <div className="grid grid-cols-[minmax(0,1fr)_56px_56px] gap-x-2 border-t border-border px-3 py-1.5 font-mono text-[10px]">
            <span className="text-muted-foreground">{by === "sector" ? "Sector" : "Topic"}</span>
            <span className="text-right text-muted-foreground">{t("news.trend.stories")}</span>
            <span className="text-right text-muted-foreground">{t("news.trend.mean")}</span>
            {data.series.slice(0, tableRows).map((s) => (
              <div key={s.group} className="contents">
                <span className="truncate">{s.group}</span>
                <span className="text-right">{s.stories}</span>
                <span className={cn("text-right", s.mean > 0.05 ? "text-emerald-500" : s.mean < -0.05 ? "text-rose-500" : "")}>
                  {s.mean > 0 ? "+" : ""}
                  {s.mean.toFixed(2)}
                </span>
              </div>
            ))}
          </div>
          <p className="px-3 pb-2 text-[10px] leading-snug text-muted-foreground">
            Mean lexicon sentiment per story (−1 to +1), each outlet counted once. Points from fewer than 2 stories are
            thin. Heuristic, not a forecast.
          </p>
        </>
      )}
    </Card>
  );
}
