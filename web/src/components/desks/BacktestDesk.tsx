import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { FlaskConical, Play } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type BacktestRequest } from "@/lib/api";
import { deltaBg, deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface BacktestDeskProps {
  defaultSymbol: string;
}

export function BacktestDesk({ defaultSymbol }: BacktestDeskProps) {
  const [symbol, setSymbol] = useState(defaultSymbol || "JKH.N0000");
  const [strategy, setStrategy] = useState<BacktestRequest["strategy"]>("sma_crossover");
  const [capital, setCapital] = useState("1000000");
  const [feePct, setFeePct] = useState("1.12");

  const runMutation = useMutation({
    mutationFn: (req: BacktestRequest) => api.backtest(req),
  });

  const handleRun = (e: React.FormEvent) => {
    e.preventDefault();
    runMutation.mutate({
      symbol: symbol.trim().toUpperCase(),
      strategy,
      initialCapital: Number(capital) || 1_000_000,
      feePct: Number(feePct) || 0,
      fastPeriod: 10,
      slowPeriod: 30,
    });
  };

  const res = runMutation.data;

  return (
    <div className="flex flex-col gap-2.5">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="amber">BTST · GO ENGINE</Badge>
            <CardTitle>CSE Strategy Backtesting Lab (1Y Daily Bars)</CardTitle>
          </div>
          <span className="font-mono text-[10.5px] text-muted-foreground">
            Includes configurable 1.12% CSE statutory round-trip fee
          </span>
        </CardHeader>

        <form
          onSubmit={handleRun}
          className="grid grid-cols-1 gap-2.5 p-3 sm:grid-cols-2 lg:grid-cols-5 items-end"
        >
          <div>
            <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
              CSE Ticker
            </label>
            <Input
              value={symbol}
              onChange={(e) => setSymbol(e.target.value)}
              placeholder="JKH.N0000"
              className="font-mono uppercase"
            />
          </div>

          <div>
            <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
              Strategy Rule
            </label>
            <select
              value={strategy}
              onChange={(e) => setStrategy(e.target.value as BacktestRequest["strategy"])}
              className="h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus:ring-1 focus:ring-ring"
            >
              <option value="sma_crossover">SMA 10 / 30 Trend Crossover</option>
              <option value="rsi_mean_reversion">RSI-14 Mean Reversion (33/67)</option>
              <option value="buy_and_hold">Buy &amp; Hold Benchmark</option>
            </select>
          </div>

          <div>
            <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
              Starting Capital (LKR)
            </label>
            <Input
              type="number"
              value={capital}
              onChange={(e) => setCapital(e.target.value)}
              className="font-mono"
            />
          </div>

          <div>
            <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
              CSE Fee % (Per Side)
            </label>
            <Input
              type="number"
              step="0.01"
              value={feePct}
              onChange={(e) => setFeePct(e.target.value)}
              className="font-mono"
            />
          </div>

          <Button type="submit" variant="default" disabled={runMutation.isPending} className="h-7">
            <Play className="h-3.5 w-3.5" />
            {runMutation.isPending ? "Simulating..." : "Run Backtest"}
          </Button>
        </form>
      </Card>

      {runMutation.isError && (
        <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-3 text-xs text-rose-500">
          {(runMutation.error as Error).message}
        </div>
      )}

      {!res && !runMutation.isPending && (
        <Card className="p-8 text-center">
          <FlaskConical className="mx-auto h-7 w-7 text-amber-500 opacity-80" />
          <div className="mt-2 text-sm font-semibold">Test a Rule on Real CSE History</div>
          <p className="mx-auto mt-1 max-w-md text-xs text-muted-foreground">
            Pick any Colombo Stock Exchange ticker (such as JKH, COMB, HNB, LOLC, or AEL), select a rule, and run the pure-Go simulator to compare strategy equity against Buy &amp; Hold after Sri Lankan brokerage fees.
          </p>
        </Card>
      )}

      {res && (
        <>
          <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-5">
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Final Equity</div>
              <div className="mt-1 tabular text-lg font-bold">LKR {fmtCompact(res.finalEquity)}</div>
              <div className="font-mono text-[10px] text-muted-foreground">
                From LKR {fmtCompact(res.initialCapital)}
              </div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Strategy Return</div>
              <div className={cn("mt-1 tabular text-lg font-bold", deltaTone(res.totalReturnPct))}>
                {fmtSign(res.totalReturnPct)}%
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">After {res.feePct}% fee</div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Buy &amp; Hold</div>
              <div className={cn("mt-1 tabular text-lg font-bold", deltaTone(res.benchmarkReturnPct))}>
                {fmtSign(res.benchmarkReturnPct)}%
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">
                Alpha {fmtSign(res.totalReturnPct - res.benchmarkReturnPct)}%
              </div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Max Drawdown</div>
              <div className="mt-1 tabular text-lg font-bold text-rose-500">
                -{fmtNum(res.maxDrawdownPct)}%
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">Peak-to-trough drop</div>
            </Card>
            <Card className="p-3">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">Win Rate / Trades</div>
              <div className="mt-1 tabular text-lg font-bold">{fmtNum(res.winRatePct, 0)}%</div>
              <div className="font-mono text-[10px] text-muted-foreground">
                {res.tradeCount} executions ({res.barsTested} daily bars)
              </div>
              {res.fromDate && res.toDate && (
                <div className="font-mono text-[10px] text-muted-foreground">
                  {res.fromDate} → {res.toDate}
                </div>
              )}
            </Card>
          </div>

          <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[minmax(0,1fr)_360px]">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Badge variant="sky">EQUITY CURVE</Badge>
                  <CardTitle>{res.symbol} — Strategy vs. Buy &amp; Hold (LKR)</CardTitle>
                </div>
              </CardHeader>
              <div className="h-[290px] w-full px-3 py-2">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart data={res.equityCurve} margin={{ top: 10, right: 12, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                    <XAxis
                      dataKey="date"
                      tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                      tickLine={false}
                      axisLine={false}
                      minTickGap={34}
                      tickFormatter={(v: string) => v.slice(5)}
                    />
                    <YAxis
                      orientation="right"
                      tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                      tickLine={false}
                      axisLine={false}
                      width={56}
                      tickFormatter={(v: number) => fmtCompact(v)}
                    />
                    <Tooltip
                      contentStyle={{
                        background: "var(--popover)",
                        border: "1px solid var(--border)",
                        borderRadius: "6px",
                        fontSize: "11px",
                        fontFamily: "var(--font-mono)",
                      }}
                    />
                    <Legend wrapperStyle={{ fontSize: "11px" }} />
                    <Line
                      type="monotone"
                      dataKey="equity"
                      name="Strategy Equity"
                      stroke="#f59e0b"
                      strokeWidth={2}
                      dot={false}
                      isAnimationActive={false}
                    />
                    <Line
                      type="monotone"
                      dataKey="benchmark"
                      name="Buy & Hold"
                      stroke="#38bdf8"
                      strokeWidth={1.6}
                      strokeDasharray="4 4"
                      dot={false}
                      isAnimationActive={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card>

            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Badge variant="amber">TRADES</Badge>
                  <CardTitle>Simulated Order Log ({res.trades.length})</CardTitle>
                </div>
              </CardHeader>
              <div className="max-h-[290px] divide-y divide-border/60 overflow-y-auto">
                {res.trades.length === 0 ? (
                  <p className="p-4 text-xs text-muted-foreground">
                    No trades triggered under this rule over the tested window.
                  </p>
                ) : (
                  res.trades.map((tr, idx) => (
                    <div key={idx} className="px-3 py-2 text-xs">
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Badge variant={tr.side === "BUY" ? "positive" : "negative"}>
                            {tr.side}
                          </Badge>
                          <span className="font-mono text-[11px]">{tr.date}</span>
                        </div>
                        <span className="tabular font-semibold">LKR {fmtNum(tr.price)}</span>
                      </div>
                      <div className="mt-1 flex items-center justify-between gap-2 text-[11px] text-muted-foreground">
                        <span className="truncate">{tr.reason}</span>
                        {tr.side === "SELL" && (
                          <span
                            className={cn(
                              "rounded border px-1 py-0.2 tabular text-[10px]",
                              deltaBg(tr.pnlPct)
                            )}
                          >
                            {fmtSign(tr.pnlPct)}%
                          </span>
                        )}
                      </div>
                    </div>
                  ))
                )}
              </div>
            </Card>
          </div>
        </>
      )}
    </div>
  );
}
