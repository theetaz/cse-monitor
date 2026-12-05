import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { StockQuote } from "@/lib/api";
import { quantApi } from "@/lib/api/quant";
import { cn } from "@/lib/utils";
import { ScannerTab } from "@/components/automation/ScannerTab";
import { WorkflowEditor } from "@/components/automation/WorkflowEditor";
import { t } from "@/lib/i18n";

interface WorkflowsDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

type Tab = "scanner" | "workflows";

const KEY = "cse-monitor-workflows-tab";

function readTab(): Tab {
  try {
    return localStorage.getItem(KEY) === "workflows" ? "workflows" : "scanner";
  } catch {
    return "scanner";
  }
}

/**
 * End-of-day technical scanner (rules over stored daily bars and screener
 * metrics, saved and scheduled, with alerts) and server-side workflows whose
 * graph drives the result.
 */
export function WorkflowsDesk({ stocks, onInspectStock }: WorkflowsDeskProps) {
  const [tab, setTab] = useState<Tab>(readTab);
  const catalog = useQuery({ queryKey: ["scanner-catalog"], queryFn: quantApi.scannerCatalog, staleTime: 30 * 60_000 });
  const choose = (t: Tab) => {
    setTab(t);
    try {
      localStorage.setItem(KEY, t);
    } catch {
      // storage unavailable
    }
  };
  return (
    <div className="flex flex-col gap-2.5">
      <datalist id="pf-stocks">
        {stocks.map((st) => (
          <option key={st.symbol} value={st.symbol}>
            {st.name}
          </option>
        ))}
      </datalist>
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1 font-mono text-[10.5px]">
          {(
            [
              { id: "scanner", label: t("workflows.tab.scanner") },
              { id: "workflows", label: t("workflows.tab.workflows") },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => choose(t.id)}
              className={cn(
                "border px-2.5 py-1 uppercase tracking-wider transition-colors cursor-pointer",
                tab === t.id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              {t.label}
            </button>
          ))}
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{t("workflows.deskNote")}</span>
      </div>
      {catalog.isLoading && <Skeleton className="h-[560px] w-full" />}
      {catalog.isError && <Card className="p-3 font-mono text-xs text-rose-500">{(catalog.error as Error).message}</Card>}
      {catalog.data && tab === "scanner" && <ScannerTab catalog={catalog.data} onInspectStock={onInspectStock} />}
      {catalog.data && tab === "workflows" && <WorkflowEditor catalog={catalog.data} onInspectStock={onInspectStock} />}
    </div>
  );
}
