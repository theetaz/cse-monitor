import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { screenerApi, type Stat } from "@/lib/api/screener";
import { TickerLink } from "@/components/TickerLink";
import { NA } from "@/lib/coverage";
import { fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { SignalChips, VERDICT_NOTE, VerdictChip } from "./cells";

interface PeersPanelProps {
  symbol: string;
  onSelectSymbol: (symbol: string) => void;
  /** Rendered between the median cards and the table (e.g. the scatter chart). */
  chart?: ReactNode;
}

function statText(s: Stat | undefined, kind: "x" | "%" | "signed"): string {
  if (!s) return NA;
  if (kind === "x") return `${fmtNum(s.median, 2)}x`;
  if (kind === "signed") return `${fmtSign(s.median, 1)}%`;
  return `${fmtNum(s.median, 2)}%`;
}

function pctCell(v: number | undefined) {
  if (v == null) return <span className="text-muted-foreground/50">{NA}</span>;
  return <span className={v >= 0 ? "text-emerald-500" : "text-rose-500"}>{fmtSign(v, 1)}%</span>;
}

/**
 * Peers on the official CSE industry group (security master), with sector
 * medians and relative-valuation verdicts. Securities without an official
 * group get no peer table instead of a heuristic guess.
 */
export function PeersPanel({ symbol, onSelectSymbol, chart }: PeersPanelProps) {
  const q = useQuery({
    queryKey: ["stock-peers", symbol],
    queryFn: () => screenerApi.peers(symbol),
    staleTime: 60_000,
  });

  if (q.isLoading) {
    return (
      <div className="space-y-1.5">
        {Array.from({ length: 6 }).map((_, i) => (
          <div key={i} className="h-6 animate-pulse bg-muted/60" />
        ))}
      </div>
    );
  }
  if (q.error || !q.data) {
    return (
      <div className="border border-rose-500/40 p-3 font-mono text-[11px] text-rose-500">
        Peers unavailable: {q.error instanceof Error ? q.error.message : "no response"}
      </div>
    );
  }

  const d = q.data;
  if (!d.officialSector) {
    return (
      <div className="border border-border bg-background/60 p-3 font-mono text-[11px] text-muted-foreground">
        <div className="mb-1 font-semibold text-foreground">No official sector peers</div>
        {d.note}
        {d.sector && <div className="mt-1">Security-master label: {d.sector}</div>}
      </div>
    );
  }

  const m = d.medians;
  const cards = [
    { label: "Median P/E", val: statText(m?.pe, "x"), n: m?.pe?.n },
    { label: "Median P/B", val: statText(m?.pb, "x"), n: m?.pb?.n },
    { label: "Median DY", val: statText(m?.dividendYield, "%"), n: m?.dividendYield?.n },
    { label: "Median ROE", val: statText(m?.roe, "%"), n: m?.roe?.n },
    { label: "Median 1Y", val: statText(m?.return1Y, "signed"), n: m?.return1Y?.n },
    { label: "Median EPS YoY", val: statText(m?.epsYoyPct, "signed"), n: m?.epsYoyPct?.n },
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-baseline gap-2 font-mono text-[10.5px]">
        <span className="font-semibold text-foreground">{d.sector}</span>
        <span className="border border-emerald-500/40 px-1 text-[9px] uppercase text-emerald-600 dark:text-emerald-400">
          official CSE industry group
        </span>
        <span className="text-muted-foreground">
          {d.peers.length} lines · {m?.issuers ?? 0} issuers · medians count each issuer once
          {m && m.pe && m.pePositive < m.issuers ? ` · P/E median uses ${m.pe.n} profitable issuers` : ""}
        </span>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
        {cards.map((c) => (
          <div key={c.label} className="border border-border bg-background/60 p-2">
            <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{c.label}</div>
            <div className="mt-0.5 font-mono text-sm font-bold text-foreground tabular">{c.val}</div>
            <div className="font-mono text-[9px] text-muted-foreground/70">{c.n ? `n=${c.n}` : "fewer than 3 issuers"}</div>
          </div>
        ))}
      </div>

      {chart}

      <div className="overflow-x-auto border border-border">
        <table className="w-full text-left font-mono text-[11px] tabular">
          <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
            <tr>
              <th className="px-2.5 py-2">Ticker / Company</th>
              <th className="px-2 py-2 text-right">Price</th>
              <th className="px-2 py-2 text-right">Chg %</th>
              <th className="px-2 py-2 text-right">Mkt cap</th>
              <th className="px-2 py-2 text-right" title={VERDICT_NOTE}>P/E</th>
              <th className="px-2 py-2 text-right" title={VERDICT_NOTE}>P/B</th>
              <th className="px-2 py-2 text-right" title={VERDICT_NOTE}>DY</th>
              <th className="px-2 py-2 text-right">ROE</th>
              <th className="px-2 py-2 text-right">EPS YoY</th>
              <th className="px-2 py-2 text-right">1Y</th>
              <th className="px-2.5 py-2">Signals</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/50">
            {d.peers.map((p) => {
              const active = p.symbol === d.symbol;
              return (
                <tr
                  key={p.symbol}
                  onClick={() => onSelectSymbol(p.symbol)}
                  className={cn("cursor-pointer transition-colors hover:bg-muted/40", active && "bg-amber-500/12 font-semibold")}
                >
                  <td className="px-2.5 py-1.5">
                    <TickerLink symbol={p.symbol} onNavigate={onSelectSymbol} className="font-semibold text-amber-600 dark:text-amber-400">
                      {p.shortSymbol}
                    </TickerLink>
                    {p.shareClass && p.shareClass !== "N" && (
                      <span className="ml-1 text-[9px] text-muted-foreground">{p.shareClass}</span>
                    )}
                    {active && <span className="ml-1.5 bg-amber-500 px-1 text-[9px] font-bold text-black">ACTIVE</span>}
                    <div className="max-w-[180px] truncate font-sans text-[10px] font-normal text-muted-foreground">{p.name}</div>
                  </td>
                  <td className="px-2 py-1.5 text-right">{p.price ? fmtNum(p.price, 2) : NA}</td>
                  <td className="px-2 py-1.5 text-right">{pctCell(p.pct)}</td>
                  <td className="px-2 py-1.5 text-right">{p.marketCap ? fmtCompact(p.marketCap) : NA}</td>
                  <td className="whitespace-nowrap px-2 py-1.5 text-right">
                    {p.pe != null ? fmtNum(p.pe, 1) : NA}
                    <VerdictChip verdict={p.peVerdict} metric="P/E" />
                  </td>
                  <td className="whitespace-nowrap px-2 py-1.5 text-right">
                    {p.pb != null ? fmtNum(p.pb, 2) : NA}
                    <VerdictChip verdict={p.pbVerdict} metric="P/B" />
                  </td>
                  <td className="whitespace-nowrap px-2 py-1.5 text-right">
                    {p.dividendYield != null ? `${fmtNum(p.dividendYield, 2)}%` : NA}
                    <VerdictChip verdict={p.dyVerdict} metric="Dividend yield" />
                  </td>
                  <td className="px-2 py-1.5 text-right">{p.roe != null ? `${fmtNum(p.roe, 1)}%` : NA}</td>
                  <td className="px-2 py-1.5 text-right">{pctCell(p.epsYoyPct)}</td>
                  <td className="px-2 py-1.5 text-right">{pctCell(p.return1Y)}</td>
                  <td className="px-2.5 py-1.5">
                    <SignalChips signals={p.signals} max={2} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="font-mono text-[9.5px] text-muted-foreground">{d.verdictNote}</p>
    </div>
  );
}
