import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Columns2,
  Columns3,
  ExternalLink,
  LayoutGrid,
  Link2,
  Monitor,
  PanelLeft,
} from "lucide-react";
import {
  api,
  type Announcement,
  type FinancialReport,
  type MarketOverview,
  type NewsItem,
  type StockQuote,
} from "@/lib/api";
import { MarketHeatmap } from "@/components/MarketHeatmap";
import { MarketInsightsView } from "@/components/MarketInsightsView";
import { MarketPulsePanel } from "@/components/MarketPulsePanel";
import { MarketTable } from "@/components/MarketTable";
import { SriLankaGeoMap } from "@/components/SriLankaGeoMap";
import { TradingChart } from "@/components/TradingChart";
import { WirePanel } from "@/components/WirePanel";
import { InvestorProfileDesk } from "@/components/desks/InvestorProfileDesk";
import { StockProfileDesk } from "@/components/desks/StockProfileDesk";
import {
  openPopoutWindow,
  useTerminalSync,
  type LinkGroup,
} from "@/hooks/useTerminalSync";

export type PaneModuleId =
  | "chart"
  | "tape"
  | "heatmap"
  | "geomap"
  | "profile"
  | "investors"
  | "pulse"
  | "wire"
  | "insights";

type GridLayoutId = "quad" | "split2" | "focus12" | "cols3";

interface PaneConfig {
  id: string;
  module: PaneModuleId;
  symbol: string;
  investor: string;
  group: LinkGroup;
}

const MODULE_LABELS: Record<PaneModuleId, string> = {
  chart: "TradingView Chart",
  tape: "CSE Equities Tape",
  heatmap: "GICS Sector Heatmap",
  geomap: "Sri Lanka Live Map",
  profile: "3-Pane Stock Profile",
  investors: "Investor Wealth Profile",
  pulse: "Market Pulse",
  wire: "Disclosures & News Wire",
  insights: "Market Insights",
};

const DEFAULT_PANES: PaneConfig[] = [
  { id: "p1", module: "chart", symbol: "JKH.N0000", investor: "HWIC Asia Fund", group: "A" },
  { id: "p2", module: "tape", symbol: "JKH.N0000", investor: "HWIC Asia Fund", group: "A" },
  { id: "p3", module: "geomap", symbol: "JKH.N0000", investor: "HWIC Asia Fund", group: "A" },
  { id: "p4", module: "heatmap", symbol: "JKH.N0000", investor: "HWIC Asia Fund", group: "A" },
];

interface MultiViewDeskProps {
  stocks: StockQuote[];
  overview?: MarketOverview;
  announcements: Announcement[];
  financials: FinancialReport[];
  news: NewsItem[];
  selectedSymbol: string;
  selectedInvestor: string;
  isStarred: (sym: string) => boolean;
  onToggleStar: (sym: string) => void;
  onSelectStock: (sym: string, openFull?: boolean) => void;
  onSelectInvestor: (name: string) => void;
}

function PaneChartView({
  symbol,
}: {
  symbol: string;
  overview?: MarketOverview;
}) {
  const q = useQuery({
    queryKey: ["explorer", symbol, "1Y"],
    queryFn: () => api.explorer(symbol, "1Y"),
    staleTime: 60_000,
  });
  return (
    <div className="h-full overflow-auto p-1.5">
      <TradingChart
        symbol={symbol}
        points={q.data?.chart || []}
        events={q.data?.events || []}
        benchmarkPoints={q.data?.benchmark}
        benchmarkLabel={q.data?.benchmarkLabel || "^ASPI"}
        chartMeta={q.data?.chartMeta}
        height={300}
      />
    </div>
  );
}

export function MultiViewDesk({
  stocks,
  overview,
  announcements,
  financials,
  news,
  selectedSymbol,
  selectedInvestor,
  isStarred,
  onToggleStar,
  onSelectStock,
  onSelectInvestor,
}: MultiViewDeskProps) {
  const [layout, setLayout] = useState<GridLayoutId>(() => {
    try {
      const saved = localStorage.getItem("cse-multiview-layout") as GridLayoutId | null;
      if (saved && ["quad", "split2", "focus12", "cols3"].includes(saved)) return saved;
    } catch {
      // ignore
    }
    return "quad";
  });

  const [panes, setPanes] = useState<PaneConfig[]>(() => {
    try {
      const raw = localStorage.getItem("cse-multiview-panes");
      if (raw) {
        const parsed = JSON.parse(raw) as PaneConfig[];
        if (Array.isArray(parsed) && parsed.length === 4) return parsed;
      }
    } catch {
      // ignore
    }
    return DEFAULT_PANES.map((p) => ({
      ...p,
      symbol: selectedSymbol || p.symbol,
      investor: selectedInvestor || p.investor,
    }));
  });

  useEffect(() => {
    try {
      localStorage.setItem("cse-multiview-layout", layout);
      localStorage.setItem("cse-multiview-panes", JSON.stringify(panes));
    } catch {
      // ignore
    }
  }, [layout, panes]);

  // Cross-monitor sync for Link Group A and Link Group B
  const syncA = useTerminalSync("A", {
    onSymbol: (sym) => {
      setPanes((prev) => prev.map((p) => (p.group === "A" ? { ...p, symbol: sym } : p)));
    },
    onInvestor: (inv) => {
      setPanes((prev) => prev.map((p) => (p.group === "A" ? { ...p, investor: inv } : p)));
    },
  });

  const syncB = useTerminalSync("B", {
    onSymbol: (sym) => {
      setPanes((prev) => prev.map((p) => (p.group === "B" ? { ...p, symbol: sym } : p)));
    },
    onInvestor: (inv) => {
      setPanes((prev) => prev.map((p) => (p.group === "B" ? { ...p, investor: inv } : p)));
    },
  });

  const handlePaneSelectSymbol = (pane: PaneConfig, sym: string) => {
    if (pane.group === "OFF") {
      setPanes((prev) => prev.map((p) => (p.id === pane.id ? { ...p, symbol: sym } : p)));
      return;
    }
    setPanes((prev) => prev.map((p) => (p.group === pane.group ? { ...p, symbol: sym } : p)));
    if (pane.group === "A") syncA.broadcastSymbol(sym, "A");
    if (pane.group === "B") syncB.broadcastSymbol(sym, "B");
    onSelectStock(sym, false);
  };

  const handlePaneSelectInvestor = (pane: PaneConfig, inv: string) => {
    if (pane.group === "OFF") {
      setPanes((prev) => prev.map((p) => (p.id === pane.id ? { ...p, investor: inv } : p)));
      return;
    }
    setPanes((prev) => prev.map((p) => (p.group === pane.group ? { ...p, investor: inv } : p)));
    if (pane.group === "A") syncA.broadcastInvestor(inv, "A");
    if (pane.group === "B") syncB.broadcastInvestor(inv, "B");
    onSelectInvestor(inv);
  };

  const cycleGroup = (paneId: string) => {
    setPanes((prev) =>
      prev.map((p) => {
        if (p.id !== paneId) return p;
        const next: LinkGroup = p.group === "A" ? "B" : p.group === "B" ? "OFF" : "A";
        return { ...p, group: next };
      })
    );
  };

  const visibleCount = layout === "split2" ? 2 : layout === "cols3" || layout === "focus12" ? 3 : 4;
  const visiblePanes = panes.slice(0, visibleCount);

  const gridClass =
    layout === "split2"
      ? "grid-cols-1 lg:grid-cols-2"
      : layout === "cols3"
        ? "grid-cols-1 lg:grid-cols-3"
        : layout === "focus12"
          ? "grid-cols-1 lg:grid-cols-[1.4fr_1fr] lg:grid-rows-2"
          : "grid-cols-1 lg:grid-cols-2 lg:grid-rows-2";

  return (
    <div className="flex h-full min-h-0 flex-col gap-1.5">
      {/* Multi-View & Multi-Monitor Workspace Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10.5px]">
          <span className="inline-flex items-center gap-1.5 font-bold uppercase tracking-wider text-amber-500">
            <Monitor className="h-3.5 w-3.5" /> Multi-View &amp; Multi-Monitor Desk
          </span>
          <span className="text-border">|</span>
          {(
            [
              { id: "quad", label: "2×2 Quad", icon: LayoutGrid },
              { id: "split2", label: "2-Col Split", icon: Columns2 },
              { id: "focus12", label: "1+2 Focus", icon: PanelLeft },
              { id: "cols3", label: "3-Col Desk", icon: Columns3 },
            ] as const
          ).map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => setLayout(id)}
              className={`inline-flex items-center gap-1 border px-2 py-0.5 uppercase cursor-pointer ${
                layout === id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              <Icon className="h-3 w-3" />
              <span>{label}</span>
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
          <span className="hidden text-muted-foreground xl:inline">
            Link Group A/B syncs tickers live across pop-out monitor windows
          </span>
          <button
            type="button"
            onClick={() =>
              openPopoutWindow({
                module: "profile",
                symbol: panes[0]?.symbol || selectedSymbol,
                group: "A",
              })
            }
            className="inline-flex items-center gap-1 border border-sky-500/50 bg-sky-500/12 px-2 py-0.5 font-semibold text-sky-600 hover:bg-sky-500/20 dark:text-sky-400 cursor-pointer"
          >
            <ExternalLink className="h-3 w-3" /> Pop Out Profile (Monitor 2)
          </button>
          <button
            type="button"
            onClick={() =>
              openPopoutWindow({
                module: "geomap",
                symbol: panes[0]?.symbol || selectedSymbol,
                group: "A",
              })
            }
            className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/12 px-2 py-0.5 font-semibold text-amber-600 hover:bg-amber-500/20 dark:text-amber-400 cursor-pointer"
          >
            <ExternalLink className="h-3 w-3" /> Pop Out SL Map
          </button>
        </div>
      </div>

      {/* Resizable/Tiled Multi-Pane Grid */}
      <div className={`grid min-h-0 flex-1 gap-1.5 ${gridClass}`}>
        {visiblePanes.map((pane, idx) => {
          const spanClass = layout === "focus12" && idx === 0 ? "lg:row-span-2" : "";
          return (
            <div
              key={pane.id}
              className={`flex min-h-[340px] flex-col overflow-hidden border border-border bg-card lg:min-h-0 ${spanClass}`}
            >
              {/* Mini Window Titlebar */}
              <div className="flex items-center justify-between gap-2 border-b border-border bg-muted/50 px-2 py-1 font-mono text-[10px]">
                <div className="flex items-center gap-1.5 min-w-0">
                  <span className="font-bold text-muted-foreground">W{idx + 1}</span>
                  <select
                    value={pane.module}
                    onChange={(e) =>
                      setPanes((prev) =>
                        prev.map((p) =>
                          p.id === pane.id
                            ? { ...p, module: e.target.value as PaneModuleId }
                            : p
                        )
                      )
                    }
                    className="border border-border bg-background px-1.5 py-0.5 text-[10px] font-semibold text-foreground outline-none"
                  >
                    {(Object.keys(MODULE_LABELS) as PaneModuleId[]).map((m) => (
                      <option key={m} value={m}>
                        {MODULE_LABELS[m]}
                      </option>
                    ))}
                  </select>
                  {(pane.module === "chart" || pane.module === "profile") && (
                    <span className="font-bold text-amber-500">{pane.symbol}</span>
                  )}
                </div>

                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    onClick={() => cycleGroup(pane.id)}
                    title="Click to cycle cross-window Link Group (A / B / OFF)"
                    className={`inline-flex items-center gap-1 border px-1.5 py-0.5 text-[9.5px] font-bold cursor-pointer ${
                      pane.group === "A"
                        ? "border-amber-500/60 bg-amber-500/15 text-amber-500"
                        : pane.group === "B"
                          ? "border-sky-500/60 bg-sky-500/15 text-sky-500"
                          : "border-border text-muted-foreground"
                    }`}
                  >
                    <Link2 className="h-2.5 w-2.5" />
                    {pane.group === "OFF" ? "FREE" : `GRP ${pane.group}`}
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      openPopoutWindow({
                        module: pane.module,
                        symbol: pane.symbol,
                        investor: pane.investor,
                        group: pane.group,
                      })
                    }
                    title="Pop this pane out into an independent window for another monitor"
                    className="inline-flex items-center gap-0.5 border border-border bg-background px-1.5 py-0.5 text-[9.5px] text-muted-foreground hover:border-amber-500/50 hover:text-foreground cursor-pointer"
                  >
                    <ExternalLink className="h-2.5 w-2.5" />
                  </button>
                </div>
              </div>

              {/* Pane Content */}
              <div className="min-h-0 flex-1 overflow-auto">
                {pane.module === "chart" && (
                  <PaneChartView symbol={pane.symbol} overview={overview} />
                )}
                {pane.module === "tape" && (
                  <MarketTable
                    stocks={stocks}
                    loading={false}
                    preset="all"
                    selectedSymbol={pane.symbol}
                    compact
                    isStarred={isStarred}
                    onToggleStar={onToggleStar}
                    onSelectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                    onOpenProfile={(sym) => handlePaneSelectSymbol(pane, sym)}
                  />
                )}
                {pane.module === "heatmap" && (
                  <MarketHeatmap
                    stocks={stocks}
                    onSelectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                  />
                )}
                {pane.module === "geomap" && (
                  <div className="p-1.5">
                    <SriLankaGeoMap
                      stocks={stocks}
                      onInspectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                    />
                  </div>
                )}
                {pane.module === "profile" && (
                  <StockProfileDesk
                    symbol={pane.symbol}
                    stocks={stocks}
                    overview={overview}
                    isStarred={isStarred}
                    onToggleStar={onToggleStar}
                    onSelectSymbol={(sym) => handlePaneSelectSymbol(pane, sym)}
                    onSelectInvestor={(inv) => handlePaneSelectInvestor(pane, inv)}
                  />
                )}
                {pane.module === "investors" && (
                  <InvestorProfileDesk
                    selectedInvestor={pane.investor}
                    onSelectInvestor={(inv) => handlePaneSelectInvestor(pane, inv)}
                    onInspectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                  />
                )}
                {pane.module === "pulse" && (
                  <div className="p-1.5">
                    <MarketPulsePanel
                      overview={overview}
                      stocks={stocks}
                      loading={false}
                      onSelectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                    />
                  </div>
                )}
                {pane.module === "wire" && (
                  <WirePanel
                    announcements={announcements}
                    financials={financials}
                    news={news}
                    stocks={stocks}
                    onOpenProfile={(sym) => handlePaneSelectSymbol(pane, sym)}
                  />
                )}
                {pane.module === "insights" && (
                  <MarketInsightsView
                    onSelectStock={(sym) => handlePaneSelectSymbol(pane, sym)}
                    onSelectInvestor={(inv) => handlePaneSelectInvestor(pane, inv)}
                  />
                )}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
