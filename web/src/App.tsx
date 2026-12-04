import { lazy, Suspense, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CommandPalette } from "@/components/CommandPalette";
import { ContextModal } from "@/components/ContextModal";
import type { DeskId } from "@/components/DeskRail";
import { FilterSidebar, type ScreenerPreset } from "@/components/FilterSidebar";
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

  const [desk, setDesk] = useState<DeskId>("markets");
  const [heroMode, setHeroMode] = useState<"STOCK" | "ASPI">("STOCK");
  const [selectedSymbol, setSelectedSymbol] = useState("JKH.N0000");
  const [preset, setPreset] = useState<ScreenerPreset>("all");
  const [activeSector, setActiveSector] = useState<string | null>(null);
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
              <StockExplorer
                mode={heroMode}
                symbol={selectedSymbol}
                overview={overviewQuery.data}
                onModeChange={setHeroMode}
                compactPane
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
              />
            </section>

            <aside className="flex min-w-0 flex-col gap-1.5 lg:h-full lg:min-h-0 lg:overflow-hidden">
              <MarketPulsePanel
                overview={overviewQuery.data}
                stocks={stocks}
                loading={stocksQuery.isLoading}
                onSelectStock={(sym) => handleSelectStock(sym, false)}
              />
              <WirePanel
                announcements={wireAnncQuery.data?.announcements || []}
                financials={wireAnncQuery.data?.financials || []}
                news={wireNewsQuery.data?.news || []}
              />
            </aside>
          </div>
        )}

        {desk === "explorer" && (
          <div className="grid grid-cols-1 gap-1.5 lg:h-full lg:min-h-0 xl:grid-cols-[minmax(0,1fr)_380px]">
            <div className="min-w-0 lg:h-full lg:min-h-0 lg:overflow-y-auto">
              <StockExplorer
                mode={heroMode}
                symbol={selectedSymbol}
                overview={overviewQuery.data}
                onModeChange={setHeroMode}
              />
            </div>
            <MarketTable
              stocks={stocks}
              loading={stocksQuery.isLoading}
              preset={preset}
              selectedSymbol={selectedSymbol}
              compact
              isStarred={isStarred}
              onToggleStar={toggleStar}
              onSelectStock={(sym) => handleSelectStock(sym, true)}
            />
          </div>
        )}

        <Suspense fallback={<DeskFallback />}>
          {desk !== "markets" && desk !== "explorer" && (
            <div className="lg:h-full lg:overflow-y-auto">
              {desk === "geopolitics" && (
                <GeopoliticsDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />
              )}

              {desk === "economics" && <EconomicsDesk />}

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
                  onInspectStock={(sym) => handleSelectStock(sym, false)}
                />
              )}

              {desk === "backtest" && <BacktestDesk defaultSymbol={selectedSymbol} />}

              {desk === "calendar" && <CalendarDesk />}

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
        onSelectStock={(sym) => handleSelectStock(sym, true)}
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
