import {
  Activity,
  Bot,
  Briefcase,
  CandlestickChart,
  FlaskConical,
  Globe2,
  Landmark,
} from "lucide-react";
import { cn } from "@/lib/utils";

export type DeskId =
  | "markets"
  | "explorer"
  | "geopolitics"
  | "economics"
  | "portfolio"
  | "ai"
  | "backtest";

export interface DeskDef {
  id: DeskId;
  label: string;
  short: string;
  code: string;
  icon: React.ComponentType<{ className?: string }>;
}

export const DESKS: DeskDef[] = [
  { id: "markets", label: "Markets", short: "MKT", code: "MKT", icon: Activity },
  { id: "explorer", label: "Research", short: "EQ", code: "DES", icon: CandlestickChart },
  { id: "geopolitics", label: "Geopolitics", short: "GEO", code: "GEO", icon: Globe2 },
  { id: "economics", label: "Economics", short: "ECO", code: "ECST", icon: Landmark },
  { id: "portfolio", label: "Portfolio", short: "PORT", code: "PORT", icon: Briefcase },
  { id: "ai", label: "AI Desk", short: "AI", code: "ASK", icon: Bot },
  { id: "backtest", label: "Backtest", short: "BT", code: "BTST", icon: FlaskConical },
];

interface DeskRailProps {
  active: DeskId;
  onSelect: (desk: DeskId) => void;
}

export function DeskRail({ active, onSelect }: DeskRailProps) {
  return (
    <>
      {/* Mobile / Tablet horizontal desk strip */}
      <nav
        aria-label="Terminal desks"
        className="flex items-center gap-1 overflow-x-auto border-b border-border bg-card px-2.5 py-1.5 lg:hidden"
      >
        {DESKS.map((d) => {
          const Icon = d.icon;
          const isActive = active === d.id;
          return (
            <button
              key={d.id}
              type="button"
              onClick={() => onSelect(d.id)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors",
                isActive
                  ? "border-amber-500/35 bg-amber-500/12 text-foreground"
                  : "border-transparent text-muted-foreground hover:bg-accent hover:text-foreground"
              )}
            >
              <Icon className={cn("h-3.5 w-3.5", isActive && "text-amber-500")} />
              <span>{d.label}</span>
            </button>
          );
        })}
      </nav>

      {/* Desktop persistent left icon rail (Fincept-inspired multi-desk navigation) */}
      <nav
        aria-label="Terminal desks"
        className="hidden lg:flex w-[76px] shrink-0 flex-col gap-1 border-r border-border bg-card/60 px-1.5 py-2.5"
      >
        {DESKS.map((d) => {
          const Icon = d.icon;
          const isActive = active === d.id;
          return (
            <button
              key={d.id}
              type="button"
              onClick={() => onSelect(d.id)}
              title={`${d.label} (${d.code})`}
              className={cn(
                "group flex flex-col items-center justify-center gap-1 rounded-lg border px-1 py-2 text-center transition-colors cursor-pointer",
                isActive
                  ? "border-amber-500/35 bg-amber-500/12 text-foreground"
                  : "border-transparent text-muted-foreground hover:bg-accent hover:text-foreground"
              )}
            >
              <Icon
                className={cn(
                  "h-4 w-4 transition-colors",
                  isActive ? "text-amber-500" : "group-hover:text-foreground"
                )}
              />
              <span className="text-[10px] font-medium leading-none">{d.label}</span>
              <span className="font-mono text-[8.5px] tracking-wider text-muted-foreground/70">
                {d.code}
              </span>
            </button>
          );
        })}
      </nav>
    </>
  );
}
