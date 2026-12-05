import type { HealthInfo, MarketOverview } from "@/lib/api";
import { fmtCompact } from "@/lib/format";
import { useT } from "@/lib/i18n";
import { DESKS, deskLabel } from "./DeskRail";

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
  const t = useT();
  const desk = DESKS.find((d) => d.id === activeDesk);
  return (
    <footer className="flex h-6 shrink-0 items-center justify-between gap-3 border-t border-border bg-card px-2.5 font-mono text-[10px] text-muted-foreground select-none overflow-x-auto">
      <div className="flex items-center gap-3 whitespace-nowrap">
        <span className="font-bold text-primary">v0.2.0</span>
        {onToggleTicker && (
          <button
            type="button"
            onClick={onToggleTicker}
            aria-pressed={tickerOn}
            title={t("shell.status.tapeTitle")}
            className="hover:text-foreground"
          >{t("shell.status.tape")}:{" "}<strong className={tickerOn ? "text-emerald-500" : "text-muted-foreground"}>{tickerOn ? t("shell.status.on") : t("shell.status.off")}</strong>
          </button>
        )}
        <span>{t("shell.status.exchange")}: <strong className="text-foreground">CSE (XCOL)</strong></span>
        <span>{t("shell.status.desk")}: <strong className="text-foreground uppercase">{desk ? deskLabel(desk.id) : activeDesk}</strong></span>
        <span>
          {t("shell.status.api")}:{" "}
          <strong className={health?.status === "ok" ? "text-emerald-500" : "text-rose-500"}>
            {health?.status === "ok" ? t("shell.status.online") : t("shell.status.connecting")}
          </strong>
        </span>
        <span>
          {t("shell.status.db")}:{" "}
          <strong className={health?.database === "postgres" ? "text-emerald-500" : "text-primary"}>
            {health?.database === "postgres"
              ? t("shell.status.postgres", { count: fmtCompact(health.storedCandles ?? 0) })
              : t("shell.status.memory")}
          </strong>
        </span>
        <span>
          {t("shell.status.redis")}:{" "}
          <strong className={health?.redis === "connected" ? "text-emerald-500" : "text-muted-foreground"}>
            {health?.redis === "connected" ? t("shell.status.connected") : t("shell.status.off")}
          </strong>
        </span>
        <span>
          {t("shell.status.sse")}:{" "}
          <strong className={sseConnected ? "text-emerald-500" : "text-muted-foreground"}>
            {sseConnected ? t("shell.status.connected") : t("shell.status.polling")}
          </strong>
        </span>
      </div>

      <div className="hidden md:flex items-center gap-3 whitespace-nowrap">
        <span>
          {t("shell.status.symbols")}: <strong className="text-foreground">{health?.stockCount ?? 0}</strong> · {t("shell.status.sectors")}:{" "}
          <strong className="text-foreground">{health?.sectorCount ?? 0}</strong>
        </span>
        <span>
          {t("shell.status.active")}: <strong className="text-primary">{selectedSymbol}</strong>
        </span>
        <span>
          {t("shell.status.session")}: <strong className="text-foreground">{overview?.marketStatus ? overview.marketStatus.toUpperCase() : t("shell.status.syncing")}</strong>
        </span>
      </div>
    </footer>
  );
}
