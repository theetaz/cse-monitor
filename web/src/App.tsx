import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CommandPalette } from "@/components/CommandPalette";
import { ContextModal } from "@/components/ContextModal";
import type { DeskId } from "@/components/DeskRail";
import { FilterSidebar, type ScreenerPreset } from "@/components/FilterSidebar";
import { CustomScreenerView } from "@/components/CustomScreenerView";
import { MarketHeatmap } from "@/components/MarketHeatmap";
import { MarketInsightsView } from "@/components/MarketInsightsView";
import { MarketPulsePanel } from "@/components/MarketPulsePanel";
import { MarketTable } from "@/components/MarketTable";
import { StatusBar } from "@/components/StatusBar";
import { StockExplorer } from "@/components/StockExplorer";
import { TopBar } from "@/components/TopBar";
import { WirePanel } from "@/components/WirePanel";
import { Skeleton } from "@/components/ui/skeleton";
import { useMarketStream } from "@/hooks/useMarketStream";
import { useTheme } from "@/hooks/useTheme";
import { useWatchlist } from "@/hooks/useWatchlist";
import { api } from "@/lib/api";

// Code-split secondary desks so initial bundle loads fast.
const StockProfileDesk = lazy(() =>
  import("@/components/desks/StockProfileDesk").then((m) => ({ default: m.StockProfileDesk }))
);
const GeopoliticsDesk = lazy(() =>
  import("@/components/desks/GeopoliticsDesk").then((m) => ({ default: m.GeopoliticsDesk }))
);
const EconomicsDesk = lazy(() =>
  import("@/components/desks/EconomicsDesk").then((m) => ({ default: m.EconomicsDesk }))
);
const PortfolioDesk = lazy(() =>
  import("@/components/desks/PortfolioDesk").then((m) => ({ default: m.PortfolioDesk }))
);
const AIDesk = lazy(() =>
  import("@/components/desks/AIDesk").then((m) => ({ default: m.AIDesk }))
);
const BacktestDesk = lazy(() =>
  import("@/components/desks/BacktestDesk").then((m) => ({ default: m.BacktestDesk }))
);
const CalendarDesk = lazy(() =>
  import("@/components/desks/CalendarDesk").then((m) => ({ default: m.CalendarDesk }))
);
const WorkflowsDesk = lazy(() =>
  import("@/components/desks/WorkflowsDesk").then((m) => ({ default: m.WorkflowsDesk }))
);

function DeskFallback() {
  return (
    <div className="space-y-2 p-2">
      <Skeleton className="h-16 w-full" />
      <Skeleton className="h-[420px] w-full" />
    </div>
  );
}

export function App() {
  const { theme, toggle: toggleTheme } = useTheme();
  const { has: isStarred, toggle: toggleStar, symbols: watchlistSymbols } = useWatchlist();
  const { connected: sseConnected } = useMarketStream();

  const initialStockParam =
    typeof window !== "undefined" ? new URLSearchParams(window.location.search).get("stock") : null;

  const [desk, setDesk] = useState<DeskId>(initialStockParam ? "explorer" : "markets");
  const [heroMode, setHeroMode] = useState<"STOCK" | "ASPI">("STOCK");
  const [selectedSymbol, setSelectedSymbol] = useState(
    initialStockParam ? initialStockParam.toUpperCase() : "JKH.N0000"
  );

  useEffect(() => {
    if (typeof window === "undefined") return;
    const url = new URL(window.location.href);
    if (desk === "explorer") {
      url.searchParams.set("stock", selectedSymbol);
    } else {
      url.searchParams.delete("stock");
    }
    window.history.replaceState({}, "", url.toString());
  }, [desk, selectedSymbol]);
  const [preset, setPreset] = useState<ScreenerPreset>("all");
  const [activeSector, setActiveSector] = useState<string | null>(null);
  const [marketView, setMarketView] = useState<"tape" | "heatmap" | "screener" | "insights">("tape");
  const [compact, setCompact] = useState(true);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [ctxOpen, setCtxOpen] = useState(false);

  const healthQuery = useQuery({
    queryKey: ["health"],
    queryFn: api.health,
    refetchInterval: 60_000,
  });

  const overviewQuery = useQuery({
    queryKey: ["overview"],
    queryFn: api.overview,
    refetchInterval: 60_000,
  });

  const stocksQuery = useQuery({
    queryKey: ["stocks"],
    queryFn: api.stocks,
    refetchInterval: 60_000,
  });

  const sectorsQuery = useQuery({
    queryKey: ["sectors"],
    queryFn: api.sectors,
    refetchInterval: 120_000,
  });

  const wireAnncQuery = useQuery({
    queryKey: ["wire-announcements"],
    queryFn: api.wireAnnouncements,
    refetchInterval: 180_000,
  });

  const wireNewsQuery = useQuery({
    queryKey: ["wire-news"],
    queryFn: api.wireNews,
    refetchInterval: 300_000,
  });

  const stocks = stocksQuery.data?.stocks || [];
  const sectors = sectorsQuery.data?.sectors || [];

  const counts = useMemo(() => {
    return {
      all: stocks.length,
      watchlist: watchlistSymbols.length,
      gainers: stocks.filter((s) => s.pct > 0).length,
      losers: stocks.filter((s) => s.pct < 0).length,
      crossings: stocks.filter((s) => s.crossingTrades > 0 && s.turnover >= 5_000_000).length,
      dividend: stocks.filter((s) => (s.dividendYield ?? 0) > 0).length,
      bestPe: stocks.filter((s) => (s.pe ?? 0) > 0).length,
      bestPb: stocks.filter((s) => (s.pb ?? 0) > 0).length,
    };
  }, [stocks, watchlistSymbols]);

  const sectorCounts = useMemo(() => {
    const map: Record<string, number> = {};
    stocks.forEach((s) => {
      if (s.sector) map[s.sector] = (map[s.sector] || 0) + 1;
    });
    return map;
  }, [stocks]);

  const handleSelectStock = (sym: string, openResearch = false) => {
    setSelectedSymbol(sym);
    setHeroMode("STOCK");
    if (openResearch) {
      setDesk("explorer");
    }
  };

  return (
    <div className="h-screen w-screen overflow-hidden flex flex-col bg-background text-foreground">
      <TopBar
        activeDesk={desk}
        onSelectDesk={setDesk}
        overview={overviewQuery.data}
        health={healthQuery.data}
        sseConnected={sseConnected}
        theme={theme}
        compact={compact}
        onToggleTheme={toggleTheme}
        onToggleCompact={() => setCompact((c) => !c)}
        onOpenCommand={() => setCmdOpen(true)}
        onOpenContext={() => setCtxOpen(true)}
        onSelectASPI={() => {
          setHeroMode("ASPI");
          setDesk("markets");
        }}
      />

      {/* Desktop viewport-locked multi-pane grid (zero empty voids); mobile scrolls naturally */}
      <main className="flex-1 min-h-0 overflow-y-auto lg:overflow-hidden p-1.5">
        {desk === "markets" && (
          <div className="grid grid-cols-1 gap-1.5 lg:h-full lg:min-h-0 lg:grid-cols-[220px_minmax(0,1fr)] xl:grid-cols-[220px_minmax(0,1fr)_330px]">
            <FilterSidebar
              preset={preset}
              onSelectPreset={setPreset}
              counts={counts}
              sectors={sectors}
              sectorCounts={sectorCounts}
              activeSector={activeSector}
              onSelectSector={setActiveSector}
            />

            <section className="flex min-w-0 flex-col gap-1.5 lg:h-full lg:min-h-0 lg:overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1">
                <div className="flex flex-wrap items-center gap-1 font-mono text-[10px]">
                  {(
                    [
                      { id: "tape", label: "Explorer + Tape" },
                      { id: "screener", label: "Custom Screener" },
                      { id: "insights", label: "Market Insights" },
                      { id: "heatmap", label: "GICS Heatmap" },
                    ] as const
                  ).map((v) => (
                    <button
                      key={v.id}
                      type="button"
                      onClick={() => setMarketView(v.id)}
                      className={`border px-2 py-0.5 uppercase tracking-wider transition-colors cursor-pointer ${
                        marketView === v.id
                          ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                          : "border-transparent text-muted-foreground hover:text-foreground"
                      }`}
                    >
                      {v.label}
                    </button>
                  ))}
                </div>
                <span className="hidden font-mono text-[10px] text-muted-foreground xl:inline">
                  All Pal Plus Screener &amp; Insights features unlocked · Free
                </span>
              </div>

              {marketView === "heatmap" ? (
                <div className="min-h-0 flex-1">
                  <MarketHeatmap
                    stocks={stocks}
                    onSelectStock={(sym) => handleSelectStock(sym, true)}
                  />
                </div>
              ) : marketView === "screener" ? (
                <div className="min-h-0 flex-1">
                  <CustomScreenerView
                    stocks={stocks}
                    sectors={sectors.map((s) => s.name)}
                    onSelectStock={(sym) => handleSelectStock(sym, true)}
                  />
                </div>
              ) : marketView === "insights" ? (
                <div className="min-h-0 flex-1">
                  <MarketInsightsView onSelectStock={(sym) => handleSelectStock(sym, true)} />
                </div>
              ) : (
                <>
                  <StockExplorer
                    mode={heroMode}
                    symbol={selectedSymbol}
                    overview={overviewQuery.data}
                    onModeChange={setHeroMode}
                    compactPane
                    onOpenFullProfile={() => setDesk("explorer")}
                  />
                  <MarketTable
                    stocks={stocks}
                    loading={stocksQuery.isLoading}
                    preset={preset}
                    activeSector={activeSector}
                    onClearSector={() => setActiveSector(null)}
                    selectedSymbol={selectedSymbol}
                    compact={compact}
                    isStarred={isStarred}
                    onToggleStar={toggleStar}
                    onSelectStock={(sym) => handleSelectStock(sym, false)}
                    onOpenProfile={(sym) => handleSelectStock(sym, true)}
                  />
                </>
              )}
            </section>

            <aside className="flex min-w-0 flex-col gap-1.5 lg:h-full lg:min-h-0 lg:overflow-hidden">
              <MarketPulsePanel
                overview={overviewQuery.data}
                stocks={stocks}
                loading={stocksQuery.isLoading}
                onSelectStock={(sym) => handleSelectStock(sym, true)}
              />
              <WirePanel
                announcements={wireAnncQuery.data?.announcements || []}
                financials={wireAnncQuery.data?.financials || []}
                news={wireNewsQuery.data?.news || []}
                stocks={stocks}
                onOpenProfile={(sym) => handleSelectStock(sym, true)}
              />
            </aside>
          </div>
        )}

        <Suspense fallback={<DeskFallback />}>
          {desk === "explorer" && (
            <StockProfileDesk
              symbol={selectedSymbol}
              stocks={stocks}
              overview={overviewQuery.data}
              isStarred={isStarred}
              onToggleStar={toggleStar}
              onSelectSymbol={(sym) => handleSelectStock(sym, true)}
            />
          )}

          {desk !== "markets" && desk !== "explorer" && (
            <div className="lg:h-full lg:overflow-y-auto">
              {desk === "geopolitics" && (
                <GeopoliticsDesk
                  stocks={stocks}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "economics" && (
                <EconomicsDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />
              )}

              {desk === "portfolio" && (
                <PortfolioDesk
                  stocks={stocks}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "ai" && (
                <AIDesk
                  selectedSymbol={selectedSymbol}
                  overview={overviewQuery.data}
                  stocks={stocks}
                  sectors={sectors}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "backtest" && <BacktestDesk defaultSymbol={selectedSymbol} />}

              {desk === "calendar" && (
                <CalendarDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />
              )}

              {desk === "workflows" && (
                <WorkflowsDesk
                  stocks={stocks}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}
            </div>
          )}
        </Suspense>
      </main>

      <StatusBar
        health={healthQuery.data}
        overview={overviewQuery.data}
        sseConnected={sseConnected}
        activeDesk={desk}
        selectedSymbol={selectedSymbol}
      />

      <CommandPalette
        open={cmdOpen}
        onOpenChange={setCmdOpen}
        stocks={stocks}
        sectors={sectors}
        onSelectStock={(sym) => handleSelectStock(sym, true)}
        onSelectSector={(sec) => {
          setActiveSector(sec);
          setDesk("markets");
        }}
        onSelectASPI={() => {
          setHeroMode("ASPI");
          setDesk("markets");
        }}
        onSelectPreset={setPreset}
        onSelectDesk={setDesk}
        onToggleTheme={toggleTheme}
        onOpenContext={() => setCtxOpen(true)}
      />

      <ContextModal
        open={ctxOpen}
        symbol={heroMode === "STOCK" ? selectedSymbol : undefined}
        onClose={() => setCtxOpen(false)}
      />
    </div>
  );
}
export default App;
