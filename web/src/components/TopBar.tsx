import { Braces, Database, Moon, Radio, Sun, Terminal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import type { HealthInfo, MarketOverview } from "@/lib/api";
import type { Theme } from "@/hooks/useTheme";
import { cn } from "@/lib/utils";

interface TopBarProps {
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

export function TopBar({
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
  const breadth = overview?.breadth;
  const advW = breadth && breadth.total > 0 ? (breadth.advancers / breadth.total) * 100 : 50;
  const decW = breadth && breadth.total > 0 ? (breadth.decliners / breadth.total) * 100 : 50;

  return (
    <header className="sticky top-0 z-40 border-b border-border bg-background/90 backdrop-blur-md">
      <div className="flex flex-wrap items-center gap-2.5 px-3.5 py-2">
        {/* Brand */}
        <div className="flex items-center gap-2 shrink-0">
          <div className="grid h-6 w-6 place-items-center rounded-md border border-amber-500/35 bg-amber-500/12 font-mono text-[11px] font-bold text-amber-600 dark:text-amber-400">
            CS
          </div>
          <div className="flex items-baseline gap-1.5">
            <span className="text-[13px] font-bold tracking-tight">CSE MONITOR</span>
            <span className="hidden sm:inline font-mono text-[10.5px] text-muted-foreground">XCOL</span>
          </div>
        </div>

        {/* Market status pill */}
        <div
          className={cn(
            "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 font-mono text-[10.5px] font-semibold tracking-wide whitespace-nowrap",
            overview?.isOpen
              ? "border-emerald-500/30 bg-emerald-500/12 text-emerald-700 dark:text-emerald-400"
              : "border-border bg-card text-muted-foreground"
          )}
        >
          <span
            className={cn(
              "h-1.5 w-1.5 rounded-full",
              overview?.isOpen ? "bg-emerald-500 shadow-[0_0_6px_#10b981]" : "bg-amber-500"
            )}
          />
          <span>{(overview?.marketStatus || "SYNCING").toUpperCase()}</span>
          {sseConnected && (
            <span title="Live SSE stream connected" className="inline-flex items-center text-emerald-500">
              <Radio className="h-3 w-3" />
            </span>
          )}
        </div>

        {/* Unified Command & Agentic Intent Bar */}
        <button
          type="button"
          onClick={onOpenCommand}
          className="order-3 sm:order-none flex w-full sm:w-auto sm:flex-1 sm:max-w-lg items-center justify-between gap-2 rounded-md border border-input bg-card px-2.5 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:border-amber-500/40 hover:text-foreground cursor-pointer"
        >
          <span className="flex items-center gap-2 min-w-0">
            <Terminal className="h-3.5 w-3.5 text-amber-500 shrink-0" />
            <span className="truncate">
              Jump to ticker (JKH, COMB, HNB) or run command (ASPI, MOST, GAIN, CTX)...
            </span>
          </span>
          <span className="hidden md:inline-flex items-center gap-1 shrink-0">
            <kbd className="rounded border border-input bg-secondary px-1.5 py-0.5 font-mono text-[10px]">
              ⌘K
            </kbd>
            <kbd className="rounded border border-input bg-secondary px-1.5 py-0.5 font-mono text-[10px]">
              /
            </kbd>
          </span>
        </button>

        {/* Actions */}
        <div className="ml-auto flex items-center gap-1.5">
          {health?.database === "postgres" && (
            <span
              title={`PostgreSQL / TimescaleDB connected · ${health.storedCandles ?? 0} daily candles stored`}
              className="hidden xl:inline-flex items-center gap-1 rounded-md border border-emerald-500/25 bg-emerald-500/10 px-2 py-1 font-mono text-[10.5px] font-medium text-emerald-700 dark:text-emerald-400"
            >
              <Database className="h-3 w-3" />
              PG · {fmtCompact(health.storedCandles ?? 0)}
            </span>
          )}
          <Button
            variant="outline"
            size="sm"
            onClick={onToggleCompact}
            className="hidden md:inline-flex"
            title="Toggle dense table spacing"
          >
            {compact ? "Compact: On" : "Compact: Off"}
          </Button>
          <Button
            variant="agent"
            size="sm"
            onClick={onOpenContext}
            title="Export live structured Markdown / JSON context for LLMs"
          >
            <Braces className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">LLM Context</span>
          </Button>
          <Button
            variant="outline"
            size="icon"
            onClick={onToggleTheme}
            title={`Switch to ${theme === "dark" ? "light" : "dark"} mode`}
            aria-label="Toggle theme"
          >
            {theme === "dark" ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
          </Button>
        </div>
      </div>

      {/* Live Macro & Breadth Strip */}
      <div className="flex items-center gap-4 overflow-x-auto border-t border-border bg-secondary/50 px-3.5 py-1.5">
        <button
          type="button"
          onClick={onSelectASPI}
          className="inline-flex items-baseline gap-2 border-r border-border pr-4 whitespace-nowrap hover:opacity-85 cursor-pointer"
          title="Inspect ASPI intraday curve"
        >
          <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted-foreground">
            ASPI
          </span>
          <span className="tabular text-[12.5px] font-semibold">
            {fmtNum(overview?.aspi.value)}
          </span>
          <span className={cn("tabular text-[11px] font-medium", deltaTone(overview?.aspi.change))}>
            {fmtSign(overview?.aspi.change)} ({fmtSign(overview?.aspi.pct)}%)
          </span>
        </button>

        <div className="inline-flex items-baseline gap-2 border-r border-border pr-4 whitespace-nowrap">
          <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted-foreground">
            S&amp;P SL20
          </span>
          <span className="tabular text-[12.5px] font-semibold">
            {fmtNum(overview?.snp.value)}
          </span>
          <span className={cn("tabular text-[11px] font-medium", deltaTone(overview?.snp.change))}>
            {fmtSign(overview?.snp.change)} ({fmtSign(overview?.snp.pct)}%)
          </span>
        </div>

        <div className="inline-flex items-baseline gap-2 border-r border-border pr-4 whitespace-nowrap">
          <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted-foreground">
            Turnover
          </span>
          <span className="tabular text-[12.5px] font-semibold">
            LKR {fmtCompact(overview?.turnover)}
          </span>
          <span className="tabular text-[11px] text-muted-foreground">
            {fmtCompact(overview?.trades)} trades
          </span>
        </div>

        {breadth && (
          <div className="inline-flex items-center gap-2 border-r border-border pr-4 whitespace-nowrap">
            <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted-foreground">
              Breadth ({breadth.total})
            </span>
            <span className="tabular text-[11px] text-emerald-600 dark:text-emerald-400">
              {breadth.advancers}▲
            </span>
            <span className="flex h-1.5 w-16 overflow-hidden rounded-full bg-muted">
              <span style={{ width: `${advW}%` }} className="bg-emerald-500" />
              <span style={{ width: `${decW}%` }} className="bg-rose-500" />
            </span>
            <span className="tabular text-[11px] text-rose-600 dark:text-rose-400">
              {breadth.decliners}▼
            </span>
          </div>
        )}

        {overview?.fxUsd && (
          <div className="inline-flex items-baseline gap-2 whitespace-nowrap">
            <span className="font-mono text-[10.5px] uppercase tracking-wider text-muted-foreground">
              USD/LKR
            </span>
            <span className="tabular text-[12.5px] font-semibold">
              {fmtNum(overview.fxUsd.rate, 2)}
            </span>
            <span className="font-mono text-[10.5px] text-sky-600 dark:text-sky-400">
              {overview.fxUsd.source}
            </span>
          </div>
        )}
      </div>
    </header>
  );
}
