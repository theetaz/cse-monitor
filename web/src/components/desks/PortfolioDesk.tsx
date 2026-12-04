import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, BellRing, Briefcase, Database, Plus, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type StockQuote } from "@/lib/api";
import {
  ATradImportPanel,
  PaperTradingDeskPanel,
  PortfolioAIChatPanel,
  PortfolioHistoryChart,
} from "@/components/PortfolioAdvancedPanels";
import { deltaBg, deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface PortfolioDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

export function PortfolioDesk({ stocks, onInspectStock }: PortfolioDeskProps) {
  const queryClient = useQueryClient();

  const portfolioQuery = useQuery({
    queryKey: ["portfolio"],
    queryFn: api.portfolio,
    retry: false,
  });

  const alertsQuery = useQuery({
    queryKey: ["alerts"],
    queryFn: api.alerts,
    retry: false,
  });

  const addHoldingMut = useMutation({
    mutationFn: api.addHolding,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["portfolio"] }),
  });

  const delHoldingMut = useMutation({
    mutationFn: api.deleteHolding,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["portfolio"] }),
  });

  const addAlertMut = useMutation({
    mutationFn: api.addAlert,
    onSuccess: () => {
      setAlertWebhook("");
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
    },
  });

  const delAlertMut = useMutation({
    mutationFn: api.deleteAlert,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["alerts"] }),
  });

  const [portfolioTab, setPortfolioTab] = useState<"holdings" | "paper" | "atrad" | "ai">("holdings");
  const [symbol, setSymbol] = useState("JKH.N0000");
  const [shares, setShares] = useState("10000");
  const [avgCost, setAvgCost] = useState("18.20");
  const [note, setNote] = useState("");

  const [alertSym, setAlertSym] = useState("COMB.N0000");
  const [alertCond, setAlertCond] = useState<"above" | "below">("above");
  const [alertPrice, setAlertPrice] = useState("215.00");
  const [alertNote, setAlertNote] = useState("Breakout watch");
  const [alertWebhook, setAlertWebhook] = useState("");

  const stockMap = useMemo(() => {
    const m = new Map<string, StockQuote>();
    stocks.forEach((s) => {
      m.set(s.symbol.toUpperCase(), s);
      m.set(s.shortSymbol.toUpperCase(), s);
    });
    return m;
  }, [stocks]);

  const holdings = portfolioQuery.data?.holdings ?? [];
  const alerts = alertsQuery.data?.alerts ?? [];

  const rows = useMemo(() => {
    return holdings.map((h) => {
      const live = stockMap.get(h.symbol.toUpperCase());
      const ltp = live?.price ?? h.avgCost;
      const costBasis = h.shares * h.avgCost;
      const marketValue = h.shares * ltp;
      const pnl = marketValue - costBasis;
      const pnlPct = costBasis > 0 ? (pnl / costBasis) * 100 : 0;
      const dayPnl = h.shares * (live?.change ?? 0);
      return {
        ...h,
        name: live?.name || h.symbol,
        short: live?.shortSymbol || h.symbol.replace(/\.N0000$/, ""),
        ltp,
        costBasis,
        marketValue,
        pnl,
        pnlPct,
        dayPnl,
      };
    });
  }, [holdings, stockMap]);

  const totals = useMemo(() => {
    const totalCost = rows.reduce((a, r) => a + r.costBasis, 0);
    const totalVal = rows.reduce((a, r) => a + r.marketValue, 0);
    const totalPnl = totalVal - totalCost;
    const totalPnlPct = totalCost > 0 ? (totalPnl / totalCost) * 100 : 0;
    const totalDayPnl = rows.reduce((a, r) => a + r.dayPnl, 0);
    return { totalCost, totalVal, totalPnl, totalPnlPct, totalDayPnl };
  }, [rows]);

  const handleAddHolding = (e: React.FormEvent) => {
    e.preventDefault();
    const qty = Number(shares);
    const cost = Number(avgCost);
    if (!symbol.trim() || qty <= 0 || cost <= 0) return;
    addHoldingMut.mutate({ symbol: symbol.trim().toUpperCase(), shares: qty, avgCost: cost, note });
    setNote("");
  };

  const handleAddAlert = (e: React.FormEvent) => {
    e.preventDefault();
    const tp = Number(alertPrice);
    if (!alertSym.trim() || tp <= 0) return;
    addAlertMut.mutate({
      symbol: alertSym.trim().toUpperCase(),
      condition: alertCond,
      targetPrice: tp,
      note: alertNote,
      webhookUrl: alertWebhook.trim() || undefined,
    });
  };

  const portfolioSummaryText = useMemo(() => {
    if (rows.length === 0) return "No current real holdings recorded.";
    return rows
      .map(
        (r) =>
          `${r.symbol}: ${r.shares} shares @ avg LKR ${r.avgCost.toFixed(2)}, LTP LKR ${r.ltp.toFixed(2)}, MktVal LKR ${r.marketValue.toFixed(0)}, PnL ${r.pnlPct.toFixed(1)}%`
      )
      .join("\n");
  }, [rows]);

  return (
    <div className="flex flex-col gap-2.5">
      {/* Portfolio Desk Sub-Navigation */}
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1 font-mono text-[10.5px]">
          {(
            [
              { id: "holdings", label: "Holdings, 400D History & Alerts" },
              { id: "paper", label: "Paper Trading (CSE 1.12% Fees)" },
              { id: "atrad", label: "Import from ATrad" },
              { id: "ai", label: "Portfolio AI Chat" },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setPortfolioTab(t.id)}
              className={`border px-2.5 py-1 uppercase tracking-wider transition-colors cursor-pointer ${
                portfolioTab === t.id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-transparent text-muted-foreground hover:text-foreground"
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          Unlimited Portfolios · 400D TimescaleDB Valuation · Free
        </span>
      </div>

      {portfolioTab === "paper" && (
        <PaperTradingDeskPanel stocks={stocks} onInspectStock={onInspectStock} />
      )}

      {portfolioTab === "atrad" && <ATradImportPanel />}

      {portfolioTab === "ai" && (
        <PortfolioAIChatPanel
          summaryText={portfolioSummaryText}
          topSymbol={rows[0]?.symbol || "JKH.N0000"}
        />
      )}

      {portfolioTab === "holdings" && (
        <>
          {/* Portfolio Summary KPIs */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
        <Card className="p-3">
          <div className="font-mono text-[10px] uppercase text-muted-foreground">Portfolio Value</div>
          <div className="mt-1 tabular text-xl font-bold">LKR {fmtNum(totals.totalVal, 0)}</div>
          <div className="font-mono text-[10.5px] text-muted-foreground">
            Cost Basis LKR {fmtCompact(totals.totalCost)}
          </div>
        </Card>
        <Card className="p-3">
          <div className="font-mono text-[10px] uppercase text-muted-foreground">Unrealized P&amp;L</div>
          <div className={cn("mt-1 tabular text-xl font-bold", deltaTone(totals.totalPnl))}>
            LKR {fmtSign(totals.totalPnl, 0)}
          </div>
          <div className={cn("font-mono text-[10.5px] font-semibold", deltaTone(totals.totalPnlPct))}>
            {fmtSign(totals.totalPnlPct)}% total return
          </div>
        </Card>
        <Card className="p-3">
          <div className="font-mono text-[10px] uppercase text-muted-foreground">Today&apos;s Change</div>
          <div className={cn("mt-1 tabular text-xl font-bold", deltaTone(totals.totalDayPnl))}>
            LKR {fmtSign(totals.totalDayPnl, 0)}
          </div>
          <div className="font-mono text-[10.5px] text-muted-foreground">Marked to live CSE quotes</div>
        </Card>
        <Card className="p-3">
          <div className="flex items-center justify-between font-mono text-[10px] uppercase text-muted-foreground">
            <span>PostgreSQL Ledger</span>
            <Database className="h-3.5 w-3.5 text-emerald-500" />
          </div>
          <div className="mt-1 tabular text-xl font-bold">
            {rows.length} <span className="text-xs font-normal text-muted-foreground">positions</span>
          </div>
          <div className="font-mono text-[10.5px] text-muted-foreground">
            {alerts.filter((a) => !a.triggered).length} active / {alerts.filter((a) => a.triggered).length} triggered alerts
          </div>
        </Card>
      </div>

      {/* 400-Day Actual Portfolio Value History Chart */}
      <PortfolioHistoryChart account="real" />

      {/* Main Split: Holdings + Alerts */}
      <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[minmax(0,1fr)_350px]">
        <div className="flex flex-col gap-2.5">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="amber">PORTFOLIO · PG</Badge>
                <CardTitle>CSE Holdings &amp; Paper Ledger</CardTitle>
              </div>
              <span className="font-mono text-[10.5px] text-muted-foreground">
                Persisted in PostgreSQL · Click row to inspect
              </span>
            </CardHeader>

            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-xs">
                <thead>
                  <tr className="border-b border-border bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
                    <th className="px-3 py-2 text-left">Security</th>
                    <th className="px-3 py-2 text-right">Shares</th>
                    <th className="px-3 py-2 text-right">Avg Cost</th>
                    <th className="px-3 py-2 text-right">Live LKR</th>
                    <th className="px-3 py-2 text-right">Value</th>
                    <th className="px-3 py-2 text-right">P&amp;L</th>
                    <th className="px-2 py-2"></th>
                  </tr>
                </thead>
                <tbody>
                  {rows.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-8 text-center text-muted-foreground">
                        No holdings recorded yet. Add your first CSE position on the right.
                      </td>
                    </tr>
                  ) : (
                    rows.map((r) => (
                      <tr
                        key={r.id}
                        onClick={() => onInspectStock(r.symbol)}
                        className="border-b border-border/50 hover:bg-accent/60 cursor-pointer"
                      >
                        <td className="px-3 py-2">
                          <div className="font-mono font-bold text-amber-600 dark:text-amber-400">
                            {r.short}
                          </div>
                          <div className="max-w-[200px] truncate text-[10.5px] text-muted-foreground">
                            {r.name}
                          </div>
                        </td>
                        <td className="px-3 py-2 text-right tabular">{fmtNum(r.shares, 0)}</td>
                        <td className="px-3 py-2 text-right tabular">{fmtNum(r.avgCost)}</td>
                        <td className="px-3 py-2 text-right tabular font-semibold">{fmtNum(r.ltp)}</td>
                        <td className="px-3 py-2 text-right tabular font-medium">
                          {fmtNum(r.marketValue, 0)}
                        </td>
                        <td className="px-3 py-2 text-right">
                          <div className={cn("tabular font-semibold", deltaTone(r.pnl))}>
                            {fmtSign(r.pnl, 0)}
                          </div>
                          <span
                            className={cn(
                              "inline-block rounded border px-1 py-0.2 tabular text-[10px]",
                              deltaBg(r.pnlPct)
                            )}
                          >
                            {fmtSign(r.pnlPct)}%
                          </span>
                        </td>
                        <td className="px-2 py-2 text-right">
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              delHoldingMut.mutate(r.id);
                            }}
                            aria-label={`Remove ${r.short}`}
                            className="rounded p-1 text-muted-foreground hover:bg-rose-500/15 hover:text-rose-500 cursor-pointer"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </Card>

          {/* Server-Side Price Alerts List */}
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="sky">ALERTS · SSE</Badge>
                <CardTitle>PostgreSQL Price Alerts ({alerts.length})</CardTitle>
              </div>
              <span className="font-mono text-[10.5px] text-muted-foreground">
                Evaluated automatically by Go on every CSE sync
              </span>
            </CardHeader>
            <div className="divide-y divide-border/60">
              {alerts.length === 0 ? (
                <div className="p-4 text-xs text-muted-foreground">
                  No price alerts set. Create an alert on the right to monitor breakouts or dips automatically.
                </div>
              ) : (
                alerts.map((a) => {
                  const live = stockMap.get(a.symbol.toUpperCase());
                  return (
                    <div
                      key={a.id}
                      className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        {a.triggered ? (
                          <BellRing className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                        ) : (
                          <Bell className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                        )}
                        <button
                          type="button"
                          onClick={() => onInspectStock(a.symbol)}
                          className="font-mono font-bold text-amber-600 dark:text-amber-400 hover:underline cursor-pointer"
                        >
                          {a.symbol.replace(/\.N0000$/, "")}
                        </button>
                        <span className="font-mono text-[11px]">
                          {a.condition === "above" ? "≥" : "≤"} LKR {fmtNum(a.targetPrice)}
                        </span>
                        {a.note && (
                          <span className="truncate text-[11px] text-muted-foreground">
                            · {a.note}
                          </span>
                        )}
                        {a.webhookUrl && (
                          <span
                            className={cn(
                              "truncate font-mono text-[10px]",
                              a.webhookStatus?.startsWith("failed") ? "text-rose-500" : "text-muted-foreground"
                            )}
                            title={a.webhookUrl}
                          >
                            · webhook {a.webhookStatus || (a.triggered ? "pending" : "armed")}
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        {live && (
                          <span className="tabular text-[11px] text-muted-foreground">
                            Now {fmtNum(live.price)}
                          </span>
                        )}
                        <Badge variant={a.triggered ? "positive" : "outline"}>
                          {a.triggered ? "TRIGGERED" : "WATCHING"}
                        </Badge>
                        <button
                          type="button"
                          onClick={() => delAlertMut.mutate(a.id)}
                          className="rounded p-1 text-muted-foreground hover:bg-rose-500/15 hover:text-rose-500 cursor-pointer"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </Card>
        </div>

        {/* Right Forms: Add Holding & Add Alert */}
        <div className="flex flex-col gap-2.5">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Briefcase className="h-3.5 w-3.5 text-amber-500" />
                <CardTitle>Log CSE Holding</CardTitle>
              </div>
            </CardHeader>
            <form onSubmit={handleAddHolding} className="space-y-2.5 p-3">
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  CSE Ticker
                </label>
                <Input
                  value={symbol}
                  onChange={(e) => setSymbol(e.target.value)}
                  placeholder="JKH, COMB, HNB"
                  className="font-mono uppercase"
                />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Shares
                  </label>
                  <Input
                    type="number"
                    min="1"
                    value={shares}
                    onChange={(e) => setShares(e.target.value)}
                    className="font-mono"
                  />
                </div>
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Avg Cost (LKR)
                  </label>
                  <Input
                    type="number"
                    step="0.01"
                    min="0.01"
                    value={avgCost}
                    onChange={(e) => setAvgCost(e.target.value)}
                    className="font-mono"
                  />
                </div>
              </div>
              <Input
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Optional note (e.g. Long-term dividend)"
              />
              <Button type="submit" variant="default" className="w-full" disabled={addHoldingMut.isPending}>
                <Plus className="h-3.5 w-3.5" /> Save to PostgreSQL
              </Button>
            </form>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Bell className="h-3.5 w-3.5 text-sky-500" />
                <CardTitle>Create Price Alert</CardTitle>
              </div>
            </CardHeader>
            <form onSubmit={handleAddAlert} className="space-y-2.5 p-3">
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Ticker
                  </label>
                  <Input
                    value={alertSym}
                    onChange={(e) => setAlertSym(e.target.value)}
                    className="font-mono uppercase"
                  />
                </div>
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Condition
                  </label>
                  <select
                    value={alertCond}
                    onChange={(e) => setAlertCond(e.target.value as "above" | "below")}
                    className="h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground"
                  >
                    <option value="above">Price ≥ Target</option>
                    <option value="below">Price ≤ Target</option>
                  </select>
                </div>
              </div>
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  Target Price (LKR)
                </label>
                <Input
                  type="number"
                  step="0.01"
                  value={alertPrice}
                  onChange={(e) => setAlertPrice(e.target.value)}
                  className="font-mono"
                />
              </div>
              <Input
                value={alertNote}
                onChange={(e) => setAlertNote(e.target.value)}
                placeholder="Alert note..."
              />
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  Webhook URL (optional)
                </label>
                <Input
                  type="url"
                  inputMode="url"
                  value={alertWebhook}
                  onChange={(e) => setAlertWebhook(e.target.value)}
                  placeholder="https://discord.com/api/webhooks/…"
                  className="font-mono text-[11px]"
                />
                <p className="mt-1 font-mono text-[10px] text-muted-foreground">
                  HTTPS only. Slack, Discord and generic JSON receivers are supported.
                </p>
              </div>
              {addAlertMut.isError && (
                <p className="font-mono text-[10px] text-rose-500">{(addAlertMut.error as Error).message}</p>
              )}
              <Button type="submit" variant="agent" className="w-full" disabled={addAlertMut.isPending}>
                <Bell className="h-3.5 w-3.5" /> Add Alert
              </Button>
            </form>
          </Card>
        </div>
      </div>
        </>
      )}
    </div>
  );
}
