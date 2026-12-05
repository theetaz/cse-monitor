import { Badge } from "@/components/ui/badge";
import type { RiskModel } from "@/lib/api/newsStore";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";
import { riskComponentName, themeLabel } from "@/lib/i18n/serverLabels";

const fmt = (v: number | null | undefined, d = 0) => (v == null ? "n/a" : v.toFixed(d));

/** MA15: the policy risk index with every component, its weight and value (heuristic). */
export function RiskModelPanel({ model }: { model: RiskModel }) {
  return (
    <div className="border-t border-border px-4 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="font-mono text-[10px] font-semibold uppercase text-muted-foreground">{t("news.risk.how")}</span>
          <Badge variant="outline" title={model.method}>{t("news.risk.heuristic")}</Badge>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {t("news.risk.window", { stories: model.stories, days: model.windowDays })}
        </span>
      </div>
      {model.index == null && model.reason && (
        <div className="mt-1 font-mono text-[10.5px] text-amber-600 dark:text-amber-400">{t("news.risk.noIndex", { reason: model.reason })}</div>
      )}
      <div className="mt-1.5 grid grid-cols-1 gap-1.5 sm:grid-cols-2 xl:grid-cols-5">
        {model.components.map((c) => (
          <div
            key={c.id}
            className={cn("border border-border bg-secondary/30 p-2", c.value == null && "opacity-70")}
            title={c.detail + (c.reason ? `\n${t("news.risk.unavailable", { reason: c.reason })}` : "")}
          >
            <div className="flex items-center justify-between gap-1 font-mono text-[10px]">
              <span className="truncate text-muted-foreground">{riskComponentName(c)}</span>
              <span className="shrink-0 text-muted-foreground">w {Math.round(c.weight * 100)}%</span>
            </div>
            <div className="mt-0.5 flex items-baseline justify-between gap-1 font-mono">
              <span className="text-sm font-bold">{fmt(c.value)}</span>
              <span className="text-[10px] text-muted-foreground">
                {c.contribution == null ? t("news.risk.notCounted") : t("news.risk.pts", { pts: `+${c.contribution.toFixed(1)}` })}
              </span>
            </div>
            <div className="mt-1 h-1 w-full bg-muted">
              <div className="h-full bg-amber-500" style={{ width: `${Math.max(0, Math.min(100, c.value ?? 0))}%` }} />
            </div>
            <p className="mt-1 line-clamp-2 text-[10px] leading-snug text-muted-foreground">{c.value == null ? c.reason : c.detail}</p>
          </div>
        ))}
      </div>
      {model.themes.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1 font-mono text-[10px]">
          {model.themes.map((tx) => (
            <span
              key={tx.theme}
              className={cn("border px-1.5 py-0.5", tx.theme === model.activeTheme ? "border-amber-500/50 bg-amber-500/10" : "border-border")}
              title={t("news.risk.themeTitle", { stories: tx.stories, negative: tx.negative, mean: tx.mean.toFixed(2) })}
            >
              {themeLabel(tx.theme)} <span className="text-muted-foreground">{tx.stories}</span>
            </span>
          ))}
        </div>
      )}
      <p className="mt-1.5 text-[10px] leading-snug text-muted-foreground">
        {t("news.risk.foot")}
      </p>
    </div>
  );
}
