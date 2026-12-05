import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Braces, CircleHelp, Database, ExternalLink, LayoutTemplate, LogIn, LogOut, Moon, MoreVertical, Radio, Search, Sun } from "lucide-react";
import { NotificationBell } from "@/components/alerts/NotificationBell";
import { LayoutMenu } from "@/components/workspace/LayoutMenu";
import { openHelp } from "@/lib/help";
import { Button } from "@/components/ui/button";
import { deltaTone, fmtCompact, fmtDate, fmtNum, fmtSign, lkrSymbol } from "@/lib/format";
import { useT } from "@/lib/i18n";
import { richT } from "@/lib/i18n/rich";
import { LanguageSettings, LanguageSwitcher } from "@/components/i18n/LanguageSwitcher";
import { Popover } from "@/components/watchlist/Popover";
import { useWorkspace } from "@/hooks/useWorkspace";
import { api, type HealthInfo, type MarketOverview } from "@/lib/api";
import { ensureSession } from "@/lib/session";
import type { Theme } from "@/hooks/useTheme";
import { cn } from "@/lib/utils";
import { DESKS, deskLabel, type DeskId } from "./DeskRail";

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
  onPopOutDesk?: () => void;
  onSelectASPI: () => void;
}

function useColomboClock() {
  const [clock, setClock] = useState("");
  useEffect(() => {
    const update = () => {
      const now = new Date();
      setClock(
        fmtDate(now, {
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
  onPopOutDesk,
  onSelectASPI,
}: TopBarProps) {
  const t = useT();
  const qc = useQueryClient();
  const istClock = useColomboClock();
  const [authHint, setAuthHint] = useState(false);

  const authQuery = useQuery({
    queryKey: ["auth-me"],
    queryFn: api.authMe,
    staleTime: 5 * 60_000,
    retry: false,
  });

  const logoutMut = useMutation({
    mutationFn: api.logout,
    // Signing out drops the session; start a fresh guest session and reload
    // every per-user query (watchlist, holdings, alerts, paper account).
    onSuccess: () => ensureSession().finally(() => qc.invalidateQueries()),
  });
  const breadth = overview?.breadth;
  const advW = breadth && breadth.total > 0 ? (breadth.advancers / breadth.total) * 100 : 50;
  const decW = breadth && breadth.total > 0 ? (breadth.decliners / breadth.total) * 100 : 50;

  return (
    <header className="shrink-0 select-none border-b border-border bg-card">
      {/* Row 1: Native Desktop Title / Menu Bar */}
      <div className="flex h-8 items-center gap-2 border-b border-border bg-background px-2.5">
        <div className="flex items-center gap-2 shrink-0">
          <span className="font-mono text-[11px] font-bold tracking-wider text-primary">
            {t("shell.brand")}
          </span>
          <span className="hidden md:inline text-border">|</span>
          <span className="hidden md:inline font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
            {t("shell.tagline")}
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
            <span className="max-sm:sr-only">{overview?.isOpen ? t("shell.live") : t("shell.closed")}</span>
          </span>
        </div>

        {/* Inline Terminal Command Input Trigger */}
        <button
          type="button"
          onClick={onOpenCommand}
          data-tour="search"
          className="ml-1 flex h-6 min-w-7 flex-1 max-w-md items-center justify-between gap-2 rounded-[2px] border border-input bg-secondary/70 px-2 text-left font-mono text-[11px] text-muted-foreground hover:border-primary/60 hover:text-foreground cursor-pointer"
        >
          <span className="flex items-center gap-1.5 truncate">
            <Search className="h-3 w-3 text-primary shrink-0" />
            <span className="truncate">{t("shell.searchPlaceholder")}</span>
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
                ? t("shell.dbCandles", { count: fmtNum(health.storedCandles ?? 0, 0) })
                : t("shell.dbStatus")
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
            {compact ? t("shell.dense") : t("shell.standard")}
          </Button>
          <Button
            variant="agent"
            size="xs"
            onClick={onOpenContext}
            data-tour="context"
            className="h-5 rounded-[2px] font-mono text-[10px] uppercase"
            title={t("shell.contextTitle")}
          >
            <Braces className="h-2.5 w-2.5" />
            <span className="hidden sm:inline">{t("shell.context")}</span>
          </Button>
          {onPopOutDesk && (
            <Button
              variant="outline"
              size="xs"
              onClick={onPopOutDesk}
              className="hidden md:inline-flex h-5 rounded-[2px] font-mono text-[10px] uppercase text-sky-600 dark:text-sky-400"
              title={t("shell.popOutTitle")}
            >
              <ExternalLink className="h-2.5 w-2.5" />
              <span className="hidden xl:inline">{t("shell.popOut")}</span>
            </Button>
          )}
          {/* On phones the layout, language, help, theme and account controls move into the
              overflow menu so the bar fits 360px in every language. */}
          <LayoutMenu triggerClassName="max-sm:hidden" />
          <div className="max-sm:hidden">
            <LanguageSwitcher />
          </div>
          <NotificationBell onOpenAlerts={() => onSelectDesk("alerts")} />
          <Button
            variant="outline"
            size="xs"
            onClick={() => openHelp()}
            className="h-5 w-6 p-0 rounded-[2px] max-sm:hidden"
            aria-label={t("shell.help")}
            title={t("shell.helpTitle")}
            data-tour="help"
          >
            <CircleHelp className="h-3 w-3" />
          </Button>
          <Button
            variant="outline"
            size="xs"
            onClick={onToggleTheme}
            className="h-5 w-6 p-0 rounded-[2px] max-sm:hidden"
            aria-label={t("shell.toggleTheme")}
            title={t("shell.switchTheme", { theme: theme === "dark" ? t("shell.themeDaylight") : t("shell.themeObsidian") })}
          >
            {theme === "dark" ? <Sun className="h-3 w-3" /> : <Moon className="h-3 w-3" />}
          </Button>

          {/* Optional Google OAuth Account Control (fixed min-w prevents CLS) */}
          <div className="relative min-w-[72px] text-right max-sm:hidden">
            {authQuery.data?.authenticated && authQuery.data.user ? (
              <div className="inline-flex h-5 items-center gap-1 rounded-[2px] border border-border bg-secondary px-1.5 font-mono text-[10px]">
                {authQuery.data.user.avatarUrl && (
                  <img
                    src={authQuery.data.user.avatarUrl}
                    alt={authQuery.data.user.name}
                    className="h-3.5 w-3.5 rounded-full"
                  />
                )}
                <span className="hidden max-w-[68px] truncate sm:inline">
                  {authQuery.data.user.name.split(" ")[0]}
                </span>
                <button
                  type="button"
                  onClick={() => logoutMut.mutate()}
                  title={t("shell.signOut")}
                  className="text-muted-foreground hover:text-rose-500 cursor-pointer"
                >
                  <LogOut className="h-2.5 w-2.5" />
                </button>
              </div>
            ) : authQuery.data?.googleEnabled ? (
              <a
                href="/api/v1/auth/google/login"
                className="inline-flex h-5 items-center gap-1 rounded-[2px] border border-amber-500/40 bg-amber-500/12 px-1.5 font-mono text-[10px] font-semibold text-amber-600 hover:bg-amber-500/20 dark:text-amber-400"
              >
                <LogIn className="h-2.5 w-2.5" />
                <span>{t("shell.signIn")}</span>
              </a>
            ) : (
              <button
                type="button"
                onClick={() => setAuthHint((v) => !v)}
                className="inline-flex h-5 items-center gap-1 rounded-[2px] border border-border bg-secondary/70 px-1.5 font-mono text-[10px] text-muted-foreground hover:text-foreground cursor-pointer"
                title={t("shell.guestTitle")}
              >
                <LogIn className="h-2.5 w-2.5" />
                <span>{t("shell.guest")}</span>
              </button>
            )}
            {authHint && !authQuery.data?.googleEnabled && (
              <div className="terminal-modal absolute right-0 top-full z-50 mt-1 w-64 border border-border bg-card p-2.5 text-left font-mono text-[10px] shadow-xl">
                <div className="font-semibold text-amber-500">{t("shell.oauthReady")}</div>
                <p className="mt-1 text-muted-foreground">
                  {richT("shell.oauthHint", {
                    id: <code className="text-foreground">GOOGLE_CLIENT_ID</code>,
                    secret: <code className="text-foreground">GOOGLE_CLIENT_SECRET</code>,
                    env: <code className="text-foreground">.env</code>,
                  })}
                </p>
              </div>
            )}
          </div>
          <OverflowMenu
            theme={theme}
            onToggleTheme={onToggleTheme}
            auth={authQuery.data}
            onSignOut={() => logoutMut.mutate()}
          />
        </div>
      </div>

      {/* Row 2: Fincept-Style Horizontal Desk Tab Strip (Solid Orange Active Tab) */}
      <nav
        aria-label={t("shell.desksNav")}
        data-tour="desks"
        className="flex items-stretch overflow-x-auto border-b border-border bg-card"
      >
        {DESKS.map((d) => {
          const isActive = activeDesk === d.id;
          return (
            <button
              key={d.id}
              type="button"
              title={`${deskLabel(d.id)} (${d.code})`}
              onClick={() => onSelectDesk(d.id)}
              className={cn(
                "px-3.5 py-1.5 font-mono text-[11px] font-bold uppercase tracking-wider whitespace-nowrap border-r border-border transition-colors cursor-pointer",
                isActive
                  ? "bg-primary text-primary-foreground"
                  : "text-muted-foreground hover:bg-accent hover:text-foreground"
              )}
            >
              {deskLabel(d.id)}
            </button>
          );
        })}
        <div className="ml-auto hidden xl:flex items-center gap-2 px-3 font-mono text-[10px] text-muted-foreground">
          {sseConnected && (
            <span className="inline-flex items-center gap-1 text-emerald-500">
              <Radio className="h-3 w-3" /> {t("shell.stream")}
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
          <span className="text-[10px] text-muted-foreground">{t("shell.turnoverShort")}</span>
          <span className="tabular font-bold">{lkrSymbol()} {fmtCompact(overview?.turnover)}</span>
          <span className="text-[10px] text-muted-foreground">
            ({fmtCompact(overview?.trades)} {t("shell.tradesShort")})
          </span>
        </div>

        <div className="inline-flex items-center gap-1.5 border-r border-border pr-3 whitespace-nowrap">
          <span className="text-[10px] text-muted-foreground">{t("shell.breadth")}</span>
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
          {overview?.fxUsd && (
            <span
              className={
                overview.fxUsd.official
                  ? "text-[10px] text-cyan-600 dark:text-cyan-400"
                  : "text-[10px] text-muted-foreground"
              }
              title={`${overview.fxUsd.source} · ${overview.fxUsd.date}`}
            >
              {overview.fxUsd.official ? t("shell.official") : t("shell.thirdParty")}
            </span>
          )}
        </div>
      </div>
    </header>
  );
}

/** Phone-only menu for the controls that do not fit in the top bar below 640px. */
function OverflowMenu({
  theme,
  onToggleTheme,
  auth,
  onSignOut,
}: {
  theme: Theme;
  onToggleTheme: () => void;
  auth?: Awaited<ReturnType<typeof api.authMe>>;
  onSignOut: () => void;
}) {
  const t = useT();
  const ws = useWorkspace();
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  const item =
    "flex w-full items-center gap-2 px-2.5 py-2 text-left text-[12px] text-foreground hover:bg-accent cursor-pointer";
  return (
    <div className="relative sm:hidden">
      <Button
        variant="outline"
        size="xs"
        onClick={() => setOpen((v) => !v)}
        className="h-5 w-6 p-0 rounded-[2px]"
        aria-label={t("shell.more")}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={t("shell.more")}
        data-tour="more"
      >
        <MoreVertical className="h-3 w-3" />
      </Button>
      <Popover open={open} onClose={close} className="w-[min(18rem,calc(100vw-1rem))] max-h-[80vh] overflow-y-auto py-1">
        <div className="px-2.5 pb-1 pt-0.5 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">
          {t("shell.language.title")}
        </div>
        <LanguageSettings />
        <div className="my-1 border-t border-border" />
        <button
          type="button"
          className={item}
          onClick={() => {
            close();
            ws.setUi({ layoutMenuOpen: true });
          }}
        >
          <LayoutTemplate className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          {t("shell.lay.layouts")}
        </button>
        <button
          type="button"
          className={item}
          onClick={() => {
            close();
            openHelp();
          }}
        >
          <CircleHelp className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          {t("shell.help")}
        </button>
        <button type="button" className={item} onClick={onToggleTheme}>
          {theme === "dark" ? (
            <Sun className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          ) : (
            <Moon className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          )}
          {t("shell.switchTheme", { theme: theme === "dark" ? t("shell.themeDaylight") : t("shell.themeObsidian") })}
        </button>
        <div className="my-1 border-t border-border" />
        {auth?.authenticated && auth.user ? (
          <button
            type="button"
            className={item}
            onClick={() => {
              close();
              onSignOut();
            }}
          >
            <LogOut className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <span className="truncate">
              {t("shell.signOut")} · {auth.user.name.split(" ")[0]}
            </span>
          </button>
        ) : auth?.googleEnabled ? (
          <a href="/api/v1/auth/google/login" className={item}>
            <LogIn className="h-3.5 w-3.5 shrink-0 text-amber-500" />
            {t("shell.signIn")}
          </a>
        ) : (
          <div className="flex items-start gap-2 px-2.5 py-2 text-[11px] text-muted-foreground">
            <LogIn className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>
              <span className="font-semibold text-foreground">{t("shell.guest")}</span> · {t("shell.guestTitle")}
            </span>
          </div>
        )}
      </Popover>
    </div>
  );
}
