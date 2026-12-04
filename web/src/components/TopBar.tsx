import { useEffect, useState } from "react";
import { Braces, Database, Moon, Radio, Search, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import type { HealthInfo, MarketOverview } from "@/lib/api";
import type { Theme } from "@/hooks/useTheme";
import { cn } from "@/lib/utils";
import { DESKS, type DeskId } from "./DeskRail";

interface TopBarProps {
  activeDesk: DeskId;
  onSelectDesk: (desk: DeskId) => void;
  overview?: MarketOverview;
  health?: HealthInfo;
  sseConnected: boolean;
  theme: Theme;
  compact: boolean;
  onToggleTheme: () => void;
  onToggleCompact: () => void;
  onOpenCommand: () => void;
  onOpenContext: () => void;
  onSelectASPI: () => void;
}

function useColomboClock() {
  const [clock, setClock] = useState("");
  useEffect(() => {
    const update = () => {
      const now = new Date();
      setClock(
        now.toLocaleString("en-GB", {
          timeZone: "Asia/Colombo",
          day: "2-digit",
          month: "short",
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
          hour12: false,
        }).toUpperCase() + " IST"
      );
    };
    update();
    const id = setInterval(update, 1000);
    return () => clearInterval(id);
  }, []);
  return clock;
}

export function TopBar({
  activeDesk,
  onSelectDesk,
  overview,
  health,
  sseConnected,
  theme,
  compact,
  onToggleTheme,
  onToggleCompact,
  onOpenCommand,
  onOpenContext,
  onSelectASPI,
}: TopBarProps) {
  const istClock = useColomboClock();
  const breadth = overview?.breadth;
  const advW = breadth && breadth.total > 0 ? (breadth.advancers / breadth.total) * 100 : 50;
  const decW = breadth && breadth.total > 0 ? (breadth.decliners / breadth.total) * 100 : 50;

  return (
    <header className="shrink-0 select-none border-b border-border bg-card">
      {/* Row 1: Native Desktop Title / Menu Bar */}
      <div className="flex h-8 items-center gap-2 border-b border-border bg-background px-2.5">
        <div className="flex items-center gap-2 shrink-0">
          <span className="font-mono text-[11px] font-bold tracking-wider text-primary">
            CSE TERMINAL
          </span>
          <span className="hidden md:inline text-border">|</span>
          <span className="hidden md:inline font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
            SRI LANKA RESEARCH DESK
          </span>
          <span
            className={cn(
              "inline-flex items-center gap-1 font-mono text-[10px] font-semibold uppercase",
              overview?.isOpen
                ? "text-emerald-500"
                : "text-primary"
            )}
          >
            <span
              className={cn(
                "h-1.5 w-1.5 rounded-full",
                overview?.isOpen ? "bg-emerald-500" : "bg-primary"
              )}
            />
            {overview?.isOpen ? "LIVE" : "CLOSED"}
          </span>
        </div>

        {/* Inline Terminal Command Input Trigger */}
        <button
          type="button"
          onClick={onOpenCommand}
          className="ml-1 flex h-6 flex-1 max-w-md items-center justify-between gap-2 rounded-[2px] border border-input bg-secondary/70 px-2 text-left font-mono text-[11px] text-muted-foreground hover:border-primary/60 hover:text-foreground cursor-pointer"
        >
          <span className="flex items-center gap-1.5 truncate">
            <Search className="h-3 w-3 text-primary shrink-0" />
            <span className="truncate">Search symbol or verb (JKH, COMB, GEO, BTST)...</span>
          </span>
          <span className="hidden sm:inline text-[9.5px] text-muted-foreground/80 shrink-0">
            Ctrl+K
          </span>
        </button>

        {/* Right Desktop Telemetry & Controls (reserved fixed widths prevent horizontal jitter) */}
        <div className="ml-auto flex items-center gap-1.5">
          <span className="hidden xl:inline-block min-w-[144px] text-right tabular text-[10.5px] text-muted-foreground pr-1">
            {istClock || "—"}
          </span>
          <span
            title={
              health?.database === "postgres"
                ? `PostgreSQL / TimescaleDB · ${health.storedCandles ?? 0} candles`
                : "Database status"
            }
            className={cn(
              "hidden lg:inline-flex h-5 min-w-[74px] items-center justify-center gap-1 rounded-[2px] border px-1.5 tabular text-[10px]",
              health?.database === "postgres"
                ? "border-emerald-500/35 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                : "border-border bg-secondary text-muted-foreground"
            )}
          >
            <Database className="h-2.5 w-2.5 shrink-0" />
            {health?.database === "postgres" ? `PG:${fmtCompact(health.storedCandles ?? 0)}` : "PG:—"}
          </span>
          <Button
            variant="outline"
            size="xs"
            onClick={onToggleCompact}
            className="hidden lg:inline-flex h-5 min-w-[54px] rounded-[2px] font-mono text-[10px] uppercase"
          >
            {compact ? "DENSE" : "STD"}
          </Button>
          <Button
            variant="agent"
            size="xs"
            onClick={onOpenContext}
            className="h-5 rounded-[2px] font-mono text-[10px] uppercase"
            title="Structured LLM-friendly market context"
          >
            <Braces className="h-2.5 w-2.5" />
            <span className="hidden sm:inline">CONTEXT</span>
          </Button>
          <Button
            variant="outline"
            size="xs"
            onClick={onToggleTheme}
            className="h-5 w-6 p-0 rounded-[2px]"
            aria-label="Toggle theme"
            title={`Switch to ${theme === "dark" ? "Daylight" : "Obsidian"} theme`}
          >
            {theme === "dark" ? <Sun className="h-3 w-3" /> : <Moon className="h-3 w-3" />}
          </Button>
        </div>
      </div>

      {/* Row 2: Fincept-Style Horizontal Desk Tab Strip (Solid Orange Active Tab) */}
      <nav
        aria-label="Terminal desks"
        className="flex items-stretch overflow-x-auto border-b border-border bg-card"
      >
        {DESKS.map((d) => {
          const isActive = activeDesk === d.id;
          return (
            <button
              key={d.id}
              type="button"
              title={`${d.label} (${d.code})`}
              onClick={() => onSelectDesk(d.id)}
              className={cn(
                "px-3.5 py-1.5 font-mono text-[11px] font-bold uppercase tracking-wider whitespace-nowrap border-r border-border transition-colors cursor-pointer",
                isActive
                  ? "bg-primary text-primary-foreground"
                  : "text-muted-foreground hover:bg-accent hover:text-foreground"
              )}
            >
              {d.label}
            </button>
          );
        })}
        <div className="ml-auto hidden xl:flex items-center gap-2 px-3 font-mono text-[10px] text-muted-foreground">
          {sseConnected && (
            <span className="inline-flex items-center gap-1 text-emerald-500">
              <Radio className="h-3 w-3" /> STREAM
            </span>
          )}
        </div>
      </nav>

      {/* Row 3: Compact Live Market Ticker Bar */}
      <div className="flex h-7 items-center gap-4 overflow-x-auto bg-background px-2.5 font-mono text-[11px]">
        <button
          type="button"
          onClick={onSelectASPI}
          className="inline-flex items-baseline gap-1.5 border-r border-border pr-3 whitespace-nowrap hover:text-primary cursor-pointer"
        >
          <span className="text-[10px] text-muted-foreground">^ASPI</span>
          <span className="tabular font-bold">{fmtNum(overview?.aspi.value)}</span>
          <span className={cn("tabular text-[10.5px] font-semibold", deltaTone(overview?.aspi.change))}>
            {fmtSign(overview?.aspi.pct)}%
          </span>
        </button>

        <div className="inline-flex items-baseline gap-1.5 border-r border-border pr-3 whitespace-nowrap">
          <span className="text-[10px] text-muted-foreground">^SL20</span>
          <span className="tabular font-bold">{fmtNum(overview?.snp.value)}</span>
          <span className={cn("tabular text-[10.5px] font-semibold", deltaTone(overview?.snp.change))}>
            {fmtSign(overview?.snp.pct)}%
          </span>
        </div>

        <div className="inline-flex items-baseline gap-1.5 border-r border-border pr-3 whitespace-nowrap">
          <span className="text-[10px] text-muted-foreground">T/O</span>
          <span className="tabular font-bold">LKR {fmtCompact(overview?.turnover)}</span>
          <span className="text-[10px] text-muted-foreground">
            ({fmtCompact(overview?.trades)} TR)
          </span>
        </div>

        <div className="inline-flex items-center gap-1.5 border-r border-border pr-3 whitespace-nowrap">
          <span className="text-[10px] text-muted-foreground">BREADTH</span>
          <span className="tabular text-emerald-600 dark:text-emerald-400 min-w-[30px] text-right">
            {breadth ? `${breadth.advancers}▲` : "—"}
          </span>
          <span className="flex h-1.5 w-14 overflow-hidden bg-muted">
            <span style={{ width: `${advW}%` }} className="bg-emerald-500" />
            <span style={{ width: `${decW}%` }} className="bg-rose-500" />
          </span>
          <span className="tabular text-rose-600 dark:text-rose-400 min-w-[30px]">
            {breadth ? `${breadth.decliners}▼` : "—"}
          </span>
        </div>

        <div className="inline-flex items-baseline gap-1.5 whitespace-nowrap">
          <span className="text-[10px] text-muted-foreground">USD/LKR</span>
          <span className="tabular font-bold text-primary min-w-[46px]">
            {overview?.fxUsd ? fmtNum(overview.fxUsd.rate, 2) : "—"}
          </span>
          <span className="text-[10px] text-cyan-600 dark:text-cyan-400">CBSL</span>
        </div>
      </div>
    </header>
  );
}
