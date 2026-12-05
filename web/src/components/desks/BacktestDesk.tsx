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

interface BacktestDeskProps {
  defaultSymbol: string;
}

const label = "mb-1 block font-mono text-[10px] uppercase text-muted-foreground";
const selectCls =
  "h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus:ring-1 focus:ring-ring";

const STRATEGY_LABEL: Record<BacktestStrategy, string> = {
  sma_crossover: "SMA crossover",
  rsi_mean_reversion: "RSI mean reversion",
  buy_and_hold: "Buy and hold",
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
          <div className="font-mono text-[10px] text-muted-foreground tabular">
            LKR {fmtCompact(s.finalEquity)} from {fmtCompact(capital)}
          </div>
          <div className="font-mono text-[10px] text-muted-foreground tabular">
            CAGR {s.cagrPct === null ? "n/a" : `${fmtSign(s.cagrPct)}%`} · Max DD -{fmtNum(s.maxDrawdownPct)}% · Vol{" "}
            {s.volatilityPct === null ? "n/a" : `${fmtNum(s.volatilityPct, 1)}%`}
          </div>
          {s.feesLkr > 0 && <div className="font-mono text-[10px] text-muted-foreground tabular">Fees LKR {fmtNum(s.feesLkr, 0)}</div>}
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
            <Badge variant="amber">BACKTEST</Badge>
            <CardTitle>Strategy lab on stored daily bars</CardTitle>
          </div>
          <span className="inline-flex items-center gap-1 font-mono text-[10.5px] text-muted-foreground">
            <ShieldCheck className="h-3 w-3 text-emerald-500" />
            CSE fees · liquidity cap · price band · next-session fills · long only
          </span>
        </CardHeader>
        <form onSubmit={submit} className="grid grid-cols-2 items-end gap-2.5 p-3 sm:grid-cols-3 lg:grid-cols-6">
          <div>
            <label className={label}>CSE ticker</label>
            <Input value={symbol} onChange={(e) => setSymbol(e.target.value)} placeholder="JKH.N0000" className="font-mono uppercase" />
          </div>
          <div>
            <label className={label}>Strategy</label>
            <select value={strategy} onChange={(e) => setStrategy(e.target.value as BacktestStrategy)} className={selectCls}>
              <option value="sma_crossover">SMA crossover</option>
              <option value="rsi_mean_reversion">RSI-14 mean reversion</option>
              <option value="buy_and_hold">Buy and hold</option>
            </select>
          </div>
          {strategy === "sma_crossover" && (
            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className={label}>Fast SMA</label>
                <Input type="number" min={2} value={fast} onChange={(e) => setFast(e.target.value)} className="font-mono" />
              </div>
              <div>
                <label className={label}>Slow SMA</label>
                <Input type="number" min={3} value={slow} onChange={(e) => setSlow(e.target.value)} className="font-mono" />
              </div>
            </div>
          )}
          {strategy === "rsi_mean_reversion" && (
            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className={label}>Buy ≤ RSI</label>
                <Input type="number" value={rsiBuy} onChange={(e) => setRsiBuy(e.target.value)} className="font-mono" />
              </div>
              <div>
                <label className={label}>Sell ≥ RSI</label>
                <Input type="number" value={rsiSell} onChange={(e) => setRsiSell(e.target.value)} className="font-mono" />
              </div>
            </div>
          )}
          {strategy === "buy_and_hold" && (
            <div className="font-mono text-[10px] text-muted-foreground">Enters on the second session and holds.</div>
          )}
          <div>
            <label className={label}>Capital (LKR)</label>
            <Input type="number" value={capital} onChange={(e) => setCapital(e.target.value)} className="font-mono" />
          </div>
          <div>
            <label className={label}>Period</label>
            <select value={days} onChange={(e) => setDays(e.target.value)} className={selectCls}>
              <option value="180">6 months</option>
              <option value="365">1 year</option>
              <option value="730">2 years</option>
              <option value="1825">5 years (where stored)</option>
            </select>
          </div>
          <div>
            <label className={label}>Execution</label>
            <select value={execution} onChange={(e) => setExecution(e.target.value as "next_close" | "next_open")} className={selectCls}>
              <option value="next_close">Next session close</option>
              <option value="next_open">Next session open</option>
            </select>
          </div>
          <div>
            <label className={label}>Fees per side</label>
            <select value={feeMode} onChange={(e) => setFeeMode(e.target.value as "cse" | "flat")} className={selectCls}>
              <option value="cse">CSE schedule (1.12% / 0.6125%)</option>
              <option value="flat">Flat override</option>
            </select>
          </div>
          {feeMode === "flat" && (
            <div>
              <label className={label}>Flat fee %</label>
              <Input type="number" step="0.01" value={flatFee} onChange={(e) => setFlatFee(e.target.value)} className="font-mono" />
            </div>
          )}
          <div>
            <label className={label} title="Shares filled per session as a share of the 20-session average volume">
              Max % of ADV / session
            </label>
            <Input type="number" step="1" min={1} max={100} value={maxAdv} onChange={(e) => setMaxAdv(e.target.value)} className="font-mono" />
          </div>
          <div>
            <label className={label} title="0 disables the check">
              Price band ±%
            </label>
            <Input type="number" step="1" min={0} value={band} onChange={(e) => setBand(e.target.value)} className="font-mono" />
          </div>
          <Button type="submit" variant="default" disabled={run.isPending} className="h-7">
            <Play className="h-3.5 w-3.5" />
            {run.isPending ? "Simulating…" : "Run backtest"}
          </Button>
        </form>
      </Card>

      {run.isError && (
        <div className="border border-rose-500/30 bg-rose-500/10 p-3 font-mono text-xs text-rose-500">{(run.error as Error).message}</div>
      )}

      {!res && !run.isPending && !run.isError && (
        <Card className="p-8 text-center">
          <FlaskConical className="mx-auto h-7 w-7 text-amber-500 opacity-80" />
          <div className="mt-2 text-sm font-semibold">Test a rule on stored CSE history</div>
          <p className="mx-auto mt-1 max-w-lg text-xs text-muted-foreground">
            The simulator fills each signal in the next session, pays the CSE fee schedule on both sides, never trades more than a set
            share of the stock's volume, skips sessions locked at the price band, and compares the result with buy and hold under the
            same rules and with the ASPI.
          </p>
        </Card>
      )}

      {res && (
        <>
          <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-5">
            <StatCard title={STRATEGY_LABEL[res.strategy as BacktestStrategy] ?? res.strategy} s={res.strategyStats} capital={res.initialCapital} accent="#f59e0b" />
            <StatCard
              title="Buy and hold"
              s={res.buyHoldStats}
              capital={res.initialCapital}
              accent="#38bdf8"
              note={`Strategy ${fmtSign(alpha)} pts vs buy and hold`}
            />
            <StatCard
              title="ASPI"
              s={res.aspiStats}
              capital={res.initialCapital}
              accent="#a78bfa"
              note={res.aspiStats ? (res.aspiFrom && res.aspiFrom !== res.fromDate ? `Rebased on ${res.aspiFrom}; price index, no costs` : "Price index, no costs") : res.aspiReason}
            />
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Trades</div>
              <div className="mt-1 tabular text-lg font-bold">{res.trades.length} fills</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">
                {res.roundTrips} round trips · win rate {res.winRatePct === null ? "n/a" : `${fmtNum(res.winRatePct, 0)}%`}
              </div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">Invested {fmtNum(res.exposurePct, 0)}% of sessions</div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Limits hit</div>
              <div className="mt-1 tabular text-lg font-bold">{res.partialFills} partial</div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">
                {res.blockedNoVolume} no-volume · {res.blockedPriceBand} band-locked sessions
              </div>
              <div className="font-mono text-[10px] text-muted-foreground tabular">
                {res.bars} bars · {res.fromDate} → {res.toDate}
                {res.unfilledShares > 0 ? ` · ${fmtNum(res.unfilledShares, 0)} sh unfilled` : ""}
                {res.openFallbacks > 0 ? ` · ${res.openFallbacks} close fallbacks` : ""}
              </div>
            </Card>
          </div>

          <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_380px]">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Badge variant="sky">EQUITY</Badge>
                  <CardTitle>{res.symbol} — strategy, buy and hold, ASPI (LKR)</CardTitle>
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
                <CardTitle>Assumptions</CardTitle>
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
              <CardTitle>Fills ({res.trades.length})</CardTitle>
              <span className="font-mono text-[10px] text-muted-foreground">Signal on one close, fill in the next session that trades</span>
            </CardHeader>
            {res.trades.length === 0 ? (
              <div className="p-3 font-mono text-[11px] text-muted-foreground">The rule never signalled an entry in this period.</div>
            ) : (
              <div className="max-h-[360px] overflow-auto">
                <table className="w-full font-mono text-[10.5px] tabular">
                  <thead className="sticky top-0 bg-card text-[9.5px] uppercase text-muted-foreground">
                    <tr className="border-b border-border">
                      <th className="px-2 py-1.5 text-left">Fill date</th>
                      <th className="px-2 py-1.5 text-left">Signal</th>
                      <th className="px-2 py-1.5 text-left">Side</th>
                      <th className="px-2 py-1.5 text-right">Shares</th>
                      <th className="px-2 py-1.5 text-right">Price</th>
                      <th className="px-2 py-1.5 text-right">Consideration</th>
                      <th className="px-2 py-1.5 text-right">Fees</th>
                      <th className="px-2 py-1.5 text-right">Round trip</th>
                      <th className="px-2 py-1.5 text-left">Reason</th>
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
