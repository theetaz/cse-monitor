import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ListChecks, RefreshCw, Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { aiApi, type AISummary } from "@/lib/api/ai";
import { hasBYOK, requestLLMConfig } from "@/lib/llmConfig";
import { FactList, GroundedText } from "@/components/ai/GroundedText";

/** Header strip shared by stock, compare and filing summaries. */
export function SummaryMeta({ s }: { s: AISummary }) {
  return (
    <div className="flex flex-wrap items-center gap-1.5 font-mono text-[9.5px] text-muted-foreground">
      <Badge variant={s.usedLlm ? "sky" : "outline"}>{s.label}</Badge>
      {s.usedLlm && s.model && <span>model {s.model}</span>}
      {s.cached && <span>· cached, data unchanged since {s.generatedAt.slice(0, 16).replace("T", " ")} UTC</span>}
      <span>
        · {s.citations.length} of {s.facts.length} facts cited
      </span>
      {(s.unknownCitations?.length ?? 0) > 0 && (
        <span className="text-rose-500" title="The model cited fact ids that do not exist; treat those sentences as unsupported.">
          · {s.unknownCitations!.length} invalid citation{s.unknownCitations!.length > 1 ? "s" : ""}
        </span>
      )}
    </div>
  );
}

/** Text, evidence and gaps of a summary. */
export function SummaryBody({ s, compact = false }: { s: AISummary; compact?: boolean }) {
  const [active, setActive] = useState<string | null>(null);
  const [showFacts, setShowFacts] = useState(false);
  const cited = useMemo(() => new Set(s.citations.map((c) => c.id)), [s.citations]);
  const select = (id: string) => {
    setActive(id);
    setShowFacts(true);
    requestAnimationFrame(() => document.getElementById(`fact-${id}`)?.scrollIntoView({ block: "nearest" }));
  };
  return (
    <div className="space-y-2">
      {s.reason && (
        <div className="flex items-start gap-1.5 border border-amber-500/30 bg-amber-500/5 px-2 py-1 font-mono text-[10px] text-amber-700 dark:text-amber-400">
          <AlertTriangle className="mt-[1px] h-3 w-3 shrink-0" />
          <span>{s.reason}</span>
        </div>
      )}
      <GroundedText text={s.text} facts={s.facts} activeFact={active} onCite={select} />
      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-1.5">
        <button
          type="button"
          onClick={() => setShowFacts((v) => !v)}
          className="inline-flex items-center gap-1 font-mono text-[10px] text-sky-600 hover:underline dark:text-sky-400"
        >
          <ListChecks className="h-3 w-3" />
          {showFacts ? "Hide" : "Show"} evidence ({s.facts.length} facts)
        </button>
        <span className="font-mono text-[9px] text-muted-foreground">{s.disclaimer}</span>
      </div>
      {showFacts && (
        <FactList
          facts={s.facts}
          cited={s.usedLlm ? cited : undefined}
          activeFact={active}
          onSelect={setActive}
          className={compact ? "max-h-48 overflow-y-auto" : "max-h-72 overflow-y-auto"}
        />
      )}
    </div>
  );
}

/** Per-stock AI summary (I1): cached AI summary or a labelled structured summary, never blank. */
export function AISummaryPanel({ symbol }: { symbol: string }) {
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: ["ai-summary", symbol],
    queryFn: () => aiApi.stockSummary(symbol),
    staleTime: 5 * 60_000,
  });
  const gen = useMutation({
    mutationFn: (refresh: boolean) => aiApi.generateStockSummary(symbol, requestLLMConfig(), refresh),
    onSuccess: (s) => qc.setQueryData(["ai-summary", symbol], s),
  });
  const s = gen.data && gen.data.subject === symbol ? gen.data : query.data;
  const hasKey = hasBYOK();

  return (
    <div className="border border-border bg-background/60">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-1.5">
        <div className="flex items-center gap-1.5">
          <Sparkles className="h-3.5 w-3.5 text-amber-500" />
          <span className="font-mono text-[10.5px] font-semibold uppercase tracking-wider text-foreground">
            Grounded research brief
          </span>
        </div>
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => gen.mutate(Boolean(s?.usedLlm))}
            disabled={gen.isPending}
            title={
              hasKey
                ? "Ask the configured model to write the brief from the cited facts"
                : "No model of your own in BYOK settings: the server model is used if one is configured, otherwise the structured summary is returned"
            }
            className="inline-flex items-center gap-1.5 border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 hover:bg-amber-500/20 disabled:opacity-50 dark:text-amber-400"
          >
            <RefreshCw className={`h-3 w-3 ${gen.isPending ? "animate-spin" : ""}`} />
            {gen.isPending ? "Writing..." : s?.usedLlm ? "Regenerate" : "Generate AI summary"}
          </button>
        </div>
      </div>
      <div className="space-y-2 p-3">
        {query.isLoading && !s ? (
          <div className="space-y-1.5">
            <Skeleton className="h-3 w-1/3" />
            <Skeleton className="h-3 w-full" />
            <Skeleton className="h-3 w-5/6" />
            <Skeleton className="h-3 w-2/3" />
          </div>
        ) : query.isError && !s ? (
          <div className="font-mono text-[11px] text-rose-500">
            Summary unavailable: {(query.error as Error).message}
          </div>
        ) : s ? (
          <>
            <SummaryMeta s={s} />
            {gen.isError && (
              <div className="font-mono text-[10.5px] text-rose-500">Generate failed: {(gen.error as Error).message}</div>
            )}
            <SummaryBody s={s} />
          </>
        ) : null}
      </div>
    </div>
  );
}
