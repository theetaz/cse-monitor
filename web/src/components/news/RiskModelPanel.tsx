import { Badge } from "@/components/ui/badge";
import type { RiskModel } from "@/lib/api/newsStore";
import { cn } from "@/lib/utils";

const fmt = (v: number | null | undefined, d = 0) => (v == null ? "n/a" : v.toFixed(d));

/** MA15: the policy risk index with every component, its weight and value (heuristic). */
export function RiskModelPanel({ model }: { model: RiskModel }) {
  return (
    <div className="border-t border-border px-4 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="font-mono text-[10px] font-semibold uppercase text-muted-foreground">How the index is built</span>
          <Badge variant="outline" title={model.method}>heuristic</Badge>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {model.stories} stories · last {model.windowDays} days
        </span>
      </div>
      {model.index == null && model.reason && (
        <div className="mt-1 font-mono text-[10.5px] text-amber-600 dark:text-amber-400">No index: {model.reason}</div>
      )}
      <div className="mt-1.5 grid grid-cols-1 gap-1.5 sm:grid-cols-2 xl:grid-cols-5">
        {model.components.map((c) => (
          <div
            key={c.id}
            className={cn("border border-border bg-secondary/30 p-2", c.value == null && "opacity-70")}
            title={c.detail + (c.reason ? `\nUnavailable: ${c.reason}` : "")}
          >
            <div className="flex items-center justify-between gap-1 font-mono text-[10px]">
              <span className="truncate text-muted-foreground">{c.name}</span>
              <span className="shrink-0 text-muted-foreground">w {Math.round(c.weight * 100)}%</span>
            </div>
            <div className="mt-0.5 flex items-baseline justify-between gap-1 font-mono">
              <span className="text-sm font-bold">{fmt(c.value)}</span>
              <span className="text-[10px] text-muted-foreground">
                {c.contribution == null ? "not counted" : `+${c.contribution.toFixed(1)} pts`}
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
              title={`${tx.stories} stories, ${tx.negative} negative, mean sentiment ${tx.mean.toFixed(2)} (heuristic)`}
            >
              {tx.theme} <span className="text-muted-foreground">{tx.stories}</span>
            </span>
          ))}
        </div>
      )}
      <p className="mt-1.5 text-[10px] leading-snug text-muted-foreground">
        Weights are rescaled over the components that have data. Scores come from a headline lexicon, not a forecast; the
        scenarios below are illustrative transmission maps, separate from this index.
      </p>
    </div>
  );
}
