import { useEffect } from "react";
import { Command } from "cmdk";
import { Terminal } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { StockQuote } from "@/lib/api";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import type { ScreenerPreset } from "./FilterSidebar";
import type { DeskId } from "./DeskRail";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  stocks: StockQuote[];
  onSelectStock: (sym: string) => void;
  onSelectASPI: () => void;
  onSelectPreset: (p: ScreenerPreset) => void;
  onSelectDesk: (desk: DeskId) => void;
  onToggleTheme: () => void;
  onOpenContext: () => void;
}

export function CommandPalette({
  open,
  onOpenChange,
  stocks,
  onSelectStock,
  onSelectASPI,
  onSelectPreset,
  onSelectDesk,
  onToggleTheme,
  onOpenContext,
}: CommandPaletteProps) {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (document.activeElement as HTMLElement | null)?.tagName;
      const typing = tag === "INPUT" || tag === "TEXTAREA";
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        onOpenChange(!open);
      } else if (!typing && e.key === "/") {
        e.preventDefault();
        onOpenChange(true);
      } else if (e.key === "Escape") {
        onOpenChange(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onOpenChange]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/65 pt-[11vh] backdrop-blur-xs px-3"
      onClick={() => onOpenChange(false)}
    >
      <div
        className="w-full max-w-xl overflow-hidden rounded-xl border border-input bg-popover shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <Command label="CSE Terminal Command Bar">
          <div className="flex items-center gap-2.5 border-b border-border px-3.5 py-2.5">
            <Terminal className="h-4 w-4 text-amber-500 shrink-0" />
            <Command.Input
              autoFocus
              placeholder="Type CSE symbol (JKH, COMB, LOLC) or command (ASPI, MOST, GAIN, THEME, CTX)..."
              className="w-full bg-transparent font-mono text-sm text-foreground placeholder:text-muted-foreground outline-none"
            />
            <kbd className="rounded border border-input bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
              ESC
            </kbd>
          </div>

          <Command.List className="max-h-[360px] overflow-y-auto p-2">
            <Command.Empty className="py-6 text-center text-xs text-muted-foreground">
              No matching tickers or terminal commands.
            </Command.Empty>

            <Command.Group
              heading="Terminal Functions"
              className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1 [&_[cmdk-group-heading]]:font-mono [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:text-muted-foreground"
            >
              {[
                { code: "MKT", label: "Switch to Markets & Screener desk", run: () => onSelectDesk("markets") },
                { code: "GEO", label: "Open Sri Lanka Geopolitics & Shock Impact Map", run: () => onSelectDesk("geopolitics") },
                { code: "ECST", label: "Open Sri Lanka Economics (World Bank & CBSL)", run: () => onSelectDesk("economics") },
                { code: "PORT", label: "Open Portfolio & Paper Trading desk", run: () => onSelectDesk("portfolio") },
                { code: "ASK", label: "Open Multi-Agent AI Research desk", run: () => onSelectDesk("ai") },
                { code: "BTST", label: "Open CSE Strategy Backtesting Lab", run: () => onSelectDesk("backtest") },
                { code: "ASPI", label: "Open All Share Price Index intraday chart", run: onSelectASPI },
                { code: "MOST", label: "Filter equities by top session turnover", run: () => { onSelectDesk("markets"); onSelectPreset("active"); } },
                { code: "GAIN", label: "Filter equities by top gainers", run: () => { onSelectDesk("markets"); onSelectPreset("gainers"); } },
                { code: "LOSE", label: "Filter equities by top losers", run: () => { onSelectDesk("markets"); onSelectPreset("losers"); } },
                { code: "CROSS", label: "Show institutional block crossings", run: () => { onSelectDesk("markets"); onSelectPreset("crossings"); } },
                { code: "THEME", label: "Toggle Dark / Light theme", run: onToggleTheme },
                { code: "CTX", label: "Export structured LLM Markdown / JSON context", run: onOpenContext },
              ].map((c) => (
                <Command.Item
                  key={c.code}
                  value={`${c.code} ${c.label}`}
                  onSelect={() => {
                    c.run();
                    onOpenChange(false);
                  }}
                  className="flex items-center justify-between gap-2 rounded-md px-2.5 py-2 text-xs cursor-pointer aria-selected:bg-accent"
                >
                  <span className="flex items-center gap-2">
                    <Badge variant="amber">{c.code}</Badge>
                    <span>{c.label}</span>
                  </span>
                  <kbd className="rounded border border-border bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                    GO
                  </kbd>
                </Command.Item>
              ))}
            </Command.Group>

            <Command.Group
              heading={`CSE Equities (${stocks.length})`}
              className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1 [&_[cmdk-group-heading]]:font-mono [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:text-muted-foreground"
            >
              {stocks.slice(0, 60).map((s) => (
                <Command.Item
                  key={s.symbol}
                  value={`${s.shortSymbol} ${s.symbol} ${s.name}`}
                  onSelect={() => {
                    onSelectStock(s.symbol);
                    onOpenChange(false);
                  }}
                  className="flex items-center justify-between gap-2 rounded-md px-2.5 py-2 text-xs cursor-pointer aria-selected:bg-accent"
                >
                  <span className="flex items-center gap-2.5 min-w-0">
                    <span className="font-mono font-bold text-amber-600 dark:text-amber-400 min-w-[64px]">
                      {s.shortSymbol}
                    </span>
                    <span className="truncate text-muted-foreground">{s.name}</span>
                  </span>
                  <span className={cn("tabular text-[11.5px] font-medium shrink-0", deltaTone(s.pct))}>
                    {fmtNum(s.price)} ({fmtSign(s.pct)}%)
                  </span>
                </Command.Item>
              ))}
            </Command.Group>
          </Command.List>
        </Command>
      </div>
    </div>
  );
}
