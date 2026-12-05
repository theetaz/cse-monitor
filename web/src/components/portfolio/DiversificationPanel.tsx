import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle, RefreshCw, Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { SummaryBody, SummaryMeta } from "@/components/ai/AISummaryPanel";
import type { AISummary } from "@/lib/api/ai";
import { personasApi, type DivBucket, type DiversificationReport } from "@/lib/api/personas";
import { hasBYOK, requestLLMConfig } from "@/lib/llmConfig";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, lkr, short } from "./common";

// AI portfolio diversification (roadmap 4.5, matrix I11): the structured report is computed
// without a model; the narrative is an optional, labelled AI summary of the same facts.

type Scope = number | "all";

const FLAG_STYLE: Record<string, string> = {
  high: "border-rose-500/40 bg-rose-500/5 text-rose-600 dark:text-rose-400",
  watch: "border-amber-500/40 bg-amber-500/5 text-amber-700 dark:text-amber-400",
  info: "border-border bg-muted/30 text-muted-foreground",
};

const FX_TONE: Record<string, string> = {
  gain: "bg-emerald-500",
  flat: "bg-sky-500",
  fall: "bg-rose-500",
  none: "bg-muted-foreground/40",
};

const pct = (v: number | null | undefined, dec = 1) => (v === null || v === undefined ? "n/a" : `${fmtNum(v, dec)}%`);
const signedPct = (v: number | null | undefined, dec = 2) =>
  v === null || v === undefined ? "n/a" : `${v > 0 ? "+" : ""}${fmtNum(v, dec)}%`;

export function DiversificationPanel({ className }: { className?: string }) {
  const [scope, setScope] = useState<Scope>("all");
  const q = useQuery({
    queryKey: ["portfolio-diversification", scope],
    queryFn: () => personasApi.diversification(scope),
    staleTime: 60_000,
  });
  const ai = useMutation({ mutationFn: () => personasApi.diversificationAI(scope, requestLLMConfig()) });
  const r = q.data;

  const changeScope = (v: string) => {
    setScope(v === "all" ? "all" : Number(v));
    ai.reset();
  };

  return (
    <Card className={cn("flex min-w-0 flex-col", className)}>
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <CardTitle>Diversification report</CardTitle>
        <div className="flex items-center gap-1.5">
          <select
            value={String(scope)}
            onChange={(e) => changeScope(e.target.value)}
            aria-label="Portfolio"
            className="h-[22px] border border-border bg-card px-1 font-mono text-[10px] outline-none focus:border-sky-500"
          >
            <option value="all">All portfolios</option>
            {(r?.portfolios ?? []).map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={() => q.refetch()}
            disabled={q.isFetching}
            title="Recompute"
            className="inline-flex h-[22px] items-center border border-border px-1.5 text-muted-foreground hover:text-foreground disabled:opacity-50"
          >
            <RefreshCw className={cn("h-3 w-3", q.isFetching && "animate-spin")} />
          </button>
        </div>
      </CardHeader>

      {q.isLoading && (
        <div className="space-y-2 p-2.5">
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-40 w-full" />
          <Skeleton className="h-28 w-full" />
        </div>
      )}
      {q.isError && (
        <div className="p-2.5 font-mono text-xs text-rose-500">Could not build the report: {(q.error as Error).message}</div>
      )}
      {r && r.holdings.length === 0 && (
        <div className="p-2.5">
          <EmptyState>
            No priced holdings in {scope === "all" ? "your portfolios" : "this portfolio"}. Record trades in the Ledger tab to
            see sector, business-line and rupee exposure.
          </EmptyState>
          <Warnings r={r} />
        </div>
      )}
      {r && r.holdings.length > 0 && (
        <div className="flex flex-col gap-2.5 p-2.5">
          <ConcentrationStrip r={r} />
          <Flags r={r} />
          <div className="grid gap-2.5 xl:grid-cols-2">
            <SectorBars r={r} />
            <FXBlock r={r} />
          </div>
          <Segments r={r} />
          <AINarrative
            pending={ai.isPending}
            error={ai.error as Error | null}
            summary={ai.data?.summary as AISummary | undefined}
            onRun={() => ai.mutate()}
          />
          <Warnings r={r} />
        </div>
      )}
      {r && (
        <Basis>
          {r.label} · as of {r.asOf.slice(0, 16).replace("T", " ")} · {r.basis.join(" ")} {r.disclaimer}
        </Basis>
      )}
    </Card>
  );
}

function Stat({ label, value, sub, tone }: { label: string; value: string; sub?: string; tone?: string }) {
  return (
    <div className="min-w-0 border border-border bg-muted/20 px-2 py-1.5">
      <div className="font-mono text-[9px] uppercase tracking-wider text-muted-foreground">{label}</div>
      <div className={cn("truncate font-mono text-sm font-semibold tabular-nums", tone)}>{value}</div>
      {sub && <div className="truncate font-mono text-[9px] text-muted-foreground">{sub}</div>}
    </div>
  );
}

function ConcentrationStrip({ r }: { r: DiversificationReport }) {
  const c = r.concentration;
  return (
    <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3 lg:grid-cols-6">
      <Stat label="Market value" value={lkr(r.marketValue)} sub={`${c.holdings} holdings`} />
      <Stat label="Largest holding" value={pct(c.top1)} sub={short(c.largest)} />
      <Stat label="Top 3 / top 5" value={`${pct(c.top3, 0)} / ${pct(c.top5, 0)}`} sub="share of value" />
      <Stat label="Effective holdings" value={fmtNum(c.effectiveN, 1)} sub={`HHI ${fmtNum(c.hhi, 0)}`} />
      <Stat label="Sectors" value={String(c.sectors)} sub={`effective ${fmtNum(c.effectiveSectors, 1)}`} />
      <Stat label="Largest sector" value={pct(c.topSector)} sub={c.largestSector || "n/a"} />
    </div>
  );
}

function Flags({ r }: { r: DiversificationReport }) {
  if (r.flags.length === 0) return null;
  return (
    <div className="space-y-1">
      <div className="font-mono text-[9px] uppercase tracking-wider text-muted-foreground">Flags (heuristic thresholds)</div>
      {r.flags.map((f) => (
        <div key={f.code + f.message} className={cn("flex items-start gap-1.5 border px-2 py-1 font-mono text-[10.5px]", FLAG_STYLE[f.level])}>
          {f.level !== "info" && <AlertTriangle className="mt-[1px] h-3 w-3 shrink-0" />}
          <span>{f.message}</span>
        </div>
      ))}
    </div>
  );
}

function BucketBars({ buckets, tone }: { buckets: DivBucket[]; tone: (b: DivBucket) => string }) {
  return (
    <div className="space-y-1">
      {buckets.map((b) => (
        <div key={b.key} className="font-mono text-[10.5px]" title={b.symbols.map(short).join(", ")}>
          <div className="flex items-baseline justify-between gap-2">
            <span className="truncate">{b.label}</span>
            <span className="shrink-0 tabular-nums text-muted-foreground">
              {pct(b.weight)} · {b.count}
            </span>
          </div>
          <div className="mt-0.5 h-1.5 w-full bg-muted">
            <div className={cn("h-full", tone(b))} style={{ width: `${Math.max(0, Math.min(100, b.weight))}%` }} />
          </div>
        </div>
      ))}
    </div>
  );
}

function SectorBars({ r }: { r: DiversificationReport }) {
  return (
    <div className="min-w-0 border border-border p-2">
      <div className="mb-1.5 font-mono text-[9px] uppercase tracking-wider text-muted-foreground">Value by official CSE sector</div>
      <BucketBars buckets={r.sectors} tone={(b) => (b.key === "Not classified" ? "bg-muted-foreground/40" : "bg-amber-500")} />
    </div>
  );
}

function FXBlock({ r }: { r: DiversificationReport }) {
  const fx = r.fx;
  const visible = fx.buckets.filter((b) => b.count > 0);
  return (
    <div className="min-w-0 border border-border p-2">
      <div className="mb-1.5 flex items-baseline justify-between gap-2 font-mono text-[9px] uppercase tracking-wider text-muted-foreground">
        <span>Rupee sensitivity · USD/LKR +{fmtNum(fx.shockPct, 0)}%</span>
        <Badge variant="outline">heuristic</Badge>
      </div>
      {!fx.measured ? (
        <EmptyState className="min-h-[80px]">{fx.reason || "Sensitivity could not be measured from stored history."}</EmptyState>
      ) : (
        <>
          <div className="mb-2 grid grid-cols-3 gap-1.5">
            <Stat
              label="Est. portfolio move"
              value={signedPct(fx.impactPct)}
              tone={fx.impactPct === null ? undefined : fx.impactPct < 0 ? "text-rose-500" : "text-emerald-500"}
            />
            <Stat label="Est. LKR change" value={fx.impactLkr === null ? "n/a" : lkr(fx.impactLkr)} />
            <Stat label="Measured" value={pct(fx.coveredPct, 0)} sub={`${pct(fx.sectorLevelPct, 0)} sector-level`} />
          </div>
          <BucketBars buckets={visible} tone={(b) => FX_TONE[b.key] ?? "bg-sky-500"} />
          <table className="mt-2 w-full font-mono text-[10px]">
            <thead className="text-muted-foreground">
              <tr className="border-b border-border">
                <th className="py-0.5 text-left font-normal">Holding</th>
                <th className="py-0.5 text-right font-normal">Weight</th>
                <th className="py-0.5 text-right font-normal">Est. move</th>
              </tr>
            </thead>
            <tbody>
              {fx.positions.map((p) => (
                <tr key={p.symbol} className="border-b border-border/40" title={p.fxReason}>
                  <td className="py-0.5">
                    {short(p.symbol)}
                    {p.fxSectorLevel && <span className="ml-1 text-muted-foreground">(sector)</span>}
                    {p.fxLowConfidence && <span className="ml-1 text-amber-600 dark:text-amber-400">low conf.</span>}
                  </td>
                  <td className="py-0.5 text-right tabular-nums">{pct(p.weight)}</td>
                  <td
                    className={cn(
                      "py-0.5 text-right tabular-nums",
                      p.fxImpact === null ? "text-muted-foreground" : p.fxImpact < 0 ? "text-rose-500" : "text-emerald-500"
                    )}
                  >
                    {signedPct(p.fxImpact)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      {fx.basis && <div className="mt-1.5 font-mono text-[9px] text-muted-foreground">{fx.basis}</div>}
    </div>
  );
}

function Segments({ r }: { r: DiversificationReport }) {
  const s = r.segments;
  return (
    <div className="min-w-0 border border-border p-2">
      <div className="mb-1 flex flex-wrap items-baseline justify-between gap-2 font-mono text-[9px] uppercase tracking-wider text-muted-foreground">
        <span>Business lines</span>
        <span className="normal-case tracking-normal">
          {s.basis === "segments" ? "revenue by segment" : "fallback: sector + stated principal activities"} · {pct(s.coveredPct, 0)}{" "}
          of value described
        </span>
      </div>
      <div className="mb-1.5 font-mono text-[9.5px] text-muted-foreground">{s.note}</div>
      <div className="grid gap-x-3 gap-y-1.5 md:grid-cols-2">
        {s.lines.map((l) => (
          <div key={l.symbol} className="min-w-0 border-l-2 border-border pl-2 font-mono text-[10.5px]">
            <div className="flex items-baseline justify-between gap-2">
              <span className="truncate font-semibold">
                {short(l.symbol)} <span className="font-normal text-muted-foreground">{l.sector}</span>
              </span>
              <span className="shrink-0 tabular-nums text-muted-foreground">{pct(l.weight)}</span>
            </div>
            {l.activities ? (
              <div className="line-clamp-3 text-[10px] text-foreground/80" title={l.activities}>
                {l.activities}
                {l.source && <span className="ml-1 text-muted-foreground">({l.source})</span>}
              </div>
            ) : (
              <div className="text-[10px] italic text-muted-foreground">{l.missing || "Principal activities not available."}</div>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

function AINarrative({
  pending,
  error,
  summary,
  onRun,
}: {
  pending: boolean;
  error: Error | null;
  summary: AISummary | undefined;
  onRun: () => void;
}) {
  const byok = hasBYOK();
  return (
    <div className="min-w-0 border border-sky-500/30 bg-sky-500/5 p-2">
      <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1 font-mono text-[10px] font-semibold uppercase tracking-wider text-sky-600 dark:text-sky-400">
          <Sparkles className="h-3 w-3" /> AI narrative
        </span>
        <button
          type="button"
          onClick={onRun}
          disabled={pending}
          className="border border-sky-500/50 px-2 py-0.5 font-mono text-[10px] text-sky-600 hover:bg-sky-500/10 disabled:opacity-50 dark:text-sky-400"
        >
          {pending ? "Writing…" : summary ? "Rewrite" : "Write narrative"}
        </button>
      </div>
      {!summary && !pending && !error && (
        <div className="font-mono text-[10px] text-muted-foreground">
          Summarises the report above with citations to its facts. Uses {byok ? "your own model settings" : "the server model"}; without
          a model a labelled fact summary is returned instead.
        </div>
      )}
      {pending && <Skeleton className="h-20 w-full" />}
      {error && <div className="font-mono text-[10.5px] text-rose-500">{error.message}</div>}
      {summary && !pending && (
        <div className="space-y-1.5">
          <SummaryMeta s={summary} />
          <SummaryBody s={summary} compact />
        </div>
      )}
    </div>
  );
}

function Warnings({ r }: { r: DiversificationReport }) {
  const notes = [...(r.excluded ?? []).map((e) => `Excluded: ${e}`), ...(r.warnings ?? [])];
  if (notes.length === 0) return null;
  return (
    <ul className="space-y-0.5 font-mono text-[9.5px] text-muted-foreground">
      {notes.map((n) => (
        <li key={n}>· {n}</li>
      ))}
    </ul>
  );
}
