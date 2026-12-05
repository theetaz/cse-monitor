import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ResultsReactionsPanel } from "@/components/studies/ResultsReactionsPanel";
import { ScenarioLab } from "@/components/studies/ScenarioLab";
import { SeasonalityPanel } from "@/components/studies/SeasonalityPanel";
import { SectorRegimesPanel } from "@/components/studies/SectorRegimesPanel";
import { studiesApi } from "@/lib/api/studies";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

type View = "reactions" | "regimes" | "seasonality" | "scenarios";

const VIEWS: { id: View; label: string; code: string }[] = [
  { id: "reactions", label: "Results Reactions", code: "F8" },
  { id: "regimes", label: "Sector Regimes", code: "MA7" },
  { id: "seasonality", label: "Seasonality", code: "C9" },
  { id: "scenarios", label: "Scenario Engine", code: "MA16" },
];

const selectCls = "h-6 border border-border bg-background px-1.5 font-mono text-[10.5px] text-foreground outline-none focus:border-primary";

function SeasonalityTarget({ target, onChange }: { target: string; onChange: (t: string) => void }) {
  // The ASPI view carries the sector list; it is cached by the panel's own query.
  const aspi = useQuery({ queryKey: ["seasonality", "ASPI"], queryFn: () => studiesApi.seasonality("ASPI"), staleTime: 30 * 60_000, retry: false });
  const [symbol, setSymbol] = useState("");
  const sectors = aspi.data?.sectors ?? [];
  const isSector = sectors.some((s) => s.code === target);
  return (
    <div className="flex items-center gap-1">
      <select className={selectCls} value={target === "ASPI" || isSector ? target : "stock"} onChange={(e) => e.target.value !== "stock" && onChange(e.target.value)}>
        <option value="ASPI">ASPI</option>
        {sectors.map((s) => (
          <option key={s.code} value={s.code}>
            {s.code} · {s.name}
          </option>
        ))}
        {target !== "ASPI" && !isSector && <option value="stock">{target}</option>}
      </select>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const s = symbol.trim().toUpperCase();
          if (s) onChange(s);
        }}
      >
        <input className={cn(selectCls, "w-24 uppercase")} placeholder={t("research.stockPlaceholder")} value={symbol} onChange={(e) => setSymbol(e.target.value)} />
      </form>
    </div>
  );
}

/**
 * Research desk: market-wide reaction to results (F8), sector P/E vs growth
 * regimes (MA7), seasonality of the ASPI, sectors and stocks (C9) and the
 * measured scenario engine with portfolio impact (MA16).
 */
export default function ResearchDesk({ onInspectStock }: { onInspectStock?: (symbol: string) => void }) {
  const [view, setView] = useState<View>("reactions");
  const [target, setTarget] = useState("ASPI");
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-1 border border-border bg-card px-2.5 py-1 font-mono text-[10px]">
        {VIEWS.map((v) => (
          <button
            key={v.id}
            type="button"
            onClick={() => setView(v.id)}
            className={cn(
              "cursor-pointer border px-2 py-0.5 uppercase tracking-wider transition-colors",
              view === v.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-transparent text-muted-foreground hover:border-border hover:text-foreground",
            )}
          >
            <span className="mr-1 opacity-60">{v.code}</span>
            {t(`research.view.${v.id}`)}
          </button>
        ))}
        <span className="ml-auto text-muted-foreground">{t("research.computed")}</span>
      </div>
      {view === "reactions" && <ResultsReactionsPanel onInspectStock={onInspectStock} />}
      {view === "regimes" && <SectorRegimesPanel />}
      {view === "seasonality" && <SeasonalityPanel target={target} toolbar={<SeasonalityTarget target={target} onChange={setTarget} />} />}
      {view === "scenarios" && <ScenarioLab onInspectStock={onInspectStock} />}
    </div>
  );
}
