import { useEffect, useMemo, useState } from "react";
import { Briefcase, Plus, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import type { StockQuote } from "@/lib/api";
import { deltaBg, deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface Holding {
  id: string;
  symbol: string;
  shares: number;
  avgCost: number;
}

const DEFAULT_HOLDINGS: Holding[] = [
  { id: "h1", symbol: "JKH.N0000", shares: 15000, avgCost: 17.8 },
  { id: "h2", symbol: "COMB.N0000", shares: 1200, avgCost: 198.0 },
  { id: "h3", symbol: "AEL.N0000", shares: 3000, avgCost: 76.5 },
];

interface PortfolioDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

export function PortfolioDesk({ stocks, onInspectStock }: PortfolioDeskProps) {
  const [holdings, setHoldings] = useState<Holding[]>(() => {
    try {
      const raw = localStorage.getItem("cse-portfolio-v1");
      if (raw) return JSON.parse(raw) as Holding[];
    } catch {
      // ignore storage errors
    }
    return DEFAULT_HOLDINGS;
  });

  const [symbol, setSymbol] = useState("HNB.N0000");
  const [shares, setShares] = useState("500");
  const [avgCost, setAvgCost] = useState("390");

  useEffect(() => {
    try {
      localStorage.setItem("cse-portfolio-v1", JSON.stringify(holdings));
    } catch {
      // ignore
    }
  }, [holdings]);

  const stockMap = useMemo(() => {
    const m = new Map<string, StockQuote>();
    stocks.forEach((s) => {
      m.set(s.symbol.toUpperCase(), s);
      m.set(s.shortSymbol.toUpperCase(), s);
    });
    return m;
  }, [stocks]);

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

  const handleAdd = (e: React.FormEvent) => {
    e.preventDefault();
    const sym = symbol.trim().toUpperCase();
    const qty = Number(shares);
    const cost = Number(avgCost);
    if (!sym || qty <= 0 || cost <= 0) return;
    const resolved = stockMap.get(sym)?.symbol || (sym.includes(".") ? sym : `${sym}.N0000`);
    setHoldings((prev) => [
      ...prev,
      { id: `${Date.now()}`, symbol: resolved, shares: qty, avgCost: cost },
    ]);
    setShares("");
    setAvgCost("");
  };

  return (
    <div className="flex flex-col gap-2.5">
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
          <div className="font-mono text-[10px] uppercase text-muted-foreground">Positions</div>
          <div className="mt-1 tabular text-xl font-bold">{rows.length}</div>
          <div className="font-mono text-[10.5px] text-muted-foreground">Paper / local ledger</div>
        </Card>
      </div>

      {/* Add Position Bar + Holdings Table */}
      <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[minmax(0,1fr)_320px]">
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="amber">PORTFOLIO</Badge>
              <CardTitle>CSE Holdings &amp; Paper Ledger</CardTitle>
            </div>
            <span className="font-mono text-[10.5px] text-muted-foreground">
              Click any holding to open Stock Explorer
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
                {rows.map((r) => (
                  <tr
                    key={r.id}
                    onClick={() => onInspectStock(r.symbol)}
                    className="border-b border-border/50 hover:bg-accent/60 cursor-pointer"
                  >
                    <td className="px-3 py-2">
                      <div className="font-mono font-bold text-amber-600 dark:text-amber-400">
                        {r.short}
                      </div>
                      <div className="max-w-[180px] truncate text-[10.5px] text-muted-foreground">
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
                          setHoldings((prev) => prev.filter((x) => x.id !== r.id));
                        }}
                        aria-label={`Remove ${r.short}`}
                        className="rounded p-1 text-muted-foreground hover:bg-rose-500/15 hover:text-rose-500 cursor-pointer"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>

        {/* Add Paper Trade Form */}
        <Card className="h-fit">
          <CardHeader>
            <div className="flex items-center gap-2">
              <Briefcase className="h-3.5 w-3.5 text-amber-500" />
              <CardTitle>Log Paper Position</CardTitle>
            </div>
          </CardHeader>
          <form onSubmit={handleAdd} className="space-y-2.5 p-3">
            <div>
              <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                CSE Ticker
              </label>
              <Input
                value={symbol}
                onChange={(e) => setSymbol(e.target.value)}
                placeholder="e.g. JKH, COMB, HNB"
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
                  placeholder="1000"
                  className="font-mono"
                />
              </div>
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  Buy Price (LKR)
                </label>
                <Input
                  type="number"
                  step="0.01"
                  min="0.01"
                  value={avgCost}
                  onChange={(e) => setAvgCost(e.target.value)}
                  placeholder="18.50"
                  className="font-mono"
                />
              </div>
            </div>
            <Button type="submit" variant="default" className="w-full">
              <Plus className="h-3.5 w-3.5" /> Add Position
            </Button>
            <p className="text-[11px] text-muted-foreground">
              Saved locally in your browser and marked live against CSE quotes. Live broker order execution is intentionally excluded because CSE requires licensed broker CDS accounts.
            </p>
          </form>
        </Card>
      </div>
    </div>
  );
}
