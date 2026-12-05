import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { StockQuote } from "@/lib/api";
import { portfolioApi } from "@/lib/api/portfolio";
import { PortfolioAIChatPanel } from "@/components/PortfolioAdvancedPanels";
import { PaperTradingPanel } from "@/components/portfolio/PaperTradingPanel";
import { AlertsCard } from "@/components/portfolio/AlertsCard";
import { AnalyticsPanel, ValueHistoryCard } from "@/components/portfolio/AnalyticsPanel";
import { EventsPanel } from "@/components/portfolio/EventsPanel";
import { HoldingsPanel, PortfolioKpis } from "@/components/portfolio/HoldingsPanel";
import { ImportPanel } from "@/components/portfolio/ImportPanel";
import { ActionForm, LedgerTable, TradeForm } from "@/components/portfolio/LedgerPanel";
import { PortfolioSwitcher } from "@/components/portfolio/PortfolioSwitcher";
import { StatementPanel } from "@/components/portfolio/StatementPanel";
import { QuantLab } from "@/components/quant/QuantLab";
import { bookKey } from "@/components/portfolio/common";
import { cn } from "@/lib/utils";

interface PortfolioDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

type Tab = "overview" | "ledger" | "analytics" | "quant" | "statement" | "import" | "paper" | "ai";

const TABS: { id: Tab; label: string }[] = [
  { id: "overview", label: "Overview" },
  { id: "ledger", label: "Ledger & corporate actions" },
  { id: "analytics", label: "Analytics & risk" },
  { id: "quant", label: "Quant lab" },
  { id: "statement", label: "Activity statement" },
  { id: "import", label: "Import" },
  { id: "paper", label: "Paper trading" },
  { id: "ai", label: "Portfolio AI" },
];

const ACTIVE_KEY = "cse-monitor-active-portfolio";

function readActive(): number | null {
  try {
    return Number(localStorage.getItem(ACTIVE_KEY)) || null;
  } catch {
    return null;
  }
}

export function PortfolioDesk({ stocks, onInspectStock }: PortfolioDeskProps) {
  const [tab, setTab] = useState<Tab>("overview");
  const [chosen, setChosen] = useState<number | null>(readActive);

  const listQuery = useQuery({ queryKey: ["portfolios"], queryFn: portfolioApi.list, staleTime: 30_000 });
  const portfolios = useMemo(() => listQuery.data?.portfolios ?? [], [listQuery.data]);
  const active = portfolios.find((p) => p.id === chosen) ?? portfolios.find((p) => p.isDefault) ?? portfolios[0];
  const activeId = active?.id ?? 0;

  useEffect(() => {
    try {
      if (activeId) localStorage.setItem(ACTIVE_KEY, String(activeId));
    } catch {
      // storage unavailable
    }
  }, [activeId]);

  const summaryQuery = useQuery({
    queryKey: bookKey(activeId, "summary"),
    queryFn: () => portfolioApi.summary(activeId),
    enabled: activeId > 0,
    refetchInterval: 60_000,
  });
  const s = summaryQuery.data;

  const aiSummary = useMemo(() => {
    if (!s || s.holdings.length === 0) return "No current real holdings recorded.";
    return s.holdings
      .map(
        (h) =>
          `${h.symbol}: ${h.shares} shares @ avg LKR ${h.avgCost.toFixed(2)}, LTP ${h.price === null ? "n/a" : `LKR ${h.price.toFixed(2)}`}, value LKR ${h.marketValue.toFixed(0)}, unrealised ${h.unrealisedPct === null ? "n/a" : `${h.unrealisedPct.toFixed(1)}%`}, net dividends LKR ${h.dividends.toFixed(0)}`
      )
      .join("\n");
  }, [s]);

  const tabBar = (
    <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1.5">
      <div className="flex flex-wrap items-center gap-1 font-mono text-[10.5px]">
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id)}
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
      <span className="font-mono text-[10px] text-muted-foreground">
        Named portfolios · corporate actions · April–March statement
      </span>
    </div>
  );

  const needsBook = tab !== "paper" && tab !== "ai" && tab !== "quant";

  return (
    <div className="flex flex-col gap-2.5">
      <datalist id="pf-stocks">
        {stocks.map((st) => (
          <option key={st.symbol} value={st.symbol}>
            {st.name}
          </option>
        ))}
      </datalist>
      {tabBar}

      {needsBook && listQuery.isLoading && <Skeleton className="h-10 w-full" />}
      {needsBook && listQuery.isError && (
        <Card className="p-3 font-mono text-xs text-rose-500">{(listQuery.error as Error).message}</Card>
      )}
      {needsBook && listQuery.data && !listQuery.data.personal && (
        <Card className="p-4 font-mono text-xs text-muted-foreground">
          Portfolios are saved per session. Reload the page to start a guest session, or sign in to keep them across devices.
        </Card>
      )}
      {needsBook && listQuery.data && active && (
        <PortfolioSwitcher data={listQuery.data} activeId={activeId} onSelect={setChosen} />
      )}

      {tab === "quant" && listQuery.data && active && (
        <PortfolioSwitcher data={listQuery.data} activeId={activeId} onSelect={setChosen} />
      )}
      {tab === "quant" && !listQuery.isLoading && <QuantLab portfolioId={activeId} onInspectStock={onInspectStock} />}
      {tab === "paper" && <PaperTradingPanel stocks={stocks} onInspectStock={onInspectStock} />}
      {tab === "ai" && <PortfolioAIChatPanel summaryText={aiSummary} topSymbol={s?.holdings[0]?.symbol || "JKH.N0000"} />}

      {needsBook && active && (
        <>
          {summaryQuery.isLoading && <Skeleton className="h-[420px] w-full" />}
          {summaryQuery.isError && (
            <Card className="p-3 font-mono text-xs text-rose-500">{(summaryQuery.error as Error).message}</Card>
          )}
          {s && tab === "overview" && (
            <>
              <PortfolioKpis s={s} />
              {s.appliedNow > 0 && (
                <div className="border border-sky-500/40 bg-sky-500/10 px-2.5 py-1 font-mono text-[10.5px] text-sky-700 dark:text-sky-400">
                  {s.appliedNow} corporate action{s.appliedNow > 1 ? "s were" : " was"} applied from CSE announcements. Review or reverse them
                  in the Ledger tab.
                </div>
              )}
              <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_360px]">
                <div className="flex min-w-0 flex-col gap-2.5">
                  <HoldingsPanel s={s} portfolios={portfolios} onInspectStock={onInspectStock} />
                  <ValueHistoryCard portfolioId={activeId} className="flex-1" />
                </div>
                <div className="flex min-w-0 flex-col gap-2.5">
                  <TradeForm portfolioId={activeId} />
                  <EventsPanel portfolioId={activeId} onInspectStock={onInspectStock} compact className="flex-1" />
                </div>
              </div>
              <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_360px]">
                <AlertsCard stocks={stocks} onInspectStock={onInspectStock} />
              </div>
            </>
          )}
          {s && tab === "ledger" && (
            <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_340px]">
              <LedgerTable s={s} />
              <div className="flex min-w-0 flex-col gap-2.5">
                <TradeForm portfolioId={activeId} />
                <ActionForm portfolioId={activeId} className="flex-1" />
              </div>
            </div>
          )}
          {tab === "analytics" && <AnalyticsPanel portfolioId={activeId} />}
          {tab === "statement" && <StatementPanel portfolioId={activeId} />}
          {tab === "import" && <ImportPanel portfolioId={activeId} portfolioName={active.name} />}
        </>
      )}
    </div>
  );
}
