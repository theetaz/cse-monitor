import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Clock, RotateCcw, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { api, type StockQuote } from "@/lib/api";
import { analyticsApi, type PaperOrder, type PaperOrderInput } from "@/lib/api/analytics";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t, tDynamic, currentLocale } from "@/lib/i18n";

interface PaperTradingPanelProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

const label = "mb-1 block font-mono text-[10px] uppercase text-muted-foreground";
const selectCls =
  "h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus:ring-1 focus:ring-ring";

/** CSE per-side fees on consideration (same schedule as the backend). */
function cseFees(gross: number): number {
  if (gross <= 0) return 0;
  const t1 = Math.min(gross, 100_000_000);
  const t2 = Math.max(0, gross - 100_000_000);
  return Math.round((t1 * 0.0112 + t2 * 0.006125) * 100) / 100;
}

const STATUS_TONE: Record<PaperOrder["status"], string> = {
  pending: "text-amber-500",
  filled: "text-emerald-500",
  cancelled: "text-muted-foreground",
  expired: "text-muted-foreground",
  rejected: "text-rose-500",
};

function colombo(ts: string): string {
  return new Date(ts).toLocaleString(currentLocale(), { timeZone: "Asia/Colombo", day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });
}

export function PaperTradingPanel({ stocks, onInspectStock }: PaperTradingPanelProps) {
  const qc = useQueryClient();
  const [symbol, setSymbol] = useState("JKH.N0000");
  const [side, setSide] = useState<"BUY" | "SELL">("BUY");
  const [type, setType] = useState<"market" | "limit">("limit");
  const [shares, setShares] = useState("100");
  const [limit, setLimit] = useState("");
  const [validity, setValidity] = useState<"day" | "gtc">("day");
  const [note, setNote] = useState("");
  const [msg, setMsg] = useState<{ tone: "ok" | "err" | "info"; text: string } | null>(null);
  const [confirmReset, setConfirmReset] = useState(false);

  const summary = useQuery({
    queryKey: ["paper-summary"],
    queryFn: analyticsApi.paperSummary,
    staleTime: 10_000,
    refetchInterval: (q) => (q.state.data?.rules.marketOpen ? 30_000 : 120_000),
  });
  const orders = useQuery({ queryKey: ["paper-orders"], queryFn: analyticsApi.paperOrders, staleTime: 10_000, refetchInterval: 60_000 });
  const history = useQuery({ queryKey: ["portfolio-history", "paper"], queryFn: () => api.portfolioHistory("paper", 400), staleTime: 60_000 });

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["paper-summary"] });
    qc.invalidateQueries({ queryKey: ["paper-orders"] });
    qc.invalidateQueries({ queryKey: ["portfolio-history", "paper"] });
  };

  const place = useMutation({
    mutationFn: (o: PaperOrderInput) => analyticsApi.placePaperOrder(o),
    onSuccess: (r) => {
      const o = r.order;
      setMsg(
        o.status === "filled"
          ? { tone: "ok", text: t("portfolio.pp.filled", { side: o.side, shares: fmtNum(o.shares, 0), symbol: o.symbol, fillPrice: fmtNum(o.fillPrice, 2), feesLkr: fmtNum(o.feesLkr, 2) }) }
          : o.status === "rejected"
            ? { tone: "err", text: t("portfolio.pp.rejected", { reason: o.reason }) }
            : { tone: "info", text: t("portfolio.pp.pending", { id: o.id, reason: o.reason || t("portfolio.pp.waitingPrice") }) }
      );
      setNote("");
      refresh();
    },
    onError: (e) => setMsg({ tone: "err", text: (e as Error).message }),
  });
  const cancel = useMutation({ mutationFn: (id: number) => analyticsApi.cancelPaperOrder(id), onSettled: refresh });
  const reset = useMutation({
    mutationFn: () => analyticsApi.resetPaper(1_000_000),
    onSuccess: () => {
      setConfirmReset(false);
      setMsg({ tone: "info", text: t("portfolio.pp.reset") });
      refresh();
    },
  });

  const s = summary.data;
  const rules = s?.rules ?? orders.data?.rules;
  const quote = useMemo(() => {
    const sym = symbol.trim().toUpperCase();
    return stocks.find((q) => q.symbol === sym || q.symbol === `${sym}.N0000` || q.shortSymbol === sym);
  }, [stocks, symbol]);
  const ref = quote ? quote.prevClose || quote.price : 0;
  const band = rules?.bandPct ?? 10;
  const lo = ref ? Math.round(ref * (1 - band / 100) * 100) / 100 : null;
  const hi = ref ? Math.round(ref * (1 + band / 100) * 100) / 100 : null;
  const px = type === "limit" ? Number(limit) || 0 : quote?.price ?? 0;
  const qty = Math.floor(Number(shares) || 0);
  const gross = qty * px;
  const fees = cseFees(gross);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setMsg(null);
    place.mutate({
      symbol: quote?.symbol ?? symbol.trim().toUpperCase(),
      side,
      type,
      shares: Number(shares),
      limitPrice: type === "limit" ? Number(limit) : undefined,
      validity: type === "market" ? "day" : validity,
      note: note.trim() || undefined,
    });
  };

  const pending = s?.pendingOrders ?? [];
  const recent = (orders.data?.orders ?? []).filter((o) => o.status !== "pending").slice(0, 30);

  if (summary.isError) {
    return <Card className="p-3 font-mono text-xs text-rose-500">{(summary.error as Error).message}</Card>;
  }

  return (
    <div className="flex flex-col gap-2.5">
      {/* Market state */}
      <div
        className={cn(
          "flex flex-wrap items-center gap-2 border px-2.5 py-1.5 font-mono text-[10.5px]",
          rules?.marketOpen ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400" : "border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400"
        )}
      >
        <Clock className="h-3 w-3" />
        {rules ? (
          rules.marketOpen ? (
            <span>{t("portfolio.pp.open")}</span>
          ) : (
            <span>{t("portfolio.pp.closed", { colombo: colombo(rules.nextOpen) })}</span>
          )
        ) : (
          <span>{t("portfolio.pp.loadingState")}</span>
        )}
        <span className="ml-auto text-muted-foreground">{rules?.sessionNote}</span>
      </div>

      {/* KPIs */}
      {summary.isLoading || !s ? (
        <Skeleton className="h-16 w-full" />
      ) : (
        <div className="grid grid-cols-2 gap-2 font-mono md:grid-cols-3 xl:grid-cols-6">
          {[
            [t("portfolio.pp.totalValue"), `LKR ${fmtCompact(s.totalValue)}`, t("portfolio.pp.sinceStart", { fmtSign: fmtSign(s.totalRetPct) }), deltaTone(s.totalRetPct)],
            [t("portfolio.lg.cash"), `LKR ${fmtCompact(s.account.cashLkr)}`, t("portfolio.pp.held", { reservedCash: fmtCompact(s.reservedCash) }), ""],
            [t("portfolio.pp.positions"), `LKR ${fmtCompact(s.equityValue)}`, `${s.positions.length} open`, ""],
            [t("portfolio.col.unrealised"), `LKR ${fmtCompact(s.unrealizedPnl)}`, t("portfolio.pp.atLast"), deltaTone(s.unrealizedPnl)],
            [t("portfolio.st.realised"), `LKR ${fmtCompact(s.realizedPnl)}`, t("portfolio.pp.afterFees"), deltaTone(s.realizedPnl)],
            [t("quant.dca.feesPaid"), `LKR ${fmtNum(s.totalFees, 0)}`, t("portfolio.pp.feeSchedule", { feeRatePct: s.feeRatePct }), ""],
          ].map(([k, v, sub, tone]) => (
            <Card key={k} className="p-2.5">
              <div className="text-[9.5px] uppercase text-muted-foreground">{k}</div>
              <div className={cn("mt-0.5 text-sm font-bold tabular", tone)}>{v}</div>
              <div className="text-[9.5px] text-muted-foreground">{sub}</div>
            </Card>
          ))}
        </div>
      )}

      <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex min-w-0 flex-col gap-2.5">
          <Card>
            <CardHeader>
              <CardTitle>{t("portfolio.pp.pendingTitle", { pendingCount: pending.length })}</CardTitle>
              <span className="font-mono text-[10px] text-muted-foreground">{t("portfolio.pp.checked")}</span>
            </CardHeader>
            {pending.length === 0 ? (
              <div className="p-3 font-mono text-[11px] text-muted-foreground">{t("portfolio.pp.noResting")}</div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full font-mono text-[10.5px] tabular">
                  <thead className="text-[9.5px] uppercase text-muted-foreground">
                    <tr className="border-b border-border">
                      <th className="px-2 py-1 text-left">#</th>
                      <th className="px-2 py-1 text-left">{t("common.symbol")}</th>
                      <th className="px-2 py-1 text-left">{t("backtest.col.side")}</th>
                      <th className="px-2 py-1 text-right">{t("investors.col.shares")}</th>
                      <th className="px-2 py-1 text-right">{t("portfolio.pp.limit")}</th>
                      <th className="px-2 py-1 text-left">{t("portfolio.pp.valid")}</th>
                      <th className="px-2 py-1 text-left">{t("portfolio.pp.waitingBecause")}</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border/40">
                    {pending.map((o) => (
                      <tr key={o.id}>
                        <td className="px-2 py-1 text-muted-foreground">{o.id}</td>
                        <td className="px-2 py-1">
                          <button type="button" onClick={() => onInspectStock(o.symbol)} className="cursor-pointer font-semibold hover:text-amber-500">
                            {o.symbol.split(".")[0]}
                          </button>
                        </td>
                        <td className={cn("px-2 py-1 font-semibold", o.side === "BUY" ? "text-emerald-500" : "text-rose-500")}>{o.side === "BUY" ? t("common.buy") : t("common.sell")}</td>
                        <td className="px-2 py-1 text-right">{fmtNum(o.shares, 0)}</td>
                        <td className="px-2 py-1 text-right">{o.limitPrice === null ? t("portfolio.pp.market") : fmtNum(o.limitPrice, 2)}</td>
                        <td className="whitespace-nowrap px-2 py-1 text-muted-foreground">{t("portfolio.pp.until", { validity: o.validity === "gtc" ? "GTC" : t("portfolio.pp.day"), until: colombo(o.expiresAt) })}</td>
                        <td className="max-w-[280px] truncate px-2 py-1 text-muted-foreground" title={o.reason}>
                          {o.reason || "—"}
                        </td>
                        <td className="px-2 py-1">
                          <button
                            type="button"
                            title={t("portfolio.pp.cancelOrder")}
                            disabled={cancel.isPending}
                            onClick={() => cancel.mutate(o.id)}
                            className="cursor-pointer text-muted-foreground hover:text-rose-500"
                          >
                            <X className="h-3 w-3" />
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t("portfolio.pp.openPositions", { count: s?.positions.length ?? 0 })}</CardTitle>
            </CardHeader>
            {!s || s.positions.length === 0 ? (
              <div className="p-3 font-mono text-[11px] text-muted-foreground">{t("portfolio.pp.noPositions")}</div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full font-mono text-[10.5px] tabular">
                  <thead className="text-[9.5px] uppercase text-muted-foreground">
                    <tr className="border-b border-border">
                      <th className="px-2 py-1 text-left">{t("common.symbol")}</th>
                      <th className="px-2 py-1 text-right">{t("investors.col.shares")}</th>
                      <th className="px-2 py-1 text-right">{t("quant.dca.avgCostCol")}</th>
                      <th className="px-2 py-1 text-right">{t("portfolio.col.last")}</th>
                      <th className="px-2 py-1 text-right">{t("common.value")}</th>
                      <th className="px-2 py-1 text-right">{t("portfolio.col.unrealised")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border/40">
                    {s.positions.map((p) => (
                      <tr key={p.symbol}>
                        <td className="px-2 py-1">
                          <button type="button" onClick={() => onInspectStock(p.symbol)} className="cursor-pointer font-semibold hover:text-amber-500">
                            {p.symbol.split(".")[0]}
                          </button>
                          <span className="ml-1 text-muted-foreground">{p.name}</span>
                        </td>
                        <td className="px-2 py-1 text-right">{fmtNum(p.shares, 0)}</td>
                        <td className="px-2 py-1 text-right">{fmtNum(p.avgCost, 2)}</td>
                        <td className="px-2 py-1 text-right">{fmtNum(p.lastPrice, 2)}</td>
                        <td className="px-2 py-1 text-right">{fmtNum(p.marketValue, 0)}</td>
                        <td className={cn("px-2 py-1 text-right", deltaTone(p.unrealizedPnl))}>
                          {fmtNum(p.unrealizedPnl, 0)} ({fmtSign(p.unrealizedPct)}%)
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card className="flex-1">
            <CardHeader>
              <CardTitle>{t("portfolio.pp.accountValue")}</CardTitle>
            </CardHeader>
            <div className="h-[200px] w-full px-2 py-1">
              {history.data && history.data.series.length > 1 ? (
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={history.data.series} margin={{ top: 6, right: 10, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="currentColor" className="text-border" opacity={0.5} />
                    <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                    <YAxis tick={{ fontSize: 10 }} width={54} tickFormatter={(v) => fmtCompact(v)} domain={["auto", "auto"]} />
                    <Tooltip contentStyle={{ fontSize: 11, fontFamily: "monospace" }} formatter={(v) => (typeof v === "number" ? `LKR ${fmtNum(v, 0)}` : String(v))} />
                    <Area type="monotone" dataKey="totalValue" name="Total" stroke="#f59e0b" fill="#f59e0b" fillOpacity={0.15} isAnimationActive={false} />
                  </AreaChart>
                </ResponsiveContainer>
              ) : (
                <div className="p-2 font-mono text-[11px] text-muted-foreground">{t("portfolio.pp.historyStarts")}</div>
              )}
            </div>
          </Card>
        </div>

        <div className="flex min-w-0 flex-col gap-2.5">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="amber">{t("portfolio.pp.ticket")}</Badge>
                <CardTitle>{t("portfolio.pp.newOrder")}</CardTitle>
              </div>
            </CardHeader>
            <form onSubmit={submit} className="grid grid-cols-2 gap-2 p-2.5">
              <div className="col-span-2">
                <label className={label}>{t("common.symbol")}</label>
                <Input list="pf-stocks" value={symbol} onChange={(e) => setSymbol(e.target.value)} className="font-mono uppercase" />
                <div className="mt-0.5 font-mono text-[9.5px] text-muted-foreground">
                  {quote
                    ? t("portfolio.pp.quote", { price: fmtNum(quote.price, 2), prevClose: fmtNum(quote.prevClose, 2), low: fmtNum(quote.low, 2), high: fmtNum(quote.high, 2), volume: fmtCompact(quote.volume) })
                    : t("portfolio.pp.unknown")}
                </div>
              </div>
              <div>
                <label className={label}>{t("backtest.col.side")}</label>
                <div className="grid grid-cols-2 gap-1">
                  {(["BUY", "SELL"] as const).map((x) => (
                    <button
                      key={x}
                      type="button"
                      onClick={() => setSide(x)}
                      className={cn(
                        "h-7 cursor-pointer border font-mono text-[11px] font-semibold",
                        side === x ? (x === "BUY" ? "border-emerald-500/60 bg-emerald-500/15 text-emerald-500" : "border-rose-500/60 bg-rose-500/15 text-rose-500") : "border-border text-muted-foreground"
                      )}
                    >
                      {x === "BUY" ? t("common.buy") : t("common.sell")}
                    </button>
                  ))}
                </div>
              </div>
              <div>
                <label className={label}>{t("common.type")}</label>
                <select value={type} onChange={(e) => setType(e.target.value as "market" | "limit")} className={selectCls}>
                  <option value="limit">{t("portfolio.pp.limit")}</option>
                  <option value="market">{t("portfolio.pp.marketDay")}</option>
                </select>
              </div>
              <div>
                <label className={label}>{t("portfolio.pp.sharesLot")}</label>
                <Input type="number" min={1} step={1} value={shares} onChange={(e) => setShares(e.target.value)} className="font-mono" />
              </div>
              <div>
                <label className={label}>{t("portfolio.pp.limitLkr")}</label>
                <Input
                  type="number"
                  step="0.01"
                  disabled={type === "market"}
                  value={type === "market" ? "" : limit}
                  placeholder={quote ? fmtNum(quote.price, 2) : ""}
                  onChange={(e) => setLimit(e.target.value)}
                  className="font-mono"
                />
              </div>
              {type === "limit" && (
                <div className="col-span-2">
                  <label className={label}>{t("portfolio.pp.validity")}</label>
                  <select value={validity} onChange={(e) => setValidity(e.target.value as "day" | "gtc")} className={selectCls}>
                    <option value="day">{t("portfolio.pp.dayExp")}</option>
                    <option value="gtc">{t("portfolio.pp.gtc", { days: rules?.gtcDays ?? 30 })}</option>
                  </select>
                </div>
              )}
              <div className="col-span-2">
                <label className={label}>{t("portfolio.pp.note")}</label>
                <Input value={note} onChange={(e) => setNote(e.target.value)} placeholder={t("portfolio.pp.optional")} />
              </div>
              <div className="col-span-2 space-y-0.5 border border-border bg-muted/30 p-1.5 font-mono text-[10px] text-muted-foreground tabular">
                <div className="flex justify-between">
                  <span>{t("portfolio.pp.band")}</span>
                  <span>{lo !== null && hi !== null ? `${fmtNum(lo, 2)} – ${fmtNum(hi, 2)}` : "n/a"}</span>
                </div>
                <div className="flex justify-between">
                  <span>{t("portfolio.pp.consideration", { at: type === "market" ? t("portfolio.pp.atLastShort") : "" })}</span>
                  <span>LKR {fmtNum(gross, 2)}</span>
                </div>
                <div className="flex justify-between">
                  <span>{t("portfolio.pp.feesEst")}</span>
                  <span>LKR {fmtNum(fees, 2)}</span>
                </div>
                <div className="flex justify-between font-semibold text-foreground">
                  <span>{side === "BUY" ? t("portfolio.pp.cashNeeded") : t("portfolio.pp.proceeds")}</span>
                  <span>LKR {fmtNum(side === "BUY" ? gross + fees : gross - fees, 2)}</span>
                </div>
              </div>
              <Button type="submit" variant="default" disabled={place.isPending || !quote || qty < 1} className="col-span-2 h-7">
                {place.isPending ? t("portfolio.pp.placing") : `${side === "BUY" ? t("common.buy") : t("common.sell")} ${qty > 0 ? qty.toLocaleString() : ""} ${quote?.shortSymbol ?? ""}`}
              </Button>
              {msg && (
                <div
                  className={cn(
                    "col-span-2 border px-2 py-1 font-mono text-[10.5px]",
                    msg.tone === "ok" ? "border-emerald-500/40 text-emerald-500" : msg.tone === "err" ? "border-rose-500/40 text-rose-500" : "border-sky-500/40 text-sky-500"
                  )}
                >
                  {msg.text}
                </div>
              )}
            </form>
          </Card>

          <Card className="flex-1">
            <CardHeader>
              <CardTitle>{t("portfolio.pp.rules")}</CardTitle>
              {confirmReset ? (
                <span className="flex items-center gap-1 font-mono text-[10px]">
                  <span className="text-rose-500">{t("portfolio.pp.eraseConfirm")}</span>
                  <button type="button" onClick={() => reset.mutate()} className="cursor-pointer border border-rose-500/50 px-1.5 text-rose-500">{t("portfolio.pp.yesReset")}</button>
                  <button type="button" onClick={() => setConfirmReset(false)} className="cursor-pointer border border-border px-1.5 text-muted-foreground">{t("common.no")}</button>
                </span>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmReset(true)}
                  className="inline-flex cursor-pointer items-center gap-1 font-mono text-[10px] text-muted-foreground hover:text-rose-500"
                >
                  <RotateCcw className="h-3 w-3" />{" "}{t("portfolio.pp.resetAccount")}</button>
              )}
            </CardHeader>
            <ul className="list-disc space-y-1 py-2 pl-6 pr-2.5 font-mono text-[10px] leading-snug text-muted-foreground">
              {(rules?.rules ?? []).map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
          </Card>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t("portfolio.pp.history")}</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">{t("portfolio.pp.historyNote")}</span>
        </CardHeader>
        {recent.length === 0 ? (
          <div className="p-3 font-mono text-[11px] text-muted-foreground">{t("portfolio.pp.noCompleted")}</div>
        ) : (
          <div className="max-h-[320px] overflow-auto">
            <table className="w-full font-mono text-[10.5px] tabular">
              <thead className="sticky top-0 bg-card text-[9.5px] uppercase text-muted-foreground">
                <tr className="border-b border-border">
                  <th className="px-2 py-1 text-left">#</th>
                  <th className="px-2 py-1 text-left">{t("portfolio.pp.placed")}</th>
                  <th className="px-2 py-1 text-left">{t("common.symbol")}</th>
                  <th className="px-2 py-1 text-left">{t("backtest.col.side")}</th>
                  <th className="px-2 py-1 text-right">{t("investors.col.shares")}</th>
                  <th className="px-2 py-1 text-right">{t("portfolio.pp.limit")}</th>
                  <th className="px-2 py-1 text-left">{t("common.status")}</th>
                  <th className="px-2 py-1 text-right">{t("portfolio.pp.fill")}</th>
                  <th className="px-2 py-1 text-right">{t("backtest.col.fees")}</th>
                  <th className="px-2 py-1 text-left">{t("portfolio.pp.detail")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/40">
                {recent.map((o) => (
                  <tr key={o.id}>
                    <td className="px-2 py-1 text-muted-foreground">{o.id}</td>
                    <td className="whitespace-nowrap px-2 py-1 text-muted-foreground">{colombo(o.createdAt)}</td>
                    <td className="px-2 py-1 font-semibold">{o.symbol.split(".")[0]}</td>
                    <td className={cn("px-2 py-1", o.side === "BUY" ? "text-emerald-500" : "text-rose-500")}>{o.side === "BUY" ? t("common.buy") : t("common.sell")}</td>
                    <td className="px-2 py-1 text-right">{fmtNum(o.shares, 0)}</td>
                    <td className="px-2 py-1 text-right">{o.limitPrice === null ? t("portfolio.pp.mkt") : fmtNum(o.limitPrice, 2)}</td>
                    <td className={cn("px-2 py-1", STATUS_TONE[o.status])}>{tDynamic(`portfolio.pp.status.${o.status}`, o.status)}</td>
                    <td className="px-2 py-1 text-right">
                      {o.fillPrice === null ? "" : fmtNum(o.fillPrice, 2)}
                      {o.filledAt && <span className="ml-1 text-muted-foreground">{colombo(o.filledAt)}</span>}
                    </td>
                    <td className="px-2 py-1 text-right text-muted-foreground">{o.feesLkr === null ? "" : fmtNum(o.feesLkr, 2)}</td>
                    <td className="max-w-[260px] truncate px-2 py-1 text-muted-foreground" title={o.reason || o.note}>
                      {o.reason || o.note || ""}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
