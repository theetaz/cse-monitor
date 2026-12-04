import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CommandPalette } from "@/components/CommandPalette";
import { ContextModal } from "@/components/ContextModal";
import { DeskRail, type DeskId } from "@/components/DeskRail";
import { AIDesk } from "@/components/desks/AIDesk";
import { BacktestDesk } from "@/components/desks/BacktestDesk";
import { EconomicsDesk } from "@/components/desks/EconomicsDesk";
import { GeopoliticsDesk } from "@/components/desks/GeopoliticsDesk";
import { PortfolioDesk } from "@/components/desks/PortfolioDesk";
import { FilterSidebar, type ScreenerPreset } from "@/components/FilterSidebar";
import { MarketTable } from "@/components/MarketTable";
import { StockExplorer } from "@/components/StockExplorer";
import { TopBar } from "@/components/TopBar";
import { WirePanel } from "@/components/WirePanel";
import { useMarketStream } from "@/hooks/useMarketStream";
import { useTheme } from "@/hooks/useTheme";
import { useWatchlist } from "@/hooks/useWatchlist";
import { api } from "@/lib/api";

export function App() {
  const { theme, toggle: toggleTheme } = useTheme();
  const { has: isStarred, toggle: toggleStar, symbols: watchlistSymbols } = useWatchlist();
  const { connected: sseConnected } = useMarketStream();

  const [desk, setDesk] = useState<DeskId>("markets");
  const [heroMode, setHeroMode] = useState<"STOCK" | "ASPI">("STOCK");
  const [selectedSymbol, setSelectedSymbol] = useState("JKH.N0000");
  const [preset, setPreset] = useState<ScreenerPreset>("all");
  const [activeSector, setActiveSector] = useState<string | null>(null);
  const [compact, setCompact] = useState(false);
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
    };
  }, [stocks, watchlistSymbols]);

  const handleSelectStock = (sym: string, openResearch = false) => {
    setSelectedSymbol(sym);
    setHeroMode("STOCK");
    if (openResearch) {
      setDesk("explorer");
    }
  };

  return (
    <div className="min-h-screen flex flex-col bg-background text-foreground">
      <TopBar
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

      <div className="flex flex-1 flex-col lg:flex-row min-w-0">
        <DeskRail active={desk} onSelect={setDesk} />

        <main className="flex-1 min-w-0 p-2.5 max-w-[1920px]">
          {desk === "markets" && (
            <div className="grid grid-cols-1 gap-2.5 lg:grid-cols-[220px_minmax(0,1fr)] xl:grid-cols-[230px_minmax(0,1fr)_340px]">
              <FilterSidebar
                preset={preset}
                onSelectPreset={setPreset}
                counts={counts}
                sectors={sectors}
                activeSector={activeSector}
                onSelectSector={setActiveSector}
              />

              <section className="flex min-w-0 flex-col gap-2.5">
                <StockExplorer
                  mode={heroMode}
                  symbol={selectedSymbol}
                  overview={overviewQuery.data}
                  onModeChange={setHeroMode}
                />
                <MarketTable
                  stocks={stocks}
                  loading={stocksQuery.isLoading}
                  preset={preset}
                  selectedSymbol={selectedSymbol}
                  compact={compact}
                  isStarred={isStarred}
                  onToggleStar={toggleStar}
                  onSelectStock={(sym) => handleSelectStock(sym, false)}
                />
              </section>

              <aside className="flex min-w-0 flex-col gap-2.5">
                <WirePanel
                  announcements={wireAnncQuery.data?.announcements || []}
                  financials={wireAnncQuery.data?.financials || []}
                  news={wireNewsQuery.data?.news || []}
                />
              </aside>
            </div>
          )}

          {desk === "explorer" && (
            <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[minmax(0,1fr)_360px]">
              <StockExplorer
                mode={heroMode}
                symbol={selectedSymbol}
                overview={overviewQuery.data}
                onModeChange={setHeroMode}
              />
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
        </main>
      </div>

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
