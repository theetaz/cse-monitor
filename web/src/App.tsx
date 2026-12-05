import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CommandPalette } from "@/components/CommandPalette";
import { ContextModal } from "@/components/ContextModal";
import { DESKS, type DeskId } from "@/components/DeskRail";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { FilterSidebar, type ScreenerPreset } from "@/components/FilterSidebar";
import { CustomScreenerView } from "@/components/CustomScreenerView";
import { countBySector, industryGroups } from "@/lib/sectors";
import { MarketHeatmap } from "@/components/MarketHeatmap";
import { MarketInsightsView } from "@/components/MarketInsightsView";
import { MacroTickerStrip } from "@/components/macro/MacroTickerStrip";
import { TickerTape } from "@/components/ticker/TickerTape";
import { MarketPulsePanel } from "@/components/MarketPulsePanel";
import { MarketTable } from "@/components/MarketTable";
import { StatusBar } from "@/components/StatusBar";
import { StockExplorer } from "@/components/StockExplorer";
import { TopBar } from "@/components/TopBar";
import { WirePanel } from "@/components/WirePanel";
import { WatchlistWorkspace } from "@/components/watchlist/WatchlistWorkspace";
import { Skeleton } from "@/components/ui/skeleton";
import { useMarketStream } from "@/hooks/useMarketStream";
import { useTerminalSync, type LinkGroup } from "@/hooks/useTerminalSync";
import { useTheme } from "@/hooks/useTheme";
import { useWatchlist } from "@/hooks/useWatchlist";
import { api } from "@/lib/api";
import { useServiceWorkerMessages, type OpenTarget } from "@/lib/pwa";
import { GoBar } from "@/components/workspace/GoBar";
import { ShortcutsOverlay } from "@/components/workspace/ShortcutsOverlay";
import { useGlobalShortcuts } from "@/components/workspace/useGlobalShortcuts";
import { useWorkspace } from "@/hooks/useWorkspace";
import { downloadUrl, reportsApi } from "@/lib/api/reports";
import { openHelp } from "@/lib/help";
import { useT } from "@/lib/i18n";
import type { GoCommand } from "@/lib/workspace/goCommand";
import { MULTIVIEW_LAYOUTS, type ProfileTab } from "@/lib/workspace/state";

// Code-split secondary desks so initial bundle loads fast.
const StockProfileDesk = lazy(() =>
  import("@/components/desks/StockProfileDesk").then((m) => ({ default: m.StockProfileDesk }))
);
const InvestorProfileDesk = lazy(() =>
  import("@/components/desks/InvestorProfileDesk").then((m) => ({
    default: m.InvestorProfileDesk,
  }))
);
const MultiViewDesk = lazy(() =>
  import("@/components/desks/MultiViewDesk").then((m) => ({ default: m.MultiViewDesk }))
);
const SriLankaGeoMap = lazy(() =>
  import("@/components/SriLankaGeoMap").then((m) => ({ default: m.SriLankaGeoMap }))
);
const TradingChart = lazy(() =>
  import("@/components/TradingChart").then((m) => ({ default: m.TradingChart }))
);
const GeopoliticsDesk = lazy(() =>
  import("@/components/desks/GeopoliticsDesk").then((m) => ({ default: m.GeopoliticsDesk }))
);
const EconomicsDesk = lazy(() =>
  import("@/components/desks/EconomicsDesk").then((m) => ({ default: m.EconomicsDesk }))
);
const ResearchDesk = lazy(() => import("@/components/desks/ResearchDesk"));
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
const CompareDesk = lazy(() =>
  import("@/components/desks/CompareDesk").then((m) => ({ default: m.CompareDesk }))
);
const DashboardDesk = lazy(() =>
  import("@/components/desks/DashboardDesk").then((m) => ({ default: m.DashboardDesk }))
);
const ReportsDesk = lazy(() =>
  import("@/components/desks/ReportsDesk").then((m) => ({ default: m.ReportsDesk }))
);
const AlertsDesk = lazy(() =>
  import("@/components/desks/AlertsDesk").then((m) => ({ default: m.AlertsDesk }))
);
const MARKET_VIEWS = ["tape", "heatmap", "screener", "insights"] as const;
const SHARED_PROFILE_TABS: ProfileTab[] = ["summary", "charts", "signals", "financials", "valuation", "shareholders", "peers"];
type MarketView = (typeof MARKET_VIEWS)[number];
const isDeskId = (v: string | null | undefined): v is DeskId => Boolean(v && DESKS.some((d) => d.id === v));
const NewsDesk = lazy(() =>
  import("@/components/desks/NewsDesk").then((m) => ({ default: m.NewsDesk }))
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
  // Subscribing here re-renders the whole tree when the language changes.
  const t = useT();
  const { theme, toggle: toggleTheme } = useTheme();
  const { has: isStarred, toggle: toggleStar, symbols: watchlistSymbols } = useWatchlist();
  const { connected: sseConnected } = useMarketStream();

  const urlParams =
    typeof window !== "undefined" ? new URLSearchParams(window.location.search) : null;
  const popoutModule = urlParams?.get("popout") || null;
  const initialStockParam = urlParams?.get("stock") || urlParams?.get("symbol");
  const initialInvestorParam = urlParams?.get("investor");
  const initialGroupParam = (urlParams?.get("group") as LinkGroup | null) || "A";

  const [linkGroup, setLinkGroup] = useState<LinkGroup>(
    ["A", "B", "OFF"].includes(initialGroupParam) ? initialGroupParam : "A"
  );
  // ?desk= and ?view= come from manifest shortcuts and notification links.
  const initialDeskParam = urlParams?.get("desk");
  const initialViewParam = urlParams?.get("view");
  const [desk, setDesk] = useState<DeskId>(
    initialInvestorParam
      ? "investors"
      : initialStockParam
        ? "explorer"
        : isDeskId(initialDeskParam)
          ? initialDeskParam
          : "markets"
  );
  const [heroMode, setHeroMode] = useState<"STOCK" | "ASPI">("STOCK");
  const [selectedSymbol, setSelectedSymbol] = useState(
    initialStockParam ? initialStockParam.toUpperCase() : "JKH.N0000"
  );
  const [selectedInvestor, setSelectedInvestor] = useState(
    initialInvestorParam || "HWIC Asia Fund"
  );

  // Live cross-monitor sync via BroadcastChannel (Group A / B)
  const { broadcastSymbol, broadcastInvestor } = useTerminalSync(linkGroup, {
    onSymbol: (sym) => {
      setSelectedSymbol(sym);
      setHeroMode("STOCK");
    },
    onInvestor: (inv) => {
      setSelectedInvestor(inv);
    },
  });

  useEffect(() => {
    if (typeof window === "undefined" || popoutModule) return;
    const url = new URL(window.location.href);
    if (desk === "explorer") {
      url.searchParams.set("stock", selectedSymbol);
      url.searchParams.delete("investor");
    } else if (desk === "investors") {
      url.searchParams.set("investor", selectedInvestor);
      url.searchParams.delete("stock");
    } else {
      url.searchParams.delete("stock");
      url.searchParams.delete("investor");
    }
    url.searchParams.delete("desk");
    url.searchParams.delete("view");
    url.searchParams.delete("tab");
    window.history.replaceState({}, "", url.toString());
  }, [desk, selectedSymbol, selectedInvestor, popoutModule]);
  const [preset, setPreset] = useState<ScreenerPreset>("all");
  const [activeSector, setActiveSector] = useState<string | null>(null);
  const [marketView, setMarketView] = useState<MarketView>(
    MARKET_VIEWS.includes(initialViewParam as MarketView) ? (initialViewParam as MarketView) : "tape"
  );
  const [compact, setCompact] = useState(true);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [ctxOpen, setCtxOpen] = useState(false);

  // ---- Workspace layouts (roadmap 3.10) ----
  const ws = useWorkspace();
  // Read once: the URL params are removed after the first render.
  const [deepLinked] = useState(() => Boolean(initialStockParam || initialInvestorParam || initialDeskParam || initialViewParam));
  // ?tab= (with ?stock=) opens a profile tab, e.g. a shared chart link.
  const [sharedTab] = useState<ProfileTab | null>(() => {
    const t = urlParams?.get("tab");
    return t && SHARED_PROFILE_TABS.includes(t as ProfileTab) && initialStockParam ? (t as ProfileTab) : null;
  });
  const [profileTabReq, setProfileTabReq] = useState<{ tab: ProfileTab; nonce: number } | undefined>(
    sharedTab ? { tab: sharedTab, nonce: 1 } : undefined
  );
  const requestProfileTab = useCallback((tab: ProfileTab) => setProfileTabReq((r) => ({ tab, nonce: (r?.nonce ?? 0) + 1 })), []);
  const [goOpen, setGoOpen] = useState(false);
  const prevDesk = useRef<DeskId>(desk);
  const syncReady = useRef(false);
  const firstApply = useRef(true);

  // A layout was loaded or switched: show its desk, view and panes.
  useEffect(() => {
    if (ws.applyVersion === 0 || popoutModule) return;
    const st = ws.state;
    const skipNav = firstApply.current && deepLinked;
    if (!skipNav) {
      setDesk(st.desk);
      setMarketView(st.marketView);
      setPreset(st.preset);
      if (firstApply.current && st.symbol) setSelectedSymbol(st.symbol);
    }
    setLinkGroup(st.linkGroup);
    setProfileTabReq((r) => ({ tab: skipNav && sharedTab ? sharedTab : st.profileTab, nonce: (r?.nonce ?? 0) + 1 }));
    firstApply.current = false;
    syncReady.current = true;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws.applyVersion]);

  // Desk, view, preset, link group and symbol changes are saved into the active layout.
  useEffect(() => {
    if (!syncReady.current || popoutModule) return;
    ws.update({ desk, marketView, preset, linkGroup, symbol: selectedSymbol });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [desk, marketView, preset, linkGroup, selectedSymbol]);

  const changeDesk = useCallback((d: DeskId) => {
    setDesk((cur) => {
      if (cur !== d) prevDesk.current = cur;
      return d;
    });
  }, []);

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
  const sectors = useMemo(() => industryGroups(sectorsQuery.data?.sectors || []), [sectorsQuery.data]);

  const counts = useMemo(() => {
    return {
      all: stocks.length,
      watchlist: watchlistSymbols.length,
      gainers: stocks.filter((s) => s.pct > 0).length,
      losers: stocks.filter((s) => s.pct < 0).length,
      crossings: stocks.filter((s) => s.crossingVolume > 0).length,
      dividend: stocks.filter((s) => (s.dividendYield ?? 0) > 0).length,
      bestPe: stocks.filter((s) => (s.pe ?? 0) > 0).length,
      bestPb: stocks.filter((s) => (s.pb ?? 0) > 0).length,
    };
  }, [stocks, watchlistSymbols]);

  const sectorCounts = useMemo(
    () => countBySector(stocks, sectors.map((s) => s.name)),
    [stocks, sectors]
  );

  const handleSelectStock = (sym: string, openResearch = false) => {
    setSelectedSymbol(sym);
    setHeroMode("STOCK");
    broadcastSymbol(sym);
    if (openResearch) {
      setDesk("explorer");
    }
  };

  // Notification clicks (service worker) and in-app links open their target.
  const openTarget = useCallback(
    (t: OpenTarget) => {
      if (t.stock) {
        setSelectedSymbol(t.stock);
        setHeroMode("STOCK");
        setDesk("explorer");
      } else if (isDeskId(t.desk)) {
        setDesk(t.desk);
      }
    },
    []
  );
  useServiceWorkerMessages(openTarget);

  const handleSelectInvestor = (investorName: string) => {
    setSelectedInvestor(investorName);
    broadcastInvestor(investorName);
    setDesk("investors");
  };

  // ---- Keyboard shortcuts and symbol entry (roadmap 3.10) ----
  const stepStock = (dir: 1 | -1) => {
    // The watchlist when the Watchlist preset is on, else every stock A to Z.
    const list =
      preset === "watchlist" && watchlistSymbols.length > 0
        ? watchlistSymbols
        : stocks.map((st) => st.symbol).sort();
    if (list.length === 0) return;
    const i = list.indexOf(selectedSymbol);
    const next = list[(i + dir + list.length) % list.length];
    handleSelectStock(next, false);
  };
  const openProfileTab = (tab: ProfileTab) => {
    changeDesk("explorer");
    requestProfileTab(tab);
  };
  const runGo = (cmd: GoCommand) => {
    if (cmd.kind === "desk") {
      changeDesk(cmd.desk);
      return;
    }
    handleSelectStock(cmd.symbol, false);
    switch (cmd.fn) {
      case "tearsheet":
        downloadUrl(reportsApi.tearSheetPdfUrl(cmd.symbol));
        break;
      case "alert":
        changeDesk("alerts");
        break;
      case "compare":
        changeDesk("compare");
        break;
      case "backtest":
        changeDesk("backtest");
        break;
      default:
        openProfileTab(cmd.fn);
    }
  };
  const shortcutHandlers: Record<string, () => void> = {
    ...Object.fromEntries(DESKS.slice(0, 10).map((d, i) => [`desk.${i + 1}`, () => changeDesk(d.id)])),
    ...Object.fromEntries(
      [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => [
        `layout.${n}`,
        () => {
          const l = ws.layouts[n - 1];
          if (l) void ws.switchTo(l.id);
        },
      ])
    ),
    "go.command": () => setGoOpen(true),
    "desk.back": () => changeDesk(prevDesk.current),
    "stock.next": () => stepStock(1),
    "stock.prev": () => stepStock(-1),
    "profile.summary": () => openProfileTab("summary"),
    "profile.charts": () => openProfileTab("charts"),
    "profile.financials": () => openProfileTab("financials"),
    "profile.valuation": () => openProfileTab("valuation"),
    "profile.shareholders": () => openProfileTab("shareholders"),
    "watchlist.toggle": () => toggleStar(selectedSymbol),
    "alert.create": () => changeDesk("alerts"),
    "report.tearsheet": () => downloadUrl(reportsApi.tearSheetPdfUrl(selectedSymbol)),
    "panes.toggle": () =>
      ws.update((st) => {
        const anyShown = st.panels.sidebar || st.panels.aside;
        return { ...st, panels: { ...st.panels, sidebar: !anyShown, aside: !anyShown } };
      }),
    "ticker.toggle": () => ws.update((st) => ({ ...st, panels: { ...st.panels, ticker: !st.panels.ticker } })),
    "multiview.cycle": () => {
      changeDesk("multiview");
      ws.update((st) => {
        const i = MULTIVIEW_LAYOUTS.indexOf(st.multiview.layout);
        return { ...st, multiview: { ...st.multiview, layout: MULTIVIEW_LAYOUTS[(i + 1) % MULTIVIEW_LAYOUTS.length] } };
      });
    },
    "layout.menu": () => ws.setUi({ layoutMenuOpen: true }),
    "layout.saveAs": () => ws.setUi({ layoutMenuOpen: true, saveAsOpen: true }),
    "dashboard.edit": () => {
      changeDesk("dashboard");
      ws.setUi({ dashboardEditing: !(desk === "dashboard" && ws.ui.dashboardEditing) });
    },
    "theme.toggle": toggleTheme,
    "help.shortcuts": () => ws.setUi({ shortcutsOpen: true }),
    "help.open": () => openHelp(),
  };
  useGlobalShortcuts(ws.bindings, shortcutHandlers, !popoutModule && !goOpen && !cmdOpen);

  // Multi-Monitor Standalone Pop-Out Window Mode (`/?popout=<module>&symbol=<sym>&group=A`)
  if (popoutModule) {
    return (
      <div className="h-screen w-screen overflow-hidden flex flex-col bg-background text-foreground">
        <header className="flex h-8 shrink-0 items-center justify-between border-b border-border bg-card px-2.5 font-mono text-[10.5px]">
          <div className="flex items-center gap-2">
            <span className="font-bold text-amber-500">CSE MONITOR · POP-OUT</span>
            <span className="border border-border bg-background px-1.5 py-0.5 uppercase text-foreground">
              {popoutModule}
            </span>
            <span className="font-semibold text-sky-500">{selectedSymbol}</span>
          </div>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() =>
                setLinkGroup((g) => (g === "A" ? "B" : g === "B" ? "OFF" : "A"))
              }
              className={`border px-2 py-0.5 text-[10px] font-bold cursor-pointer ${
                linkGroup === "A"
                  ? "border-amber-500/60 bg-amber-500/15 text-amber-500"
                  : linkGroup === "B"
                    ? "border-sky-500/60 bg-sky-500/15 text-sky-500"
                    : "border-border text-muted-foreground"
              }`}
              title={t("shell.popout.syncTitle")}
            >
              {t("shell.popout.sync", { group: linkGroup === "OFF" ? t("shell.popout.independent") : t("shell.popout.group", { group: linkGroup }) })}
            </button>
            <button
              type="button"
              onClick={toggleTheme}
              className="border border-border bg-background px-2 py-0.5 text-[10px] text-muted-foreground hover:text-foreground cursor-pointer"
            >
              {theme === "dark" ? t("shell.popout.light") : t("shell.popout.dark")}
            </button>
          </div>
        </header>
        <main className="min-h-0 flex-1 overflow-auto p-1.5">
          <Suspense fallback={<DeskFallback />}>
            {popoutModule === "profile" && (
              <StockProfileDesk
                symbol={selectedSymbol}
                stocks={stocks}
                overview={overviewQuery.data}
                isStarred={isStarred}
                onToggleStar={toggleStar}
                onSelectSymbol={(sym) => handleSelectStock(sym, false)}
                onSelectInvestor={(inv) => {
                  setSelectedInvestor(inv);
                  broadcastInvestor(inv);
                }}
              />
            )}
            {popoutModule === "investors" && (
              <InvestorProfileDesk
                selectedInvestor={selectedInvestor}
                onSelectInvestor={(inv) => {
                  setSelectedInvestor(inv);
                  broadcastInvestor(inv);
                }}
                onInspectStock={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "geomap" && (
              <SriLankaGeoMap
                stocks={stocks}
                onInspectStock={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "heatmap" && (
              <MarketHeatmap
                stocks={stocks}
                onSelectStock={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "tape" && (
              <MarketTable
                stocks={stocks}
                loading={stocksQuery.isLoading}
                preset="all"
                selectedSymbol={selectedSymbol}
                compact
                isStarred={isStarred}
                onToggleStar={toggleStar}
                onSelectStock={(sym) => handleSelectStock(sym, false)}
                onOpenProfile={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "chart" && (
              <TradingChart symbol={selectedSymbol} height={560} />
            )}
            {popoutModule === "pulse" && (
              <MarketPulsePanel
                overview={overviewQuery.data}
                stocks={stocks}
                loading={stocksQuery.isLoading}
                onSelectStock={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "wire" && (
              <WirePanel
                announcements={wireAnncQuery.data?.announcements || []}
                financials={wireAnncQuery.data?.financials || []}
                news={wireNewsQuery.data?.news || []}
                stocks={stocks}
                onOpenProfile={(sym) => handleSelectStock(sym, false)}
              />
            )}
            {popoutModule === "insights" && (
              <MarketInsightsView
                onSelectStock={(sym) => handleSelectStock(sym, false)}
                onSelectInvestor={(inv) => {
                  setSelectedInvestor(inv);
                  broadcastInvestor(inv);
                }}
              />
            )}
          </Suspense>
        </main>
      </div>
    );
  }

  return (
    <div className="h-screen w-screen overflow-hidden flex flex-col bg-background text-foreground">
      <TopBar
        activeDesk={desk}
        onSelectDesk={changeDesk}
        overview={overviewQuery.data}
        health={healthQuery.data}
        sseConnected={sseConnected}
        theme={theme}
        compact={compact}
        onToggleTheme={toggleTheme}
        onToggleCompact={() => setCompact((c) => !c)}
        onOpenCommand={() => setCmdOpen(true)}
        onOpenContext={() => setCtxOpen(true)}
        onPopOutDesk={() => {
          const mod =
            desk === "explorer"
              ? "profile"
              : desk === "investors"
                ? "investors"
                : desk === "geopolitics"
                  ? "geomap"
                  : marketView === "heatmap"
                    ? "heatmap"
                    : "tape";
          ws.openPopout({
            module: mod,
            symbol: selectedSymbol,
            investor: selectedInvestor,
            group: linkGroup,
          });
        }}
        onSelectASPI={() => {
          setHeroMode("ASPI");
          setDesk("markets");
        }}
      />
      <MacroTickerStrip />
      {ws.state.panels.ticker && (
        <TickerTape
          overview={overviewQuery.data}
          stocks={stocks}
          onSelectStock={(sym) => handleSelectStock(sym, true)}
          onClose={() => ws.update((st) => ({ ...st, panels: { ...st.panels, ticker: false } }))}
        />
      )}

      {/* Desktop viewport-locked multi-pane grid (zero empty voids); mobile scrolls naturally */}
      <main className="flex-1 min-h-0 overflow-y-auto lg:overflow-hidden p-1.5">
        <ErrorBoundary resetKey={`${desk}-${selectedSymbol}-${selectedInvestor}`}>
        {desk === "markets" && (
          <div
            className={`grid grid-cols-1 gap-1.5 lg:h-full lg:min-h-0 ${
              ws.state.panels.sidebar && ws.state.panels.aside
                ? "lg:grid-cols-[220px_minmax(0,1fr)] xl:grid-cols-[220px_minmax(0,1fr)_330px]"
                : ws.state.panels.sidebar
                  ? "lg:grid-cols-[220px_minmax(0,1fr)]"
                  : ws.state.panels.aside
                    ? "xl:grid-cols-[minmax(0,1fr)_330px]"
                    : ""
            }`}
          >
            {ws.state.panels.sidebar && (
            <FilterSidebar
              preset={preset}
              onSelectPreset={setPreset}
              counts={counts}
              sectors={sectors}
              sectorCounts={sectorCounts}
              activeSector={activeSector}
              onSelectSector={setActiveSector}
            />
            )}

            <section className="flex min-w-0 flex-col gap-1.5 lg:h-full lg:min-h-0 lg:overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1">
                <div className="flex flex-wrap items-center gap-1 font-mono text-[10px]">
                  {(
                    [
                      { id: "tape", label: t("markets.views.tape") },
                      { id: "screener", label: t("markets.views.screener") },
                      { id: "insights", label: t("markets.views.insights") },
                      { id: "heatmap", label: t("markets.views.heatmap") },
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
                <span className="flex items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
                  <span className="hidden 2xl:inline">{t("markets.views.unlocked")}</span>
                  <button
                    type="button"
                    onClick={() => ws.update((st) => ({ ...st, panels: { ...st.panels, sidebar: !st.panels.sidebar } }))}
                    aria-pressed={ws.state.panels.sidebar}
                    className="hidden border border-border px-1.5 py-0.5 uppercase hover:text-foreground lg:inline"
                    title={t("markets.views.filtersTitle")}
                  >
                    {t("markets.views.filters")}
                  </button>
                  <button
                    type="button"
                    onClick={() => ws.update((st) => ({ ...st, panels: { ...st.panels, aside: !st.panels.aside } }))}
                    aria-pressed={ws.state.panels.aside}
                    className="hidden border border-border px-1.5 py-0.5 uppercase hover:text-foreground lg:inline"
                    title={t("markets.views.pulseTitle")}
                  >
                    {t("markets.views.pulse")}
                  </button>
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
                  <MarketInsightsView
                    onSelectStock={(sym) => handleSelectStock(sym, true)}
                    onSelectInvestor={handleSelectInvestor}
                  />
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
                  <WatchlistWorkspace enabled={preset === "watchlist"} onOpen={(sym) => handleSelectStock(sym, true)}>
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
                  </WatchlistWorkspace>
                </>
              )}
            </section>

            {ws.state.panels.aside && (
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
            )}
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
              onSelectInvestor={handleSelectInvestor}
              requestedTab={profileTabReq}
              onTabChange={(tab) => ws.update({ profileTab: tab })}
            />
          )}

          {desk === "investors" && (
            <InvestorProfileDesk
              selectedInvestor={selectedInvestor}
              onSelectInvestor={handleSelectInvestor}
              onInspectStock={(sym) => handleSelectStock(sym, true)}
            />
          )}

          {desk === "multiview" && (
            <MultiViewDesk
              stocks={stocks}
              overview={overviewQuery.data}
              announcements={wireAnncQuery.data?.announcements || []}
              financials={wireAnncQuery.data?.financials || []}
              news={wireNewsQuery.data?.news || []}
              selectedSymbol={selectedSymbol}
              selectedInvestor={selectedInvestor}
              isStarred={isStarred}
              onToggleStar={toggleStar}
              onSelectStock={handleSelectStock}
              onSelectInvestor={handleSelectInvestor}
            />
          )}

          {desk !== "markets" &&
            desk !== "explorer" &&
            desk !== "investors" &&
            desk !== "multiview" && (
            <div className="lg:h-full lg:overflow-y-auto">
              {desk === "geopolitics" && (
                <GeopoliticsDesk
                  stocks={stocks}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "dashboard" && (
                <DashboardDesk
                  stocks={stocks}
                  stocksLoading={stocksQuery.isLoading}
                  overview={overviewQuery.data}
                  selectedSymbol={selectedSymbol}
                  onSelectStock={(sym) => handleSelectStock(sym, false)}
                />
              )}

              {desk === "reports" && (
                <ReportsDesk
                  stocks={stocks}
                  selectedSymbol={selectedSymbol}
                  onSelectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "news" && <NewsDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />}

              {desk === "economics" && (
                <EconomicsDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />
              )}

              {desk === "research" && <ResearchDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />}

              {desk === "portfolio" && (
                <PortfolioDesk
                  stocks={stocks}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                  onOpenAlerts={(sym) => {
                    handleSelectStock(sym, false);
                    changeDesk("alerts");
                  }}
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

              {desk === "compare" && (
                <CompareDesk
                  stocks={stocks}
                  defaultSymbol={selectedSymbol}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
              )}

              {desk === "calendar" && (
                <CalendarDesk onInspectStock={(sym) => handleSelectStock(sym, true)} />
              )}

              {desk === "alerts" && (
                <AlertsDesk
                  stocks={stocks}
                  selectedSymbol={selectedSymbol}
                  onInspectStock={(sym) => handleSelectStock(sym, true)}
                />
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
        </ErrorBoundary>
      </main>

      <StatusBar
        health={healthQuery.data}
        overview={overviewQuery.data}
        sseConnected={sseConnected}
        activeDesk={desk}
        selectedSymbol={selectedSymbol}
        tickerOn={Boolean(ws.state.panels.ticker)}
        onToggleTicker={() => ws.update((st) => ({ ...st, panels: { ...st.panels, ticker: !st.panels.ticker } }))}
      />

      <CommandPalette
        open={cmdOpen}
        onOpenChange={setCmdOpen}
        stocks={stocks}
        sectors={sectors}
        onSelectStock={(sym) => handleSelectStock(sym, true)}
        onSelectInvestor={handleSelectInvestor}
        onSelectSector={(sec) => {
          setActiveSector(sec);
          setDesk("markets");
        }}
        onSelectASPI={() => {
          setHeroMode("ASPI");
          setDesk("markets");
        }}
        onSelectPreset={setPreset}
        onSelectDesk={changeDesk}
        onToggleTheme={toggleTheme}
        onOpenContext={() => setCtxOpen(true)}
      />

      <GoBar open={goOpen} stocks={stocks} onClose={() => setGoOpen(false)} onRun={runGo} />
      <ShortcutsOverlay />

      <ContextModal
        open={ctxOpen}
        symbol={heroMode === "STOCK" ? selectedSymbol : undefined}
        onClose={() => setCtxOpen(false)}
      />
    </div>
  );
}
export default App;
