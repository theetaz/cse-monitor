import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { FlaskConical, Play, ShieldCheck } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { analyticsApi, type BacktestStrategy, type HonestBacktestRequest, type HonestStats } from "@/lib/api/analytics";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

interface BacktestDeskProps {
  defaultSymbol: string;
}

const label = "mb-1 block font-mono text-[10px] uppercase text-muted-foreground";
const selectCls =
  "h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus:ring-1 focus:ring-ring";

const STRATEGY_LABEL: Record<BacktestStrategy, string> = {
  get sma_crossover() { return t("backtest.strategy.sma"); },
  get rsi_mean_reversion() { return t("backtest.strategy.rsi"); },
  get buy_and_hold() { return t("backtest.strategy.hold"); },
};

function StatCard({ title, s, capital, note, accent }: { title: string; s: HonestStats | null; capital: number; note?: string; accent?: string }) {
  return (
    <Card className="p-3">
      <div className="flex items-center justify-between font-mono text-[10px] uppercase text-muted-foreground">
        <span className="inline-flex items-center gap-1">
          {accent && <span className="h-2 w-2" style={{ backgroundColor: accent }} />}
          {title}
        </span>
      </div>
      {s ? (
        <>
          <div className={cn("mt-1 tabular text-lg font-bold", deltaTone(s.totalReturnPct))}>{fmtSign(s.totalReturnPct)}%</div>
          <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.stat.equity", { finalEquity: fmtCompact(s.finalEquity), capital: fmtCompact(capital) })}</div>
          <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.stat.line", { cagr: s.cagrPct === null ? "n/a" : `${fmtSign(s.cagrPct)}%`, dd: fmtNum(s.maxDrawdownPct), v: " ", vol: s.volatilityPct === null ? "n/a" : `${fmtNum(s.volatilityPct, 1)}%` })}</div>
          {s.feesLkr > 0 && <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.stat.fees", { feesLkr: fmtNum(s.feesLkr, 0) })}</div>}
        </>
      ) : (
        <div className="mt-1 font-mono text-xs text-muted-foreground">n/a</div>
      )}
      {note && <div className="mt-0.5 font-mono text-[9.5px] text-muted-foreground">{note}</div>}
    </Card>
  );
}

export function BacktestDesk({ defaultSymbol }: BacktestDeskProps) {
  const [symbol, setSymbol] = useState(defaultSymbol || "JKH.N0000");
  const [strategy, setStrategy] = useState<BacktestStrategy>("sma_crossover");
  const [fast, setFast] = useState("10");
  const [slow, setSlow] = useState("30");
  const [rsiBuy, setRsiBuy] = useState("30");
  const [rsiSell, setRsiSell] = useState("70");
  const [capital, setCapital] = useState("1000000");
  const [days, setDays] = useState("365");
  const [execution, setExecution] = useState<"next_close" | "next_open">("next_close");
  const [feeMode, setFeeMode] = useState<"cse" | "flat">("cse");
  const [flatFee, setFlatFee] = useState("1.12");
  const [maxAdv, setMaxAdv] = useState("10");
  const [band, setBand] = useState("10");

  const run = useMutation({ mutationFn: (req: HonestBacktestRequest) => analyticsApi.backtest(req) });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    run.mutate({
      symbol: symbol.trim().toUpperCase(),
      strategy,
      initialCapital: Number(capital) || 1_000_000,
      fastPeriod: Number(fast) || 10,
      slowPeriod: Number(slow) || 30,
      rsiPeriod: 14,
      rsiBuy: Number(rsiBuy) || 30,
      rsiSell: Number(rsiSell) || 70,
      days: Number(days) || 365,
      execution,
      feePct: feeMode === "flat" ? Number(flatFee) || 0 : null,
      maxAdvPct: Number(maxAdv) || 10,
      priceBandPct: Number(band) >= 0 ? Number(band) : 10,
    });
  };

  const res = run.data;
  const alpha = res ? res.strategyStats.totalReturnPct - res.buyHoldStats.totalReturnPct : 0;

  return (
    <div className="flex flex-col gap-2.5">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="amber">{t("backtest.title")}</Badge>
            <CardTitle>{t("backtest.subtitle")}</CardTitle>
          </div>
          <span className="inline-flex items-center gap-1 font-mono text-[10.5px] text-muted-foreground">
            <ShieldCheck className="h-3 w-3 text-emerald-500" />{t("backtest.rules")}</span>
        </CardHeader>
        <form onSubmit={submit} className="grid grid-cols-2 items-end gap-2.5 p-3 sm:grid-cols-3 lg:grid-cols-6">
          <div>
            <label className={label}>{t("backtest.ticker")}</label>
            <Input value={symbol} onChange={(e) => setSymbol(e.target.value)} placeholder="JKH.N0000" className="font-mono uppercase" />
          </div>
          <div>
            <label className={label}>{t("backtest.strategy.label")}</label>
            <select value={strategy} onChange={(e) => setStrategy(e.target.value as BacktestStrategy)} className={selectCls}>
              <option value="sma_crossover">{t("backtest.strategy.sma")}</option>
              <option value="rsi_mean_reversion">{t("backtest.strategy.rsi14")}</option>
              <option value="buy_and_hold">{t("backtest.strategy.hold")}</option>
            </select>
          </div>
          {strategy === "sma_crossover" && (
            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className={label}>{t("backtest.fastSma")}</label>
                <Input type="number" min={2} value={fast} onChange={(e) => setFast(e.target.value)} className="font-mono" />
              </div>
              <div>
                <label className={label}>{t("backtest.slowSma")}</label>
                <Input type="number" min={3} value={slow} onChange={(e) => setSlow(e.target.value)} className="font-mono" />
              </div>
            </div>
          )}
          {strategy === "rsi_mean_reversion" && (
            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className={label}>{t("backtest.buyRsi")}</label>
                <Input type="number" value={rsiBuy} onChange={(e) => setRsiBuy(e.target.value)} className="font-mono" />
              </div>
              <div>
                <label className={label}>{t("backtest.sellRsi")}</label>
                <Input type="number" value={rsiSell} onChange={(e) => setRsiSell(e.target.value)} className="font-mono" />
              </div>
            </div>
          )}
          {strategy === "buy_and_hold" && (
            <div className="font-mono text-[10px] text-muted-foreground">{t("backtest.holdNote")}</div>
          )}
          <div>
            <label className={label}>{t("backtest.capital")}</label>
            <Input type="number" value={capital} onChange={(e) => setCapital(e.target.value)} className="font-mono" />
          </div>
          <div>
            <label className={label}>{t("common.period")}</label>
            <select value={days} onChange={(e) => setDays(e.target.value)} className={selectCls}>
              <option value="180">{t("backtest.p6m")}</option>
              <option value="365">{t("backtest.p1y")}</option>
              <option value="730">{t("backtest.p2y")}</option>
              <option value="1825">{t("backtest.p5y")}</option>
            </select>
          </div>
          <div>
            <label className={label}>{t("backtest.execution")}</label>
            <select value={execution} onChange={(e) => setExecution(e.target.value as "next_close" | "next_open")} className={selectCls}>
              <option value="next_close">{t("backtest.nextClose")}</option>
              <option value="next_open">{t("backtest.nextOpen")}</option>
            </select>
          </div>
          <div>
            <label className={label}>{t("backtest.feesSide")}</label>
            <select value={feeMode} onChange={(e) => setFeeMode(e.target.value as "cse" | "flat")} className={selectCls}>
              <option value="cse">{t("backtest.cseSchedule")}</option>
              <option value="flat">{t("backtest.flatOverride")}</option>
            </select>
          </div>
          {feeMode === "flat" && (
            <div>
              <label className={label}>{t("backtest.flatFee")}</label>
              <Input type="number" step="0.01" value={flatFee} onChange={(e) => setFlatFee(e.target.value)} className="font-mono" />
            </div>
          )}
          <div>
            <label className={label} title={t("backtest.advTitle")}>{t("backtest.adv")}</label>
            <Input type="number" step="1" min={1} max={100} value={maxAdv} onChange={(e) => setMaxAdv(e.target.value)} className="font-mono" />
          </div>
          <div>
            <label className={label} title={t("backtest.bandOff")}>{t("backtest.band")}</label>
            <Input type="number" step="1" min={0} value={band} onChange={(e) => setBand(e.target.value)} className="font-mono" />
          </div>
          <Button type="submit" variant="default" disabled={run.isPending} className="h-7">
            <Play className="h-3.5 w-3.5" />
            {run.isPending ? t("backtest.simulating") : t("backtest.run")}
          </Button>
        </form>
      </Card>

      {run.isError && (
        <div className="border border-rose-500/30 bg-rose-500/10 p-3 font-mono text-xs text-rose-500">{(run.error as Error).message}</div>
      )}

      {!res && !run.isPending && !run.isError && (
        <Card className="p-8 text-center">
          <FlaskConical className="mx-auto h-7 w-7 text-amber-500 opacity-80" />
          <div className="mt-2 text-sm font-semibold">{t("backtest.emptyTitle")}</div>
          <p className="mx-auto mt-1 max-w-lg text-xs text-muted-foreground">{t("backtest.emptyBody")}</p>
        </Card>
      )}

      {res && (
        <>
          <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-5">
            <StatCard title={STRATEGY_LABEL[res.strategy as BacktestStrategy] ?? res.strategy} s={res.strategyStats} capital={res.initialCapital} accent="#f59e0b" />
            <StatCard
              title={t("backtest.strategy.hold")}
              s={res.buyHoldStats}
              capital={res.initialCapital}
              accent="#38bdf8"
              note={t("backtest.vsHold", { fmtSign: fmtSign(alpha) })}
            />
            <StatCard
              title="ASPI"
              s={res.aspiStats}
              capital={res.initialCapital}
              accent="#a78bfa"
              note={res.aspiStats ? (res.aspiFrom && res.aspiFrom !== res.fromDate ? t("backtest.rebased", { aspiFrom: res.aspiFrom }) : t("backtest.priceIndexNoCost")) : res.aspiReason}
            />
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">{t("common.trades")}</div>
              <div className="mt-1 tabular text-lg font-bold">{res.trades.length} fills</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.roundTrips", { trips: res.roundTrips, win: res.winRatePct === null ? "n/a" : `${fmtNum(res.winRatePct, 0)}%` })}</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.invested", { exposurePct: fmtNum(res.exposurePct, 0) })}</div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">{t("backtest.limits")}</div>
              <div className="mt-1 tabular text-lg font-bold">{res.partialFills} partial</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.blocked", { blockedNoVolume: res.blockedNoVolume, blockedPriceBand: res.blockedPriceBand })}</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">{t("backtest.barsLine", { bars: res.bars, from: res.fromDate, to: res.toDate, unfilled: res.unfilledShares > 0 ? t("backtest.unfilled", { unfilledShares: fmtNum(res.unfilledShares, 0) }) : "", fallbacks: res.openFallbacks > 0 ? t("backtest.fallbacks", { openFallbacks: res.openFallbacks }) : "" })}</div>
            </Card>
          </div>

          <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_380px]">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Badge variant="sky">{t("backtest.equity")}</Badge>
                  <CardTitle>{t("backtest.equityNote", { symbol: res.symbol })}</CardTitle>
                </div>
              </CardHeader>
              <div className="h-[280px] w-full px-3 py-2">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart data={res.curve} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="currentColor" className="text-border" opacity={0.5} />
                    <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                    <YAxis tick={{ fontSize: 10 }} tickFormatter={(v) => fmtCompact(v)} width={56} domain={["auto", "auto"]} />
                    <Tooltip
                      contentStyle={{ fontSize: 11, fontFamily: "monospace" }}
                      formatter={(v) => (typeof v === "number" ? `LKR ${fmtNum(v, 0)}` : String(v))}
                    />
                    <Legend wrapperStyle={{ fontSize: 10 }} />
                    <Line type="monotone" dataKey="equity" name="Strategy" stroke="#f59e0b" dot={false} strokeWidth={1.8} isAnimationActive={false} />
                    <Line type="monotone" dataKey="buyHold" name="Buy and hold" stroke="#38bdf8" dot={false} strokeWidth={1.4} isAnimationActive={false} />
                    <Line type="monotone" dataKey="aspi" name="ASPI" stroke="#a78bfa" dot={false} strokeWidth={1.2} strokeDasharray="4 3" connectNulls isAnimationActive={false} />
                  </LineChart>
                </ResponsiveContainer>
              </div>
              <div className="h-[110px] w-full border-t border-border px-3 py-1">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={res.curve} margin={{ top: 4, right: 12, left: 0, bottom: 0 }}>
                    <XAxis dataKey="date" hide />
                    <YAxis tick={{ fontSize: 10 }} width={56} tickFormatter={(v) => `${v}%`} domain={["dataMin", 0]} />
                    <Tooltip contentStyle={{ fontSize: 11, fontFamily: "monospace" }} formatter={(v) => (typeof v === "number" ? `${fmtNum(v, 2)}%` : String(v))} />
                    <Area type="monotone" dataKey="drawdownPct" name="Strategy drawdown" stroke="#f43f5e" fill="#f43f5e" fillOpacity={0.25} isAnimationActive={false} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </Card>
            <Card className="h-full">
              <CardHeader>
                <CardTitle>{t("backtest.assumptions")}</CardTitle>
              </CardHeader>
              <ol className="flex-1 list-decimal space-y-1.5 overflow-y-auto py-2 pl-7 pr-3 font-mono text-[10px] leading-snug text-muted-foreground xl:max-h-[390px]">
                {res.assumptions.map((a) => (
                  <li key={a}>{a}</li>
                ))}
              </ol>
            </Card>
          </div>

          <Card>
            <CardHeader>
              <CardTitle>{t("backtest.fills", { tradesCount: res.trades.length })}</CardTitle>
              <span className="font-mono text-[10px] text-muted-foreground">{t("backtest.fillsNote")}</span>
            </CardHeader>
            {res.trades.length === 0 ? (
              <div className="p-3 font-mono text-[11px] text-muted-foreground">{t("backtest.noEntry")}</div>
            ) : (
              <div className="max-h-[360px] overflow-auto">
                <table className="w-full font-mono text-[10.5px] tabular">
                  <thead className="sticky top-0 bg-card text-[9.5px] uppercase text-muted-foreground">
                    <tr className="border-b border-border">
                      <th className="px-2 py-1.5 text-left">{t("backtest.col.fillDate")}</th>
                      <th className="px-2 py-1.5 text-left">{t("backtest.col.signal")}</th>
                      <th className="px-2 py-1.5 text-left">{t("backtest.col.side")}</th>
                      <th className="px-2 py-1.5 text-right">{t("investors.col.shares")}</th>
                      <th className="px-2 py-1.5 text-right">{t("common.price")}</th>
                      <th className="px-2 py-1.5 text-right">{t("backtest.col.consideration")}</th>
                      <th className="px-2 py-1.5 text-right">{t("backtest.col.fees")}</th>
                      <th className="px-2 py-1.5 text-right">{t("backtest.col.roundTrip")}</th>
                      <th className="px-2 py-1.5 text-left">{t("backtest.col.reason")}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border/40">
                    {res.trades.map((t, i) => (
                      <tr key={`${t.date}-${i}`}>
                        <td className="px-2 py-1">{t.date}</td>
                        <td className="px-2 py-1 text-muted-foreground">{t.signalDate}</td>
                        <td className={cn("px-2 py-1 font-semibold", t.side === "BUY" ? "text-emerald-500" : "text-rose-500")}>
                          {t.side}
                          {t.partial && <span className="ml-1 text-[9px] font-normal text-amber-500">partial</span>}
                        </td>
                        <td className="px-2 py-1 text-right">{fmtNum(t.shares, 0)}</td>
                        <td className="px-2 py-1 text-right">
                          {fmtNum(t.price, 2)}
                          {t.priceBasis === "open" && <span className="ml-0.5 text-[9px] text-muted-foreground">o</span>}
                        </td>
                        <td className="px-2 py-1 text-right">{fmtNum(t.gross, 0)}</td>
                        <td className="px-2 py-1 text-right text-muted-foreground">{fmtNum(t.fees, 2)}</td>
                        <td className={cn("px-2 py-1 text-right", deltaTone(t.pnlPct))}>{t.pnlPct == null ? "" : `${fmtSign(t.pnlPct)}%`}</td>
                        <td className="max-w-[280px] truncate px-2 py-1 text-muted-foreground" title={t.reason}>
                          {t.reason}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}
    </div>
  );
}
