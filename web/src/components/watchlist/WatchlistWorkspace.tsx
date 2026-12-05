import { useState, type ReactNode } from "react";
import { BarChart3, Table2 } from "lucide-react";
import { useWatchlist } from "@/hooks/useWatchlist";
import { cn } from "@/lib/utils";
import { WatchlistAnalytics } from "./WatchlistAnalytics";
import { WatchlistBar } from "./WatchlistBar";
import { t } from "@/lib/i18n";

const MODE_KEY = "cse-monitor-watchlist-mode";

function readMode(): "table" | "analytics" {
  try {
    return localStorage.getItem(MODE_KEY) === "analytics" ? "analytics" : "table";
  } catch {
    return "table";
  }
}

/**
 * The watchlist preset of the market desk: the list switcher, then either the
 * live market table (children) or the list's analytics (configurable columns,
 * heat map, correlation, import and export). Renders only children when the
 * watchlist preset is not active.
 */
export function WatchlistWorkspace({ enabled, onOpen, children }: { enabled: boolean; onOpen: (symbol: string) => void; children: ReactNode }) {
  const wl = useWatchlist();
  const [mode, setMode] = useState<"table" | "analytics">(readMode);
  if (!enabled) return <>{children}</>;

  const choose = (m: "table" | "analytics") => {
    setMode(m);
    try {
      localStorage.setItem(MODE_KEY, m);
    } catch {
      // storage unavailable
    }
  };

  return (
    <>
      <div className="flex flex-wrap items-stretch gap-1.5">
        <WatchlistBar className="min-w-0 flex-1" />
        <div className="flex items-center gap-1 border border-border bg-card px-1.5 font-mono text-[10px]">
          {(
            [
              ["table", t("markets.wl.liveTable"), Table2],
              ["analytics", t("markets.wl.analytics"), BarChart3],
            ] as const
          ).map(([id, label, Icon]) => (
            <button
              key={id}
              type="button"
              onClick={() => choose(id)}
              className={cn(
                "inline-flex cursor-pointer items-center gap-1 border px-2 py-0.5 uppercase tracking-wider",
                mode === id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              <Icon className="h-3 w-3" />
              {label}
            </button>
          ))}
        </div>
      </div>
      {mode === "analytics" && wl.active ? (
        <WatchlistAnalytics list={wl.active} persisted={wl.persisted} onOpen={onOpen} isWatched={wl.has} onToggleWatch={wl.toggle} />
      ) : (
        children
      )}
    </>
  );
}
