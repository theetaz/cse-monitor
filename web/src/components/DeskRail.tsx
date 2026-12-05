import {
  Activity,
  BellRing,
  Bot,
  Briefcase,
  CalendarDays,
  CandlestickChart,
  FileText,
  FlaskConical,
  GitCompareArrows,
  Globe2,
  Landmark,
  LayoutDashboard,
  LayoutGrid,
  Microscope,
  Newspaper,
  Users,
  Workflow,
} from "lucide-react";
import { t } from "@/lib/i18n";

export type DeskId =
  | "markets"
  | "dashboard"
  | "explorer"
  | "compare"
  | "investors"
  | "multiview"
  | "geopolitics"
  | "news"
  | "economics"
  | "research"
  | "calendar"
  | "portfolio"
  | "reports"
  | "alerts"
  | "ai"
  | "backtest"
  | "workflows";

export interface DeskDef {
  id: DeskId;
  /** English name; use deskLabel() for the UI language. */
  label: string;
  short: string;
  code: string;
  icon: React.ComponentType<{ className?: string }>;
}

export const DESKS: DeskDef[] = [
  { id: "markets", label: "Markets", short: "MKT", code: "MKT", icon: Activity },
  { id: "dashboard", label: "Dashboard", short: "DASH", code: "DASH", icon: LayoutDashboard },
  { id: "explorer", label: "Equity", short: "EQ", code: "DES", icon: CandlestickChart },
  { id: "compare", label: "Compare", short: "CMP", code: "COMP", icon: GitCompareArrows },
  { id: "investors", label: "Investors", short: "INV", code: "OWN", icon: Users },
  { id: "multiview", label: "Multi-View", short: "GRID", code: "QUAD", icon: LayoutGrid },
  { id: "geopolitics", label: "Geopolitics", short: "GEO", code: "GEO", icon: Globe2 },
  { id: "news", label: "News", short: "NEWS", code: "TOP", icon: Newspaper },
  { id: "economics", label: "Economics", short: "ECO", code: "ECST", icon: Landmark },
  { id: "research", label: "Research", short: "RSCH", code: "RSCH", icon: Microscope },
  { id: "calendar", label: "Calendar", short: "CAL", code: "EVTS", icon: CalendarDays },
  { id: "portfolio", label: "Portfolio", short: "PORT", code: "PORT", icon: Briefcase },
  { id: "reports", label: "Reports", short: "RPT", code: "RPT", icon: FileText },
  { id: "alerts", label: "Alerts", short: "ALRT", code: "ALRT", icon: BellRing },
  { id: "ai", label: "AI Chat", short: "AI", code: "ASK", icon: Bot },
  { id: "backtest", label: "Backtest", short: "BT", code: "BTST", icon: FlaskConical },
  { id: "workflows", label: "Nodes", short: "NODE", code: "FLOW", icon: Workflow },
];

/** The desk's name in the UI language (call from a component that uses useT). */
export function deskLabel(id: DeskId): string {
  return t(`desks.${id}.label`);
}

/** The desk's one-line guide in the UI language. */
export function deskGuide(id: DeskId): string {
  return t(`desks.${id}.guide`);
}
