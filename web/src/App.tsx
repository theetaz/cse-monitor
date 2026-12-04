import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CommandPalette } from "@/components/CommandPalette";
import { ContextModal } from "@/components/ContextModal";
import { FilterSidebar, type ScreenerPreset } from "@/components/FilterSidebar";
import { MarketTable } from "@/components/MarketTable";
import { StockExplorer } from "@/components/StockExplorer";
import { TopBar } from "@/components/TopBar";
import { WirePanel } from "@/components/WirePanel";
import { useMarketStream } from "@/hooks/useMarketStream";
import { useTheme } from "@/hooks/useTheme";
import { useWatchlist } from "@/hooks/useWatchlist";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";

type MobileTab = "explorer" | "screener" | "sectors" | "wire";

export function App() {
  const { theme, toggle: toggleTheme } = useTheme();
  const { has: isStarred, toggle: toggleStar, symbols: watchlistSymbols } = useWatchlist();
  const { connected: sseConnected } = useMarketStream();

  const [heroMode, setHeroMode] = useState<"STOCK" | "ASPI">("STOCK");
  const [selectedSymbol, setSelectedSymbol] = useState("JKH.N0000");
  const [preset, setPreset] = useState<ScreenerPreset>("all");
  const [activeSector, setActiveSector] = useState<string | null>(null);
  const [compact, setCompact] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [ctxOpen, setCtxOpen] = useState(false);
  const [mobileTab, setMobileTab] = useState<MobileTab>("explorer");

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

  const handleSelectStock = (sym: string) => {
    setSelectedSymbol(sym);
    setHeroMode("STOCK");
    setMobileTab("explorer");
  };

  return (
    <div className="min-h-screen bg-background text-foreground">
      <TopBar
        overview={overviewQuery.data}
        sseConnected={sseConnected}
        theme={theme}
        compact={compact}
        onToggleTheme={toggleTheme}
        onToggleCompact={() => setCompact((c) => !c)}
        onOpenCommand={() => setCmdOpen(true)}
        onOpenContext={() => setCtxOpen(true)}
        onSelectASPI={() => {
          setHeroMode("ASPI");
          setMobileTab("explorer");
        }}
      />

      {/* Mobile View Switcher */}
      <nav className="flex gap-1 border-b border-border bg-card px-2.5 py-1.5 lg:hidden">
        {(
          [
            { id: "explorer", label: "Explorer" },
            { id: "screener", label: "Screener" },
            { id: "sectors", label: "Sectors" },
            { id: "wire", label: "Wire" },
          ] as { id: MobileTab; label: string }[]
        ).map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setMobileTab(t.id)}
            className={cn(
              "flex-1 rounded-md py-1.5 text-xs font-medium cursor-pointer",
              mobileTab === t.id
                ? "bg-secondary text-foreground border border-border"
                : "text-muted-foreground"
            )}
          >
            {t.label}
          </button>
        ))}
      </nav>

      {/* Main Responsive Multi-Pane Terminal Grid */}
      <main className="mx-auto grid max-w-[1920px] grid-cols-1 gap-2.5 px-3 py-2.5 lg:grid-cols-[220px_minmax(0,1fr)] xl:grid-cols-[230px_minmax(0,1fr)_340px]">
        {/* Left Filter & GICS Sector Sidebar (pal.lk inspired) */}
        <div className={cn(mobileTab === "sectors" ? "block" : "hidden lg:block")}>
          <FilterSidebar
            preset={preset}
            onSelectPreset={(p) => {
              setPreset(p);
              setMobileTab("screener");
            }}
            counts={counts}
            sectors={sectors}
            activeSector={activeSector}
            onSelectSector={setActiveSector}
          />
        </div>

        {/* Center Stage: Stock Explorer (with News/Event Overlay) + Screener Tape */}
        <section className="flex min-w-0 flex-col gap-2.5">
          <div className={cn(mobileTab === "explorer" ? "block" : "hidden lg:block")}>
            <StockExplorer
              mode={heroMode}
              symbol={selectedSymbol}
              overview={overviewQuery.data}
              onModeChange={setHeroMode}
            />
          </div>

          <div className={cn(mobileTab === "screener" ? "block" : "hidden lg:block")}>
            <MarketTable
              stocks={stocks}
              loading={stocksQuery.isLoading}
              preset={preset}
              selectedSymbol={selectedSymbol}
              compact={compact}
              isStarred={isStarred}
              onToggleStar={toggleStar}
              onSelectStock={handleSelectStock}
            />
          </div>
        </section>

        {/* Right Intelligence Rail: Market Wire (Filings, Financial PDFs, EconomyNext) */}
        <aside
          className={cn(
            "flex min-w-0 flex-col gap-2.5",
            mobileTab === "wire" ? "block" : "hidden xl:flex"
          )}
        >
          <WirePanel
            announcements={wireAnncQuery.data?.announcements || []}
            financials={wireAnncQuery.data?.financials || []}
            news={wireNewsQuery.data?.news || []}
          />
        </aside>
      </main>

      <CommandPalette
        open={cmdOpen}
        onOpenChange={setCmdOpen}
        stocks={stocks}
        onSelectStock={handleSelectStock}
        onSelectASPI={() => setHeroMode("ASPI")}
        onSelectPreset={(p) => {
          setPreset(p);
          setMobileTab("screener");
        }}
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
