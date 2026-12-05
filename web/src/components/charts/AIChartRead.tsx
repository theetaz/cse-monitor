import { useEffect, useMemo, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Bot, RefreshCw, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { FactList, GroundedText } from "@/components/ai/GroundedText";
import { agentLLMConfig, agentsApi } from "@/lib/api/agents";
import { cn } from "@/lib/utils";

// AI chart read (roadmap C8): sends the computed indicators, heuristic signal readings, support
// and resistance zones and recent events (numbers, never a chart image) to the model and shows a
// short labelled technical read that cites them. Without a model it shows the structured read.

/** Indicators the server computes by default (internal/store/chart_read.go). */
const DEFAULT_INDICATORS = ["sma:20", "sma:50", "sma:200", "rsi:14", "macd:12,26,9", "bb:20,2", "atr:14", "adx:14"];
const MAX_INDICATORS = 12;

export function AIChartRead({ symbol, indicators = [] }: { symbol: string; indicators?: string[] }) {
  const [open, setOpen] = useState(false);
  const [showFacts, setShowFacts] = useState(false);
  const [activeFact, setActiveFact] = useState<string | null>(null);
  const specs = useMemo(
    () => Array.from(new Set([...DEFAULT_INDICATORS, ...indicators])).slice(0, MAX_INDICATORS),
    [indicators]
  );

  const read = useMutation({
    mutationFn: (sym: string) => agentsApi.chartRead(sym, agentLLMConfig(), specs),
  });
  const { reset, mutate } = read;

  // A read belongs to one symbol: drop it when the chart changes.
  useEffect(() => {
    reset();
    setActiveFact(null);
  }, [symbol, reset]);

  const toggle = () => {
    const next = !open;
    setOpen(next);
    if (next && !read.data && !read.isPending) mutate(symbol);
  };

  const sum = read.data?.summary;
  const a = read.data?.analysis;
  const cited = useMemo(() => new Set((sum?.citations ?? []).map((f) => f.id)), [sum]);

  return (
    <span className="relative">
      <button
        type="button"
        onClick={toggle}
        title="AI technical read of this chart's indicators, signals, levels and events (cited; not advice)"
        className={cn(
          "inline-flex h-6 items-center gap-1 border px-1.5 font-mono text-[10px]",
          open
            ? "border-sky-500 bg-sky-500/15 text-sky-600 dark:text-sky-400"
            : "border-sky-500/40 bg-sky-500/5 text-sky-600 hover:bg-sky-500/15 dark:text-sky-400"
        )}
      >
        <Bot className="h-3 w-3" /> AI read
      </button>
      {open && (
        <div className="absolute right-0 top-full z-40 mt-1 flex max-h-[min(560px,80vh)] w-[min(420px,92vw)] flex-col border border-sky-500/50 bg-card shadow-xl">
          <div className="flex items-center gap-1.5 border-b border-border bg-sky-500/10 px-2 py-1">
            <span className="font-mono text-[10.5px] font-semibold text-sky-600 dark:text-sky-400">CHART READ · {symbol}</span>
            {sum && <Badge variant={sum.usedLlm ? "sky" : "outline"}>{sum.label}</Badge>}
            <div className="ml-auto flex items-center gap-1">
              <button
                type="button"
                title="Read again"
                disabled={read.isPending}
                onClick={() => mutate(symbol)}
                className="p-0.5 text-muted-foreground hover:text-foreground disabled:opacity-50"
              >
                <RefreshCw className={cn("h-3 w-3", read.isPending && "animate-spin")} />
              </button>
              <button type="button" title="Close" onClick={() => setOpen(false)} className="p-0.5 text-muted-foreground hover:text-foreground">
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
          <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-2.5">
            {read.isPending ? (
              <div className="space-y-1.5">
                <div className="font-mono text-[10px] text-sky-500">Computing indicators, signals and levels…</div>
                <Skeleton className="h-3 w-full" />
                <Skeleton className="h-3 w-5/6" />
                <Skeleton className="h-3 w-4/6" />
              </div>
            ) : read.isError ? (
              <div className="font-mono text-[11px] text-rose-500">{(read.error as Error).message}</div>
            ) : sum && a ? (
              <>
                {a.bars === 0 ? (
                  <div className="font-mono text-[11px] text-muted-foreground">
                    No stored daily bars for {symbol}, so there is nothing to read yet.
                  </div>
                ) : (
                  <GroundedText text={sum.text} facts={sum.facts} activeFact={activeFact} onCite={(id) => { setActiveFact(id); setShowFacts(true); }} />
                )}
                {sum.reason && <div className="font-mono text-[10px] text-amber-600 dark:text-amber-400">{sum.reason}</div>}
                {sum.unknownCitations && sum.unknownCitations.length > 0 && (
                  <div className="font-mono text-[10px] text-rose-500">
                    The model cited ids that are not in the data ({sum.unknownCitations.join(", ")}).
                  </div>
                )}
                <div className="font-mono text-[9.5px] text-muted-foreground">
                  {a.bars} daily bars to {a.asOf ?? "n/a"}
                  {a.provisional ? " (last bar is today's live session)" : ""} · {a.indicators.length} indicators ·{" "}
                  {a.levels.length} levels · {a.events.length} events. {a.heuristic}
                </div>
                <button
                  type="button"
                  onClick={() => setShowFacts((v) => !v)}
                  className="font-mono text-[10px] text-sky-600 hover:underline dark:text-sky-400"
                >
                  {showFacts ? "Hide" : "Show"} the {sum.facts.length} facts sent ({sum.citations.length} cited)
                </button>
                {showFacts && <FactList facts={sum.facts} cited={cited} activeFact={activeFact} onSelect={setActiveFact} />}
                <div className="border-t border-border pt-1 font-mono text-[9.5px] text-muted-foreground">{sum.disclaimer}</div>
              </>
            ) : null}
          </div>
        </div>
      )}
    </span>
  );
}
