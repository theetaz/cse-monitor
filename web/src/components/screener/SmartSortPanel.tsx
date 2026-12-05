import { X } from "lucide-react";
import type { MetricsCatalog } from "@/lib/api/screener";

export const DEFAULT_SMART_WEIGHTS: Record<string, number> = { pe: 2, pb: 2, dividendYield: 1, roe: 1, return1Y: 1 };

const TEMPLATES: { label: string; weights: Record<string, number> }[] = [
  { label: "Value", weights: { pe: 3, pb: 3, dividendYield: 1 } },
  { label: "Income", weights: { dividendYield: 3, pe: 1, roe: 1 } },
  { label: "Quality", weights: { roe: 3, epsYoyPct: 2, navYoyPct: 1 } },
  { label: "Momentum", weights: { return3M: 2, return1Y: 2, sma200GapPct: 1 } },
  { label: "Liquidity", weights: { turnoverMedian20: 3, turnoverSurge: 1 } },
];

interface SmartSortPanelProps {
  catalog: MetricsCatalog | undefined;
  weights: Record<string, number>;
  onChange: (weights: Record<string, number>) => void;
  onClose: () => void;
  ignored?: string[];
}

/**
 * User-weighted Smart Sort. Each metric is turned into a percentile rank
 * across the universe (inverted when lower is better); the score is the
 * weighted average over the metrics a stock has. A heuristic, not advice.
 */
export function SmartSortPanel({ catalog, weights, onChange, onClose, ignored }: SmartSortPanelProps) {
  const metrics = (catalog?.metrics ?? []).filter((m) => m.better !== "neutral");
  const entries = Object.entries(weights);

  return (
    <div className="space-y-1.5 border-b border-amber-500/40 bg-amber-500/5 px-2.5 py-1.5 font-mono text-[10px]">
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="font-semibold text-amber-600 dark:text-amber-400">SMART SORT</span>
        <span className="border border-amber-500/40 px-1 text-[9px] uppercase text-amber-600 dark:text-amber-400">heuristic</span>
        <span className="text-muted-foreground">Templates:</span>
        {TEMPLATES.map((t) => (
          <button
            key={t.label}
            type="button"
            onClick={() => onChange(t.weights)}
            className="border border-border px-1 py-0.5 text-muted-foreground hover:text-foreground"
          >
            {t.label}
          </button>
        ))}
        <button type="button" onClick={onClose} className="ml-auto text-muted-foreground hover:text-foreground" aria-label="Close Smart Sort">
          <X className="h-3 w-3" />
        </button>
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        {entries.map(([key, w]) => {
          const m = metrics.find((x) => x.key === key);
          return (
            <span key={key} className="inline-flex items-center gap-1 border border-border bg-background/60 px-1 py-0.5">
              <span className="text-foreground" title={m ? `${m.better === "lower" ? "Lower" : "Higher"} is ranked better` : undefined}>
                {m?.label ?? key}
                <span className="ml-0.5 text-muted-foreground">{m?.better === "lower" ? "↓" : "↑"}</span>
              </span>
              <input
                type="range"
                min={0}
                max={5}
                step={1}
                value={w}
                onChange={(e) => onChange({ ...weights, [key]: Number(e.target.value) })}
                className="h-1 w-16 accent-amber-500"
                aria-label={`${m?.label ?? key} weight`}
              />
              <span className="w-3 text-right tabular">{w}</span>
              <button
                type="button"
                onClick={() => {
                  const next = { ...weights };
                  delete next[key];
                  onChange(next);
                }}
                aria-label={`Remove ${m?.label ?? key}`}
                className="text-muted-foreground hover:text-rose-500"
              >
                <X className="h-2.5 w-2.5" />
              </button>
            </span>
          );
        })}
        <select
          value=""
          onChange={(e) => e.target.value && onChange({ ...weights, [e.target.value]: 1 })}
          className="max-w-[180px] border border-border bg-background px-1 py-0.5 text-[10.5px] text-foreground outline-none"
        >
          <option value="">+ metric</option>
          {metrics
            .filter((m) => !(m.key in weights))
            .map((m) => (
              <option key={m.key} value={m.key}>
                {m.label}
              </option>
            ))}
        </select>
      </div>
      <div className="text-[9.5px] text-muted-foreground">
        {catalog?.smartSortNote ??
          "Heuristic ranking: weighted average of percentile ranks over the metrics each stock has. Not investment advice."}
        {ignored && ignored.length > 0 && <span className="ml-1 text-amber-600">Ignored: {ignored.join(", ")}.</span>}
      </div>
    </div>
  );
}
