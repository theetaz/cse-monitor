// Workspace layout document (mirrors backend/internal/workspace). A layout
// captures the open desk and market view, the multi-view panes with their
// link groups, the pinned desks, the pop-out windows and the dashboard
// widget grid. The backend validates and stores it per user.
import type { DeskId } from "@/components/DeskRail";
import type { ScreenerPreset } from "@/components/FilterSidebar";
import type { LinkGroup } from "@/hooks/useTerminalSync";

export type MarketView = "tape" | "heatmap" | "screener" | "insights";
export type Preset = ScreenerPreset;
export type PaneModuleId = "chart" | "tape" | "heatmap" | "geomap" | "profile" | "investors" | "pulse" | "wire" | "insights";
export type GridLayoutId = "quad" | "split2" | "focus12" | "cols3";
export type ProfileTab = "summary" | "charts" | "signals" | "financials" | "valuation" | "shareholders" | "peers" | "studies";
export type WidgetType =
  | "indices"
  | "movers"
  | "watchlist"
  | "portfolio"
  | "minichart"
  | "heatmap"
  | "macro"
  | "sentiment"
  | "notifications"
  | "news"
  | "events";
export type RoleId = "" | "trader" | "analyst" | "macro" | "income" | "custom";

export interface PaneConfig {
  id: string;
  module: PaneModuleId;
  symbol: string;
  investor: string;
  group: LinkGroup;
}

export interface PopoutConfig {
  module: PaneModuleId;
  symbol?: string;
  investor?: string;
  group: LinkGroup;
}

export interface WidgetConfig {
  symbol?: string;
  mode?: string;
}

export interface WidgetSpec {
  id: string;
  type: WidgetType;
  /** Grid columns, 1 to 12. */
  w: number;
  /** Grid rows, 1 to 8. */
  h: number;
  config: WidgetConfig;
}

export interface WorkspaceState {
  version: number;
  desk: DeskId;
  marketView: MarketView;
  preset: Preset;
  profileTab: ProfileTab;
  linkGroup: LinkGroup;
  symbol?: string;
  pinnedDesks: DeskId[];
  panels: { sidebar: boolean; aside: boolean; ticker?: boolean };
  multiview: { layout: GridLayoutId; panes: PaneConfig[] };
  popouts: PopoutConfig[];
  dashboard: { widgets: WidgetSpec[] };
}

export const GRID_COLUMNS = 12;
export const MAX_WIDGET_HEIGHT = 8;
export const MAX_WIDGETS = 24;
export const MAX_POPOUTS = 8;

export const MULTIVIEW_LAYOUTS: GridLayoutId[] = ["quad", "split2", "focus12", "cols3"];

export const WIDGET_CATALOGUE: { type: WidgetType; label: string; description: string; w: number; h: number; modes?: { id: string; label: string }[] }[] = [
  { type: "indices", label: "Index strip", description: "ASPI, S&P SL20, breadth and turnover", w: 12, h: 1 },
  {
    type: "movers",
    label: "Top movers",
    description: "Session gainers, losers or most traded",
    w: 4,
    h: 3,
    modes: [
      { id: "gainers", label: "Gainers" },
      { id: "losers", label: "Losers" },
      { id: "active", label: "Most traded" },
    ],
  },
  { type: "watchlist", label: "Watchlist", description: "Your active watchlist with live prices", w: 4, h: 3 },
  { type: "portfolio", label: "Portfolio summary", description: "Value, P&L and positions of your portfolios", w: 4, h: 3 },
  { type: "minichart", label: "Mini chart", description: "Price chart of the linked or a fixed symbol", w: 8, h: 4 },
  { type: "heatmap", label: "Sector heatmap", description: "Market map by GICS industry group", w: 8, h: 4 },
  { type: "macro", label: "Macro ticker", description: "Policy rates, yields, FX and inflation", w: 12, h: 1 },
  { type: "sentiment", label: "Sentiment gauge", description: "Composite market sentiment (heuristic)", w: 4, h: 4 },
  { type: "notifications", label: "Notifications", description: "Your latest alert notifications", w: 4, h: 3 },
  {
    type: "news",
    label: "News wire",
    description: "Announcements, filings and press",
    w: 6,
    h: 3,
  },
  { type: "events", label: "Upcoming events", description: "Dividend dates and market holidays", w: 4, h: 3 },
];

export function defaultPanes(symbol = "JKH.N0000", investor = ""): PaneConfig[] {
  return (["chart", "tape", "geomap", "heatmap"] as PaneModuleId[]).map((m, i) => ({
    id: `p${i + 1}`,
    module: m,
    symbol,
    investor,
    group: "A" as LinkGroup,
  }));
}

export function defaultState(symbol = "JKH.N0000"): WorkspaceState {
  return {
    version: 1,
    desk: "markets",
    marketView: "tape",
    preset: "all",
    profileTab: "summary",
    linkGroup: "A",
    symbol,
    pinnedDesks: [],
    panels: { sidebar: true, aside: true, ticker: false },
    multiview: { layout: "quad", panes: defaultPanes(symbol) },
    popouts: [],
    dashboard: {
      widgets: [
        { id: "idx", type: "indices", w: 12, h: 1, config: {} },
        { id: "chart", type: "minichart", w: 8, h: 4, config: {} },
        { id: "gain", type: "movers", w: 4, h: 2, config: { mode: "gainers" } },
        { id: "lose", type: "movers", w: 4, h: 2, config: { mode: "losers" } },
        { id: "wl", type: "watchlist", w: 4, h: 3, config: {} },
        { id: "news", type: "news", w: 4, h: 3, config: {} },
        { id: "ev", type: "events", w: 4, h: 3, config: {} },
      ],
    },
  };
}

/** Fills fields missing from an older or partial document with defaults. */
export function normalizeState(raw: Partial<WorkspaceState> | null | undefined): WorkspaceState {
  const d = defaultState(raw?.symbol || undefined);
  if (!raw) return d;
  const panes = Array.isArray(raw.multiview?.panes) && raw.multiview!.panes.length > 0 ? raw.multiview!.panes : d.multiview.panes;
  return {
    ...d,
    ...raw,
    version: 1,
    panels: { ...d.panels, ...(raw.panels ?? {}) },
    pinnedDesks: raw.pinnedDesks ?? [],
    multiview: {
      layout: raw.multiview?.layout ?? d.multiview.layout,
      panes: [0, 1, 2, 3].map((i) => ({ ...d.multiview.panes[i], ...(panes[i] ?? {}), id: `p${i + 1}` })),
    },
    popouts: raw.popouts ?? [],
    dashboard: { widgets: raw.dashboard?.widgets ?? d.dashboard.widgets },
  };
}

// ---- local storage (guest mode without a server session, and migration) ----

const LOCAL_KEY = "cse-workspace-local-v1";
const LEGACY_LAYOUT = "cse-multiview-layout";
const LEGACY_PANES = "cse-multiview-panes";

function readLS(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeLS(key: string, value: string | null) {
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    // storage blocked
  }
}

export function loadLocalState(): WorkspaceState | null {
  const raw = readLS(LOCAL_KEY);
  if (!raw) return null;
  try {
    return normalizeState(JSON.parse(raw) as Partial<WorkspaceState>);
  } catch {
    return null;
  }
}

export function saveLocalState(s: WorkspaceState) {
  writeLS(LOCAL_KEY, JSON.stringify(s));
}

/**
 * Reads the single multi-view layout that older versions kept in
 * localStorage. Returns null when there is none.
 */
export function readLegacyMultiview(): WorkspaceState["multiview"] | null {
  const layout = readLS(LEGACY_LAYOUT) as GridLayoutId | null;
  const rawPanes = readLS(LEGACY_PANES);
  if (!layout && !rawPanes) return null;
  let panes: PaneConfig[] | null = null;
  try {
    const parsed = rawPanes ? (JSON.parse(rawPanes) as PaneConfig[]) : null;
    if (Array.isArray(parsed) && parsed.length === 4) panes = parsed;
  } catch {
    panes = null;
  }
  return {
    layout: layout && MULTIVIEW_LAYOUTS.includes(layout) ? layout : "quad",
    panes: panes ?? defaultPanes(),
  };
}

/** Removes the legacy keys once their layout has been saved on the server. */
export function clearLegacyMultiview() {
  writeLS(LEGACY_LAYOUT, null);
  writeLS(LEGACY_PANES, null);
}
