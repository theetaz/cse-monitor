import { useState } from "react";
import { Card } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import { EmptyState } from "@/components/portfolio/common";
import { BasketsPanel } from "./BasketsPanel";
import { DcaPanel } from "./DcaPanel";
import { MonteCarloPanel } from "./MonteCarloPanel";
import { OptimiserPanel } from "./OptimiserPanel";
import { StressPanel } from "./StressPanel";

type Sub = "montecarlo" | "optimiser" | "stress" | "baskets" | "dca";

const SUBS: { id: Sub; label: string; needsBook: boolean }[] = [
  { id: "montecarlo", label: "Monte Carlo", needsBook: true },
  { id: "optimiser", label: "Optimiser", needsBook: false },
  { id: "stress", label: "Stress tests", needsBook: true },
  { id: "baskets", label: "Custom baskets", needsBook: false },
  { id: "dca", label: "DCA & average cost", needsBook: false },
];

const KEY = "cse-monitor-quant-tab";

function readSub(): Sub {
  try {
    const v = localStorage.getItem(KEY) as Sub | null;
    return v && SUBS.some((s) => s.id === v) ? v : "montecarlo";
  } catch {
    return "montecarlo";
  }
}

/** Portfolio quant lab: simulations, optimisation, stress tests, baskets and DCA. */
export function QuantLab({ portfolioId, onInspectStock }: { portfolioId: number; onInspectStock: (s: string) => void }) {
  const [sub, setSub] = useState<Sub>(readSub);
  const choose = (s: Sub) => {
    setSub(s);
    try {
      localStorage.setItem(KEY, s);
    } catch {
      // storage unavailable
    }
  };
  const spec = SUBS.find((s) => s.id === sub)!;
  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1">
        <div className="flex flex-wrap gap-1 font-mono text-[10.5px]">
          {SUBS.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => choose(s.id)}
              className={cn(
                "border-b-2 px-2 py-1 uppercase tracking-wider cursor-pointer",
                sub === s.id ? "border-amber-500 text-amber-600 dark:text-amber-400" : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              {s.label}
            </button>
          ))}
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">Stored daily history · illustrations, not advice</span>
      </div>
      {spec.needsBook && portfolioId <= 0 ? (
        <Card>
          <EmptyState className="m-2.5 min-h-[300px]">Create or select a portfolio with holdings to run {spec.label.toLowerCase()}.</EmptyState>
        </Card>
      ) : (
        <>
          {sub === "montecarlo" && <MonteCarloPanel key={portfolioId} portfolioId={portfolioId} />}
          {sub === "optimiser" && <OptimiserPanel key={portfolioId} portfolioId={portfolioId} onInspectStock={onInspectStock} />}
          {sub === "stress" && <StressPanel key={portfolioId} portfolioId={portfolioId} />}
          {sub === "baskets" && <BasketsPanel onInspectStock={onInspectStock} />}
          {sub === "dca" && <DcaPanel />}
        </>
      )}
    </div>
  );
}
