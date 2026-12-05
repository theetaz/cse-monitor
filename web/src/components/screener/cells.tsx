import type { ScreenerRow, ScreenerSignal, Verdict } from "@/lib/api/screener";
import { NA } from "@/lib/coverage";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";
import { signalLabel, signalDetail } from "@/lib/i18n/serverLabels";

export const VERDICT_NOTE =
  "Relative valuation only: the multiple against the median of the stock's official CSE sector " +
  "(cheap ≤ 0.8× median, high ≥ 1.25× median). Not a recommendation.";

export const verdictNote = () => t("screener.verdictNote");

const verdictTone: Record<string, string> = {
  cheap: "border-emerald-500/40 bg-emerald-500/12 text-emerald-700 dark:text-emerald-400",
  fair: "border-border bg-muted text-muted-foreground",
  high: "border-rose-500/40 bg-rose-500/12 text-rose-700 dark:text-rose-400",
};

/** "Cheap / Fair / High" chip against the official-sector median. */
export function VerdictChip({ verdict, metric }: { verdict?: Verdict; metric: string }) {
  if (!verdict) return null;
  const rel = `${verdict.relPct > 0 ? "+" : ""}${verdict.relPct.toFixed(0)}%`;
  return (
    <span
      title={t("screener.verdictTitle", { metric, value: fmtNum(verdict.value, 2), sector: verdict.sector, median: fmtNum(verdict.median, 2), rel, peers: verdict.peers, note: verdictNote() })}
      className={cn(
        "ml-1 inline-block rounded-[2px] border px-1 py-px font-mono text-[8.5px] font-semibold uppercase leading-none",
        verdictTone[verdict.label]
      )}
    >
      {tDynamic(`screener.verdict.${verdict.label}`, verdict.label)}
    </span>
  );
}

const signalTone: Record<string, string> = {
  up: "border-emerald-500/40 text-emerald-700 dark:text-emerald-400",
  down: "border-rose-500/40 text-rose-700 dark:text-rose-400",
  neutral: "border-sky-500/40 text-sky-700 dark:text-sky-400",
};

export function SignalChips({ signals, max = 3 }: { signals?: ScreenerSignal[]; max?: number }) {
  if (!signals || signals.length === 0) {
    return <span className="text-muted-foreground/50">—</span>;
  }
  const shown = signals.slice(0, max);
  const rest = signals.length - shown.length;
  return (
    <span className="inline-flex flex-wrap gap-0.5" title={signals.map((s) => `${signalLabel(s)}: ${signalDetail(s)}`).join("\n")}>
      {shown.map((s) => (
        <span
          key={s.code}
          className={cn("rounded-[2px] border px-1 py-px font-mono text-[9px] leading-none", signalTone[s.tone])}
        >
          {signalLabel(s)}
        </span>
      ))}
      {rest > 0 && <span className="font-mono text-[9px] text-muted-foreground">+{rest}</span>}
    </span>
  );
}

export function Sparkline({ data }: { data?: number[] }) {
  if (!data || data.length < 3) {
    return <span className="font-mono text-[10px] text-muted-foreground/50">{NA}</span>;
  }
  const min = Math.min(...data);
  const max = Math.max(...data);
  const span = max - min || 1;
  const w = 64;
  const h = 16;
  const pts = data
    .map((v, i) => `${((i / (data.length - 1)) * w).toFixed(1)},${(h - 2 - ((v - min) / span) * (h - 4)).toFixed(1)}`)
    .join(" ");
  const up = data[data.length - 1] >= data[0];
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} className="inline-block align-middle" aria-hidden>
      <polyline fill="none" stroke={up ? "#10b981" : "#f43f5e"} strokeWidth="1.3" points={pts} />
    </svg>
  );
}

/** Position of the price in its 52-week range as a small bar. */
export function RangeBar({ row }: { row: ScreenerRow }) {
  if (row.pos52w == null) return <span className="text-muted-foreground/50">{NA}</span>;
  return (
    <span
      className="inline-flex items-center gap-1"
      title={t("screener.range52w", { low: fmtNum(row.low52w), high: fmtNum(row.high52w), asOf: row.techAsOf ?? NA })}
    >
      <span className="relative inline-block h-1 w-10 rounded-full bg-muted align-middle">
        <span
          style={{ left: `${Math.max(2, Math.min(98, row.pos52w))}%` }}
          className="absolute -top-0.5 h-2 w-1 -translate-x-1/2 rounded-[1px] bg-amber-500"
        />
      </span>
      <span className="tabular">{fmtNum(row.pos52w, 0)}</span>
    </span>
  );
}
