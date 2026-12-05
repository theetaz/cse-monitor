import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowDown, ArrowUp } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi, type SectorFundamentals } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, PanelState, isNum, lkr, num, signed, toneOf } from "./shared";
import { t } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

type SortKey = "sector" | "marketCap" | "turnover" | "pe" | "pb" | "dy" | "roe" | "profitablePct" | "return1M" | "return1Y";

const COLS: { key: SortKey; label: string; title?: string }[] = [
  { key: "sector", get label() { return t("markets.int.industryGroup"); } },
  { key: "marketCap", get label() { return t("screener.col.marketCap"); } },
  { key: "turnover", get label() { return t("common.turnover"); } },
  { key: "pe", label: "P/E", get title() { return t("markets.int.sf.pe"); } },
  { key: "pb", label: "P/B", get title() { return t("markets.int.sf.pb"); } },
  { key: "dy", label: "DY %", get title() { return t("markets.int.sf.dy"); } },
  { key: "roe", label: "ROE %", get title() { return t("markets.int.sf.roe"); } },
  { key: "profitablePct", get label() { return t("markets.int.sf.profitable"); }, get title() { return t("markets.int.sf.profitableTitle"); } },
  { key: "return1M", label: "1M", get title() { return t("markets.int.sf.groupIdx"); } },
  { key: "return1Y", label: "1Y", get title() { return t("markets.int.sf.groupIdx"); } },
];

function sortVal(r: SectorFundamentals, k: SortKey): number | string | null {
  if (k === "sector") return r.sector;
  const v = r[k];
  return isNum(v) ? v : null;
}

/** Aggregate value with its coverage and the sector median beneath. */
function AggCell({
  agg,
  median,
  cov,
  dec = 2,
  note,
}: {
  agg: number | null;
  median: number | null;
  cov?: number | null;
  dec?: number;
  note?: string;
}) {
  const low = isNum(cov) && cov < 60;
  return (
    <td className="px-2 py-1 text-right" title={note ? t("markets.int.sf.aggNote", { value: num(agg, dec), note: note }) : isNum(cov) ? t("markets.int.sf.covers", { cov: cov }) : undefined}>
      <div className={cn("font-semibold", (low || note) && "text-muted-foreground")}>
        {note ? "n.m." : num(agg, dec)}
        {low && !note && <span className="ml-0.5 text-[8.5px] text-amber-500">*</span>}
      </div>
      <div className="text-[9.5px] text-muted-foreground">med {num(median, dec)}</div>
    </td>
  );
}

/** MA10: sector fundamentals by official industry group. */
export function SectorFundamentalsTable({ className, onSelectSector }: { className?: string; onSelectSector?: (sector: string) => void }) {
  const q = useQuery({ queryKey: ["sector-fundamentals"], queryFn: macroApi.sectorFundamentals, staleTime: 5 * 60_000 });
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "marketCap", desc: true });
  const v = q.data;
  const rows = useMemo(() => {
    const list = [...(v?.sectors ?? [])];
    list.sort((a, b) => {
      const x = sortVal(a, sort.key);
      const y = sortVal(b, sort.key);
      if (x === null && y === null) return 0;
      if (x === null) return 1;
      if (y === null) return -1;
      const c = typeof x === "string" ? x.localeCompare(String(y)) : x - (y as number);
      return sort.desc ? -c : c;
    });
    return list;
  }, [v, sort]);
  const asOf = rows.find((r) => r.returnAsOf)?.returnAsOf;

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA10</Badge>
          <CardTitle>{t("markets.insights.tab.sectors")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {t("markets.int.sf.head", { count: rows.length, cap: lkr(v?.total.marketCap) })}
          {v && v.unclassifiedLines > 0 ? ` · ${t("markets.int.sf.unclassified", { n: v.unclassifiedLines })}` : ""}
          {asOf ? ` · ${t("markets.int.sf.returnsTo", { date: shortDate(asOf) })}` : ""}
        </span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={t("markets.int.sf.noQuotes")} rows={10}>
        <div className="min-h-0 flex-1 overflow-auto">
          <table className="w-full text-left font-mono text-[10.5px] tabular">
            <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
              <tr>
                {COLS.map((c) => (
                  <th
                    key={c.key}
                    title={c.title}
                    onClick={() => setSort((s) => ({ key: c.key, desc: s.key === c.key ? !s.desc : c.key !== "sector" }))}
                    className={cn("cursor-pointer select-none px-2 py-1.5 hover:text-foreground", c.key !== "sector" && "text-right")}
                  >
                    <span className="inline-flex items-center gap-0.5">
                      {c.label}
                      {sort.key === c.key && (sort.desc ? <ArrowDown className="h-2.5 w-2.5" /> : <ArrowUp className="h-2.5 w-2.5" />)}
                    </span>
                  </th>
                ))}
                <th className="px-2 py-1.5 text-right">{t("markets.int.advDec")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {rows.map((r) => (
                <tr
                  key={r.sector}
                  onClick={onSelectSector ? () => onSelectSector(r.sector) : undefined}
                  className={cn("hover:bg-muted/30", onSelectSector && "cursor-pointer")}
                >
                  <td className="max-w-[210px] px-2 py-1">
                    <div className="truncate font-semibold text-foreground" title={r.sector}>
                      {r.indexCode && <span className="mr-1 text-muted-foreground">{r.indexCode}</span>}
                      {sectorLabel(r.sector)}
                    </div>
                    <div className="text-[9.5px] text-muted-foreground">{t("markets.int.sf.issuers", { issuers: r.issuers, lines: r.lines })}</div>
                  </td>
                  <td className="px-2 py-1 text-right">
                    <div className="font-semibold">{lkr(r.marketCap, false)}</div>
                    <div className="text-[9.5px] text-muted-foreground">{num(r.marketCapPct, 1, "%")}</div>
                  </td>
                  <td className="px-2 py-1 text-right" title={r.turnoverSource}>
                    <div className="font-semibold">{lkr(r.turnover, false)}</div>
                    <div className="text-[9.5px] text-muted-foreground">{num(r.turnoverPct, 1, "%")}</div>
                  </td>
                  <AggCell agg={r.pe} median={r.peMedian} cov={r.peCoveragePct} note={r.peNote} />
                  <AggCell agg={r.pb} median={r.pbMedian} cov={r.pbCoveragePct} />
                  <AggCell agg={r.dy} median={r.dyMedian} cov={r.dyCoveragePct} />
                  <AggCell agg={r.roe} median={r.roeMedian} dec={1} />
                  <td className="px-2 py-1 text-right">{num(r.profitablePct, 0, "%")}</td>
                  <td className={cn("px-2 py-1 text-right", toneOf(r.return1M))}>{signed(r.return1M, 1, "%")}</td>
                  <td className={cn("px-2 py-1 text-right", toneOf(r.return1Y))} title={r.return1YFrom ? t("markets.int.sf.from", { date: shortDate(r.return1YFrom) }) : undefined}>
                    <div>{signed(r.return1Y, 1, "%")}</div>
                    <div className="text-[9.5px] text-muted-foreground">med {signed(r.medianReturn1Y, 1, "%")}</div>
                  </td>
                  <td className="px-2 py-1 text-right">
                    <span className="text-emerald-600 dark:text-emerald-400">{r.advancers}</span>
                    <span className="text-muted-foreground"> / </span>
                    <span className="text-rose-600 dark:text-rose-400">{r.decliners}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </PanelState>
      <Basis
        lines={[
          v?.basis,
          t("markets.int.sf.foot"),
        ]}
      />
    </Card>
  );
}
