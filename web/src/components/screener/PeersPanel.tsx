import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { screenerApi, type Stat } from "@/lib/api/screener";
import { TickerLink } from "@/components/TickerLink";
import { NA } from "@/lib/coverage";
import { fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { SignalChips, VerdictChip, verdictNote } from "./cells";
import { currentLang, useT } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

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
  const t = useT();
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
        {t("screener.peers.unavailable", { error: q.error instanceof Error ? q.error.message : t("screener.peers.noResponse") })}
      </div>
    );
  }

  const d = q.data;
  if (!d.officialSector) {
    return (
      <div className="border border-border bg-background/60 p-3 font-mono text-[11px] text-muted-foreground">
        <div className="mb-1 font-semibold text-foreground">{t("screener.peers.none")}</div>
        {d.note}
        {d.sector && <div className="mt-1">{t("screener.peers.masterLabel", { sector: d.sector })}</div>}
      </div>
    );
  }

  const m = d.medians;
  const cards = [
    { label: t("screener.peers.median", { metric: "P/E" }), val: statText(m?.pe, "x"), n: m?.pe?.n },
    { label: t("screener.peers.median", { metric: "P/B" }), val: statText(m?.pb, "x"), n: m?.pb?.n },
    { label: t("screener.peers.median", { metric: "DY" }), val: statText(m?.dividendYield, "%"), n: m?.dividendYield?.n },
    { label: t("screener.peers.median", { metric: "ROE" }), val: statText(m?.roe, "%"), n: m?.roe?.n },
    { label: t("screener.peers.median", { metric: t("screener.col.return1Y") }), val: statText(m?.return1Y, "signed"), n: m?.return1Y?.n },
    { label: t("screener.peers.median", { metric: t("screener.col.epsYoyPct") }), val: statText(m?.epsYoyPct, "signed"), n: m?.epsYoyPct?.n },
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-baseline gap-2 font-mono text-[10.5px]">
        <span className="font-semibold text-foreground">{sectorLabel(d.sector)}</span>
        <span className="border border-emerald-500/40 px-1 text-[9px] uppercase text-emerald-600 dark:text-emerald-400">
          {t("screener.peers.official")}
        </span>
        <span className="text-muted-foreground">
          {t("screener.peers.summary", { lines: d.peers.length, issuers: m?.issuers ?? 0 })}
          {m && m.pe && m.pePositive < m.issuers ? t("screener.peers.peProfitable", { count: m.pe.n }) : ""}
        </span>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
        {cards.map((c) => (
          <div key={c.label} className="border border-border bg-background/60 p-2">
            <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{c.label}</div>
            <div className="mt-0.5 font-mono text-sm font-bold text-foreground tabular">{c.val}</div>
            <div className="font-mono text-[9px] text-muted-foreground/70">{c.n ? `n=${c.n}` : t("screener.peers.fewIssuers")}</div>
          </div>
        ))}
      </div>

      {chart}

      <div className="overflow-x-auto border border-border">
        <table className="w-full text-left font-mono text-[11px] tabular">
          <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
            <tr>
              <th className="px-2.5 py-2">{t("markets.insights.col.tickerCompany")}</th>
              <th className="px-2 py-2 text-right">{t("screener.col.price")}</th>
              <th className="px-2 py-2 text-right">{t("screener.col.pct")}</th>
              <th className="px-2 py-2 text-right">{t("screener.col.marketCap")}</th>
              <th className="px-2 py-2 text-right" title={verdictNote()}>P/E</th>
              <th className="px-2 py-2 text-right" title={verdictNote()}>P/B</th>
              <th className="px-2 py-2 text-right" title={verdictNote()}>DY</th>
              <th className="px-2 py-2 text-right">ROE</th>
              <th className="px-2 py-2 text-right">{t("screener.col.epsYoyPct")}</th>
              <th className="px-2 py-2 text-right">{t("screener.col.return1Y")}</th>
              <th className="px-2.5 py-2">{t("screener.col.signals")}</th>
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
                    {active && <span className="ml-1.5 bg-amber-500 px-1 text-[9px] font-bold text-black">{t("screener.peers.active")}</span>}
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
                    <VerdictChip verdict={p.dyVerdict} metric={t("screener.peers.dividendYield")} />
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
      <p className="font-mono text-[9.5px] text-muted-foreground">{currentLang() === "en" ? d.verdictNote : verdictNote()}</p>
    </div>
  );
}
