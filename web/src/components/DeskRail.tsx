import {
  Activity,
  Bot,
  Briefcase,
  CalendarDays,
  CandlestickChart,
  FlaskConical,
  Globe2,
  Landmark,
  Workflow,
} from "lucide-react";

export type DeskId =
  | "markets"
  | "explorer"
  | "geopolitics"
  | "economics"
  | "calendar"
  | "portfolio"
  | "ai"
  | "backtest"
  | "workflows";

export interface DeskDef {
  id: DeskId;
  label: string;
  short: string;
  code: string;
  icon: React.ComponentType<{ className?: string }>;
}

export const DESKS: DeskDef[] = [
  { id: "markets", label: "Markets", short: "MKT", code: "MKT", icon: Activity },
  { id: "explorer", label: "Equity", short: "EQ", code: "DES", icon: CandlestickChart },
  { id: "geopolitics", label: "Geopolitics", short: "GEO", code: "GEO", icon: Globe2 },
  { id: "economics", label: "Economics", short: "ECO", code: "ECST", icon: Landmark },
  { id: "calendar", label: "Calendar", short: "CAL", code: "EVTS", icon: CalendarDays },
  { id: "portfolio", label: "Portfolio", short: "PORT", code: "PORT", icon: Briefcase },
  { id: "ai", label: "AI Chat", short: "AI", code: "ASK", icon: Bot },
  { id: "backtest", label: "Backtest", short: "BT", code: "BTST", icon: FlaskConical },
  { id: "workflows", label: "Nodes", short: "NODE", code: "FLOW", icon: Workflow },
];
