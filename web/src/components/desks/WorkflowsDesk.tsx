import { useMemo, useState } from "react";
import { Play, Workflow } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import type { StockQuote } from "@/lib/api";
import { deltaBg, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface PipelineParams {
  minTurnoverM: number;
  minMarketCapB: number;
  minPct: string;
  maxPct: string;
  maxRsi: string;
}

const TEMPLATES: { id: string; name: string; desc: string; params: PipelineParams }[] = [
  {
    id: "momentum",
    name: "High-Turnover Breakout",
    desc: "Active CSE equities trading >= LKR 5M turnover and gaining >= +1.0% today",
    params: { minTurnoverM: 5, minMarketCapB: 0, minPct: "1", maxPct: "", maxRsi: "" },
  },
  {
    id: "oversold",
    name: "Oversold Blue-Chip Scan",
    desc: "Large-cap CSE stocks (>= LKR 15B Mkt Cap) with RSI-14 <= 50",
    params: { minTurnoverM: 1, minMarketCapB: 15, minPct: "", maxPct: "", maxRsi: "50" },
  },
  {
    id: "pullback",
    name: "Sharp Pullback Watch",
    desc: "Liquid stocks (>= LKR 5M turnover) down <= -1.5% on the session",
    params: { minTurnoverM: 5, minMarketCapB: 0, minPct: "", maxPct: "-1.5", maxRsi: "" },
  },
];

interface WorkflowsDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

export function WorkflowsDesk({ stocks, onInspectStock }: WorkflowsDeskProps) {
  const [activeTpl, setActiveTpl] = useState("momentum");
  const [params, setParams] = useState<PipelineParams>(TEMPLATES[0].params);
  const [ranCount, setRanCount] = useState(1);

  const applyTemplate = (id: string) => {
    const found = TEMPLATES.find((t) => t.id === id);
    if (!found) return;
    setActiveTpl(id);
    setParams(found.params);
    setRanCount((c) => c + 1);
  };

  const results = useMemo(() => {
    const minTurn = (params.minTurnoverM || 0) * 1e6;
    const minCap = (params.minMarketCapB || 0) * 1e9;
    const minP = params.minPct.trim() === "" ? null : Number(params.minPct);
    const maxP = params.maxPct.trim() === "" ? null : Number(params.maxPct);
    const maxR = params.maxRsi.trim() === "" ? null : Number(params.maxRsi);

    return stocks
      .filter((s) => {
        if (s.turnover < minTurn) return false;
        if (s.marketCap < minCap) return false;
        if (minP !== null && !Number.isNaN(minP) && s.pct < minP) return false;
        if (maxP !== null && !Number.isNaN(maxP) && s.pct > maxP) return false;
        if (maxR !== null && !Number.isNaN(maxR)) {
          if (s.rsi14 === undefined || s.rsi14 > maxR) return false;
        }
        return true;
      })
      .sort((a, b) => b.turnover - a.turnover);
  }, [stocks, params, ranCount]);

  return (
    <div className="flex flex-col gap-2">
      {/* Top Pipeline Toolbar */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2 flex-wrap">
            <Workflow className="h-3.5 w-3.5 text-primary" />
            <CardTitle>Visual Node Research Pipeline (CSE)</CardTitle>
            <Badge variant="sky">{results.length} SIGNALS MATCHED</Badge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {TEMPLATES.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => applyTemplate(t.id)}
                className={cn(
                  "rounded-[2px] border px-2 py-0.5 font-mono text-[10px] uppercase cursor-pointer",
                  activeTpl === t.id
                    ? "border-primary bg-primary text-primary-foreground font-bold"
                    : "border-border bg-secondary text-muted-foreground hover:text-foreground"
                )}
              >
                {t.name}
              </button>
            ))}
            <Button
              variant="default"
              size="xs"
              className="rounded-[2px] font-mono text-[10px]"
              onClick={() => setRanCount((c) => c + 1)}
            >
              <Play className="h-3 w-3" /> EXECUTE
            </Button>
          </div>
        </CardHeader>

        {/* Dotted Desktop Node Canvas */}
        <div
          className="relative overflow-x-auto p-4"
          style={{
            backgroundImage:
              "radial-gradient(color-mix(in oklab, var(--muted-foreground) 26%, transparent) 1px, transparent 1px)",
            backgroundSize: "16px 16px",
          }}
        >
          <div className="grid min-w-[780px] grid-cols-4 items-center gap-4">
            {/* Node 1: Data Source */}
            <div className="rounded-[2px] border border-primary/60 bg-card shadow-md">
              <div className="flex items-center justify-between border-b border-border bg-primary/15 px-2.5 py-1 font-mono text-[10px] font-bold uppercase text-primary">
                <span>01 · SOURCE</span>
                <span>LIVE</span>
              </div>
              <div className="p-2.5 space-y-1 text-xs">
                <div className="font-mono font-bold">CSE Live Feed</div>
                <p className="text-[11px] text-muted-foreground">
                  Streams {stocks.length} equities + TimescaleDB 1Y technicals from Go API.
                </p>
              </div>
            </div>

            {/* Node 2: Liquidity & Size Gate */}
            <div className="rounded-[2px] border border-cyan-500/50 bg-card shadow-md">
              <div className="flex items-center justify-between border-b border-border bg-cyan-500/12 px-2.5 py-1 font-mono text-[10px] font-bold uppercase text-cyan-600 dark:text-cyan-400">
                <span>02 · LIQUIDITY</span>
                <span>FILTER</span>
              </div>
              <div className="p-2.5 space-y-2">
                <div>
                  <label className="block font-mono text-[9.5px] uppercase text-muted-foreground">
                    Min Turnover (LKR M)
                  </label>
                  <Input
                    type="number"
                    min="0"
                    value={params.minTurnoverM}
                    onChange={(e) => setParams({ ...params, minTurnoverM: Number(e.target.value) })}
                    className="mt-0.5 h-6 font-mono text-[11px]"
                  />
                </div>
                <div>
                  <label className="block font-mono text-[9.5px] uppercase text-muted-foreground">
                    Min Mkt Cap (LKR B)
                  </label>
                  <Input
                    type="number"
                    min="0"
                    value={params.minMarketCapB}
                    onChange={(e) => setParams({ ...params, minMarketCapB: Number(e.target.value) })}
                    className="mt-0.5 h-6 font-mono text-[11px]"
                  />
                </div>
              </div>
            </div>

            {/* Node 3: Momentum & Technical Gate */}
            <div className="rounded-[2px] border border-amber-500/50 bg-card shadow-md">
              <div className="flex items-center justify-between border-b border-border bg-amber-500/12 px-2.5 py-1 font-mono text-[10px] font-bold uppercase text-amber-600 dark:text-amber-400">
                <span>03 · SIGNAL RULE</span>
                <span>MATH</span>
              </div>
              <div className="p-2.5 space-y-2">
                <div className="grid grid-cols-2 gap-1.5">
                  <div>
                    <label className="block font-mono text-[9.5px] uppercase text-muted-foreground">
                      Chg % ≥
                    </label>
                    <Input
                      value={params.minPct}
                      onChange={(e) => setParams({ ...params, minPct: e.target.value })}
                      placeholder="any"
                      className="mt-0.5 h-6 font-mono text-[11px]"
                    />
                  </div>
                  <div>
                    <label className="block font-mono text-[9.5px] uppercase text-muted-foreground">
                      Chg % ≤
                    </label>
                    <Input
                      value={params.maxPct}
                      onChange={(e) => setParams({ ...params, maxPct: e.target.value })}
                      placeholder="any"
                      className="mt-0.5 h-6 font-mono text-[11px]"
                    />
                  </div>
                </div>
                <div>
                  <label className="block font-mono text-[9.5px] uppercase text-muted-foreground">
                    RSI-14 ≤ (Backfilled)
                  </label>
                  <Input
                    value={params.maxRsi}
                    onChange={(e) => setParams({ ...params, maxRsi: e.target.value })}
                    placeholder="e.g. 40"
                    className="mt-0.5 h-6 font-mono text-[11px]"
                  />
                </div>
              </div>
            </div>

            {/* Node 4: Output Sink */}
            <div className="rounded-[2px] border border-emerald-500/50 bg-card shadow-md">
              <div className="flex items-center justify-between border-b border-border bg-emerald-500/12 px-2.5 py-1 font-mono text-[10px] font-bold uppercase text-emerald-600 dark:text-emerald-400">
                <span>04 · OUTPUT SINK</span>
                <span>LIVE</span>
              </div>
              <div className="p-2.5 space-y-1 text-xs">
                <div className="tabular text-xl font-bold text-emerald-500">
                  {results.length}{" "}
                  <span className="text-[11px] font-normal text-muted-foreground">matches</span>
                </div>
                <p className="text-[11px] text-muted-foreground">
                  Click any matched ticker below to open its full Equity Research Explorer.
                </p>
              </div>
            </div>
          </div>
        </div>
      </Card>

      {/* Live Pipeline Output Table */}
      <Card>
        <CardHeader>
          <CardTitle>Pipeline Output Signals ({results.length})</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">
            Sorted by session turnover
          </span>
        </CardHeader>
        <div className="max-h-[300px] overflow-auto">
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 bg-secondary font-mono text-[10px] uppercase text-muted-foreground">
              <tr className="border-b border-border">
                <th className="px-3 py-1.5 text-left">Symbol / Entity</th>
                <th className="px-3 py-1.5 text-right">Price (LKR)</th>
                <th className="px-3 py-1.5 text-right">Chg %</th>
                <th className="px-3 py-1.5 text-right">RSI-14</th>
                <th className="px-3 py-1.5 text-right">Turnover</th>
                <th className="px-3 py-1.5 text-right">Mkt Cap</th>
              </tr>
            </thead>
            <tbody>
              {results.length === 0 ? (
                <tr>
                  <td colSpan={6} className="p-6 text-center font-mono text-xs text-muted-foreground">
                    No equities match the active node constraints. Adjust filter values above.
                  </td>
                </tr>
              ) : (
                results.map((s) => (
                  <tr
                    key={s.symbol}
                    onClick={() => onInspectStock(s.symbol)}
                    className="border-b border-border/50 hover:bg-accent cursor-pointer"
                  >
                    <td className="px-3 py-1.5">
                      <span className="font-mono font-bold text-primary">{s.shortSymbol}</span>
                      <span className="ml-2 text-[11px] text-muted-foreground">{s.name}</span>
                    </td>
                    <td className="px-3 py-1.5 text-right tabular font-semibold">{fmtNum(s.price)}</td>
                    <td className="px-3 py-1.5 text-right">
                      <span className={cn("inline-block rounded-[2px] border px-1.5 py-0.2 tabular text-[10.5px]", deltaBg(s.pct))}>
                        {fmtSign(s.pct)}%
                      </span>
                    </td>
                    <td className="px-3 py-1.5 text-right tabular">
                      {s.rsi14 !== undefined ? fmtNum(s.rsi14, 1) : "—"}
                    </td>
                    <td className="px-3 py-1.5 text-right tabular">LKR {fmtCompact(s.turnover)}</td>
                    <td className="px-3 py-1.5 text-right tabular text-muted-foreground">
                      LKR {fmtCompact(s.marketCap)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
