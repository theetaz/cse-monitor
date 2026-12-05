// Dashboard widgets (row U9). Each reuses an existing panel or API and
// handles its own loading, empty and error states.
import { lazy, Suspense, useMemo, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { MarketHeatmap } from "@/components/MarketHeatmap";
import { WirePanel } from "@/components/WirePanel";
import { MacroTickerStrip } from "@/components/macro/MacroTickerStrip";
import { SentimentGaugePanel } from "@/components/internals/SentimentGaugePanel";
import { NotificationRow, useMarkRead } from "@/components/alerts/NotificationBell";
import { Skeleton } from "@/components/ui/skeleton";
import { useWatchlist } from "@/hooks/useWatchlist";
import { api, type MarketOverview, type StockQuote } from "@/lib/api";
import { alertKeys, alertsApi } from "@/lib/api/alerts";
import { portfolioApi } from "@/lib/api/portfolio";
import { reportsApi } from "@/lib/api/reports";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import type { WidgetSpec } from "@/lib/workspace/state";
import { cn } from "@/lib/utils";
import { t, currentLocale } from "@/lib/i18n";

const TradingChart = lazy(() => import("@/components/TradingChart").then((m) => ({ default: m.TradingChart })));

export interface WidgetContext {
  stocks: StockQuote[];
  stocksLoading: boolean;
  overview?: MarketOverview;
  selectedSymbol: string;
  onSelectStock: (symbol: string) => void;
  /** Pixel height available to the widget body. */
  bodyHeight: number;
}

function Note({ children, tone = "muted" }: { children: ReactNode; tone?: "muted" | "error" }) {
  return <p className={cn("px-2.5 py-3 text-[11px]", tone === "error" ? "text-rose-500" : "text-muted-foreground")}>{children}</p>;
}

function Loading() {
  return (
    <div className="space-y-1.5 p-2">
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-5/6" />
      <Skeleton className="h-4 w-2/3" />
    </div>
  );
}

function errMsg(e: unknown) {
  return e instanceof Error ? e.message.replace(/^API \d+: /, "") : t("dashboard.w.reqFailed");
}

function QuoteRows({ rows, onSelect, value }: { rows: StockQuote[]; onSelect: (s: string) => void; value?: (s: StockQuote) => ReactNode }) {
  return (
    <table className="w-full font-mono text-[11px]">
      <tbody className="divide-y divide-border/50">
        {rows.map((s) => (
          <tr key={s.symbol} className="cursor-pointer hover:bg-accent/50" onClick={() => onSelect(s.symbol)}>
            <td className="px-2 py-1">
              <button type="button" className="text-left font-semibold text-foreground hover:text-primary focus-visible:text-primary focus-visible:outline-none" onClick={(e) => { e.stopPropagation(); onSelect(s.symbol); }}>
                {s.shortSymbol || s.symbol}
              </button>
            </td>
            <td className="px-2 py-1 text-right tabular">{fmtNum(s.price)}</td>
            <td className={cn("px-2 py-1 text-right tabular", deltaTone(s.pct))}>{fmtSign(s.pct)}%</td>
            {value && <td className="px-2 py-1 text-right tabular text-muted-foreground">{value(s)}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function IndicesWidget({ ctx }: { ctx: WidgetContext }) {
  const o = ctx.overview;
  if (!o) return <Loading />;
  const b = o.breadth;
  const cell = (label: string, value: ReactNode, sub?: ReactNode) => (
    <div className="flex min-w-[110px] flex-1 flex-col justify-center border-r border-border/60 px-2.5 last:border-r-0">
      <span className="font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">{label}</span>
      <span className="font-mono text-[13px] font-bold tabular">{value}</span>
      {sub && <span className="font-mono text-[10px] tabular">{sub}</span>}
    </div>
  );
  return (
    <div className="flex h-full items-stretch overflow-x-auto">
      {cell("ASPI", fmtNum(o.aspi.value), <span className={deltaTone(o.aspi.change)}>{fmtSign(o.aspi.change)} ({fmtSign(o.aspi.pct)}%)</span>)}
      {cell("S&P SL20", fmtNum(o.snp.value), <span className={deltaTone(o.snp.change)}>{fmtSign(o.snp.change)} ({fmtSign(o.snp.pct)}%)</span>)}
      {cell(t("common.turnover"), t("markets.wl.lkr", { turnover: fmtCompact(o.turnover) }), <span className="text-muted-foreground">{t("dashboard.w.trades", { n: fmtCompact(o.trades) })}</span>)}
      {cell(
        t("shell.breadth"),
        <span>
          <span className="text-emerald-500">{b.advancers}</span> / <span className="text-rose-500">{b.decliners}</span> /{" "}
          <span className="text-muted-foreground">{b.unchanged}</span>
        </span>,
        <span className="text-muted-foreground">{t("dashboard.w.udf")}</span>
      )}
      {cell(t("help.groups.Market"), o.isOpen ? t("dashboard.w.open") : t("shell.closed"), <span className="text-muted-foreground">{o.marketStatus}</span>)}
    </div>
  );
}

export function MoversWidget({ ctx, mode }: { ctx: WidgetContext; mode: string }) {
  const rows = useMemo(() => {
    const traded = ctx.stocks.filter((s) => s.turnover > 0 && s.price > 0);
    if (mode === "losers") return traded.filter((s) => s.pct < 0).sort((a, b) => a.pct - b.pct).slice(0, 25);
    if (mode === "active") return [...traded].sort((a, b) => b.turnover - a.turnover).slice(0, 25);
    return traded.filter((s) => s.pct > 0).sort((a, b) => b.pct - a.pct).slice(0, 25);
  }, [ctx.stocks, mode]);
  if (ctx.stocksLoading) return <Loading />;
  if (rows.length === 0) return <Note>{t(mode === "losers" ? "dashboard.w.noneLower" : mode === "active" ? "dashboard.w.noneTraded" : "dashboard.w.noneHigher")}</Note>;
  return <QuoteRows rows={rows} onSelect={ctx.onSelectStock} value={mode === "active" ? (s) => fmtCompact(s.turnover) : undefined} />;
}

export function WatchlistWidget({ ctx }: { ctx: WidgetContext }) {
  const wl = useWatchlist();
  const rows = useMemo(() => {
    const by = new Map(ctx.stocks.map((s) => [s.symbol, s]));
    return wl.symbols.map((sym) => by.get(sym)).filter((s): s is StockQuote => Boolean(s));
  }, [wl.symbols, ctx.stocks]);
  if (ctx.stocksLoading) return <Loading />;
  if (wl.symbols.length === 0) return <Note>{t("dashboard.w.wlEmpty")}</Note>;
  return <QuoteRows rows={rows} onSelect={ctx.onSelectStock} />;
}

export function PortfolioWidget() {
  const q = useQuery({ queryKey: ["portfolios"], queryFn: portfolioApi.list, staleTime: 60_000 });
  if (q.isLoading) return <Loading />;
  if (q.isError) return <Note tone="error">{t("dashboard.w.pfErr", { msg: errMsg(q.error) })}</Note>;
  const list = q.data?.portfolios ?? [];
  if (list.length === 0) return <Note>{t("dashboard.w.noPf")}</Note>;
  return (
    <table className="w-full font-mono text-[11px]">
      <thead>
        <tr className="text-[9.5px] uppercase tracking-wider text-muted-foreground">
          <th className="px-2 py-1 text-left font-normal">{t("common.portfolio")}</th>
          <th className="px-2 py-1 text-right font-normal">{t("common.value")}</th>
          <th className="px-2 py-1 text-right font-normal">{t("news.trend.day")}</th>
          <th className="px-2 py-1 text-right font-normal">{t("portfolio.col.unrealised")}</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-border/50">
        {list.map((p) => (
          <tr key={p.id}>
            <td className="truncate px-2 py-1 font-sans text-foreground">
              {p.name}
              <span className="ml-1 text-[9.5px] text-muted-foreground">{p.totals.openPositions} pos</span>
            </td>
            <td className="px-2 py-1 text-right tabular">{fmtCompact(p.totals.marketValue)}</td>
            <td className={cn("px-2 py-1 text-right tabular", deltaTone(p.totals.dayChange))}>{fmtSign(p.totals.dayChange, 0)}</td>
            <td className={cn("px-2 py-1 text-right tabular", deltaTone(p.totals.unrealised))}>
              {p.totals.unrealisedPct == null ? "n/a" : `${fmtSign(p.totals.unrealisedPct)}%`}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function MiniChartWidget({ ctx, symbol }: { ctx: WidgetContext; symbol?: string }) {
  const sym = symbol || ctx.selectedSymbol;
  return (
    <Suspense fallback={<Loading />}>
      <div className="h-full overflow-hidden p-1">
        <TradingChart symbol={sym} height={Math.max(120, ctx.bodyHeight - 60)} compact />
      </div>
    </Suspense>
  );
}

export function HeatmapWidget({ ctx }: { ctx: WidgetContext }) {
  if (ctx.stocksLoading) return <Loading />;
  return (
    <div className="h-full [&>*]:h-full">
      <MarketHeatmap stocks={ctx.stocks} onSelectStock={ctx.onSelectStock} />
    </div>
  );
}

export function MacroWidget() {
  return (
    <div className="flex h-full items-center [&>*]:h-full [&>*]:w-full [&>*]:border-b-0">
      <MacroTickerStrip />
    </div>
  );
}

export function SentimentWidget() {
  return <SentimentGaugePanel className="h-full border-0" />;
}

export function NotificationsWidget({ ctx }: { ctx: WidgetContext }) {
  const q = useQuery({
    queryKey: [...alertKeys.notifications, "widget"],
    queryFn: () => alertsApi.notifications({ limit: 20 }),
    refetchInterval: 120_000,
  });
  const markRead = useMarkRead();
  if (q.isLoading) return <Loading />;
  if (q.isError) return <Note tone="error">{t("dashboard.w.notifErr", { msg: errMsg(q.error) })}</Note>;
  const events = q.data?.events ?? [];
  if (events.length === 0) return <Note>{t("dashboard.w.noNotif")}</Note>;
  return (
    <ul className="divide-y divide-border/50">
      {events.map((ev) => (
        <NotificationRow
          key={ev.id}
          ev={ev}
          onOpen={(e) => {
            if (!e.readAt) markRead.mutate([e.id]);
            if (e.symbol) ctx.onSelectStock(e.symbol);
          }}
          onRead={(e) => markRead.mutate([e.id])}
        />
      ))}
    </ul>
  );
}

export function NewsWidget({ ctx }: { ctx: WidgetContext }) {
  const annc = useQuery({ queryKey: ["wire-announcements"], queryFn: api.wireAnnouncements, refetchInterval: 180_000 });
  const news = useQuery({ queryKey: ["wire-news"], queryFn: api.wireNews, refetchInterval: 300_000 });
  if (annc.isLoading && news.isLoading) return <Loading />;
  if (annc.isError && news.isError) return <Note tone="error">{t("dashboard.w.wireErr", { msg: errMsg(annc.error) })}</Note>;
  return (
    <div className="flex h-full flex-col [&>*]:min-h-0 [&>*]:flex-1 [&>*]:border-0">
      <WirePanel
        announcements={annc.data?.announcements ?? []}
        financials={annc.data?.financials ?? []}
        news={news.data?.news ?? []}
        stocks={ctx.stocks}
        onOpenProfile={ctx.onSelectStock}
      />
    </div>
  );
}

const EVENT_TONE: Record<string, string> = {
  xd: "text-amber-600 dark:text-amber-400",
  payment: "text-emerald-600 dark:text-emerald-400",
  agm: "text-sky-600 dark:text-sky-400",
  holiday: "text-rose-500",
};

export function EventsWidget({ ctx }: { ctx: WidgetContext }) {
  const q = useQuery({ queryKey: ["upcoming-events", 14], queryFn: () => reportsApi.upcoming(14), staleTime: 30 * 60_000 });
  if (q.isLoading) return <Loading />;
  if (q.isError) return <Note tone="error">{t("dashboard.w.eventsErr", { msg: errMsg(q.error) })}</Note>;
  const ev = q.data?.events ?? [];
  if (ev.length === 0) return <Note>{t("dashboard.w.noEvents")}</Note>;
  return (
    <ul className="divide-y divide-border/50 text-[11px]">
      {ev.map((e, i) => (
        <li key={`${e.date}-${e.kind}-${e.symbol ?? i}`} className="flex items-baseline gap-2 px-2 py-1">
          <span className="w-14 shrink-0 font-mono text-[10px] text-muted-foreground">
            {new Date(`${e.date}T00:00:00`).toLocaleDateString(currentLocale(), { day: "2-digit", month: "short" })}
          </span>
          {e.symbol ? (
            <button type="button" onClick={() => ctx.onSelectStock(e.symbol!)} className="w-12 shrink-0 text-left font-mono font-semibold hover:text-primary">
              {e.symbol}
            </button>
          ) : (
            <span className="w-12 shrink-0" />
          )}
          <span className={cn("min-w-0 truncate", EVENT_TONE[e.kind])}>{e.text}</span>
        </li>
      ))}
    </ul>
  );
}

/** Widgets that bring their own card header. */
export const SELF_FRAMED = new Set(["sentiment", "news", "heatmap"]);

export function renderWidget(w: WidgetSpec, ctx: WidgetContext): ReactNode {
  switch (w.type) {
    case "indices":
      return <IndicesWidget ctx={ctx} />;
    case "movers":
      return <MoversWidget ctx={ctx} mode={w.config.mode ?? "gainers"} />;
    case "watchlist":
      return <WatchlistWidget ctx={ctx} />;
    case "portfolio":
      return <PortfolioWidget />;
    case "minichart":
      return <MiniChartWidget ctx={ctx} symbol={w.config.symbol} />;
    case "heatmap":
      return <HeatmapWidget ctx={ctx} />;
    case "macro":
      return <MacroWidget />;
    case "sentiment":
      return <SentimentWidget />;
    case "notifications":
      return <NotificationsWidget ctx={ctx} />;
    case "news":
      return <NewsWidget ctx={ctx} />;
    case "events":
      return <EventsWidget ctx={ctx} />;
  }
}
