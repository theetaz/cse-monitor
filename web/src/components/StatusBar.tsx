import type { HealthInfo, MarketOverview } from "@/lib/api";
import { fmtCompact } from "@/lib/format";

interface StatusBarProps {
  health?: HealthInfo;
  overview?: MarketOverview;
  sseConnected: boolean;
  activeDesk: string;
  selectedSymbol: string;
  tickerOn?: boolean;
  onToggleTicker?: () => void;
}

export function StatusBar({
  health,
  overview,
  sseConnected,
  activeDesk,
  selectedSymbol,
  tickerOn,
  onToggleTicker,
}: StatusBarProps) {
  return (
    <footer className="flex h-6 shrink-0 items-center justify-between gap-3 border-t border-border bg-card px-2.5 font-mono text-[10px] text-muted-foreground select-none overflow-x-auto">
      <div className="flex items-center gap-3 whitespace-nowrap">
        <span className="font-bold text-primary">v0.2.0</span>
        {onToggleTicker && (
          <button
            type="button"
            onClick={onToggleTicker}
            aria-pressed={tickerOn}
            title="Show or hide the scrolling ticker tape (Shift+T)"
            className="hover:text-foreground"
          >
            TAPE: <strong className={tickerOn ? "text-emerald-500" : "text-muted-foreground"}>{tickerOn ? "ON" : "OFF"}</strong>
          </button>
        )}
        <span>EXCHANGE: <strong className="text-foreground">CSE (XCOL)</strong></span>
        <span>DESK: <strong className="text-foreground uppercase">{activeDesk}</strong></span>
        <span>
          API:{" "}
          <strong className={health?.status === "ok" ? "text-emerald-500" : "text-rose-500"}>
            {health?.status === "ok" ? "ONLINE" : "CONNECTING"}
          </strong>
        </span>
        <span>
          DB:{" "}
          <strong className={health?.database === "postgres" ? "text-emerald-500" : "text-primary"}>
            {health?.database === "postgres"
              ? `POSTGRES (${fmtCompact(health.storedCandles ?? 0)} CANDLES)`
              : "MEMORY"}
          </strong>
        </span>
        <span>
          REDIS:{" "}
          <strong className={health?.redis === "connected" ? "text-emerald-500" : "text-muted-foreground"}>
            {health?.redis === "connected" ? "CONNECTED" : "OFF"}
          </strong>
        </span>
        <span>
          SSE:{" "}
          <strong className={sseConnected ? "text-emerald-500" : "text-muted-foreground"}>
            {sseConnected ? "CONNECTED" : "POLLING"}
          </strong>
        </span>
      </div>

      <div className="hidden md:flex items-center gap-3 whitespace-nowrap">
        <span>
          SYMBOLS: <strong className="text-foreground">{health?.stockCount ?? 0}</strong> · SECTORS:{" "}
          <strong className="text-foreground">{health?.sectorCount ?? 0}</strong>
        </span>
        <span>
          ACTIVE: <strong className="text-primary">{selectedSymbol}</strong>
        </span>
        <span>
          SESSION: <strong className="text-foreground">{(overview?.marketStatus || "SYNCING").toUpperCase()}</strong>
        </span>
      </div>
    </footer>
  );
}
