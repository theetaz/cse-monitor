import { useQuery } from "@tanstack/react-query";
import { Radar } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { TickerLink } from "@/components/TickerLink";
import { newsStoreApi } from "@/lib/api/newsStore";
import { t } from "@/lib/i18n";

/** N9: velocity spikes (per ticker and topic) and triangulated stories from the stored wire. */
export function NewsSignalsPanel({ onOpenProfile }: { onOpenProfile?: (symbol: string) => void }) {
  const q = useQuery({
    queryKey: ["news-signals"],
    queryFn: newsStoreApi.signals,
    refetchInterval: 300_000,
    staleTime: 60_000,
  });
  const d = q.data;
  return (
    <Card className="min-w-0">
      <CardHeader>
        <div className="flex flex-wrap items-center gap-2">
          <Radar className="h-3.5 w-3.5 text-primary" />
          <CardTitle>{t("news.signals.title")}</CardTitle>
          <Badge variant="outline" title={d?.method}>{t("news.heuristic")}</Badge>
        </div>
        {d && (
          <span className="font-mono text-[10px] text-muted-foreground" title={t("news.signals.baselineTitle")}>
            base {d.baselineDays.toFixed(1)}d
          </span>
        )}
      </CardHeader>
      {q.isLoading ? (
        <div className="h-24 animate-pulse bg-muted/20" />
      ) : q.isError || !d ? (
        <div className="px-3 py-4 font-mono text-[11px] text-amber-600 dark:text-amber-400">
          {q.error ? t("news.sig.unavailableMsg", { message: (q.error as Error).message }) : t("news.sig.unavailable")}
        </div>
      ) : (
        <div className="divide-y divide-border/60">
          <section className="px-3 py-2">
            <div className="mb-1 font-mono text-[9.5px] uppercase text-muted-foreground">{t("news.signals.spikes")}</div>
            {d.spikes.length === 0 ? (
              <div className="text-[11px] text-muted-foreground">{d.note || t("news.sig.none")}</div>
            ) : (
              <ul className="space-y-1.5">
                {d.spikes.map((s) => (
                  <li key={`${s.kind}:${s.key}`} className="text-[11px]">
                    <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
                      <span className="flex items-center gap-1">
                        <span className="border border-amber-500/50 bg-amber-500/10 px-1 text-[9px] text-amber-600 dark:text-amber-400">
                          {s.kind === "ticker" ? t("news.sig.ticker") : t("news.sig.topic")}
                        </span>
                        {s.kind === "ticker" ? (
                          <TickerLink symbol={s.key} onNavigate={onOpenProfile} className="text-amber-600 dark:text-amber-400">
                            {s.key.split(".")[0]}
                          </TickerLink>
                        ) : (
                          <span className="text-foreground">{s.key}</span>
                        )}
                      </span>
                      <span className="text-muted-foreground" title={t("news.sig.z", { z: s.z.toFixed(1) })}>
                        {s.recent} vs {s.baselinePerDay.toFixed(1)}/day · ×{s.ratio.toFixed(1)}
                      </span>
                    </div>
                    {s.stories.slice(0, 2).map((st) => (
                      <a key={st.key} href={st.link} target="_blank" rel="noopener noreferrer" className="block truncate text-muted-foreground hover:text-foreground">
                        {st.title}
                      </a>
                    ))}
                  </li>
                ))}
              </ul>
            )}
          </section>
          <section className="px-3 py-2">
            <div className="mb-1 font-mono text-[9.5px] uppercase text-muted-foreground">{t("news.signals.triangulated")}</div>
            {d.triangulated.length === 0 ? (
              <div className="text-[11px] text-muted-foreground">{t("news.signals.noTri")}</div>
            ) : (
              <ul className="space-y-1.5">
                {d.triangulated.slice(0, 8).map((tr) => (
                  <li key={tr.key} className="text-[11px]">
                    <a href={tr.link} target="_blank" rel="noopener noreferrer" className="font-medium hover:text-amber-600 dark:hover:text-amber-400">
                      {tr.title}
                    </a>
                    <div className="font-mono text-[9.5px] text-muted-foreground">
                      {t("news.sig.outlets", { count: tr.independent, publishers: tr.publishers.join(", "), spread: tr.spreadMinutes < 120 ? `${tr.spreadMinutes}m` : `${Math.round(tr.spreadMinutes / 60)}h` })}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}
    </Card>
  );
}
